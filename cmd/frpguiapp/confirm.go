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
	confirmOpen bool
	confirmMsg  string
	confirmOK   func()
)

// openConfirm 打开确认弹窗：显示 msg 与「确定/取消」按钮；点击确定执行 onOK。
// openConfirm opens the dialog showing msg with OK/Cancel; clicking OK runs onOK.
func openConfirm(msg string, onOK func()) {
	confirmMsg = msg
	confirmOK = onOK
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
			Label(T("confirm_title"), FontWeight(WeightBold), FontSize(16))
			Label(confirmMsg, TextColorVec(Th.TextSecondary))
			Filler(1)
			Container(Attrs(Row, Expand), func() {
				Filler(1)
				if btn(T("confirm_cancel")) {
					confirmOpen = false
				}
				if btn(T("confirm_ok")) {
					confirmOpen = false
					if confirmOK != nil {
						confirmOK()
					}
				}
			})
		})
	})
}
