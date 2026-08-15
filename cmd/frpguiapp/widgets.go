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
// 常态中灰、悬停加深（不再发白），文字取对比色。颜色来自当前主题的语义角色（Th.*），
// 切换主题后下一帧自动生效（热重载）。
// Unified neutral button palette replacing Shirei's default blue-steel ButtonAccent:
// medium gray at rest, darkened on hover (no longer whitens); text uses the contrasting
// color. Colors come from the active theme's semantic roles (Th.*), so they hot-reload next
// frame when the theme changes.
func btn(label string) bool {
	clicked := false
	Container(Attrs(Row, CrossMid, Gap(2), Pad2(6, 14), Corners(4),
		BackgroundVec(Th.ButtonBg), BorderColorVec(Th.ButtonBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(BackgroundVec(Th.ButtonBgHover))
		}
		Label(label, TextColorVec(Th.ButtonText))
		clicked = st.Clicked
	})
	return clicked
}

// smallToggleButton 渲染一个窄小的方块切换按钮（用于左栏折叠/展开）：
// 不固定宽高、纯靠内容 + 内边距撑开；左右内边距 5（竖向 20、横向 5，Pad2 顺序为
// (竖向, 横向)），竖向大留白使按钮成为约 52px 高、约 20px 宽、易于点按的竖块。
// 颜色来自主题的按钮语义角色（Th.*），随主题热重载。
// smallToggleButton renders a narrow square toggle button (for sidebar collapse/expand):
// no fixed size, sized purely by content + padding; horizontal padding 5, vertical 20
// (Pad2 order is (vertical, horizontal)). Colors come from the theme's button roles (Th.*),
// hot-reloaded with the theme.
func smallToggleButton(glyph string, onClick func()) {
	Container(Attrs(Row, CrossMid, Pad2(20, 5),
		BackgroundVec(Th.ButtonBg), BorderColorVec(Th.ButtonBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(BackgroundVec(Th.ButtonBgHover))
		}
		// 小字号三角，确保在窄按钮内完整显示、不被裁切。
		// Small font so the triangle fits fully inside the narrow button without clipping.
		Label(glyph, TextColorVec(Th.ButtonText), FontSize(12))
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
			inPadW   float32 = 8   // 输入框容器左右内边距 4*2 / input wrapper L/R padding
			sidePadW float32 = 40  // 左栏 10*2 + 面板 10*2 内边距 / sidebar+panel padding
		)
		inW := sideBarWidth - sidePadW - labelW - gapW - inPadW
		if inW < 72 {
			inW = 72 // 不低于 Shirei 文本框下限，避免内容被压没 / floor at the text box minimum
		}
		// 输入框容器：主题化面板（深色=深底白字 / 浅色=白底黑字）+ 悬停外圈边框；
		// NoAutoFocus 避免启动即抢占焦点。Shirei 的 TextInputExt 自带与主题无关的白色面板，
		// 故此处用底层 ProcessTextInput + DrawTextInputPlain 复刻其外观，仅把面板底色与文字/
		// 光标色改为跟随主题（否则深色模式下输入框仍是白底，与整体不协调）。
		// Input container: a themed panel (dark bg + white text in dark mode, white bg +
		// black text in light) plus a hover ring; NoAutoFocus avoids stealing focus on
		// startup. Shirei's TextInputExt paints a theme-independent white face, so we
		// re-create its look with the low-level ProcessTextInput + DrawTextInputPlain and
		// only swap the face/text/caret colors to follow the theme (otherwise inputs stay
		// white in dark mode, clashing with the rest).
		// 输入框尺寸契约（与 Shirei 原生 TextInputExt 一致，保证文本垂直居中）：
		// 容器 Padding 必须与 cfg.Padding 完全相同，且容器高度 = 单行字高 + 上下内边距。
		// 这样内容区高度恰等于文本视口高度 availH，文本 top-align 即精确居中；若容器过高
		// （如固定 26）而文本仅 13 高，文本就会偏上。ProcessTextInput 不创建子元素撑开尺寸，
		// 因此高度必须显式给定，否则塌缩成「一条缝」。
		// Input-sizing contract (matches Shirei's TextInputExt for vertical centering):
		// the container's Padding must equal cfg.Padding exactly, and the container height
		// must be glyph height + v-padding, so the content box equals the text viewport
		// (availH) and top-aligned text is centered. ProcessTextInput creates no child to
		// grow the box, so the height must be explicit or it collapses to a sliver.
		inCfg := TextInputConfigFromAttrs(DefaultTextInputAttrs())
		inCfg.FontSize = 13
		inCfg.MinWidth = 72
		inCfg.NoAutoFocus = true
		inCfg.TextColor = Th.TextPrimary   // 文字色跟随主题（占位符由此降透明度派生）
		inCfg.CaretColor = Th.TextPrimary  // 光标色同向
		inCfg.Padding = Vec4{4, 4, 4, 4}   // 四边内边距；下方 PadVec 必须与之完全一致
		inBoxH := inCfg.FontSize + inCfg.Padding[1] + inCfg.Padding[3] // lineHeight + 上下内边距
		Container(Attrs(FixWidth(inW), FixHeight(inBoxH), Focusable, Corners(6),
			BackgroundVec(Th.PanelBg), BorderWidth(1), BorderColorVec(Th.PanelBorder),
			PadVec(inCfg.Padding), Clip), func() {
			if IsHovered() {
				ModAttrs(BorderWidth(2), BorderColorVec(Th.FieldHoverBorder)) // 悬停外圈边框 / hover: outer ring
			}
			st := ProcessTextInput(buf, inCfg)
			if st.HasFocus {
				ModAttrs(BorderColorVec(Th.FieldHoverBorder))
			}
			DrawTextInputPlain(st, inCfg)
		})
	})
}
