//go:build !windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// stop_other.go：非 Windows 下优先发送 SIGTERM 让 frpc 优雅退出（flush、释放资源），
// 若发送失败（进程已不存在等）再回退到 Kill 强杀。
// stop_other.go: on non-Windows, prefer SIGTERM so frpc exits gracefully (flush, release
// resources); fall back to a hard Kill only if signaling fails (e.g. already gone).
package main

import (
	"os/exec"
	"syscall"
)

// stopProcess 终止 frpc 子进程（非 Windows：先 SIGTERM 后回退 Kill）。
// stopProcess terminates the frpc subprocess (non-Windows: SIGTERM first, Kill fallback).
func stopProcess(cmd *exec.Cmd) error {
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
