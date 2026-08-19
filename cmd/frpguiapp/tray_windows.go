//go:build windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// tray_windows.go：Windows 系统托盘支持（仅在 windows 平台编译）。
// 设计要点：
//   - Shirei 自身不提供托盘 API，也不拦截 WM_CLOSE（直接走 DefWindowProc 销毁窗口并退出），
//     所以这里直接用 Win32 实现。
//   - 关键简化：不创建独立的「仅消息」宿主窗口（message-only window 在部分环境下
//     CreateWindowExW 会失败）。改为把 Shirei 主窗口本身作为托盘通知窗口——托盘回调消息
//     直接由已经子类化的 trayMainProc 一并处理，省掉一个窗口与一个独立的消息循环。
//   - 子类化（subclass）Shirei 主窗口的 WndProc 来拦截 WM_CLOSE：运行中则隐藏到托盘
//     （不退出），未运行则直接退出；用户从托盘菜单选择「退出」时亦直接退出。子类化必须
//     在 UI 线程执行，故通过 trayCmdCh 派发。
//   - 所有需要触碰 Shirei 主窗口或 frpc 状态的操作，统一经 trayCmdCh 在主线程（每帧的
//     RootView 中）执行，并用 shirei.RequestNextFrame() 保证该帧会被调度，避免竞态。
//
// tray_windows.go: Windows system-tray support (compiled only on windows).
// Shirei has no tray API and does not intercept WM_CLOSE (it falls through to DefWindowProc,
// destroying the window and quitting), so we implement the tray with raw Win32. The key
// simplification: instead of a separate message-only host window (whose CreateWindowExW can
// fail on some setups), we use Shirei's own main window as the tray notify window — tray
// callback messages are handled directly by the already-subclassed trayMainProc, removing a
// whole window and its message loop. We subclass Shirei's main window WndProc to intercept
// WM_CLOSE: while running it hides to tray (never quits); while stopped it quits directly; the tray menu
// "Exit" also quits directly. Subclassing must happen on the UI thread, so it is dispatched
// via trayCmdCh. Every operation that touches the Shirei window or frpc state runs on the UI
// thread through trayCmdCh, and shirei.RequestNextFrame() guarantees that frame is scheduled.
package main

import (
	"errors"
	"syscall"
	"time"
	"unsafe"

	"go.hasen.dev/shirei"
)

// Win32 消息 / 常量。Win32 message / constant values.
const (
	wmClose         = 0x0010
	wmSize          = 0x0005
	wmAppTrayNotify = 0x8000 + 1 // WM_APP + 1，托盘回调消息 / tray callback message

	swHide    = 0
	swRestore = 9

	gwlpWndProc = ^uintptr(3) // GWLP_WNDPROC = -4（以 uintptr 表示 / as uintptr）

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	imageIcon = 1 // IMAGE_ICON

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	mfString = 0x00000000

	trayMenuMain   = 1 // 主界面 / Main Window
	trayMenuToggle = 2 // 启动/停止 / Start/Stop
	trayMenuExit   = 3 // 退出 / Exit
)

// 延迟加载需要的系统 DLL 与函数。Lazily load the system DLLs and procs we need.
var (
	user32  = syscall.NewLazyDLL("user32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")
	kern32  = syscall.NewLazyDLL("kernel32.dll")

	procFindWindowW       = user32.NewProc("FindWindowW")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procSendMessageW      = user32.NewProc("SendMessageW")
	procShowWindow        = user32.NewProc("ShowWindow")
	procSetForegroundWin  = user32.NewProc("SetForegroundWindow")
	procInvalidateRect    = user32.NewProc("InvalidateRect")
	procGetCursorPos      = user32.NewProc("GetCursorPos")
	procTrackPopupMenuEx  = user32.NewProc("TrackPopupMenuEx")
	procCreatePopupMenu   = user32.NewProc("CreatePopupMenu")
	procAppendMenuW       = user32.NewProc("AppendMenuW")
	procDestroyMenu       = user32.NewProc("DestroyMenu")
	procLoadImageW        = user32.NewProc("LoadImageW")
	procGetModuleHandleW  = kern32.NewProc("GetModuleHandleW")
	procShellNotifyIconW  = shell32.NewProc("Shell_NotifyIconW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
)

// notifyIconData 对应 Win32 NOTIFYICONDATAW（Vista+ 布局）。Must match the Win32
// NOTIFYICONDATAW layout (Vista+); cbSize is set from unsafe.Sizeof at runtime.
type notifyIconData struct {
	cbSize           uint32
	hWnd             syscall.Handle
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            syscall.Handle
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     syscall.Handle
}

// 全局状态。Global state.
var (
	mainHWND     syscall.Handle // Shirei 主窗口句柄 / Shirei main window handle
	origMainProc uintptr        // 原始 WndProc / original WndProc
	trayExiting  bool           // 正在走退出流程 / exiting
)

// initTray 启动托盘（新建 goroutine 负责轮询主窗口并安装托盘）。须在 app.Run 之前调用。
// initTray starts the tray (a goroutine polls for the main window and installs the tray).
// Call before app.Run.
func initTray() {
	go trayLoop()
}

// queueOnUI 把闭包派发到 UI 线程执行。queueOnUI dispatches a closure to run on the UI thread.
func queueOnUI(f func()) {
	trayCmdCh <- f
}

// requestFrame 确保 Shirei 下一帧会被调度（让排队的 UI 操作得以执行）。
// requestFrame makes sure Shirei schedules the next frame (so queued UI work runs).
func requestFrame() {
	shirei.RequestNextFrame()
}

// trayLoop 托盘 goroutine：轮询主窗口句柄（Shirei 在 Run() 内部才创建窗口），找到后
// 立即添加托盘图标并派发子类化，然后退出（托盘回调由 Shirei 主窗口的消息循环负责派发）。
// trayLoop (tray goroutine): poll for the main window handle (Shirei creates it inside
// Run()), then add the tray icon and dispatch subclassing, then return. Tray callbacks are
// delivered by Shirei's own main-window message loop.
func trayLoop() {
	hIcon := loadTrayIcon()
	cls, _ := syscall.UTF16PtrFromString("shireiWindowClass")
	for i := 0; i < 200; i++ { // 最多约 10 秒 / up to ~10s
		if h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0); h != 0 {
			mainHWND = syscall.Handle(h)
			addTrayIcon(mainHWND, hIcon)
			queueOnUI(subclassMainWindow)
			requestFrame()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// trayMainProc 子类化的主窗口过程：同时处理 WM_CLOSE（最小化为托盘 / 退出）与
// 托盘回调（单击恢复 / 右键菜单）。其余消息转发给原始 WndProc。
// trayMainProc (subclassed main window): handles both WM_CLOSE (minimize-to-tray / exit) and
// tray callbacks (click to restore / right-click menu). All other messages forward to the
// original WndProc.
func trayMainProc(hWnd, msg, wparam, lparam uintptr) uintptr {
	switch uint32(msg) {
	case wmClose:
		if trayExiting {
			// 用户从托盘菜单选择「退出」或已在退出流程：清理托盘、停止 frpc、放行销毁。
			// User chose "Exit" from the tray menu (or exit already in progress): clean
			// tray, stop frpc, allow destroy.
			removeTrayIcon()
			if frpc.IsRunning() {
				_ = frpc.Stop()
			}
			return callWindowProc(origMainProc, hWnd, msg, wparam, lparam)
		}
		// 动态行为：运行中 → 关闭按钮最小化到托盘（不退出）；未运行 → 直接退出。
		// Dynamic behavior: running → close minimizes to tray (no quit); stopped → quit.
		if frpc.IsRunning() {
			procShowWindow.Call(hWnd, swHide)
			return 0
		}
		// 未运行：清理托盘后放行 WM_CLOSE，交给原始 WndProc 销毁窗口 → 进程退出。
		// Not running: clean tray then let the original WndProc destroy the window → exit.
		performExit()
		return 0
	case wmAppTrayNotify:
		event := uint32(lparam) & 0xffff // LOWORD(lParam)：具体鼠标事件 / mouse event
		switch event {
		case 0x0201, 0x0203: // WM_LBUTTONDOWN / WM_LBUTTONDBLCLK：单击或双击 → 恢复
			restoreMainWindow()
		case 0x0204, 0x0205, 0x007B: // WM_RBUTTONDOWN / WM_RBUTTONUP / WM_CONTEXTMENU：右键 → 菜单
			showTrayMenu()
		}
		return 0
	}
	return callWindowProc(origMainProc, hWnd, msg, wparam, lparam)
}

// showTrayMenu 在光标处弹出右键菜单：主界面 / 启动·停止 / 退出。
// showTrayMenu pops the right-click menu at the cursor: Main / Start·Stop / Exit.
func showTrayMenu() {
	if mainHWND == 0 {
		return
	}
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	appendMenu(uintptr(hMenu), mfString, trayMenuMain, mustUTF16(T("tray_main")))
	if frpc.IsRunning() {
		appendMenu(uintptr(hMenu), mfString, trayMenuToggle, mustUTF16(T("tray_stop")))
	} else {
		appendMenu(uintptr(hMenu), mfString, trayMenuToggle, mustUTF16(T("tray_start")))
	}
	appendMenu(uintptr(hMenu), mfString, trayMenuExit, mustUTF16(T("tray_exit")))

	var pt struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// 让弹出菜单在外部点击时自动消失的标准手法：先把窗口前置，弹出后再 PostMessage(WM_NULL)。
	// Standard trick so the popup dismisses on outside click: foreground the owner, then post
	// WM_NULL after TrackPopupMenuEx returns.
	procSetForegroundWin.Call(uintptr(mainHWND))
	id, _, _ := procTrackPopupMenuEx.Call(
		uintptr(hMenu),
		tpmRightButton|tpmReturnCmd,
		uintptr(pt.X), uintptr(pt.Y),
		uintptr(mainHWND), 0,
	)
	procDestroyMenu.Call(uintptr(hMenu))
	procPostMessageW.Call(uintptr(mainHWND), 0, 0, 0) // WM_NULL

	switch int(id) {
	case trayMenuMain:
		restoreMainWindow()
	case trayMenuToggle:
		toggleFrpc()
	case trayMenuExit:
		// 运行中退出会停止 frpc 并断开连接：先弹确认框，确认后才真正退出，避免误触。
		// Exiting while running stops frpc and drops the connection: confirm first, then exit.
		if frpc.IsRunning() {
			trayConfirmExit()
		} else {
			performExit()
		}
	}
}

// trayConfirmExit 在托盘菜单选择「退出」时：先恢复（显示）主窗口，再弹确认框并请求一帧，
// 确保弹窗立即可见、无需用户把鼠标移到窗口上来触发重绘（此时窗口多处于最小化/隐藏态）。
// trayConfirmExit (chosen "Exit" from the tray menu): restore (show) the main window first,
// then open the confirm dialog and request a frame, so the popup is visible immediately rather
// than only after the user moves the mouse over the window (which is usually minimized/hidden).
func trayConfirmExit() {
	restoreMainWindow()
	openConfirm(T("confirm_disconnect"), performExit)
	requestFrame()
}

// restoreMainWindow 恢复（显示并前置）主窗口。ShowWindow/SetForegroundWindow 可跨线程调用；
// 托盘回调本就在 UI 线程执行（trayMainProc 是 Shirei 主窗口的 WndProc），因此调用安全。
// restoreMainWindow shows and foregrounds the main window. These calls are safe cross-thread;
// the tray callback already runs on the UI thread (trayMainProc is Shirei's main window WndProc).
func restoreMainWindow() {
	if mainHWND == 0 {
		return
	}
	procShowWindow.Call(uintptr(mainHWND), swRestore)
	procSetForegroundWin.Call(uintptr(mainHWND))
	// 关键修复：隐藏再恢复后，Shirei 的「内容哈希跳过渲染」优化会把重绘吃掉——窗口虽可见，
	// 但 UI 内容与上次毫无变化（哈希命中），produceFrame 返回 skipped=true 而根本不往窗口 DC
	// 上画任何像素，于是窗口停在空白（DWM 已丢弃隐藏期间的像素）；只有悬停按钮改变了 UI 哈希
	// 才会真正重绘（这正是「晃鼠标没用、悬停按钮才秒显」的成因）。
	// 解决办法：主动发一个 WM_SIZE，触发 Shirei 的 wmSize 处理（win32backend_windows.go:245）
	// 把 havePresented 置 false、dirty 置 true，从而绕过哈希跳过、强制整帧重绘并呈现。这与
	// Windows 正常「最小化→恢复」时自己发的 WM_SIZE 完全一致，属标准无害行为。
	// Key fix: after hide+restore, Shirei's content-hash skip optimization eats the repaint —
	// the window is visible but the UI is unchanged (hash hit), so produceFrame returns
	// skipped=true and never paints to the window DC; the window stays blank (DWM dropped the
	// hidden pixels), and only hovering a button (which changes the hash) repaints — exactly the
	// "shaking the mouse does nothing, hovering a button shows instantly" symptom. Sending
	// WM_SIZE triggers Shirei's wmSize handler (win32backend_windows.go:245) which sets
	// havePresented=false and dirty=true, bypassing the skip and forcing a full re-render+paint.
	// This mirrors the WM_SIZE Windows itself sends on restore-from-minimize, so it is benign.
	procSendMessageW.Call(uintptr(mainHWND), wmSize, swRestore, 0)
	// 双重保险：立即产生一次 WM_PAINT（哈希跳过已被上面的 WM_SIZE 破除，这里确保永不遗漏）。
	// Belt and suspenders: raise a WM_PAINT now (the hash skip is already defeated above).
	procInvalidateRect.Call(uintptr(mainHWND), 0, 0)
}

// toggleFrpc 切换 frpc 运行态（运行中→停止，否则→启动）。在 UI 线程调用。
// toggleFrpc toggles frpc (running→stop, else→start). Called on the UI thread.
func toggleFrpc() {
	if frpc.IsRunning() {
		if err := frpc.Stop(); err != nil {
			if errors.Is(err, errFrpcNotRunning) {
				pushAppLogErr(T("frpc_not_running"))
			} else {
				pushAppLogErr(Tf("log_op_failed", err.Error()))
			}
		}
	} else {
		startFrpc()
	}
}

// performExit 真正退出：清理托盘、停止 frpc，再走原始 WndProc 的 WM_CLOSE 路径销毁窗口
// （→ Shirei 循环结束 → 进程退出）。在 UI 线程调用。
// performExit actually exits: clean tray, stop frpc, then let the original WndProc's WM_CLOSE
// path destroy the window (→ Shirei loop ends → process exits). Called on the UI thread.
func performExit() {
	if mainHWND == 0 {
		return
	}
	trayExiting = true
	removeTrayIcon()
	if frpc.IsRunning() {
		_ = frpc.Stop()
	}
	shutdownLogging() // 优雅落盘所有待写日志后再销毁窗口
	callWindowProc(origMainProc, uintptr(mainHWND), wmClose, 0, 0)
}

// subclassMainWindow 在 UI 线程把 Shirei 主窗口的 WndProc 替换为 trayMainProc。
// subclassMainWindow replaces Shirei's main window WndProc with trayMainProc (on UI thread).
func subclassMainWindow() {
	if mainHWND == 0 {
		return
	}
	origMainProc = setWindowLongPtr(uintptr(mainHWND), gwlpWndProc, syscall.NewCallback(trayMainProc))
}

// --- Win32 辅助封装 / Win32 helpers -------------------------------------------------

func setWindowLongPtr(hwnd, index, wndproc uintptr) uintptr {
	r, _, _ := procSetWindowLongPtrW.Call(hwnd, index, wndproc)
	return r
}

func callWindowProc(prev, hwnd, msg, wparam, lparam uintptr) uintptr {
	r, _, _ := procCallWindowProcW.Call(prev, hwnd, msg, wparam, lparam)
	return r
}

func getModuleHandle() uintptr {
	h, _, _ := procGetModuleHandleW.Call(0)
	return h
}

func loadTrayIcon() uintptr {
	// 从嵌入在 exe 中的 RT_GROUP_ICON（资源 id=1，见 icon_windows.rc）加载 16×16 图标。
	// Load the 16x16 icon from the RT_GROUP_ICON embedded in the exe (resource id 1, see
	// icon_windows.rc). MAKEINTRESOURCE(1) is passed as the integer-valued pointer 1.
	h, _, _ := procLoadImageW.Call(
		getModuleHandle(),
		uintptr(1),
		imageIcon,
		16, 16,
		0, // LR_DEFAULTCOLOR
	)
	return h
}

func addTrayIcon(hwnd syscall.Handle, hIcon uintptr) bool {
	tip, _ := syscall.UTF16FromString(T("app_title"))
	nid := notifyIconData{
		hWnd:             hwnd,
		uID:              1,
		uFlags:           nifMessage | nifIcon | nifTip,
		uCallbackMessage: wmAppTrayNotify,
		hIcon:            syscall.Handle(hIcon),
	}
	copy(nid.szTip[:], tip)
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func removeTrayIcon() {
	if mainHWND == 0 {
		return
	}
	nid := notifyIconData{
		hWnd:   mainHWND,
		uID:    1,
		cbSize: uint32(unsafe.Sizeof(notifyIconData{})),
	}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func appendMenu(hMenu, flags, id uintptr, text []uint16) {
	procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(&text[0])))
}

// mustUTF16 把字符串转成带 NUL 结尾的 UTF-16 切片（菜单标签用）。
// mustUTF16 converts a string to a NUL-terminated UTF-16 slice (for menu labels).
func mustUTF16(s string) []uint16 {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return []uint16{0}
	}
	return u
}
