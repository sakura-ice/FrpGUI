// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// profiles_test.go：多配置预设的确定性测试（阶段2：测试深度）。
// 覆盖两块：① sanitizeProfileName 的「路径穿越防护」（安全关键）；② 文件级操作与
// 增删改切状态机。测试把 profileDir 指向临时目录，并把 prefsPath 置空——persistPrefs
// 在 prefsPath=="" 时是安全 no-op，frpc 未启动也不跑进程，因此整条状态机可在纯内存中确定性跑通。
// profiles_test.go: deterministic tests for multi-profile support. Covers (1) path-traversal
// prevention in sanitizeProfileName (security-critical) and (2) file ops + the add/delete/
// rename/switch state machine. Tests point profileDir at a temp dir and blank prefsPath, so
// persistPrefs is a safe no-op and the whole state machine runs deterministically in memory.

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// resetProfileTestState 把预设相关全局重置到「干净」状态：profileDir 指向临时目录，
// prefsPath 留空（persistPrefs 成 no-op），并清零 appState 中预设切换会触碰的字段。
// resetProfileTestState resets profile globals to a clean slate: profileDir -> temp dir,
// prefsPath left blank (persistPrefs becomes a no-op), and the appState fields a switch touches.
func resetProfileTestState(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	profileDir = dir
	prefsPath = "" // persistPrefs 在 "" 时是安全 no-op / safe no-op when blank
	activeProfile = ""
	configPath = ""
	appState.cfg = Config{}
	appState.cfgName = ""
	appState.selected = -1
	appState.edit = proxyEdit{idx: -1}
	appState.loaded = false
	return dir
}

// TestSanitizeProfileName 验证名称消毒能抵御路径穿越并保持长度上限。
// TestSanitizeProfileName verifies name sanitization resists path traversal and caps length.
func TestSanitizeProfileName(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"normal", "normal"},
		{"  spaced  ", "spaced"},
		{"a/b", "ab"},
		{"a\\b", "ab"},
		{"../escape", "escape"},
		{"../../etc/passwd", "etcpasswd"},
		{"..\\..\\win", "win"},
		{"..", ""},
		{"/", ""},
	}
	for _, c := range cases {
		if got := sanitizeProfileName(c.in); got != c.want {
			t.Errorf("sanitizeProfileName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// 长度上限 64
	long := strings.Repeat("a", 100)
	if got := sanitizeProfileName(long); len(got) != 64 {
		t.Errorf("length cap: got len %d want 64", len(got))
	}
}

// TestProfileFileOps 验证 profileFilePath/exists/ensure/ListProfiles 的文件级行为。
// TestProfileFileOps verifies the file-level profile helpers (path/exists/ensure/list).
func TestProfileFileOps(t *testing.T) {
	dir := resetProfileTestState(t)
	if got := ListProfiles(); len(got) != 0 {
		t.Fatalf("expected empty profile list, got %v", got)
	}
	if profileFileExists("foo") {
		t.Fatal("foo.toml should not exist yet")
	}
	ensureProfileFile("foo")
	if _, err := os.Stat(profileFilePath("foo")); err != nil {
		t.Fatalf("ensureProfileFile should create foo.toml: %v", err)
	}
	if !profileFileExists("foo") {
		t.Fatal("profileFileExists should report true after ensure")
	}
	// 再次 ensure 不应覆盖（保持幂等）
	cfg, loaded, err := LoadConfig(profileFilePath("foo"))
	if err != nil || !loaded {
		t.Fatalf("load foo failed: err=%v loaded=%v", err, loaded)
	}
	if cfg.ServerAddr != "127.0.0.1" {
		t.Errorf("ensureProfileFile content wrong: %+v", cfg)
	}
	// 非 .toml 文件应被 ListProfiles 排除
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"foo"}) {
		t.Errorf("ListProfiles should ignore non-toml: %v", got)
	}
}

// TestProfileLifecycle 覆盖增/删/改/切完整状态机与各项边界。
// TestProfileLifecycle exercises the full new/delete/rename/switch state machine and its edges.
func TestProfileLifecycle(t *testing.T) {
	dir := resetProfileTestState(t)

	if got := ListProfiles(); len(got) != 0 {
		t.Fatalf("expected empty, got %v", got)
	}

	// 新建 work 并切换过去
	NewProfile("work")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"work"}) {
		t.Fatalf("after NewProfile work: %v", got)
	}
	if activeProfile != "work" {
		t.Fatalf("activeProfile = %q want work", activeProfile)
	}
	if _, err := os.Stat(profileFilePath("work")); err != nil {
		t.Fatalf("work.toml should exist: %v", err)
	}

	// 重复创建同名应被忽略（不覆盖、不新增）
	NewProfile("work")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"work"}) {
		t.Fatalf("duplicate create must not add: %v", got)
	}

	// 再建 home，应切换过去且列表按字母序
	NewProfile("home")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"home", "work"}) {
		t.Fatalf("after NewProfile home: %v", got)
	}
	if activeProfile != "home" {
		t.Fatalf("activeProfile = %q want home", activeProfile)
	}

	// 重命名 work -> project（仅改名，内容随文件移动）
	RenameProfile("work", "project")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"home", "project"}) {
		t.Fatalf("after rename: %v", got)
	}
	if _, err := os.Stat(profileFilePath("work")); err == nil {
		t.Fatal("work.toml should be gone after rename")
	}
	if _, err := os.Stat(profileFilePath("project")); err != nil {
		t.Fatalf("project.toml should exist: %v", err)
	}

	// 切换到 project
	SwitchProfile("project")
	if activeProfile != "project" || appState.cfgName != "project" {
		t.Fatalf("switch failed: active=%q cfgName=%q", activeProfile, appState.cfgName)
	}
	if configPath != profileFilePath("project") {
		t.Fatalf("configPath mismatch: %q", configPath)
	}

	// 删除非激活的 home
	DeleteProfile("home")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"project"}) {
		t.Fatalf("after delete home: %v", got)
	}

	// 删除仅剩的最后一个预设应被拒绝（防止无预设可用）
	DeleteProfile("project")
	if got := ListProfiles(); !reflect.DeepEqual(got, []string{"project"}) {
		t.Fatalf("last profile must not be deleted: %v", got)
	}

	// 安全：穿越式名称被消毒为目录内的安全基名，绝不逃出 profileDir
	NewProfile("../../evil")
	if _, err := os.Stat(profileFilePath("evil")); err != nil {
		t.Fatalf("evil.toml should exist as safe basename: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil.toml")); err == nil {
		t.Fatal("path traversal escaped profileDir!")
	}
}

// TestRequestSwitchProfileConfirm 验证「运行中切换预设」会先弹确认框、确认后才切换；
// 非运行中则直接切换、不弹确认。
// TestRequestSwitchProfileConfirm verifies that switching while frpc is running pops a confirmation
// first and only switches after confirm, while a non-running switch happens immediately.
func TestRequestSwitchProfileConfirm(t *testing.T) {
	resetProfileTestState(t)
	NewProfile("home")
	NewProfile("work")
	SwitchProfile("home")
	if activeProfile != "home" {
		t.Fatalf("setup: active=%q want home", activeProfile)
	}

	// 模拟 frpc 运行中
	frpc.running = true
	defer func() { frpc.running = false }()
	confirmOpen = false

	// 运行中切换：应弹确认、且不立即切换
	requestSwitchProfile("work")
	if !confirmOpen {
		t.Fatal("expected confirm dialog when switching while running")
	}
	if activeProfile != "home" {
		t.Fatalf("must not switch before confirm: active=%q", activeProfile)
	}
	// 点击「确定」执行回调（弹窗按钮的实操顺序：先关弹窗再调回调），应真正切换
	if confirmOK == nil {
		t.Fatal("confirmOK callback must be set")
	}
	confirmOpen = false // 模拟弹窗「确定」按钮先关闭弹窗
	confirmOK()
	if activeProfile != "work" {
		t.Fatalf("after confirm should switch to work: active=%q", activeProfile)
	}

	// 非运行中：直接切换、不弹确认
	confirmOpen = false
	frpc.running = false
	requestSwitchProfile("home")
	if confirmOpen {
		t.Fatal("must not confirm when not running")
	}
	if activeProfile != "home" {
		t.Fatalf("should switch directly: active=%q", activeProfile)
	}
}
