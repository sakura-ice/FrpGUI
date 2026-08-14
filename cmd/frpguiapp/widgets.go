// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// widgets.go：自定义基础控件——中性灰按钮 btn 与「标签+输入框」表单行 field。
// widgets.go: custom base widgets — the neutral-gray btn and the "label + input" field row.
package main

import (
	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// btn 自定义文本按钮：外层 NoClip，规避 Shirei 默认 Button 在紧凑测量下裁切中文首字（如「导」）的问题。
// 用法与 Button 一致：if btn("文本") { 动作 }。
// btn is a custom text button whose outer container is NoClip, avoiding Shirei's default
// Button clipping the first CJK glyph (e.g. "导") under tight text measurement. Same usage
// as Button: if btn("label") { action }.
// 统一的中性灰按钮配色，替代 Shirei 默认的蓝钢色 ButtonAccent：
// 常态中灰、悬停加深（不再发白），文字取对比色。
// Unified neutral-gray button palette replacing Shirei's default blue-steel ButtonAccent:
// medium gray at rest, darkened on hover (no longer whitens); text uses the contrasting color.
var (
	btnBg      = Vec4{0, 0, 87, 1} // 常态灰 / normal gray
	btnBgHover = Vec4{0, 0, 75, 1} // 悬停加深 / darker on hover
	btnText    = Vec4{0, 0, 15, 1} // 按钮文字深色（中灰底上白字看不清）/ dark button text (white on mid-gray is unreadable)
)

func btn(label string) bool {
	clicked := false
	Container(Attrs(Row, CrossMid, Gap(2), Pad2(6, 14), Corners(4),
		BackgroundVec(btnBg), BorderColorVec(btnBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(BackgroundVec(btnBgHover))
		}
		Label(label, TextColorVec(btnText))
		clicked = st.Clicked
	})
	return clicked
}

// field 一行「标签 + 文本框」的辅助布局；标签列加宽并关闭裁切，避免中文被截断。
// field is a helper layout for one "label + text box" row; the label column is widened and
// unclipped so CJK labels are not truncated.
func field(label string, buf *string) {
	// 外层 Row 必须 Expand：左栏是竖向布局，Row 的 cross 轴是横向，Expand 让它撑满面板宽度；
	// 否则整行只按内容收缩，输入框填不满、鼠标也常落在框外（不变文本光标）。
	// The outer Row must Expand: the left column is vertical, the Row's cross axis is
	// horizontal, so Expand stretches it to the panel width; otherwise the whole row
	// shrinks to content, the input won't fill, and the mouse often lands outside the box.
	Container(Attrs(Row, Expand, CrossMid, Gap(8), MinHeight(34)), func() {
		Container(Attrs(FixWidth(110), NoClip), func() {
			Label(label)
		})
		// 输入框容器：作为 Row 让内部 TextInput 横向铺满剩余宽度；悬停时在 2px 内缩处
		// 显示一圈外框，提示此处可编辑（Shirei 自带 chrome 仅响应焦点、无 hover 反馈）；
		// NoAutoFocus 避免程序启动即把焦点落到某个输入框上。
		// Input wrapper: a Row so the inner TextInput fills the remaining width; on hover it
		// shows an outer ring (2px inset) to signal editability — Shirei's stock chrome only
		// reacts to focus, not hover. NoAutoFocus prevents stealing focus on app startup.
		Container(Attrs(Row, Grow(1), Corners(6), Pad(2), Background(0, 0, 100, 1)), func() {
			if IsHovered() {
				ModAttrs(BorderWidth(2), BorderColor(0, 0, 0, 0.35)) // 悬停外圈边框 / hover: outer ring
			}
			// 显式指定字号 15，使输入框与全局标签字号一致（Shirei 输入框默认 12，不跟随 AmendTextStyle）。
			// Set the font size explicitly to 15 so inputs match the global label size
			// (Shirei inputs default to 12 and ignore AmendTextStyle's inherited size).
			attrs := DefaultTextInputAttrs()
			attrs.NoAutoFocus = true
			attrs.FontSize = 13
			TextInputExt(buf, attrs)
		})
	})
}
