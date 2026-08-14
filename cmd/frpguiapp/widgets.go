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

// smallToggleButton 渲染一个窄小的方块切换按钮（用于左栏折叠/展开）：
// 固定 16×20、小字号三角符号，避免符号被裁切；左右内边距 2px、无圆角；
// onClick 在点击完成时回调。
// smallToggleButton renders a narrow square toggle button (for sidebar collapse/expand):
// fixed 16×20 with a small-font triangle glyph so the symbol isn't clipped; 2px horizontal
// padding, no rounded corners; onClick fires on completed click.
func smallToggleButton(glyph string, onClick func()) {
	// 不固定宽高：按钮纯靠内容 + 内边距撑开。左右内边距 3（竖向 20、横向 3，Pad2 顺序为
	// (竖向, 横向)），竖向大留白使按钮成为约 52px 高、约 20px 宽、易于点按的竖块。
	// No fixed size: the button is sized purely by content + padding. Horizontal padding 3,
	// vertical 20 (Pad2 order is (vertical, horizontal)), giving a tall, easy-to-tap block.
	Container(Attrs(Row, CrossMid, Pad2(20, 5),
		BackgroundVec(btnBg), BorderColorVec(btnBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(BackgroundVec(btnBgHover))
		}
		// 小字号三角，确保在 16px 宽的按钮内完整显示、不被裁切。
		// Small font so the triangle fits fully inside the 16px-wide button without clipping.
		Label(glyph, TextColorVec(btnText), FontSize(12))
		if st.Clicked && onClick != nil {
			onClick()
		}
	})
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
		// 输入框宽度必须显式跟随左栏宽度计算，不能用 Grow(1) 填充「剩余空间」：
		// Shirei 的伸缩布局只在容器变宽时「加」增长量（shirei.go:1401 的
		// child.resolvedSize[mainAxis] += growthAmount），收缩时不会从已增长的子节点
		// 回扣尺寸；并且父容器计算自身内容尺寸时取的是子节点上一帧的「已增长」尺寸，
		// 形成只增不减的反馈环。后果：左栏拉宽输入框跟着变宽，但拉窄时输入框卡在
		// 曾经的最大值、不再变窄。
		// 改为用全局 sideBarWidth（左栏宽度的唯一真相源）直接算出输入框可用宽度并
		// FixWidth 钉死，彻底绕开这个反馈环——无论左栏变宽还是变窄，输入框都确定性
		// 地跟随。各内边距/间距是固定的（左栏 10*2 + 面板 10*2 + 标签 110 + 间距 8 +
		// 输入框容器左右内边距 2*2），sidebarWidth 变化时一并重算即可。
		// The input width must be derived explicitly from the sidebar width, not filled with
		// Grow(1): Shirei's flex only ever ADDS growth when a container widens and never
		// reclaims it when the container narrows (the parent's content size is read from
		// children's previous, already-grown sizes), so a grown input can't shrink. Pinning
		// the width from the global sideBarWidth with FixWidth breaks that feedback loop in
		// both directions.
		const (
			labelW   float32 = 110 // 标签列固定宽 / fixed label column width
			gapW     float32 = 8   // 标签与输入框之间的间距 / gap between label and input
			inPadW   float32 = 4   // 输入框容器左右内边距 2*2 / input wrapper L/R padding
			sidePadW float32 = 40  // 左栏 10*2 + 面板 10*2 内边距 / sidebar+panel padding
		)
		inW := sideBarWidth - sidePadW - labelW - gapW - inPadW
		if inW < 72 {
			inW = 72 // 不低于 Shirei 文本框下限，避免内容被压没 / floor at the text box minimum
		}
		// 输入框容器：固定宽度（随左栏计算）+ 悬停外圈边框；NoAutoFocus 避免启动即抢占焦点。
		// Input wrapper: fixed (sidebar-derived) width + a hover ring; NoAutoFocus avoids
		// stealing focus on startup.
		Container(Attrs(FixWidth(inW), Corners(6), Pad(2), Background(0, 0, 100, 1)), func() {
			if IsHovered() {
				ModAttrs(BorderWidth(2), BorderColor(0, 0, 0, 0.35)) // 悬停外圈边框 / hover: outer ring
			}
			// 显式指定字号 13，使输入框与全局标签字号一致（Shirei 输入框默认 12，不跟随 AmendTextStyle）。
			// Set the font size explicitly to 13 so inputs match the global label size
			// (Shirei inputs default to 12 and ignore AmendTextStyle's inherited size).
			attrs := DefaultTextInputAttrs()
			attrs.NoAutoFocus = true
			attrs.FontSize = 13
			// 显式降低最小宽度（Shirei 文本框默认约 10em≈130px 的最小宽度），与上面的 inW 下限一致。
			// Lower the min width explicitly (Shirei's text input defaults to ~10em≈130px min),
			// matching the inW floor above.
			attrs.MinWidth = 72
			TextInputExt(buf, attrs)
		})
	})
}
