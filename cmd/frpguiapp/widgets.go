// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// widgets.go：自定义基础控件——中性灰按钮 btn 与「标签+输入框」表单行 field。
// widgets.go: custom base widgets — the neutral-gray btn and the "label + input" field row.
package main

import (
	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// formLabelW 是表单标签列的统一宽度，field() 与 optionRow() 共用，
// 保证文本框与枚举按钮行的控件左边缘对齐（避免按钮行比文本框更靠右、显得前面空一段）。
// formLabelW is the shared label-column width for field() and optionRow(), keeping the
// text-box and the enum-button-row controls left-aligned (so option buttons don't sit
// further right than the inputs, which looked like a blank gap before the buttons).
const formLabelW float32 = 110

// fillBg 设定纯色填充背景，并显式清零 Shirei 默认的背景渐变（AttrSet.Gradient）。
// Shirei 给每个容器背景都画成「Background → Background+Gradient」的渐变（shirei.go:1470），
// 其默认样式带一道细微斜向渐变（shirei.go:1182 的样式合并会保留 Gradient 通道）；在中性灰底上
// 几乎看不出，但在彩色主题的饱和底色上非常明显，于是「部分主题」的按钮看起来像渐变色。
// 这里把渐变清零，保证所有卡片/按钮都是单色、无渐变。
// fillBg sets a solid fill and zeroes Shirei's default background gradient (AttrSet.Gradient).
// Shirei paints every container as Background→Background+Gradient (shirei.go:1470); its default
// style seeds a subtle bevel (the style merge at shirei.go:1182 keeps the Gradient channel), which
// is invisible on gray but obvious on saturated colored themes — hence "some themes look gradient".
// Zeroing it forces every card/button to be single-color.
func fillBg(v [4]float32) AttrsFn {
	return func(a *AttrSet) {
		a.Background = v
		a.Gradient = Vec4{0, 0, 0, 0}
	}
}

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
		fillBg(Th.ButtonBg), BorderColorVec(Th.ButtonBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(fillBg(Th.ButtonBgHover))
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
		fillBg(Th.ButtonBg), BorderColorVec(Th.ButtonBg), BorderWidth(1), NoClip), func() {
		st := ProcessButtonEvents(false)
		if st.Hovered {
			ModAttrs(fillBg(Th.ButtonBgHover))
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
		Container(Attrs(FixWidth(formLabelW), NoClip), func() {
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
			labelW   float32 = formLabelW // 标签列固定宽（与 optionRow 共用，保证控件对齐）
			gapW     float32 = 8          // 标签与输入框之间的间距 / gap between label and input
			inPadW   float32 = 8          // 输入框容器左右内边距 4*2 / input wrapper L/R padding
			sidePadW float32 = 20         // 表单列 10*2 内边距 / form column padding
		)
		inW := formWidth - sidePadW - labelW - gapW - inPadW
		if inW < 120 {
			inW = 120 // 不低于可读宽度 / floor at a readable width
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
		inputBox(buf, inW, false)
	})
}

// inputBox 渲染一个主题化的单行文本框：field 与内联「标签+输入框+按钮」行共用，
// 保证外观（面板底色/悬停边框/无自动聚焦）完全一致。宽度由调用方决定：grow=false
// 时显式 FixWidth(w) 钉死（用于可调侧栏的 field，绕开 Shirei 伸缩反馈环，详见 field
// 注释）；grow=true 时改用 Grow(1) 吃掉剩余空间，把同行按钮顶到右边（用于工具页等
// 卡片宽度确定、无拖拽侧栏的静态布局，不会触发反馈环）。
// inputBox renders one themed single-line text box shared by field() and the inline
// "label + input + button" row. width: grow=false pins FixWidth(w) (used by field in the
// resizable sidebar, avoiding Shirei's flex feedback loop); grow=true uses Grow(1) to
// consume the remaining space and push a same-row button to the right (safe in static
// card layouts like the Tools page where the card width is fixed).
func inputBox(buf *string, w float32, grow bool) {
	// 输入框尺寸契约（与 Shirei 原生 TextInputExt 一致，保证文本垂直居中）：
	// 容器 Padding 必须与 cfg.Padding 完全相同，且容器高度 = 单行字高 + 上下内边距。
	// 这样内容区高度恰等于文本视口高度 availH，文本 top-align 即精确居中；若容器过高
	// 而文本仅 13 高，文本就会偏上。ProcessTextInput 不创建子元素撑开尺寸，故高度必
	// 须显式给定，否则塌缩成「一条缝」。
	// Input-sizing contract (matches Shirei's TextInputExt for vertical centering): the
	// container's Padding must equal cfg.Padding exactly and its height = glyph height +
	// v-padding, so the content box equals the text viewport (availH) and top-aligned text
	// is centered. ProcessTextInput creates no child to grow the box, so height must be
	// explicit or it collapses to a sliver.
	inCfg := TextInputConfigFromAttrs(DefaultTextInputAttrs())
	inCfg.FontSize = 13
	inCfg.MinWidth = 72
	inCfg.NoAutoFocus = true
	inCfg.TextColor = Th.TextPrimary   // 文字色跟随主题（占位符由此降透明度派生）
	inCfg.CaretColor = Th.TextPrimary  // 光标色同向
	inCfg.Padding = Vec4{4, 4, 4, 4}   // 四边内边距；下方 PadVec 必须与之完全一致
	inBoxH := inCfg.FontSize + inCfg.Padding[1] + inCfg.Padding[3] // lineHeight + 上下内边距
	// 宽度属性：grow 时用 Grow(1) 吃掉剩余空间（按钮顶右），否则 FixWidth(w) 钉死。
	// Width attr: Grow(1) when grow (pushes button to the right edge), else pinned FixWidth.
	var widthAttr AttrsFn
	if grow {
		widthAttr = Grow(1)
	} else {
		widthAttr = FixWidth(w)
	}
	Container(Attrs(widthAttr, FixHeight(inBoxH), Focusable, Corners(6),
		fillBg(Th.PanelBg), BorderWidth(1), BorderColorVec(Th.PanelBorder),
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
}

// checkBox 一行「勾选框 + 标签」：点击切换 *checked 的布尔值。颜色来自主题语义角色。
// checkBox is one "checkbox + label" row: clicking toggles the *checked bool. Colors come
// from the active theme's semantic roles.
func checkBox(label string, checked *bool) {
	Container(Attrs(Row, Expand, CrossMid, Gap(8), MinHeight(30)), func() {
		// 勾选框：固定 18x18 方块，选中时填强调色并画对勾。
		// The box: a fixed 18x18 square, filled with the accent and a check when on.
		Container(Attrs(FixWidth(18), FixHeight(18), Corners(4),
			fillBg(Th.PanelBg), BorderWidth(1), BorderColorVec(Th.PanelBorder), NoClip), func() {
			if *checked {
				ModAttrs(fillBg(Th.Accent))
			}
			st := ProcessButtonEvents(false)
			if st.Hovered {
				ModAttrs(BorderColorVec(Th.FieldHoverBorder))
			}
			if st.Clicked {
				*checked = !*checked
				RequestNextFrame()
			}
			if *checked {
				Label("✓", TextColorVec(Th.TextPrimary), FontSize(13), FontWeight(WeightBold))
			}
		})
		Label(label, TextColorVec(Th.TextPrimary))
	})
}

// optionRow 一行「标签 + 若干选项按钮」：当前选中的选项高亮，点击把 *sel 设为对应值。
// 用于代理类型、角色、协议等枚举字段的就地选择。
// optionRow is one "label + option buttons" row: the selected option is highlighted, and
// clicking sets *sel to that value. Used for inline enum selection (proxy type, role, etc.).
func optionRow(label string, options []string, sel *string) {
	Container(Attrs(Row, Expand, CrossMid, Gap(8), MinHeight(30), Wrap), func() {
		Container(Attrs(FixWidth(formLabelW), NoClip), func() {
			Label(label)
		})
		for _, opt := range options {
			o := opt
			selected := *sel == o
			Container(Attrs(Row, CrossMid, Pad2(5, 10), Corners(4), NoClip,
				fillBg(Th.ButtonBg), BorderWidth(1),
				BorderColorVec(Th.ButtonBg)), func() {
				if selected {
					ModAttrs(fillBg(Th.Accent), BorderColorVec(Th.Accent))
				} else if IsHovered() {
					ModAttrs(fillBg(Th.ButtonBgHover))
				}
				st := ProcessButtonEvents(false)
				Label(o, TextColorVec(Th.ButtonText), FontSize(12))
				if st.Clicked {
					*sel = o
					RequestNextFrame()
				}
			})
		}
	})
}
