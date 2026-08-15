//go:build windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// stop_windows.go：Windows 下停止 frpc 只能用 TerminateProcess（Kill），
// 因为 Windows 没有与 SIGTERM 等价的进程级优雅退出信号。
// stop_windows.go: on Windows, stopping frpc can only use TerminateProcess (Kill), as
// Windows has no SIGTERM-equivalent graceful process signal.
package main

import "os/exec"

// stopProcess 终止 frpc 子进程（Windows：直接强杀）。
// stopProcess terminates the frpc subprocess (Windows: hard kill).
func stopProcess(cmd *exec.Cmd) error {
	return cmd.Process.Kill()
}
