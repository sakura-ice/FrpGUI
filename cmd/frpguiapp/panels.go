// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// panels.go：Shirei 即时模式的根视图与各功能面板（控制区/服务器/代理列表/代理详情/日志）。
// panels.go: the Shirei immediate-mode root view and feature panels
// (control/server/proxy-list/proxy-editor/log).
package main

import (
	"strings"
	"sync/atomic"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// ===== 左栏可拖拽 / 折叠状态 =====
// Left-sidebar resize / collapse state.
var (
	sideBarWidth      float32 = 400 // 当前左栏宽度（像素） / current sidebar width in px
	sideBarCollapsed  bool    = false // 是否折叠 / collapsed?
	sideBarDragging   bool    = false // 拖拽手柄是否处于拖动中 / is the drag handle being dragged?
	sideBarDragOffset float32 = 0     // 拖动开始时「鼠标X − 左栏宽」的偏移，避免抓取瞬间跳变 / grab offset so the width doesn't jump on grab
)

const (
	sideBarMinWidth float32 = 300 // 最小宽度，避免挤垮右栏 / min width so the right column keeps room
	sideBarMaxWidth float32 = 720 // 最大宽度 / max width
)

// RootView 是 Shirei 即时模式的根视图，每帧重绘。
// RootView is the Shirei immediate-mode root view, redrawn every frame.
func RootView() {
	if !appState.selfCheck {
		runSelfCheck()
		appState.selfCheck = true
	}
	// 处理待弹出的文件选择器：在主线程打开自绘文件选择弹窗（替代 sqweek/dialog，无 cgo
	// 依赖），弹窗自身在 ioPickerPopup 中每帧渲染，确认/取消再回调 handleIO。
	// Handle any pending file picker: open the self-drawn picker on the main thread (replacing
	// sqweek/dialog, no cgo dependency); the popup renders each frame in ioPickerPopup and
	// confirm/cancel calls back into handleIO.
	if pendingIO != "" {
		k := pendingIO
		pendingIO = ""
		openIOPicker(k)
	}
	// 执行托盘派发到主线程的操作（子类化 / 启动停止切换等）。
	// Run tray-dispatched UI-thread work (subclass / start-stop toggle, etc.).
	select {
	case f := <-trayCmdCh:
		f()
	default:
	}

	// 根容器统一指定 UI 字体，确保中文在所有控件（标签/按钮/输入框）中完整显示。
	// Pin the UI font on the root container so CJK renders fully across all widgets
	// (labels/buttons/inputs).
	rootAttrs := []AttrsFn{Viewport, BackgroundVec(Th.RootBg)}
	rootAttrs = append(rootAttrs, uiFontAttrs()...)

	Container(Attrs(rootAttrs...), func() {
		MenuBar()
		// 主体左右分栏：左=固定宽度控制区（代理列表动态占高、代理详情钉底），右=自适应高度运行日志
		// Main body splits left/right: left = fixed-width control area (proxy list grows,
		// proxy editor pinned to bottom); right = auto-height run log.
		Container(Attrs(Row, Grow(1), Expand, Clip), func() {
			if sideBarCollapsed {
			// 折叠态：仅一条窄条 + 展开按钮（▶）。窄条用 Row + CrossMid：
			// Row 的 cross 轴是竖直方向，CrossMid 才能把按钮在整条高度内垂直居中
			// （若用默认 Column，CrossMid 只管水平居中，按钮会贴顶）。
			// Collapsed: a thin strip with an expand button (▶). The strip is a Row +
			// CrossMid: a Row's cross axis is vertical, so CrossMid centers the button
			// vertically across the full strip height (a default Column would only center
			// horizontally and pin the button to the top).
			Container(Attrs(Row, FixWidth(22), Expand, BackgroundVec(Th.StripBg), Pad(2), CrossMid), func() {
					smallToggleButton("▶", func() { // 展开 / expand
						sideBarCollapsed = false
						RequestNextFrame()
						persistPrefs()
					})
				})
			} else {
				// 展开态：左栏（宽度可变）+ 右侧拖拽手柄（含折叠按钮）。
				// Expanded: the resizable left column + a drag handle (with the collapse button).
				Container(Attrs(FixWidth(sideBarWidth), NoAnimate, Expand, Clip, Pad(10), Gap(10)), func() {
					ControlPanel()
					ServerPanel()
					ProxyListPanel()   // Grow(1)：动态高度 / dynamic height
					ProxyEditorPanel() // FixHeight：固定在底部 / pinned to the bottom
				})
			// 拖拽手柄 + 折叠按钮：左侧 6px 细线为拖拽热区（占满高度），
			// 右侧贴一个垂直居中的窄小方块折叠按钮（◀，小字号三角）。手柄区自身 CrossMid，
			// 直接把按钮容器在整条高度内居中，不依赖按钮容器的拉伸。
			// Drag handle + collapse button: the left 6px line is the drag hotspot
			// (full height); to its right sits a vertically-centered narrow square collapse
			// button (◀, small-font triangle). The handle zone itself uses CrossMid so it
			// centers the button container directly, without relying on it being stretched.
			Container(Attrs(Row, FixWidth(22), Expand, CrossMid), func() {
				// 拖拽热区（左侧细线，占满高度；宽度 4px）。
				// Drag hotspot: the left thin line, full height; 4px wide.
				Container(Attrs(FixWidth(4), Expand, BackgroundVec(Th.DragLineBg)), func() {
					hovered := IsHovered()
					if hovered {
						ModAttrs(BackgroundVec(Th.DragLineHover)) // 悬停高亮（强调色） / hover tint (accent)
					}
						if hovered && IsClicked() {
							// 记录抓取偏移，避免按下瞬间宽度跳到鼠标位置。
							// Record the grab offset so the width doesn't snap to the cursor on press.
							sideBarDragging = true
							sideBarDragOffset = GetInputState().MousePoint[0] - sideBarWidth
						}
						if sideBarDragging {
							// 用鼠标绝对 X 直接定位左栏右缘：向左拖→变窄，向右拖→变宽，
							// 不依赖逐帧位移累加，方向/符号/丢帧都不会出错。
							// Position the sidebar's right edge from the cursor's absolute X: drag
							// left → narrower, drag right → wider. No per-frame delta accumulation,
							// so direction/sign/dropped-frame bugs can't desync the width.
							sideBarWidth = GetInputState().MousePoint[0] - sideBarDragOffset
							if sideBarWidth < sideBarMinWidth {
								sideBarWidth = sideBarMinWidth
							} else if sideBarWidth > sideBarMaxWidth {
								sideBarWidth = sideBarMaxWidth
							}
							RequestNextFrame()
							// 松开检测用全局鼠标动作（拖拽中可能已离开手柄，不能依赖 IsHovered）。
							// Release is detected from the global mouse action (the cursor may have
							// left the handle mid-drag, so IsHovered can't be relied on).
							if GetFrameInput().Mouse == MouseRelease {
								sideBarDragging = false
								persistPrefs()
							}
						}
					})
					// 折叠按钮容器：由手柄区 CrossMid 在整条高度内垂直居中；
					// 窄小方块（◀，小字号三角），贴手柄线右侧。
					// Collapse button container: centered vertically across the full height by
					// the handle zone's CrossMid; a narrow square (◀, small-font triangle)
					// sits just to the right of the drag line.
					Container(Attrs(Grow(1), CrossMid), func() {
						smallToggleButton("◀", func() { // 折叠 / collapse
							sideBarCollapsed = true
							RequestNextFrame()
							persistPrefs()
						})
					})
				})
			}
			// 右栏：运行日志，自适应高度
			// Right column: run log, fills remaining height
			Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(10)), func() {
				LogPanel()
			})
		})
	})

	// 注册「关于」弹窗（若已打开）。Popup 在 PopupsHost 独立渲染遍绘制，不受根容器裁切影响。
	// Register the About dialog (if open). Popup is drawn in a separate PopupsHost pass, so it
	// is unaffected by the root container's clipping.
	aboutPopup()
	fontPickerPopup()
	ioPickerPopup()
}

// ControlPanel 控制区：启动/停止 + 配置状态 + 导入/导出配置。
// ControlPanel: start/stop controls + config status + import/export config.
func ControlPanel() {
	Container(Attrs(Gap(8), BackgroundVec(Th.PanelBg), Pad(10), Corners(8), Expand), func() {
		// 第一行：运行状态（标题黑 + 内容原色，运行中变绿）靠左，启停按钮靠右。
		// Row 1: run status (black title + current-color content, green when running) on the left,
		// start/stop button on the right.
		Container(Attrs(Row, Expand, CrossMid, Gap(10)), func() {
			// 标题「状态：」与内容各为一个控件，黑 + 原色；运行中时内容转绿。
			// Title "状态：" and content are separate controls (black + current color);
			// content turns green while frpc is running.
			Container(Attrs(Row, CrossMid, Gap(0)), func() {
				Label(T("status_prefix"), TextColorVec(Th.TextPrimary))
				statusTxt := frpc.Status()
				statusCol := Th.StatusIdle // 原色（深灰，HSL）
				switch {
				case frpc.IsRunning():
					statusCol = Th.StatusRunning // 运行中的绿色
				case frpc.StatusCode() == "start-failed" || frpc.StatusCode() == "conn-failed":
					statusCol = Th.StatusError // 错误态红色（启动失败 / 连接失败）
				}
				Label(statusTxt, TextColorVec(statusCol))
			})
			Filler(1)
			if frpc.IsRunning() {
				if btn(T("stop")) {
					frpc.Stop()
					pushAppLog(T("log_stopping"))
				}
			} else {
				if btn(T("start")) {
					startFrpc()
				}
			}
		})
		// 第二行：已加载配置（标题黑 + 文件名原色）靠左，导入/导出按钮靠右。
		// Row 2: loaded config (black title + current-color file name) on the left,
		// import/export buttons on the right.
		Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
			Container(Attrs(Row, CrossMid, Gap(0)), func() {
				Label(T("status_loaded_title"), TextColorVec(Th.TextPrimary)) // 标题「已加载：」
				Label(appState.cfgName, TextColorVec(Th.TextMuted))              // 原色内容（文件名）
			})
			Filler(1)
			if btn(T("menu_import")) {
				triggerImport()
			}
			if btn(T("menu_export")) {
				triggerExport()
			}
		})
	})
}

// ServerPanel 服务器配置表单。
// ServerPanel: server configuration form.
func ServerPanel() {
	c := &appState.cfg
	Container(Attrs(Gap(8), BackgroundVec(Th.PanelBg), Pad(10), Corners(8), Expand), func() {
		// 标题行：左侧「服务器配置」，右侧「保存配置」按钮（与代理列表/详情的标题按钮对齐）
		// Title row: "Server" on the left, the "Save Config" button on the right
		// (aligned with the proxy list/details title buttons).
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("server_title"), FontWeight(WeightBold))
			Filler(1)
			if btn(T("save_config")) {
				saveNow()
			}
		})
		field(T("server_addr"), &c.ServerAddr)
		// 整型端口经字符串缓冲桥接：每帧把输入写回（空白视为未设置）
		// The integer port is bridged via a string buffer: write input back each frame
		// (blank = unset).
		c.ServerPort = parsePort(appState.serverPortBuf)
		field(T("server_port"), &appState.serverPortBuf)
		field(T("token"), &c.Auth.Token)
	})
}

// ProxyListPanel 代理列表（动态高度、可滚动）：点击选中，按钮新增。
// 高度随左栏剩余空间伸缩（Grow），代理过多时内部滚动，不再固定 170px。
// ProxyListPanel: proxy list (dynamic height, scrollable); click to select, button to add.
// Height grows with the remaining left-column space (Grow); scrolls internally when there
// are many proxies, instead of a fixed 170px.
func ProxyListPanel() {
	Container(Attrs(Gap(8), BackgroundVec(Th.PanelBg), Pad(10), Corners(8), Grow(1), Expand), func() {
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("proxy_list_title"), FontWeight(WeightBold))
			Filler(1)
			if btn(T("add")) {
				addProxy()
			}
		})
		// 列表滚动区：Viewport 自带 Extrinsic 尺寸，内部 ScrollOnInput 接收滚轮
		// List scroll area: Viewport provides an extrinsic size; ScrollOnInput handles wheel scrolling.
		Container(Attrs(Viewport), func() {
			ScrollOnInput()
			ScrollBars()
			for i := range appState.cfg.Proxies {
				p := &appState.cfg.Proxies[i]
				// 选中态：背景不变，用「外层描边色 + 内层 1px 内缩原背景」实现向内边框线。
				// 关键：1px 内缩必须加在【外层 Padding】上，内层盒子才会真的缩小、露出外层深灰描边；
				// 若加在内层 Padding 上，内层背景会铺满整盒、把描边盖掉（上次就是这 bug）。
				// 文字位于最内层之上，绝不会被描边或悬停色遮挡。
				// Selected: background unchanged — an inward border via an outer border-colored
				// layer with a 1px-inset inner layer. The 1px inset MUST be on the OUTER Padding
				// so the inner box actually shrinks and reveals the gray ring; an inner Padding
				// would let the inner background cover the whole box and hide the border (the prior bug).
			inset := float32(0)
			if appState.selected == i {
				inset = 1
			}
				ContainerWithKey(i, Attrs(Row, CrossMid, Expand, FixHeight(40), Gap(8),
					Pad2(inset, inset)), func() { // 选中时外层内缩 1px，露出细描边 / selected: outer inset 1px reveals thin border
					if IsClicked() {
						appState.selected = i
					}
				if appState.selected == i {
					ModAttrs(BackgroundVec(Th.RowSelectedBorder)) // 选中：外层显示描边色 / selected: outer shows border color
				}
				Container(Attrs(Row, CrossMid, Expand, Grow(1), Gap(8), Pad2(0, 8),
					BackgroundVec(rowBg(i, p))), func() { // 内层保留斑马背景 + 左右 8px 内边距；Expand 纵向撑满、Grow 横向铺满
					if IsHovered() {
						ModAttrs(BackgroundVec(Th.RowHoverBg)) // 统一悬浮色 / unified hover color
					}
					Label(p.Name)
					Filler(1)
					Label(p.Type, TextColorVec(Th.TextMuted))
				})
				})
			}
		})
	})
}

// rowBg 斑马纹：返回该行的 HSL 四元组（来自主题的 RowBgA/B）。背景不因选中而改变，
// 选中态改用向内边框线标识（见上层 ModAttrs(Th.RowSelectedBorder)）。
// rowBg: zebra striping — returns the row's HSL quadruplet from the theme's RowBgA/B.
// Background does not change on selection; the selected state is instead marked by an inward
// border line (see the upper ModAttrs(Th.RowSelectedBorder)).
func rowBg(i int, p *Proxy) [4]float32 {
	if i%2 == 1 {
		return Th.RowBgB
	}
	return Th.RowBgA
}

// ProxyEditorPanel 选中代理的详情编辑表单（固定高度、内容可滚动）。
// ProxyEditorPanel: edit form for the selected proxy's details (fixed height, scrollable).
func ProxyEditorPanel() {
	// 用索引解析出当前选中的代理指针（索引无效或越界则视为未选）。
	// Resolve the selected proxy by index (invalid/out-of-range index means none selected).
	sel := appState.selected
	var p *Proxy
	if sel >= 0 && sel < len(appState.cfg.Proxies) {
		p = &appState.cfg.Proxies[sel]
	}
	Container(Attrs(Gap(8), BackgroundVec(Th.PanelBg), Pad(10), Corners(8), FixHeight(300), Expand), func() {
		// 标题行：左侧「代理详情」，右侧「删除代理」按钮（与代理列表的「新增」按钮对齐）
		// Title row: "Proxy Details" on the left, the "Delete Proxy" button on the right
		// (aligned with the proxy list's "Add" button).
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("proxy_editor_title"), FontWeight(WeightBold))
			Filler(1)
			if p != nil {
				if btn(T("delete_proxy")) {
					removeSelected()
				}
			}
		})
		if p == nil {
			Label(T("select_proxy_hint"))
			return
		}
		// 切换选中代理时同步端口字符串缓冲（用索引判断切换，避免指针比较）
		// When the selected proxy changes, sync the port string buffers (detect change by
		// index, not by pointer).
		if appState.edit.idx != sel {
			appState.edit.idx = sel
			appState.edit.localPort = portDisplay(p.LocalPort)
			appState.edit.remotePort = portDisplay(p.RemotePort)
		}
		// 把端口字符串写回整型字段（空白视为未设置，非破坏性）
		// Write the port strings back to the integer fields (blank = unset, non-destructive).
		p.LocalPort = parsePort(appState.edit.localPort)
		p.RemotePort = parsePort(appState.edit.remotePort)
		Container(Attrs(Viewport, Gap(8)), func() {
			ScrollOnInput()
			ScrollBars()
			field(T("f_name"), &p.Name)
			field(T("f_type"), &p.Type)
			field(T("f_local_ip"), &p.LocalIP)
			field(T("f_local_port"), &appState.edit.localPort)
			field(T("f_remote_port"), &appState.edit.remotePort)
			field(T("f_subdomain"), &p.Subdomain)
		})
	})
}

// LogPanel 运行日志区：只读逐行显示（不可编辑），自适应高度、可滚动、背景铺满。
// 点击某行选中整行、Shift+点击扩展选区；Ctrl+C（鼠标位于日志区内时）或「复制」按钮
// 把选中行（无选中则全部）写入系统剪贴板。
// LogPanel: runtime log area — read-only per-line display (not editable), auto-height,
// scrollable, with a full background. Click a line to select it, Shift+click to extend
// the selection; Ctrl+C (while hovering the log area) or the Copy button writes the
// selected lines (or all, if none selected) to the system clipboard.
func LogPanel() {
	// 合并程序自身日志与 frpc 进程日志（各自来源处已裁剪到最多 1000 行）。
	// 仅在日志版本号变化时才重建（按需重建），避免每帧拷贝 ≤2000 字符串造成分配抖动；
	// 版本号由 pushAppLog / frpc.appendLog 在追加日志时原子自增（可由后台 goroutine 触发）。
	// Merge the app's own log with the frpc process log (each capped at 1000 lines upstream).
	// Rebuild only when the log version changed (on demand) to avoid copying ≤2000 strings
	// every frame; the version is atomically bumped by pushAppLog / frpc.appendLog.
	if atomic.LoadUint64(&logGen) != appState.logGen {
		appState.logGen = atomic.LoadUint64(&logGen)
		lines := make([]string, 0, len(appState.appLog)+len(frpc.LogLines()))
		lines = append(lines, appState.appLog...)
		lines = append(lines, frpc.LogLines()...)
		appState.logLines = lines
	}
	lines := appState.logLines

	hovering := false
	Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(6), BackgroundVec(Th.PanelBg), Corners(8)), func() {
		// 标题行：左侧标题，右侧「复制」按钮（复制选中行，无选中则全部）。
		// Title row: heading on the left, Copy button on the right.
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("log_title"), FontWeight(WeightBold))
			Filler(1)
			if btn(T("log_copy")) {
				copyLogSelection()
			}
		})
		// 日志滚动区：逐行只读 Label；Viewport 撑满、背景铺满。
		// Log scroll area: per-line read-only Labels; Viewport fills and its background covers.
		//
		// 选中方式（三种并存）：
		//   · 单击某行：选中该行；
		//   · 按住鼠标在行上拖动：从按下行到当前悬停行的一段连续选区（拖选多行）；
		//   · Shift+单击：从已有起点扩展到单击行（兼容旧习惯）。
		// Selection methods (all coexist):
		//   · click a row to select it;
		//   · press and drag across rows for a contiguous multi-row selection;
		//   · Shift+click to extend from the existing anchor (legacy habit).
		Container(Attrs(Viewport, Grow(1)), func() {
			ScrollOnInput()
			ScrollBars()
			// 钉底逻辑（pin-to-bottom）：仅当滚动条已在最底部时才自动滚到底；
			// 用户主动上滑查看历史日志则取消钉底，滚回底部再恢复。
			// Pin-to-bottom: only auto-scroll when the bar is already at the bottom;
			// scrolling up to inspect history unpins, scrolling back to the bottom re-pins.
			st := GetScrollingState()
			atBottom := st.Offset[1] >= st.MaxOffset[1]-2
			if st.ActiveThisFrame && st.OffsetDelta[1] < -0.5 {
				appState.logStick = false // 用户上滑：取消钉底 / user scrolled up: unpin
			} else if !st.Needed || atBottom {
				appState.logStick = true // 未溢出或已回到底：恢复钉底 / not overflowing or back at bottom: re-pin
			}
			if appState.logStick && st.Needed {
				SetScrollOffset(Vec2{0, st.MaxOffset[1]}) // 钉到底 / pin to bottom
				if !atBottom {
					RequestNextFrame() // 内容增长尚未到底，继续追赶 / keep catching up while content grows
				}
			}
			if IsHovered() {
				hovering = true
			}
			// 鼠标松开即结束拖选（无论松开在何处）。
			// Release ends the drag no matter where the pointer is released.
			if GetFrameInput().Mouse == MouseRelease {
				appState.logDrag = false
			}
			for i := range lines {
				idx := i
				ContainerWithKey(idx, Attrs(Row, CrossMid, Expand, FixHeight(20), Gap(4), Pad2(0, 6)), func() {
					if inLogSel(idx) {
						ModAttrs(BackgroundVec(Th.HoverBg)) // 选中行：中性浅灰高亮 / selected line: neutral light-gray highlight
					}
					if IsClicked() {
						if GetInputState().Modifiers&ModShift != 0 {
							appState.logSelB = idx // Shift+单击：仅扩展终点 / Shift+click: extend focus only
						} else {
							appState.logSelA = idx
							appState.logSelB = idx
							appState.logDrag = true // 普通按下：开始拖选 / plain press: begin drag
						}
					} else if appState.logDrag && IsHovered() {
						// 拖选过程中：光标悬停到哪行，选区终点就跟到哪行。
						// During a drag: the focus follows whichever row the cursor hovers.
						appState.logSelB = idx
					}
					Label(lines[idx], TextColorVec(Th.TextSecondary))
				})
			}
		})
		// 仅在鼠标位于日志区内时响应 Ctrl+C，避免与输入框的复制冲突。
		// Only react to Ctrl+C while hovering the log area, so it won't hijack copy in input fields.
		if hovering && GetFrameInput().Key == KeyC && GetInputState().Modifiers&ModCtrl != 0 {
			copyLogSelection()
		}
	})
}

// inLogSel 判断第 i 行是否在当前选区内。
// inLogSel reports whether line i falls within the current selection.
func inLogSel(i int) bool {
	if appState.logSelA < 0 {
		return false
	}
	a, b := appState.logSelA, appState.logSelB
	if a > b {
		a, b = b, a
	}
	return i >= a && i <= b
}

// copyLogSelection 把选中行（无选中则全部）拼接后写入系统剪贴板。
// copyLogSelection copies the selected lines (or all lines if none selected) to the clipboard.
func copyLogSelection() {
	if len(appState.logLines) == 0 {
		return
	}
	a, b := appState.logSelA, appState.logSelB
	if a < 0 {
		a, b = 0, len(appState.logLines)-1 // 无选中：复制全部 / none selected: copy all
	}
	if a > b {
		a, b = b, a
	}
	var sb strings.Builder
	for i := a; i <= b; i++ {
		sb.WriteString(appState.logLines[i])
		sb.WriteByte('\n')
	}
	RequestTextCopy(sb.String())
	pushAppLog(T("log_copied"))
}
