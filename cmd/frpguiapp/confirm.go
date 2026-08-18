// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// confirm.go：通用确认弹窗（二次确认，防止破坏性操作误触）。
//
// 用法：openConfirm(消息, 确认回调)。弹窗在主线程渲染（PopupsHost 独立渲染遍），
// 与 aboutPopup / fontPickerPopup 同一套「暗色遮罩 + 居中卡片」模式。
//
// confirm.go: a generic confirmation dialog (a second step to prevent destructive mis-clicks).
//
// Usage: openConfirm(message, onConfirm). Rendered on the main thread (PopupsHost pass), sharing
// the "dim backdrop + centered card" pattern with aboutPopup / fontPickerPopup.
package main

import (
	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// 确认弹窗状态（主线程读写，无需加锁）。
// Confirm-dialog state (read/written on the main thread; no lock needed).
var (
	confirmOpen     bool
	confirmMsg      string
	confirmOK       func()
	confirmInfoOnly bool // true = 仅「确定」的信息提示框（成功/错误），无取消按钮
)

// openConfirm 打开确认弹窗：显示 msg 与「确定/取消」按钮；点击确定执行 onOK。
// openConfirm opens the dialog showing msg with OK/Cancel; clicking OK runs onOK.
func openConfirm(msg string, onOK func()) {
	confirmMsg = msg
	confirmOK = onOK
	confirmInfoOnly = false
	confirmOpen = true
}

// openInfo 打开仅含「确定」的信息提示弹窗（成功/错误提示，无取消按钮）。
// 用于导入成功/失败这类纯提示场景：标题显示 info_title，点击「确定」关闭。
// openInfo opens an OK-only notice popup (success/error notice; no Cancel). Used for
// pure notifications like import success/failure: it shows info_title and closes on OK.
func openInfo(msg string) {
	confirmMsg = msg
	confirmOK = nil
	confirmInfoOnly = true
	confirmOpen = true
}

// confirmPopup 渲染确认弹窗（仅在 confirmOpen 时注册到 PopupsHost）。点击遮罩或「取消」关闭；
// 点击「确定」先关闭再执行回调。
// confirmPopup renders the dialog (registered with PopupsHost only while confirmOpen). Clicking
// the backdrop or Cancel closes it; OK closes then runs the callback.
func confirmPopup() {
	if !confirmOpen {
		return
	}
	// 弹窗打开期间持续驱动帧循环，确保遮罩与按钮即时绘制、可交互（即便由托盘等
	// 渲染循环外的路径触发，也不会卡在「只靠鼠标移动才重绘」的状态）。
	// Keep requesting frames while the dialog is open so the backdrop and buttons are drawn
	// and interactive immediately (even when opened from outside the render loop, e.g. the tray),
	// instead of only repainting once the mouse happens to move over the window.
	RequestNextFrame()
	Popup(func() {
		winW := GetHost().WindowSize[0]
		winH := GetHost().WindowSize[1]
		boxW, boxH := float32(440), float32(180)
		// 暗色遮罩：覆盖整个窗口，点击任意处关闭弹窗。
		// Dim backdrop: covers the whole window; clicking anywhere dismisses the dialog.
		Container(Attrs(FixWidth(winW), FixHeight(winH), NoClip, fillBg(Th.OverlayBg)), func() {
			ModAttrs(FloatVec(Vec2{0, 0}))
			if IsClicked() {
				confirmOpen = false
			}
		})
		attrs := []AttrsFn{FixWidth(boxW), FixHeight(boxH), Corners(8),
			Pad(16), Gap(12), fillBg(Th.PanelBg),
			BorderWidth(1), BorderColorVec(Th.PanelBorder), NoClip}
		attrs = append(attrs, uiFontAttrs()...)
		Container(Attrs(attrs...), func() {
			ModAttrs(FloatVec(Vec2{(winW - boxW) / 2, (winH - boxH) / 2}))
			// 信息模式（成功/错误提示）用 info_title，确认模式用 confirm_title。
			// Info mode (success/error notice) uses info_title; confirm mode uses confirm_title.
			title := T("confirm_title")
			if confirmInfoOnly {
				title = T("info_title")
			}
			Label(title, FontWeight(WeightBold), FontSize(16))
			Label(confirmMsg, TextColorVec(Th.TextSecondary))
			Filler(1)
			// 按钮区：确认在左、取消在右，二者之间留 8px 间距（Row 的 Gap），整组右对齐。
			// Button row: OK on the left, Cancel on the right, with an 8px gap between them
			// (Row Gap); the group is right-aligned.
			Container(Attrs(Row, Expand, Gap(8)), func() {
				Filler(1)
				if confirmInfoOnly {
					// 信息提示：仅「确定」按钮，点击即关闭。
					// Info notice: only an OK button; click to close.
					if btn(T("confirm_ok")) {
						confirmOpen = false
					}
					return
				}
				if btn(T("confirm_ok")) {
					confirmOpen = false
					if confirmOK != nil {
						confirmOK()
					}
				}
				if btn(T("confirm_cancel")) {
					confirmOpen = false
				}
			})
		})
	})
}
