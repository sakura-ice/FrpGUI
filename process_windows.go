// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideConsole 让 Windows 下启动的 frpc 子进程不创建独立控制台窗口（CREATE_NO_WINDOW）。
// hideConsole stops the frpc subprocess launched on Windows from creating its own console
// window (CREATE_NO_WINDOW).
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000}
}
