// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// startup_linux.go：Linux 开机自启（写入 ~/.config/autostart 的 .desktop 文件）。
// 纯 Go，无 cgo 依赖。
// startup_linux.go: Linux autostart via a ~/.config/autostart .desktop file. Pure Go, no cgo.
//
//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const autostartDesktopFile = "frp-gui.desktop"

// enableAutostart 在 ~/.config/autostart 写入 .desktop 自启项。
// enableAutostart writes a .desktop autostart entry under ~/.config/autostart.
func enableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".config", "autostart")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// .desktop 的 Exec 中空格会被当作参数分隔符，必须转义为反斜杠空格；
	// 其余保留字符本场景罕见，仅转义空格已覆盖绝大多数真实路径。
	// In a .desktop Exec the space separates arguments, so it must be escaped as
	// backslash-space; other reserved chars are rare in real exe paths, so escaping
	// the space covers the overwhelming majority of cases.
	exeEsc := strings.ReplaceAll(exe, " ", "\\ ")
	content := fmt.Sprintf("[Desktop Entry]\n"+
		"Type=Application\n"+
		"Name=FrpGUI\n"+
		"Comment=FrpGUI frpc manager\n"+
		"Exec=%s\n"+
		"Hidden=false\n"+
		"NoDisplay=false\n"+
		"X-GNOME-Autostart-enabled=true\n", exeEsc)
	return os.WriteFile(filepath.Join(dir, autostartDesktopFile), []byte(content), 0o644)
}

// disableAutostart 删除 .desktop 自启项（不存在视为已禁用）。
// disableAutostart removes the .desktop entry (missing = already disabled).
func disableAutostart() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	p := filepath.Join(home, ".config", "autostart", autostartDesktopFile)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// isAutostartEnabled 报告 .desktop 自启项是否存在。
// isAutostartEnabled reports whether the .desktop autostart entry exists.
func isAutostartEnabled() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(home, ".config", "autostart", autostartDesktopFile))
	return err == nil
}
