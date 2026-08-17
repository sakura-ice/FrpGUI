// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEnumerateLangsAlwaysIncludesBuiltins 断言即便磁盘上没有任何 lang 目录，
// 语言菜单也始终列出内置的 en / zh-CN / zh-TW（删光文件仍能选中可用语言）。
// TestEnumerateLangsAlwaysIncludesBuiltins asserts that even with no lang dir on disk, the
// language menu always lists the built-in en / zh-CN / zh-TW.
func TestEnumerateLangsAlwaysIncludesBuiltins(t *testing.T) {
	want := map[string]bool{"en": true, "zh-CN": true, "zh-TW": true}
	got := map[string]bool{}
	for _, c := range enumerateLangs() {
		got[c] = true
	}
	for code := range want {
		if !got[code] {
			t.Errorf("enumerateLangs missing built-in language %q", code)
		}
	}
}

// TestBuiltinLangBytes 校验内嵌兜底包的字节可取、且非内置语言返回不存在。
// TestBuiltinLangBytes checks the embedded fallback packs are retrievable and non-built-ins miss.
func TestBuiltinLangBytes(t *testing.T) {
	for _, code := range []string{"en", "zh-CN", "zh-TW"} {
		b, ok := builtinLangBytes(code)
		if !ok || len(b) == 0 {
			t.Errorf("builtinLangBytes(%q) = (%d bytes, %v), want non-empty", code, len(b), ok)
		}
	}
	if _, ok := builtinLangBytes("fr"); ok {
		t.Errorf("builtinLangBytes(%q) should be absent (not a built-in)", "fr")
	}
}

// TestBuiltinLangFallbackWhenFilesAbsent 模拟「用户删光所有 lang/*.toml」：
// 切到不含 lang 目录的临时目录后，loadLang 仍应回退到内嵌包，界面文案与 lang_name 正常解析。
// TestBuiltinLangFallbackWhenFilesAbsent simulates deleting every lang/*.toml: after chdir to a
// temp dir with no lang dir, loadLang must still fall back to the embedded pack so UI text and
// lang_name resolve.
func TestBuiltinLangFallbackWhenFilesAbsent(t *testing.T) {
	dir := t.TempDir()
	old, _ := os.Getwd()
	defer os.Chdir(old)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	loadLang("zh-CN")
	if got := T("menu_language"); got == "" || got == "!menu_language" {
		t.Fatalf("embedded zh-CN not loaded: T(menu_language)=%q", got)
	}
	if name := langNameOf("zh-CN"); name == "zh-CN" {
		t.Fatalf("langNameOf(zh-CN) should resolve the built-in lang_name, got %q", name)
	}

	// 加载一个非内置的删除语言应回退到内置英文，而非满屏 !key。
	// Loading a deleted non-built-in language should fall back to embedded English, not "!key".
	loadLang("fr")
	if got := T("menu_language"); got == "" || got == "!menu_language" {
		t.Fatalf("deleted non-built-in lang should fall back to en: T(menu_language)=%q", got)
	}
}

// TestBuiltinLangFileOverride 校验「磁盘同名文件覆盖内置」：在临时 lang 目录放一份
// zh-CN.toml（刻意改了 lang_name），loadLang 应优先采用文件版本而非内嵌。
// TestBuiltinLangFileOverride checks same-name file precedence: a zh-CN.toml in a temp lang dir
// (with a tweaked lang_name) must be picked over the embedded pack.
func TestBuiltinLangFileOverride(t *testing.T) {
	dir := t.TempDir()
	langDir := filepath.Join(dir, "lang")
	if err := os.MkdirAll(langDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 取一份内嵌原版内容，仅改写 lang_name 行，证明加载的是文件而非内置。
	// Take the embedded original, change only the lang_name line to prove the file (not built-in) is used.
	b, ok := builtinLangBytes("zh-CN")
	if !ok {
		t.Fatal("cannot read embedded zh-CN for override test")
	}
	marker := "ZH-CN-OVERRIDE-MARKER"
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "lang_name") {
			out = append(out, "lang_name = \""+marker+"\"")
			continue
		}
		out = append(out, line)
	}
	if err := os.WriteFile(filepath.Join(langDir, "zh-CN.toml"), []byte(strings.Join(out, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	old, _ := os.Getwd()
	defer os.Chdir(old)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	loadLang("zh-CN")
	if name := langNameOf("zh-CN"); name != marker {
		t.Fatalf("file override not applied: langNameOf(zh-CN)=%q, want %q", name, marker)
	}
}
