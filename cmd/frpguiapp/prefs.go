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

// prefsPath 为偏好文件完整路径；由 initPrefs 按 OS 配置目录设定。
// prefsPath is the full path to the prefs file, set by initPrefs from the OS config dir.
var prefsPath string

// initPrefs 计算偏好文件路径：优先 os.UserConfigDir()/FrpGUI/settings.json（跨平台标准位置），
// 取不到时回退到当前目录。
// initPrefs computes the prefs path: prefer os.UserConfigDir()/FrpGUI/settings.json (the
// cross-platform standard location), falling back to the cwd.
func initPrefs() {
	if d, err := os.UserConfigDir(); err == nil {
		prefsPath = filepath.Join(d, "FrpGUI", "settings.json")
	} else {
		prefsPath = "frpgui_settings.json"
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
