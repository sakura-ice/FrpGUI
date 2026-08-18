// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// profiles.go：多配置预设支持。
// 每个预设是 profiles/ 目录下的一份独立 frpc.toml；当前激活预设决定运行时读取/写入的
// 配置文件路径。切换预设会先停掉 frpc（避免孤儿进程占用端口），再保存当前预设、载入目标。
// profiles.go: multi-config-profile support.
// Each profile is an independent frpc.toml under profiles/; the active profile decides the
// runtime config path. Switching stops frpc first (no orphan holding ports), then saves the
// current profile and loads the target.
package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// profileDir 为预设目录（与程序同目录的 profiles/）。
// profileDir is the profiles directory (colocated with the exe).
var profileDir string

// activeProfile 为当前激活的预设名（不含扩展名）。
// activeProfile is the active profile name (without extension).
var activeProfile string

// configPath 为当前激活预设的完整文件路径；随预设切换而更新。
// configPath is the active profile's full file path; updated on profile switch.
var configPath string

// initProfiles 计算预设目录、确保存在一个 default 预设、并把 configPath 指向激活预设。
// initProfiles computes the profile dir, ensures a default profile exists, and points
// configPath at the active profile.
func initProfiles() {
	if exe, err := os.Executable(); err == nil {
		profileDir = filepath.Join(filepath.Dir(exe), "profiles")
	} else {
		profileDir = "profiles"
	}
	_ = os.MkdirAll(profileDir, 0o755)

	// 激活预设：优先用偏好里记录的，否则 default。
	// Active profile: prefer the one recorded in prefs, else "default".
	activeProfile = "default"
	if p := loadActiveProfilePref(); p != "" {
		activeProfile = p
	}
	// 若该预设文件不存在，回退到 default 并确保其存在。
	// If that profile file is missing, fall back to "default" and ensure it exists.
	if !profileFileExists(activeProfile) {
		activeProfile = "default"
	}
	ensureProfileFile(activeProfile)
	configPath = profileFilePath(activeProfile)
}

// loadActiveProfilePref 从偏好文件读激活预设名（容错：缺失或解析失败时返回 ""）。
// loadActiveProfilePref reads the active profile name from the prefs file (tolerant:
// returns "" on missing/unparseable).
func loadActiveProfilePref() string {
	p := loadPrefs()
	return p.ActiveProfile
}

// profileFilePath 返回指定预设名的完整文件路径。
// profileFilePath returns the full file path for a profile name.
func profileFilePath(name string) string {
	return filepath.Join(profileDir, name+".toml")
}

// profileFileExists 报告预设文件是否已存在。
// profileFileExists reports whether a profile file exists.
func profileFileExists(name string) bool {
	_, err := os.Stat(profileFilePath(name))
	return err == nil
}

// ensureProfileFile 确保某预设文件存在（不存在则写入默认配置）。
// ensureProfileFile ensures a profile file exists (writes a default config if missing).
func ensureProfileFile(name string) {
	if profileFileExists(name) {
		return
	}
	_ = SaveConfig(profileFilePath(name), DefaultConfig())
}

// profileNameUnsafe 匹配预设名中不允许的字符；仅保留字母/数字/下划线/点/连字符。
// 相比「只剔除 / \ ..」，白名单可一并消除 Windows 驱动器号（C:foo → Cfoo）、控制字符等，
// 杜绝 filepath.Join(profileDir, name+".toml") 解析异常。
// profileNameUnsafe matches characters disallowed in a profile name; only letters/digits/
// underscore/dot/hyphen survive. Unlike "just strip / \ ..", a whitelist also neutralizes
// Windows drive letters (C:foo → Cfoo) and control chars, preventing odd filepath.Join results.
var profileNameUnsafe = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// windowsReservedDevices 是 Windows 保留设备名（无扩展名时），用作预设基名会在
// os.Create 上行为异常，故一律拒绝。
// windowsReservedDevices are Windows reserved device names (without extension); using one as a
// profile basename makes os.Create misbehave, so they're rejected outright.
var windowsReservedDevices = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// sanitizeProfileName 规整预设名：白名单过滤、限制长度、拒绝 Windows 保留设备名。
// sanitizeProfileName normalizes a profile name: whitelist filtering, length cap, and rejection
// of Windows reserved device names.
func sanitizeProfileName(name string) string {
	name = strings.TrimSpace(name)
	name = profileNameUnsafe.ReplaceAllString(name, "")
	// 折叠 ".." 路径成分（白名单保留了点以支持 prod.v2 这类合法名，但 ".." 必须消除，
	// 否则 "../x" 经白名单后变成 "..x" 仍可能被误解；与历史行为一致）。
	// Collapse ".." path components (the whitelist keeps dots so legit names like prod.v2
	// survive, but ".." must go — otherwise "../x" becomes "..x" and stays ambiguous; matches
	// historical behavior).
	name = strings.ReplaceAll(name, "..", "")
	if name == "" {
		return ""
	}
	if len(name) > 64 {
		name = name[:64]
	}
	// 去掉尾随点号（Windows 文件名尾点无效），再判空。
	// Drop trailing dots (invalid as a Windows filename suffix), then re-check empty.
	name = strings.TrimRight(name, ".")
	if name == "" {
		return ""
	}
	// 无扩展名时拒绝 Windows 保留设备名。
	// Reject Windows reserved device names when there's no extension.
	base := name
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if windowsReservedDevices[strings.ToUpper(base)] {
		return ""
	}
	return name
}

// ListProfiles 列出所有预设名（不含扩展名），按字母排序。
// ListProfiles lists all profile names (without extension), sorted alphabetically.
func ListProfiles() []string {
	entries, err := os.ReadDir(profileDir)
	if err != nil {
		return []string{}
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasSuffix(strings.ToLower(n), ".toml") {
			continue
		}
		out = append(out, strings.TrimSuffix(n, ".toml"))
	}
	sort.Strings(out)
	return out
}

// profilesCache 缓存预设列表，避免工具页（与菜单）每帧 os.ReadDir profiles/（约 60 次/秒）。
// 所有读写都在 GUI 主线程（渲染与按钮回调），无需加锁。
// profilesCache caches the profile list so ToolsPanel (and the menu) don't os.ReadDir profiles/
// every frame (~60×/s). All access runs on the GUI main thread (render + button callbacks), so
// no lock is needed.
var (
	profilesCache      []string
	profilesCacheValid bool
)

// ListProfilesCached 返回缓存的预设列表，仅在失效或首次时读盘。
// ListProfilesCached returns the cached profile list, reading the disk only when invalidated or
// on first call.
func ListProfilesCached() []string {
	if !profilesCacheValid {
		profilesCache = ListProfiles()
		profilesCacheValid = true
	}
	return profilesCache
}

// InvalidateProfilesCache 在预设新增/删除/重命名后使缓存失效，下次渲染重新读盘。
// InvalidateProfilesCache invalidates the cache after a profile is created/deleted/renamed, so
// the next render re-reads the disk.
func InvalidateProfilesCache() { profilesCacheValid = false }

// SwitchProfile 切换到指定预设：停 frpc、保存当前、载入目标、重置编辑态与端口缓冲。
// SwitchProfile switches to the named profile: stops frpc, saves current, loads target,
// and resets edit/port state.
func SwitchProfile(name string) {
	name = sanitizeProfileName(name)
	if name == "" {
		return
	}
	if !profileFileExists(name) {
		pushAppLogWarn(Tf("log_profile_missing", name))
		return
	}
	// 若正在运行，先停（端口/连接由当前预设占用，切换后属于另一个配置）。
	// Stop first if running (ports/connections belong to the current profile).
	if frpc.IsRunning() {
		_ = frpc.Stop()
	}
	// 保存当前预设（避免编辑丢失）。
	// Save the current profile (avoid losing edits).
	if appState.cfgName != "" {
		_ = SaveConfig(configPath, getConfig())
	}
	activeProfile = name
	configPath = profileFilePath(name)
	cfg, loaded, err := LoadConfig(configPath)
	putConfig(cfg)
	appState.loaded = loaded
	// 回填所有字符串缓冲（端口、连接池/心跳/admin 端口等），让输入框显示新预设的真实值。
	// Refill every string buffer (ports, pool/heartbeat/admin ports…) so inputs show the new
	// profile's on-disk values.
	loadConfigBuffers()
	markCfgClean() // 切换预设后以新配置为自动保存基线，避免立刻回写相同内容
	appState.cfgName = name
	appState.selected = -1
	appState.edit.idx = -1
	if err != nil {
		pushAppLogWarn(Tf("log_cfg_err", err.Error()))
	}
	persistPrefs()
	pushAppLog(Tf("log_profile_switched", name))
}

// requestSwitchProfile 切换预设的安全入口：若 frpc 正在运行，先弹出确认框警告「将断开连接」，
// 用户确认后才真正切换；否则直接切换。菜单与工具页的切换都走这里，避免运行中误触导致连接
// 悄无声息地断开。
// requestSwitchProfile is the safe entry for switching profiles: if frpc is running, it pops a
// confirmation warning that the connection will drop, and only switches after the user confirms;
// otherwise it switches immediately. The menu and the Tools-tab switcher both route through here
// so a running session is never silently disconnected by a mis-click.
func requestSwitchProfile(name string) {
	if frpc.IsRunning() {
		openConfirm(T("confirm_disconnect"), func() { SwitchProfile(name) })
		return
	}
	SwitchProfile(name)
}

// NewProfile 新建预设（默认配置）并切换过去；已存在同名则返回而不覆盖。
// NewProfile creates a profile (default config) and switches to it; does nothing if the
// name already exists (no overwrite).
func NewProfile(name string) {
	name = sanitizeProfileName(name)
	if name == "" {
		return
	}
	if profileFileExists(name) {
		pushAppLogWarn(Tf("log_profile_exists", name))
		return
	}
	ensureProfileFile(name)
	pushAppLog(Tf("log_profile_created", name))
	SwitchProfile(name)
	InvalidateProfilesCache() // 新增预设后使列表缓存失效 / invalidate the list cache after creating a profile
}

// DeleteProfile 删除预设；仅剩一个时拒绝删除。若删除的是当前激活预设，先切到另一个。
// DeleteProfile removes a profile; refuses when it's the last one. If deleting the active
// profile, switches to another first.
func DeleteProfile(name string) {
	name = sanitizeProfileName(name)
	if name == "" {
		return
	}
	list := ListProfiles()
	if len(list) <= 1 {
		pushAppLogWarn(T("log_profile_last"))
		return
	}
	if !profileFileExists(name) {
		return
	}
	if name == activeProfile {
		// 先切到其它预设（会保存当前、停 frpc）。删除当前激活预设会触发自动切换，
		// 先记一句说明，避免日志里凭空多出一条「已切换到预设」让人误以为是手动切换。
		// Switch to another profile first (saves current, stops frpc). Deleting the active
		// profile triggers an auto-switch; log a note first so the later "switched" line isn't
		// mistaken for a manual switch.
		next := ""
		for _, p := range list {
			if p != name {
				next = p
				break
			}
		}
		if next != "" {
			pushAppLog(Tf("log_profile_switch_before_delete", name, next))
			SwitchProfile(next)
		}
	}
	if err := os.Remove(profileFilePath(name)); err != nil {
		pushAppLogErr(Tf("log_profile_del_fail", err.Error()))
		return
	}
	pushAppLog(Tf("log_profile_deleted", name))
	InvalidateProfilesCache() // 删除预设后使列表缓存失效 / invalidate the list cache after deleting a profile
}

// RenameProfile 重命名预设：仅改文件名，内容随文件移动；激活预设同步更新 configPath。
// RenameProfile renames a profile (file move, content follows); the active profile's
// configPath is updated if it was the renamed one.
func RenameProfile(oldName, newName string) {
	oldName = sanitizeProfileName(oldName)
	newName = sanitizeProfileName(newName)
	if oldName == "" || newName == "" || oldName == newName {
		return
	}
	if !profileFileExists(oldName) || profileFileExists(newName) {
		pushAppLogWarn(T("log_profile_rename_fail"))
		return
	}
	if err := os.Rename(profileFilePath(oldName), profileFilePath(newName)); err != nil {
		pushAppLogErr(Tf("log_profile_del_fail", err.Error()))
		return
	}
	if oldName == activeProfile {
		activeProfile = newName
		configPath = profileFilePath(newName)
		appState.cfgName = newName
		persistPrefs()
	}
	pushAppLog(Tf("log_profile_renamed", oldName, newName))
	InvalidateProfilesCache() // 重命名预设后使列表缓存失效 / invalidate the list cache after renaming a profile
}
