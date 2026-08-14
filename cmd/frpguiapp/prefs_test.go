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
