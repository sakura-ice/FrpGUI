// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// prefs.go：用户偏好（语言 + 字体）的持久化，独立于 frpc.toml，避免污染 frp 配置。
// prefs.go: persistence of user preferences (language + font), kept separate from frpc.toml
// so the frp config is never polluted.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// prefs 为持久化的用户偏好；与界面配置（frpc.toml）分开存放。
// prefs holds persisted user preferences, stored separately from the frpc config.
type prefs struct {
	Lang     string `json:"lang"`      // 当前界面语言码 / active UI language code
	Font     string `json:"font"`      // 当前全局 UI 字体族（""=系统默认） / active global UI font (""=system default)
	LogLevel string `json:"log_level"` // 日志级别（DEBUG/INFO/WARN/ERROR），默认 INFO / log level (default INFO)
	SideBarWidth float32 `json:"sidebar_width"` // 左栏宽度（像素），默认 400 / left sidebar width in px (default 400)
	SideBarCollapsed bool `json:"sidebar_collapsed"` // 左栏是否折叠 / whether the left sidebar is collapsed
	Theme        string `json:"theme"`         // 当前主题 id（minimal/blue/green/.../dark），默认 "minimal" / active theme id (default "minimal")
	ActiveProfile string `json:"active_profile"` // 当前激活的配置档案名（不含扩展名），默认 "default" / active config profile name (default "default")
}

// prefsPath 为偏好文件完整路径；由 initPrefs 按可执行文件所在目录设定。
// prefsPath is the full path to the prefs file, set by initPrefs from the exe's directory.
var prefsPath string

// initPrefs 计算偏好文件路径：写到可执行文件所在目录的 settings.json（便携、随程序同目录，
// 便于绿色版/U 盘迁移）；取不到可执行路径时回退到当前工作目录。
// initPrefs computes the prefs path: write settings.json next to the executable (portable,
// colocated so a green-build / USB copy moves cleanly); falls back to the cwd if the exe
// path can't be resolved.
func initPrefs() {
	if exe, err := os.Executable(); err == nil {
		prefsPath = filepath.Join(filepath.Dir(exe), "settings.json")
	} else {
		prefsPath = "settings.json"
	}
}

// loadPrefs 读取偏好；文件不存在或解析失败时返回零值（调用方再决定默认）。
// loadPrefs reads the prefs; on missing file or parse error it returns the zero value and the
// caller applies defaults.
func loadPrefs() prefs {
	p := prefs{}
	if prefsPath == "" {
		return p
	}
	data, err := os.ReadFile(prefsPath)
	if err != nil {
		return p
	}
	if err := json.Unmarshal(data, &p); err != nil {
		// 偏好文件损坏：不静默回退，记录告警以便用户察觉（仍继续用零值）。
		// Corrupted prefs file: don't fail silently — log a warning (zero values still apply).
		pushAppLogWarn(Tf("log_prefs_corrupt", err.Error()))
	}
	// 应用左栏布局偏好（带范围钳制）；文件中缺省时保留编译期默认值（400 / 未折叠）。
	// Apply left-sidebar layout prefs (clamped); missing values keep compile-time defaults.
	if p.SideBarWidth >= sideBarMinWidth && p.SideBarWidth <= sideBarMaxWidth {
		sideBarWidth = p.SideBarWidth
	}
	sideBarCollapsed = p.SideBarCollapsed
	// 应用主题偏好；文件中缺省或为空时保留编译期默认 "minimal"；再钳成确实存在的内置/文件主题。
	// Apply theme pref; missing/empty keeps the compile-time default "minimal", then clamp to an
	// existing built-in/file theme.
	if p.Theme != "" {
		appTheme = p.Theme
	}
	return p
}

// savePrefs 写入偏好（先建目录）。
// savePrefs writes the prefs (creating the directory first).
func savePrefs(p prefs) {
	if prefsPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(prefsPath), 0755); err != nil {
		return
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	// 原子写 + 权限 0600：避免写到一半被杀截断 settings.json，且同机其他用户不可读。
	// Atomic write + 0600: a kill mid-write can't truncate settings.json, and other local
	// users can't read it.
	if err := atomicWriteFile(prefsPath, data, 0o600); err != nil {
		return
	}
}

// persistPrefs 把当前的语言、字体、日志级别、左栏布局、主题与激活档案写回偏好文件。
// persistPrefs writes the current language, font, log level, left-sidebar layout, theme, and
// active profile back.
func persistPrefs() {
	savePrefs(prefs{
		Lang:             appLang,
		Font:             appFontFamily,
		LogLevel:         appLogLevel,
		SideBarWidth:     sideBarWidth,
		SideBarCollapsed: sideBarCollapsed,
		Theme:            appTheme,
		ActiveProfile:    activeProfile,
	})
}
