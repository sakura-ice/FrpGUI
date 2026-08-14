//go:build !windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// tray_other.go：非 Windows 平台的托盘桩。Shirei 的默认行为是点击关闭按钮即退出程序，
// 这里保持该行为（托盘最小化是 Windows 专属实现，见 tray_windows.go）。
// tray_other.go: tray stub for non-Windows platforms. Shirei's default is to quit on close,
// which we keep (tray-minimize is Windows-only, see tray_windows.go).
package main

// initTray 在非 Windows 平台为空实现。No-op on non-Windows.
func initTray() {}
