// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// TestLangPackConsistency 校验 lang/ 下每个语言包的键集与母语参考包 en.toml 完全一致
// （无缺键、无多余键），且每个包都定义了非空的 lang_name（语言菜单依赖它显示）。
// 这能拦住此前出现过的「13 个语言包仍是英文占位 / 存在死键」的漂移——CI 每次 push 都会跑。
// TestLangPackConsistency asserts that every language pack under lang/ has exactly the same key
// set as the canonical English pack (en.toml) — no missing and no extra keys — and that each
// pack defines a non-empty lang_name (the language menu relies on it). This guards against the
// earlier drift where 13 packs still shipped English placeholders / dead keys; CI runs it on
// every push.
func TestLangPackConsistency(t *testing.T) {
	// 用调用方文件名反推仓库根，避免依赖测试工作目录（go test 在 cmd/frpguiapp 下运行，
	// 直接相对 lang/ 会找不到）。
	// Resolve the repo root from this file's path instead of relying on the test's cwd
	// (go test runs inside cmd/frpguiapp, so a relative lang/ lookup would miss).
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file path")
	}
	pkgDir := filepath.Dir(thisFile)               // .../cmd/frpguiapp
	repoRoot := filepath.Dir(filepath.Dir(pkgDir)) // repo root (FrpGUI/)
	langDir := filepath.Join(repoRoot, "lang")

	entries, err := filepath.Glob(filepath.Join(langDir, "*.toml"))
	if err != nil {
		t.Fatalf("glob lang dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("no language packs found in %s", langDir)
	}

	const ref = "en"
	refKeys, err := loadTomlKeys(filepath.Join(langDir, ref+".toml"))
	if err != nil {
		t.Fatalf("load reference pack %s.toml: %v", ref, err)
	}

	for _, path := range entries {
		code := strings.TrimSuffix(filepath.Base(path), ".toml")
		keys, err := loadTomlKeys(path)
		if err != nil {
			t.Errorf("pack %s: parse error: %v", code, err)
			continue
		}
		if name, ok := keys["lang_name"]; !ok || strings.TrimSpace(name) == "" {
			t.Errorf("pack %s: missing or empty lang_name", code)
		}
		if code == ref {
			continue
		}
		missing, extra := keyDiff(refKeys, keys)
		for _, k := range missing {
			t.Errorf("pack %s: missing key %q (present in %s)", code, k, ref)
		}
		for _, k := range extra {
			t.Errorf("pack %s: extra key %q (not in %s)", code, k, ref)
		}
	}
}

// loadTomlKeys 把语言包解析为扁平键值表（与 lang.go 的 loadLang 同构）。
// loadTomlKeys parses a language pack into a flat key-value table (same shape as lang.go's loadLang).
func loadTomlKeys(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tbl map[string]string
	if err := toml.Unmarshal(data, &tbl); err != nil {
		return nil, err
	}
	return tbl, nil
}

// keyDiff 返回 ref 有而 got 无的缺键，以及 got 有而 ref 无的多键（均已排序）。
// keyDiff returns the keys missing from got (present in ref) and the extra keys in got,
// both sorted.
func keyDiff(ref, got map[string]string) (missing, extra []string) {
	for k := range ref {
		if _, ok := got[k]; !ok {
			missing = append(missing, k)
		}
	}
	for k := range got {
		if _, ok := ref[k]; !ok {
			extra = append(extra, k)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	return
}
