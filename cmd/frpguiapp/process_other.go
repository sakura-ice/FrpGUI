// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

//go:build !windows

package main

import "os/exec"

// hideConsole 非 Windows 平台无需隐藏控制台，空实现。
// hideConsole is a no-op on non-Windows platforms.
func hideConsole(cmd *exec.Cmd) {}
