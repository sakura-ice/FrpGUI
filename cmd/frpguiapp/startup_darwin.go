// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// startup_darwin.go：macOS 开机自启（写入 ~/Library/LaunchAgents 的 plist）。
// 纯 Go，无 cgo 依赖（macOS 打包需在 Mac 上用 Xcode CLT 构建，详见 tools/build.go）。
// startup_darwin.go: macOS autostart via a ~/Library/LaunchAgents plist. Pure Go, no cgo
// (macOS builds must run on a Mac with Xcode CLT; see tools/build.go).
//
//go:build darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

const launchAgentFile = "com.frpguiapp.gui.plist"

// launchAgentLabel 是 launchd 用来标识该代理的标识符（规范要求与文件名去后缀一致，
// 不应直接把文件名当 Label 用）。
// launchAgentLabel is the identifier launchd keys the agent on (convention: match the filename
// minus .plist; the bare filename must not be used as the Label).
const launchAgentLabel = "com.frpguiapp.gui"

// enableAutostart 写入 LaunchAgent plist，登录时自启。
// enableAutostart writes a LaunchAgent plist to start at login.
func enableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, "Library", "LaunchAgents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	plist := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"+
		"<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" "+
		"\"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n"+
		"<plist version=\"1.0\">\n<dict>\n"+
		"\t<key>Label</key>\n\t<string>%s</string>\n"+
		"\t<key>ProgramArguments</key>\n\t<array>\n\t\t<string>%s</string>\n\t</array>\n"+
		"\t<key>RunAtLoad</key>\n\t<true/>\n"+
		"\t<key>KeepAlive</key>\n\t<false/>\n"+
		"</dict>\n</plist>\n", launchAgentLabel, exe)
	return os.WriteFile(filepath.Join(dir, launchAgentFile), []byte(plist), 0o644)
}

// disableAutostart 删除 LaunchAgent plist（不存在视为已禁用）。
// disableAutostart removes the LaunchAgent plist (missing = already disabled).
func disableAutostart() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	p := filepath.Join(home, "Library", "LaunchAgents", launchAgentFile)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// isAutostartEnabled 报告 LaunchAgent plist 是否存在。
// isAutostartEnabled reports whether the LaunchAgent plist exists.
func isAutostartEnabled() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(home, "Library", "LaunchAgents", launchAgentFile))
	return err == nil
}
