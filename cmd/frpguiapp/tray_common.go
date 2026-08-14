// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// tray_common.go：托盘相关的跨平台共享声明（无构建约束，所有平台都编译）。
// 仅声明命令通道；具体的 Windows 实现在 tray_windows.go，其它平台桩在 tray_other.go。
// tray_common.go: cross-platform shared tray declarations (no build constraint). Only the
// command channel is declared here; the Windows implementation lives in tray_windows.go and
// the stub in tray_other.go.
package main

// trayCmdCh 把需要在 UI 线程执行的操作从托盘 goroutine 派发到主线程（每帧 RootView 排空）。
// 非 Windows 平台下没有任何发送方，通道始终保持为空，排空是空操作。
// trayCmdCh dispatches UI-thread work from the tray goroutine to the main thread (drained
// each frame by RootView). On non-Windows there are no senders, so it stays empty and the
// drain is a no-op.
var trayCmdCh = make(chan func(), 16)
