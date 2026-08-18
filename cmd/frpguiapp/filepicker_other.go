// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// filepicker_other.go：非 Windows 平台的 windowsDrives 占位实现（恒返回空）。
// 「此电脑」虚拟根本就不会在非 Windows 上被到达，故无需真实枚举。
// filepicker_other.go: non-Windows stub for windowsDrives (always empty). The "This PC"
// virtual root is never reached off Windows, so no real enumeration is needed.
//go:build !windows

package main

// windowsDrives 在非 Windows 平台恒返回 nil（驱动器枚举是 Windows 专属概念）。
// windowsDrives always returns nil off Windows (drive enumeration is a Windows-only concept).
func windowsDrives() []string {
	return nil
}
