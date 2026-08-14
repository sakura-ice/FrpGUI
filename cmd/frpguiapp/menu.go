// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// menu.go：顶部菜单栏（字体/语言/帮助）、下拉浮层机制与「关于」弹窗。
// menu.go: top menu bar (Font/Language/Help), dropdown plumbing, and the About dialog.
package main

import (
	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// MenuBar 顶部菜单栏：仅三个按钮——字体 / 语言 / 帮助。
// 字体让用户选择并热载入全局 UI 字体；语言切换或重新载入语言包；
// 帮助打开「关于」小弹窗（不写入日志）。
// MenuBar is the top bar with exactly three buttons: Font / Language / Help.
// Font lets the user pick and hot-reload the global UI font; Language switches or reloads
// the language pack; Help opens the About dialog (not logged).
func MenuBar() {
	Container(Attrs(Row, CrossMid, Gap(8), Pad2(8, 12), MinHeight(44), Expand, Background(0, 0, 45, 1)), func() {
		// 字体：选择并热载入全局 UI 字体（family 名对应系统已安装字体；空串=系统默认）。
		// Font: pick and hot-reload the global UI font (family matches an installed system
		// font; empty string = system default).
		menuBtn(T("menu_font"), func() {
			type fontOpt struct {
				label  string
				family string
			}
			fonts := []fontOpt{
				{T("font_yahei"), "Microsoft YaHei"},
				{T("font_simsun"), "SimSun"},
				{T("font_simhei"), "SimHei"},
				{T("font_dengxian"), "DengXian"},
				{T("font_kaiti"), "KaiTi"},
				{T("font_fangsong"), "FangSong"},
				{T("font_system"), ""},
			}
			for _, opt := range fonts {
				label := opt.label
				if appFontFamily == opt.family {
					label += T("font_current")
				}
				menuItemRow(label, func() {
					setFont(opt.family)
					_mbState.open = false
				})
			}
		})
		// 语言：切换或重新载入语言包（热载入，无需重启）。
		// Language: switch or reload the language pack (hot, no restart).
		menuBtn(T("menu_language"), func() {
			menuItemRow(T("lang_zh"), func() {
				setLang("zh-CN")
				_mbState.open = false
			})
			menuItemRow(T("lang_en"), func() {
				setLang("en")
				_mbState.open = false
			})
			MenuSeparator()
			menuItemRow(T("lang_reload"), func() {
				reloadLang()
				_mbState.open = false
			})
		})
		// 帮助：查看软件关于信息（小弹窗，不写入日志）。
		// Help: show the about dialog (small popup, not logged).
		menuBtn(T("menu_help"), func() {
			menuItemRow(T("menu_about"), func() {
				_aboutOpen = true
				_mbState.open = false
			})
		})
	})
}

// menuBtnState 记录下拉菜单的开合状态：同屏仅一个菜单展开，按 activeKey（菜单标题）区分是哪一个。
// menuBtnState records the open/closed state of a dropdown: only one menu is open at a time,
// identified by activeKey (the menu title) so each trigger controls its own menu.
type menuBtnState struct {
	open      bool
	activeKey string // 当前展开的菜单标题（"" 表示全部关闭） / Title of the open menu ("" = all closed)
	btnId     ContainerId
	menuId    ContainerId
}

// _mbState 是所有菜单按钮共享的状态实例。
// _mbState is the shared state instance for all menu buttons.
var _mbState = menuBtnState{}

// _aboutOpen 控制「关于」弹窗的显隐；由帮助菜单的「关于」项置 true，弹窗内关闭。
// _aboutOpen toggles the About dialog; set true by the Help ▸ About item, cleared by the dialog.
var _aboutOpen bool

// menuBtn 顶部菜单栏按钮：外观与 btn() 完全一致（实心强调色、常规字号、NoClip 防裁切），
// 点击后展开由 fn 构建的下拉菜单。复刻 Shirei MenuButtonExt 的下拉逻辑，但触发按钮改用
// 自定义 NoClip 样式，规避默认 Button 裁切中文首字、且字号为 0.8× 偏小的问题。
// menuBtn is a top menu-bar button whose look matches btn() exactly (solid accent, normal
// font size, NoClip against glyph clipping). It opens the dropdown built by fn. The dropdown
// logic mirrors Shirei's MenuButtonExt, but the trigger uses a custom NoClip style to avoid
// the default Button clipping the first CJK glyph and using a too-small 0.8x font.
func menuBtn(label string, fn func()) {
	// 触发按钮直接复用 btn()，保证与界面中其它按钮视觉统一。
	// The trigger reuses btn() so it matches the app's other buttons.
	clicked := btn(label)
	curId := GetLastId()

	if clicked {
		if _mbState.activeKey == label {
			// 再次点击当前已展开的菜单 → 收起 / Click the already-open menu again → collapse.
			_mbState.open = false
			_mbState.activeKey = ""
		} else {
			// 切换到本菜单（或首次展开） / Switch to this menu (or open for the first time).
			_mbState.open = true
			_mbState.activeKey = label
		}
	}

	// 只有「当前激活的菜单」才渲染下拉浮层；其余菜单按钮直接返回，
	// 避免共用开关导致三个菜单同时弹出。
	// Only the currently active menu renders its dropdown; the others return immediately,
	// preventing the shared flag from opening all three menus at once.
	if !_mbState.open || _mbState.activeKey != label {
		return
	}
	_mbState.btnId = curId

	// 展开下拉浮层，定位到触发按钮正下方（逻辑取自 Shirei 的 MenuButtonExt）。
	// Open the dropdown, anchored below the trigger (logic from Shirei's MenuButtonExt).
	Popup(func() {
		maxH := GetHost().WindowSize[1] - 8
		// 下拉浮层是脱离根子树的独立渲染树，需自行 pin 中文字体，否则菜单项会退化到
		// 缺字的默认回退链（部分汉字缺失被「丢」）。
		// The dropdown is a standalone render tree detached from the root, so it must pin the
		// CJK font itself; otherwise menu items fall back to the incomplete default chain and
		// drop some Han glyphs.
		menuAttrs := []AttrsFn{MinWidth(160), MaxWidth(600), MaxHeight(maxH),
			Corners(4), Pad2(6, 0), Gap(2), NoClip,
			Background(0, 0, 100, 1),
			BorderWidth(1), BorderColor(0, 0, 0, 0.12)}
		menuAttrs = append(menuAttrs, uiFontAttrs()...)
		ContainerWithKey("action-menu", Attrs(menuAttrs...), func() {
			ModAttrs(FloatVec(positionBelow(_mbState.btnId)))
			_mbState.menuId = CurrentId()
			ScrollOnInput()
			ScrollBars()
			fn()
		})
	})

	// 点击浮层外部关闭。
	// Close when clicking outside the popup.
	if !IdIsHovered(_mbState.btnId) && !IdIsHovered(_mbState.menuId) && GetFrameInput().Mouse == MouseClick {
		_mbState.open = false
		_mbState.activeKey = ""
	}
}

// menuItemRow 自定义菜单项：用「容器背景」做悬停高亮（背景恒在文字下层，不会被遮），
// 规避 Shirei 原生 MenuItem 的悬停浮层会盖住文字的问题。点击返回 true。
// menuItemRow: a custom menu row whose hover highlight is a container background (always
// behind the text, so it never covers it), avoiding Shirei's MenuItem float that paints
// over the label. Returns true on the click frame.
func menuItemRow(label string, onClick func()) {
	Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Pad2(4, 8), Gap(12),
		Background(0, 0, 100, 1), NoClip), func() {
		if IsHovered() {
			ModAttrs(Background(0, 0, 88, 1)) // 悬停浅灰高亮，垫在文字下方 / light-gray hover behind text
		}
		if IsClicked() {
			onClick()
		}
		Label(label)
	})
}

// positionBelow 计算浮层锚定到触发按钮正下方的屏幕坐标；必要时翻转到窗口内。
// positionBelow returns the screen coords to anchor the popup just below the trigger,
// flipping inside the window when it would overflow.
func positionBelow(anchorId ContainerId) Vec2 {
	rect := GetResolvedRectOf(anchorId)
	pos := rect.Origin
	pos[1] += rect.Size[1] + 4
	self := GetResolvedSize()
	if pos[0]+self[0] > GetHost().WindowSize[0] {
		pos[0] = GetHost().WindowSize[0] - self[0] - 4
	}
	if pos[1]+self[1] > GetHost().WindowSize[1] {
		pos[1] = GetHost().WindowSize[1] - self[1] - 4
	}
	if pos[0] < 0 {
		pos[0] = 0
	}
	if pos[1] < 0 {
		pos[1] = 0
	}
	return pos
}

// aboutPopup 渲染「关于」小弹窗：暗色遮罩 + 居中卡片，仅在 _aboutOpen 时注册到 PopupsHost。
// 点击遮罩或「关闭」按钮关闭；所有信息直接绘制在弹窗内，不写入运行日志。
// aboutPopup renders the About dialog: a dim backdrop plus a centered card, registered with
// PopupsHost only while _aboutOpen. Clicking the backdrop or the Close button dismisses it;
// all info is drawn in the dialog itself, never written to the run log.
func aboutPopup() {
	if !_aboutOpen {
		return
	}
	Popup(func() {
		winW := GetHost().WindowSize[0]
		winH := GetHost().WindowSize[1]
		boxW, boxH := float32(400), float32(240)
		// 暗色遮罩：覆盖整个窗口，点击任意处关闭弹窗。
		// Dim backdrop: covers the whole window; clicking anywhere dismisses the dialog.
		Container(Attrs(FixWidth(winW), FixHeight(winH), NoClip, Background(0, 0, 0, 0.45)), func() {
			ModAttrs(FloatVec(Vec2{0, 0}))
			if IsClicked() {
				_aboutOpen = false
			}
		})
		// 关于卡片：固定尺寸并居中；垂直排布标题/版本/描述/版权，按钮钉在右下。
		// About card: fixed-size and centered; stacks title/version/desc/copyright vertically,
		// with the Close button pinned bottom-right.
		attrs := []AttrsFn{FixWidth(boxW), FixHeight(boxH), Corners(8),
			Pad(16), Gap(8), Background(0, 0, 100, 1),
			BorderWidth(1), BorderColor(0, 0, 0, 0.2), NoClip}
		attrs = append(attrs, uiFontAttrs()...)
		Container(Attrs(attrs...), func() {
			ModAttrs(FloatVec(Vec2{(winW - boxW) / 2, (winH - boxH) / 2}))
			Label(T("about_title"), FontWeight(WeightBold), FontSize(20))
			Label(T("about_version"))
			Label(T("about_desc"))
			Label(T("about_copyright"))
			Filler(1)
			Container(Attrs(Row, Expand), func() {
				Filler(1)
				if btn(T("about_close")) {
					_aboutOpen = false
				}
			})
		})
	})
}
