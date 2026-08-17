// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// startup_windows.go：Windows 开机自启（写入注册表 Run 键）。纯 Go，无 cgo 依赖。
// startup_windows.go: Windows autostart via the registry Run key. Pure Go, no cgo.
//
//go:build windows

package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartRegKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	autostartRegVal = "FrpGUI"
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
	// 精确比对写入时的全路径（enableAutostart 存的是带引号的完整路径），避免不同目录下
	// 同名 exe 被误判为已启用。
	// Match the exact full path written by enableAutostart (quoted), so an exe with the same
	// basename in a different directory isn't mistaken for being enabled.
	return strings.EqualFold(strings.TrimSpace(v), `"`+exe+`"`)
}
