//go:build windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// single_instance_windows.go：Windows 单实例锁（命名互斥体）。
// 防止软件多开：两个实例同目录会争写同一 profiles/<name>.toml/settings.json（非原子写→截断损坏），
// 且都 Start frpc 会与同一 frps 同名代理冲突。拿到互斥体前先激活已有窗口并退出。
// single_instance_windows.go: Windows single-instance lock (named mutex). Prevents multi-open:
// two instances in the same dir race on the same profiles/<name>.toml/settings.json and both start frpc,
// conflicting on the frps server. Before owning the mutex we activate the existing window
// and exit.
package main

import (
	"syscall"
	"unsafe"
)

// frpGUIInstanceMutex 为命名互斥体名字；会话内唯一，确保同一用户只跑一个 FrpGUI。
// frpGUIInstanceMutex is the named-mutex name; unique within a session so only one FrpGUI
// runs per user.
const frpGUIInstanceMutex = "FrpGUI_SingleInstance"

var (
	kernel32SI       = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32SI.NewProc("CreateMutexW")
)

const errnoAlreadyExists = 183 // ERROR_ALREADY_EXISTS

// acquireSingleInstance 尝试创建一个命名互斥体来独占运行。若已存在（另一实例在运行），
// 返回 false；调用方应激活已有窗口并退出。互斥体句柄随本进程退出自动释放，无需手动关闭。
// acquireSingleInstance tries to own a named mutex for single-run. Returns false if another
// instance already holds it; the caller should activate the existing window and exit. The
// mutex handle is released automatically when this process exits.
func acquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(frpGUIInstanceMutex)
	r, _, e := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if r == 0 {
		return false
	}
	if errno, ok := e.(syscall.Errno); ok && errno == errnoAlreadyExists {
		return false
	}
	return true
}

// activateExistingInstance 找到已有的 FrpGUI 主窗口（Shirei 窗口类 shireiWindowClass），
// 还原（若最小化）并提到前台。复用 tray_windows.go 已声明的 procFindWindowW /
// procShowWindow / procSetForegroundWin。
// activateExistingInstance finds the existing FrpGUI main window (Shirei's shireiWindowClass),
// restores (if minimized) and brings it to the foreground. Reuses procs declared in
// tray_windows.go.
func activateExistingInstance() {
	cls, _ := syscall.UTF16PtrFromString("shireiWindowClass")
	if h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0); h != 0 {
		procShowWindow.Call(h, swRestore)
		procSetForegroundWin.Call(h)
	}
}
