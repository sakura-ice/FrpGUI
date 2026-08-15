package main

import (
	"os"
	"testing"
)

// TestSidebarWidthPersistedRoundTrip 端到端验证：把某个宽度写入偏好文件，
// 再重置全局并重新加载，确认能从 settings.json 恢复（即侧栏宽度的持久化链路打通）。
// End-to-end check: persist a width, reset the global, reload, and assert it's restored from
// settings.json — proving the sidebar-width persistence chain works.
func TestSidebarWidthPersistedRoundTrip(t *testing.T) {
	initPrefs()
	if prefsPath == "" {
		t.Skip("prefsPath not resolvable in this environment")
	}
	// 清理可能残留的偏好文件，避免污染仓库 / 影响其它测试。
	defer os.Remove(prefsPath)

	orig := sideBarWidth
	defer func() { sideBarWidth = orig }()

	// 设一个明显非默认的宽度并持久化（模拟拖拽松手时 persistPrefs 的写入）。
	want := float32(560)
	sideBarWidth = want
	persistPrefs()

	// 模拟「下次启动」：清空全局，重新从文件加载。
	sideBarWidth = 0
	loadPrefs()

	if sideBarWidth != want {
		t.Errorf("sidebar width NOT restored from prefs: got %.0f want %.0f", sideBarWidth, want)
	} else {
		t.Logf("OK restored sidebar_width=%.0f from %s", sideBarWidth, prefsPath)
	}
}

// TestSidebarCollapsedPersistedRoundTrip 端到端验证：把折叠状态写入偏好文件，
// 再重置全局并重新加载，确认能从 settings.json 恢复（即折叠/展开状态的持久化链路打通）。
// End-to-end check: persist the collapsed state, reset the global, reload, and assert it's
// restored from settings.json — proving the collapse/expand persistence chain works.
func TestSidebarCollapsedPersistedRoundTrip(t *testing.T) {
	initPrefs()
	if prefsPath == "" {
		t.Skip("prefsPath not resolvable in this environment")
	}
	defer os.Remove(prefsPath)

	orig := sideBarCollapsed
	defer func() { sideBarCollapsed = orig }()

	// 设为明显的非默认状态（折叠）并持久化（模拟点击 ◀/▶ 时 persistPrefs 的写入）。
	want := true
	sideBarCollapsed = want
	persistPrefs()

	// 模拟「下次启动」：清空全局，重新从文件加载。
	sideBarCollapsed = false
	loadPrefs()

	if sideBarCollapsed != want {
		t.Errorf("sidebar collapsed state NOT restored from prefs: got %v want %v", sideBarCollapsed, want)
	} else {
		t.Logf("OK restored sidebar_collapsed=%v from %s", sideBarCollapsed, prefsPath)
	}
}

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

// TestThemeMenuOrder 锁定「主题」菜单的固定展示顺序：简约（默认）置顶、深色紧随其后，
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
