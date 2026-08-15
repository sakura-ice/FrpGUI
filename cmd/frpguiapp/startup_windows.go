// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// startup_windows.go：Windows 开机自启（写入注册表 Run 键）。纯 Go，无 cgo 依赖。
// startup_windows.go: Windows autostart via the registry Run key. Pure Go, no cgo.
//
//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartRegVal  = "FrpGUI"
)

// enableAutostart 把当前 exe 写入当前用户的 Run 键，登录时自动启动。
// enableAutostart writes the current exe into the current user's Run key to launch at login.
func enableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, autostartRegKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(autostartRegVal, `"`+exe+`"`)
}

// disableAutostart 删除 Run 键中的 FrpGUI 项（键不存在视为已禁用）。
// disableAutostart removes the FrpGUI Run-key entry (a missing key is treated as disabled).
func disableAutostart() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartRegKey, registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	_ = k.DeleteValue(autostartRegVal)
	return nil
}

// isAutostartEnabled 报告 Run 键中是否已存在指向本 exe 的项。
// isAutostartEnabled reports whether a Run-key entry pointing at this exe already exists.
func isAutostartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, autostartRegKey, registry.READ)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(autostartRegVal)
	if err != nil {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(v, filepath.Base(exe))
}
