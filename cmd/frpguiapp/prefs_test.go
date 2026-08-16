package main

import (
	"os"
	"testing"
)

// TestThemePersistedRoundTrip 端到端验证：把「深色主题 dark」写入偏好文件，
// 再重置全局并重新加载，确认能从 settings.json 恢复；并验证 applyTheme 把语义变量 Th
// 填成对应的深色配色（菜单栏底色应为暗色 L≈22，而非浅色 L≈88）。
// End-to-end check: persist theme=dark, reset the global, reload, and assert it's restored;
// also verifies applyTheme fills Th with the dark palette (the "dark" theme is dark-flagged).
func TestThemePersistedRoundTrip(t *testing.T) {
	// 测试运行于包目录，主题回退目录是 cwd/theme；这里只需内置 "dark"，无需复制文件。
	// Tests run in the package dir; the built-in "dark" theme needs no file copy.
	tmp := t.TempDir()
	oldWd, _ := os.Getwd()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWd)

	initPrefs()
	if prefsPath == "" {
		t.Skip("prefsPath not resolvable in this environment")
	}
	defer os.Remove(prefsPath)

	origTheme := appTheme
	defer func() { appTheme = origTheme }()

	// 设为非默认「深色主题」并持久化（模拟 setTheme 的写入）。
	wantTheme := "dark"
	appTheme = wantTheme
	persistPrefs()

	// 模拟「下次启动」：清空全局，重新从文件加载。
	appTheme = "minimal"
	loadPrefs()

	if appTheme != wantTheme {
		t.Errorf("theme NOT restored from prefs: got %q want %q", appTheme, wantTheme)
		return
	}
	// 按主题填充语义变量并确认确实是深色配色（菜单栏底色应为暗色 L≈22）。
	applyTheme()
	if Th.MenuBarBg[2] >= 50 {
		t.Errorf("Th not filled with dark palette: MenuBarBg L=%v want < 50", Th.MenuBarBg[2])
		return
	}
	t.Logf("OK restored theme=%s from %s (Th.MenuBarBg H=%.0f L=%.0f)",
		appTheme, prefsPath, Th.MenuBarBg[0], Th.MenuBarBg[2])
}

// TestThemeMenuOrder 锁定「主题」菜单的固定展示顺序：浅色（默认）置顶、深色紧随其后，
// 其余彩色主题按色系排列。任何改动若打乱此契约都会被本测试拦截。
// TestThemeMenuOrder locks the Theme menu's display order: minimal (default) on top, dark
// right beneath it, then the colored themes. Any change that breaks this contract fails.
func TestThemeMenuOrder(t *testing.T) {
	order := enumerateThemes()
	if len(order) < 2 {
		t.Fatalf("theme list too short: %v", order)
	}
	if order[0] != "minimal" {
		t.Errorf("first theme should be \"minimal\" (default, on top), got %q", order[0])
	}
	if order[1] != "dark" {
		t.Errorf("second theme should be \"dark\" (right beneath minimal), got %q", order[1])
	}
	t.Logf("OK theme order: %v", order)
}
