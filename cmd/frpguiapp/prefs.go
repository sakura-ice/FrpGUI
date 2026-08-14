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
	Lang string `json:"lang"` // 当前界面语言码 / active UI language code
	Font string `json:"font"` // 当前全局 UI 字体族（""=系统默认） / active global UI font (""=system default)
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
	_ = json.Unmarshal(data, &p)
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
	_ = os.WriteFile(prefsPath, data, 0644)
}

// persistPrefs 把当前的语言与字体选择写回偏好文件。
// persistPrefs writes the current language and font choices back to the prefs file.
func persistPrefs() {
	savePrefs(prefs{Lang: appLang, Font: appFontFamily})
}
