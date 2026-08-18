// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// filepicker_windows.go：Windows 下枚举所有可用驱动器（供「此电脑」虚拟根使用）。
// filepicker_windows.go: on Windows, enumerate every available drive (for the "This PC" virtual root).
//go:build windows

package main

import "syscall"

// windowsDrives 返回本机所有存在的驱动器根（如 C:\、D:\）。直接调用 kernel32 的
// GetLogicalDrives 位掩码，不会因未就绪的软驱/光驱而阻塞（仅反映「存在」，不保证可访问）。
// windowsDrives returns every existing drive root (e.g. C:\, D:\) via kernel32's GetLogicalDrives
// bitmask; it never blocks on an unready floppy/CD drive (it only reports presence, not accessibility).
func windowsDrives() []string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetLogicalDrives")
	r, _, _ := proc.Call()
	mask := uint32(r)
	if mask == 0 {
		return nil
	}
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			out = append(out, string(rune('A'+i))+":\\")
		}
	}
	return out
}
