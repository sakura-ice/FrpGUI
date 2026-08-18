// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// menu.go：顶部菜单栏（预设/主题/字体/语言/帮助）、下拉浮层机制与「关于」弹窗。
// menu.go: top menu bar (Profile/Theme/Font/Language/Help), dropdown plumbing, and the About dialog.
package main

import (
	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// MenuBar 顶部菜单栏：预设 / 主题 / 字体 / 语言 / 帮助。
// 预设快速切换多配置预设；主题切换配色并热载入；字体选择并热载入全局 UI 字体；
// 语言切换或重新载入语言包；帮助打开「关于」小弹窗（不写入日志）。
// MenuBar is the top bar: Profile / Theme / Font / Language / Help.
// Profile switches multi-config profiles; Theme switches the palette and hot-reloads;
// Font picks and hot-reloads the global UI font; Language switches or reloads the language
// pack; Help opens the About dialog (not logged).
func MenuBar() {
	Container(Attrs(Row, CrossMid, Gap(8), Pad2(8, 12), MinHeight(44), Expand, fillBg(Th.MenuBarBg)), func() {
		// 预设：列出所有多配置预设，点击即切换（停 frpc→保存当前→载入目标）；
		// 当前激活预设在名字后追加「（当前）」。管理（新建/重命名/删除）统一在
		// 「工具」标签页完成，菜单只负责快速切换，避免在此堆砌操作。
		// Profiles: list every multi-config profile; clicking switches (stop frpc → save current
		// → load target). The active profile is marked with "(current)". Full management (new/
		// rename/delete) lives on the Tools tab; the menu only switches for speed.
		menuBtn(T("menu_profile"), func() {
			for _, name := range ListProfilesCached() {
				n := name
				label := n
				if n == activeProfile {
					label += T("font_current")
				}
				menuItemRow(label, func() {
					requestSwitchProfile(n)
					_mbState.open = false
				})
			}
			MenuSeparator()
			menuItemRow(T("profile_manage"), func() {
				appState.activeTab = "tools"
				RequestNextFrame()
				_mbState.open = false
			})
		})
		// 主题：动态枚举内置/theme/*.toml（内置 minimal 与 dark 恒在），按各主题自己的
		// theme_name 列出；切换即热载入（Th 下一帧自动生效）并持久化。浅色主题（浅色/蓝色/绿色/
		// 粉色/橙色/咖啡/薄荷）用马卡龙淡色+黑字；深色主题（深色 Dark）用暗底+白字。
		// Theme: enumerate built-in/theme/*.toml dynamically (built-in "minimal" and "dark" always
		// present), listed by each theme's own theme_name; switching hot-reloads (Th next frame)
		// and persists. Light themes use macaron pastels + black text; the dark theme uses a dark
		// base + white text.
		menuBtn(T("menu_theme"), func() {
			for _, id := range enumerateThemes() {
				c := id
				label := themeNameOf(c)
				if appTheme == c {
					label += T("font_current")
				}
				menuItemRow(label, func() {
					setTheme(c)
					_mbState.open = false
				})
			}
		})
		// 字体：打开「选择字体」弹窗（列出系统全部字体，跨平台、动态枚举）。
		// Font: open the font-picker dialog (lists every system font, cross-platform and dynamic).
		menuBtn(T("menu_font"), func() {
			menuItemRow(T("font_select"), func() {
				_fontPickerOpen = true
				_mbState.open = false
			})
		})
		// 语言：动态枚举 lang/*.toml，按各语言包自己的 lang_name 列出；切换即热载入并持久化。
		// Language: enumerate lang/*.toml dynamically, listed by each pack's own lang_name;
		// switching hot-reloads and persists.
		menuBtn(T("menu_language"), func() {
			for _, code := range enumerateLangs() {
				c := code
				label := langNameOf(c)
				if appLang == c {
					label += T("font_current")
				}
				menuItemRow(label, func() {
					setLang(c)
					_mbState.open = false
				})
			}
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

// _fontPickerOpen 控制「选择字体」弹窗的显隐；由字体菜单的「选择字体…」项置 true，弹窗内关闭。
// _fontPickerOpen toggles the font-picker dialog; set true by the Font ▸ "选择字体…" item,
// cleared by the dialog.
var _fontPickerOpen bool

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
			Corners(4), Pad2(6, 0), Gap(2), Clip,
			fillBg(Th.PanelBg),
			BorderWidth(1), BorderColorVec(Th.BorderSubtle)}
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
		fillBg(Th.PanelBg), NoClip), func() {
		if IsHovered() {
			ModAttrs(fillBg(Th.HoverBg)) // 悬停浅灰高亮，垫在文字下方 / light-gray hover behind text
		}
		if IsClicked() {
			onClick()
			// 点击任意菜单项后，清偿式清除下拉的激活键与展开态。
			// 否则 activeKey 会残留为当前菜单标题：关掉子弹窗（字体/关于）或
			// 选中某主题/语言后，再次点击同一触发按钮会误入「收起」分支
			// （把本已关闭的状态再关一次，表现为「第一次点击没反应」），
			// 需点第三次才真正展开。子弹窗（字体/关于）的处理函数只置了
			// open=false，未清 activeKey，故必须在此统一清偿。
			// Clear the dropdown's active key and open flag after any item click.
			// Without this, activeKey stays equal to the current menu title, so
			// re-clicking the SAME trigger after closing a sub-popup (font/about)
			// or picking a theme/language hits the "collapse" branch (a no-op when
			// already closed) and only the third click re-opens it.
			_mbState.open = false
			_mbState.activeKey = ""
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
		Container(Attrs(FixWidth(winW), FixHeight(winH), NoClip, fillBg(Th.OverlayBg)), func() {
			ModAttrs(FloatVec(Vec2{0, 0}))
			if IsClicked() {
				_aboutOpen = false
			}
		})
		// 关于卡片：固定尺寸并居中；垂直排布标题/版本/描述/版权，按钮钉在右下。
		// About card: fixed-size and centered; stacks title/version/desc/copyright vertically,
		// with the Close button pinned bottom-right.
		attrs := []AttrsFn{FixWidth(boxW), FixHeight(boxH), Corners(8),
			Pad(16), Gap(8), fillBg(Th.PanelBg),
			BorderWidth(1), BorderColorVec(Th.PanelBorder), NoClip}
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

// fontPickerPopup 渲染「选择字体」模态弹窗：暗色遮罩 + 居中卡片，列出系统全部字体族
// （availableFontFamilies 读取启动时缓存的列表，跨平台且完整；如需刷新可点底部「刷新字体列表」）。
// 列表可滚动，每项用当前 UI 字体渲染名字（不逐一用自身字体解析，避免首开卡顿）；「系统默认」项恢复
// Shirei 默认回退链；当前字体标「（当前）」。点击任意项即热载入并关闭弹窗。
// fontPickerPopup renders the font-picker modal: a dim backdrop plus a centered card listing
// every system font family (availableFontFamilies reads the list cached at startup — complete
// and cross-platform; click "Rescan Fonts" at the bottom to refresh). The list scrolls; each
// row renders its name in the current UI font (not its own, to avoid parsing every font on
// open); "System Default" restores Shirei's chain; the active font is marked "(current)".
// Clicking a row hot-reloads and closes.
func fontPickerPopup() {
	if !_fontPickerOpen {
		return
	}
	Popup(func() {
		winW := GetHost().WindowSize[0]
		winH := GetHost().WindowSize[1]
		boxW, boxH := float32(360), float32(520)
		// 暗色遮罩：覆盖整个窗口，点击任意处关闭弹窗。
		// Dim backdrop: covers the whole window; clicking anywhere dismisses the dialog.
		Container(Attrs(FixWidth(winW), FixHeight(winH), NoClip, fillBg(Th.OverlayBg)), func() {
			ModAttrs(FloatVec(Vec2{0, 0}))
			if IsClicked() {
				_fontPickerOpen = false
			}
		})
		// 卡片：固定尺寸并居中；标题 + 可滚动字体列表 + 底部关闭按钮。
		// Card: fixed-size and centered; title + scrollable font list + bottom close button.
		attrs := []AttrsFn{FixWidth(boxW), FixHeight(boxH), Corners(8),
			Pad(12), Gap(8), fillBg(Th.PanelBg),
			BorderWidth(1), BorderColorVec(Th.PanelBorder), NoClip}
		attrs = append(attrs, uiFontAttrs()...)
		Container(Attrs(attrs...), func() {
			ModAttrs(FloatVec(Vec2{(winW - boxW) / 2, (winH - boxH) / 2}))
			Label(T("font_picker_title"), FontWeight(WeightBold), FontSize(16))
			// 可滚动字体列表（Expand + Grow 占满卡片剩余高度；ScrollBars 提供滚动）。
			// Scrollable font list (Expand + Grow fill the remaining card height; ScrollBars scrolls).
			// 列表容器必须 Clip（默认即为 Clip=true，这里显式声明以抵消误用的 NoClip）：
			// 否则几百个字体族会从弹窗底部溢出。
			// 还必须用 MaxHeight 强行约束视口高度：Shirei 的 flex-grow 只在「有剩余空间」时
			// 才分配，内容本身已经超过卡片高度时 Grow(1) 不会把列表压回视口内，于是列表真实
			// 高度等于全部字体行高之和（几百行），依旧溢出。MaxHeight 直接把列表的 resolved
			// 高度钳到 boxH-120，使视口（≈400）远小于内容高度，ScrollOnInput/ScrollBars 才有
			// 意义，滚动条随之出现。字体已由卡片的 uiFontAttrs() 固定，启用 Clip 不会丢字。
			// The list MUST clip (Clip=true is the default; stated to counter the stray
			// NoClip): otherwise hundreds of families overflow the popup. It also MUST cap its
			// viewport with MaxHeight: Shirei's flex-grow only distributes when there is spare
			// room — when the content already exceeds the card, Grow(1) never shrinks the list
			// back, so the list's real height equals the sum of all font rows (hundreds) and
			// still overflows. MaxHeight clamps the list's resolved height to boxH-120, making
			// the viewport (~400) far smaller than the content, so ScrollOnInput/ScrollBars
			// have something to scroll and the scrollbar appears. Font pinned via uiFontAttrs().
			Container(Attrs(Expand, Grow(1), MaxHeight(boxH-120), Pad2(4, 0), Gap(2),
				fillBg(Th.RowBgA), Corners(4), Clip), func() {
				ScrollOnInput()
				ScrollBars()
				// 「系统默认」始终置顶作为重置项；当前选中的真实字体紧随其后置顶显示，
				// 用户打开弹窗无需在几百个字体里滚动寻找当前项。选中项在 fontRow 内加深背景。
				// "System Default" stays pinned at the top as the reset entry; the active real
				// family follows it at the top so the user needn't scroll through hundreds.
				fontRow("", T("font_system"))
				for _, fam := range orderedFontFamilies() {
					fontRow(fam, fam)
				}
			})
			// 底部：左侧「刷新字体列表」按需重新扫描系统字体（启动已扫一次，平时只读缓存）；
			// 右侧关闭按钮钉到右下。
			// Bottom: a "Rescan Fonts" button on the left re-scans system fonts on demand (startup
			// already scanned once, the picker normally just reads the cache); the close button is
			// pinned bottom-right.
			Container(Attrs(Row, Expand), func() {
				if btn(T("font_rescan")) {
					scanFontFamilies()
				}
				Filler(1)
				if btn(T("about_close")) {
					_fontPickerOpen = false
				}
			})
		})
	})
}

// orderedFontFamilies 返回字体族的展示顺序：当前选中的真实字体（appFontFamily 非空时）
// 置顶，其余按 availableFontFamilies 的排序紧随其后。「系统默认」由调用方单独置顶，
// 不在此列。这样用户打开弹窗无需滚动即可看到并确认当前选中项。
// orderedFontFamilies returns the display order: the active real family (when appFontFamily is
// non-empty) is pinned to the top, the rest follow in availableFontFamilies order. The
// "System Default" entry is rendered separately by the caller and not included here.
func orderedFontFamilies() []string {
	all := availableFontFamilies()
	if appFontFamily == "" {
		return all
	}
	out := make([]string, 0, len(all))
	// 先把选中的那一族放到最前（仅当它仍在可用列表里）。
	// Pin the selected family to the front (only when it is still in the available list).
	for _, f := range all {
		if f == appFontFamily {
			out = append(out, f)
			break
		}
	}
	// 再按原排序补齐其余字体。
	// Then append the rest in their original order.
	for _, f := range all {
		if f != appFontFamily {
			out = append(out, f)
		}
	}
	return out
}

// fontRow 字体列表中的一行：悬停高亮（背景垫在文字下层），点击即热载入该字体并关闭弹窗；
// 当前选中的字体在名字后追加「（当前）」标记，并以常驻加深底色突出显示（不靠 hover），
// 便于一眼定位。名字用当前 UI 字体渲染，避免触发 Shirei 对每一项字体文件的按需解析
// （几百个家族逐一解析会卡顿）。
// fontRow is one row in the font list: hover highlight (behind text), click hot-reloads that
// font and closes. The active font appends the "(current)" marker and gets a persistently
// darkened background (not just on hover) so it's easy to spot. Names render in the current
// UI font to avoid triggering Shirei's per-row font-file parse (parsing hundreds would stall).
func fontRow(family, label string) {
	selected := appFontFamily == family
	rowLabel := label
	if selected {
		rowLabel += T("font_current")
	}
	// 默认白底；选中项常驻加深底色（L:100→84），一眼可辨当前字体。
	// Default white background; the selected row keeps a darkened background at rest
	// 底色：选中行用 RowBgB 略深、普通行用 PanelBg（即列表容器的 RowBgA 之上再区分），
	// 悬停统一用 RowHoverBg；均来自主题语义角色，随主题热重载。
	// Base: the selected row uses the slightly darker RowBgB, normal rows use PanelBg (above the
	// list's RowBgA), hover uniformly uses RowHoverBg — all from theme roles, hot-reloaded.
	bg := Th.PanelBg
	if selected {
		bg = Th.RowBgB
	}
	Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Pad2(4, 8), Gap(8),
		fillBg(bg), NoClip), func() {
		if IsHovered() {
			ModAttrs(fillBg(Th.RowHoverBg))
		}
		if IsClicked() {
			setFont(family)
			_fontPickerOpen = false
		}
		Label(rowLabel)
	})
}
