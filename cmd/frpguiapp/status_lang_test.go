// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// TestStatusCodesMatchLangKeys 直接从源码提取 FrpcManager 实际使用的状态代码
// （process.go 的 setStatus/statusCode 字面量 + panels.go 的 StatusCode()=="..." 判断），
// 断言每个 code 拼成的 status_<code> 在所有语言包里都有对应翻译 key。
//
// 这个测试专门拦住「代码状态代码的分隔符/拼写与语言包 key 不符」的回归——
// 此前 start_failed/conn_failed 在代码里用连字符、语言包用下划线，导致运行时
// T("status_conn-failed") 找不到，界面显示 !status_conn-failed；而仅校验语言包
// 之间键集一致的 TestLangPackConsistency 抓不到这类「代码侧拼错 key」的问题。
// TestStatusCodesMatchLangKeys extracts the actual status-code literals used by the code
// (setStatus / statusCode in process.go, StatusCode()=="..." in panels.go) and asserts that
// every status_<code> exists in all language packs. It guards against a mismatch between the
// code-side status code spelling and the language-pack key spelling (e.g. hyphen vs underscore).
func TestStatusCodesMatchLangKeys(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file path")
	}
	pkgDir := filepath.Dir(thisFile)               // .../cmd/frpguiapp
	repoRoot := filepath.Dir(filepath.Dir(pkgDir)) // repo root (FrpGUI/)

	// 提取源码中使用到的状态代码字面量。
	// Extract the status-code literals used in the source.
	srcFiles := []string{
		filepath.Join(pkgDir, "process.go"),
		filepath.Join(pkgDir, "panels.go"),
	}
	re := regexp.MustCompile(`setStatus\(\s*"([^"]+)"|StatusCode\(\)\s*==\s*"([^"]+)"|statusCode:\s*"([^"]+)"`)
	codes := map[string]bool{}
	for _, sf := range srcFiles {
		data, err := os.ReadFile(sf)
		if err != nil {
			t.Fatalf("read %s: %v", sf, err)
		}
		for _, m := range re.FindAllStringSubmatch(string(data), -1) {
			c := m[1]
			if c == "" {
				c = m[2]
			}
			if c == "" {
				c = m[3]
			}
			if c != "" {
				codes[c] = true
			}
		}
	}
	if len(codes) == 0 {
		t.Fatal("no status codes extracted from source — extraction regex may be out of date")
	}

	langDir := filepath.Join(repoRoot, "lang")
	entries, err := filepath.Glob(filepath.Join(langDir, "*.toml"))
	if err != nil {
		t.Fatalf("glob lang dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatalf("no language packs found in %s", langDir)
	}

	for _, path := range entries {
		code := strings.TrimSuffix(filepath.Base(path), ".toml")
		keys, err := loadTomlKeys(path)
		if err != nil {
			t.Errorf("pack %s: parse error: %v", code, err)
			continue
		}
		for c := range codes {
			key := "status_" + c
			if _, ok := keys[key]; !ok {
				t.Errorf("pack %s: status code %q -> key %q missing (untranslatable: UI would show !%s at runtime)",
					code, c, key, key)
			}
		}
	}
}
