// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// panels.go：Shirei 即时模式的根视图与各功能面板（标签栏/控制区/服务端/代理/工具/日志）。
// panels.go: the Shirei immediate-mode root view and feature panels
// (tab bar / control / server / proxy / tools / log).
package main

import (
	"strings"
	"time"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// proxyTypes 覆盖 frp 全部常见代理类型（选项行就地选择用）。
// proxyTypes covers all common frp proxy types (used by the inline option row).
var proxyTypes = []string{"tcp", "udp", "http", "https", "stcp", "xtcp", "tcpmux", "sudp"}

// RootView 是 Shirei 即时模式的根视图，每帧重绘。
// RootView is the Shirei immediate-mode root view, redrawn every frame.
func RootView() {
	if !appState.selfCheck {
		runSelfCheck()
		appState.selfCheck = true
	}
	// 配置自动保存（防抖）：服务端/代理的编辑直接写入 appState.cfg，这里检测变化后原子
	// 落盘，取代原先「保存」按钮。静默执行，不刷屏。
	// Auto-save (debounced): server/proxy edits write straight into appState.cfg; this detects
	// changes and persists atomically, replacing the old "Save" button. Silent (no log spam).
	autoSaveConfig()
	// 处理待弹出的文件选择器（自绘 IMGUI 弹窗，无 cgo 依赖）。
	// Handle any pending file picker (a self-drawn IMGUI popup, no cgo dependency).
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

	// 按当前标签页计算表单可用宽度（代理页左侧有列表，其余页更宽）。
	// 表单占满页面宽度：仅扣除内容容器内边距（左右各 10px）与代理页左侧 300px 列表，
	// 不再设上限、不再居中留边、不再额外留边距。
	// The form fills the full page width: only the content container padding (10px each
	// side) and, on the proxy tab, the 300px left list are subtracted — no cap, no
	// centering, no extra side margin.
	w := GetHost().WindowSize[0]
	avail := w - 20
	if appState.activeTab == "proxy" {
		avail = w - 300 - 20
	}
	if avail < 360 {
		avail = 360
	}
	formWidth = avail

	// 根容器统一指定 UI 字体，确保中文在所有控件中完整显示。
	// Pin the UI font on the root container so CJK renders fully across all widgets.
	rootAttrs := []AttrsFn{Viewport, fillBg(Th.RootBg)}
	rootAttrs = append(rootAttrs, uiFontAttrs()...)

	Container(Attrs(rootAttrs...), func() {
		MenuBar()
		// 控制条（状态/启停/已加载预设/导入导出）放在标签页上方（用户要求）。
		// The control strip (status/start-stop/loaded profile/import-export) sits above
		// the tab strip (per user request).
		ControlPanel()
		// 控制条与标签页之间留白，避免两者视觉粘连。
		// A small gap between the control strip and the tab strip.
		Container(Attrs(FixHeight(6), fillBg(Th.RootBg)), func() {})
		TabBar()
		// 内容区：标签页主体占满页面、左对齐、不居中留边。
		// Content area: the tab body fills the page, left-aligned, no centering margin.
		Container(Attrs(Grow(1), Expand, Clip), func() {
			Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(10)), func() {
				switch appState.activeTab {
				case "server":
					ServerPanel()
				case "proxy":
					ProxyTab()
				case "tools":
					ToolsPanel()
				default:
					LogPanel()
				}
			})
		})
	})

	// 注册「关于」「字体」「文件选择」弹窗（若已打开）。
	// Register the About / font-picker / file-picker popups (if open).
	aboutPopup()
	fontPickerPopup()
	ioPickerPopup()
	confirmPopup()
}

// TabBar 顶部标签页：服务端 / 代理 / 工具 / 日志。
// TabBar is the top tab strip: Server / Proxy / Tools / Log.
func TabBar() {
	tabs := []struct {
		id  string
		key string
	}{
		{"server", "tab_server"},
		{"proxy", "tab_proxy"},
		{"tools", "tab_tools"},
		{"log", "tab_log"},
	}
	// 标签页底色用视口底色（RootBg），与下方内容区同一片背景，而非菜单栏底色；
	// 非激活标签用面板色（PanelBg）与内容卡片同色，激活标签用强调色——视觉上「标签页属于内容区」。
	// The tab strip uses the viewport background (RootBg), the same surface as the content
	// area below, NOT the menu bar color; inactive tabs use the panel surface (PanelBg) like
	// the content cards, the active tab uses the accent — so the tabs read as belonging to the
	// content region.
	Container(Attrs(Row, Expand, CrossMid, Gap(4), Pad2(6, 10), fillBg(Th.RootBg)), func() {
		for _, t := range tabs {
			id, key := t.id, t.key
			active := appState.activeTab == id
			Container(Attrs(Row, CrossMid, Pad2(6, 16), Corners(4), NoClip,
				fillBg(Th.PanelBg), BorderWidth(1), BorderColorVec(Th.PanelBorder)), func() {
				if active {
					ModAttrs(fillBg(Th.Accent), BorderColorVec(Th.Accent))
				} else if IsHovered() {
					ModAttrs(fillBg(Th.HoverBg))
				}
				st := ProcessButtonEvents(false)
				Label(T(key), TextColorVec(Th.ButtonText))
				if st.Clicked {
					appState.activeTab = id
					RequestNextFrame()
				}
			})
		}
	})
}

// ControlPanel 控制区：启动/停止 + 当前预设 + 导入/导出配置。
// ControlPanel: start/stop controls + current profile + import/export config.
func ControlPanel() {
	Container(Attrs(Gap(8), fillBg(Th.PanelBg), Pad(10), Corners(8), Expand), func() {
		// 第一行：运行状态与启停按钮。
		// Row 1: run status and start/stop button.
		Container(Attrs(Row, Expand, CrossMid, Gap(10)), func() {
			Container(Attrs(Row, CrossMid, Gap(0)), func() {
				Label(T("status_prefix"), TextColorVec(Th.TextPrimary))
				statusTxt := frpc.Status()
				statusCol := Th.StatusIdle
				switch {
				case frpc.IsRunning():
					statusCol = Th.StatusRunning
				case frpc.StatusCode() == "start_failed" || frpc.StatusCode() == "conn_failed":
					statusCol = Th.StatusError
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
		// 第二行：当前预设名 + 导入/导出。
		// Row 2: current profile name + import/export.
		Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
			Container(Attrs(Row, CrossMid, Gap(0)), func() {
				Label(T("status_loaded_title"), TextColorVec(Th.TextPrimary))
				Label(appState.cfgName, TextColorVec(Th.TextMuted))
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

// ServerPanel 服务端（common）配置表单：覆盖 frp 全部常见服务端参数。
// ServerPanel: the server (common) config form — covers all common frp server params.
func ServerPanel() {
	c := &appState.cfg
	// 把整数字段缓冲写回模型（空白=0，omitempty 会省略）。
	// Write integer buffers back to the model (blank=0, omitted by omitempty).
	c.Transport.PoolCount = parsePort(appState.serverBuf.poolCount)
	c.Transport.HeartbeatInterval = parsePort(appState.serverBuf.heartbeatInterval)
	c.Transport.HeartbeatTimeout = parsePort(appState.serverBuf.heartbeatTimeout)
	c.Transport.DialServerTimeout = parsePort(appState.serverBuf.dialServerTimeout)
	c.Transport.DialServerKeepAlive = parsePort(appState.serverBuf.dialServerKeepAlive)
	c.Admin.Port = parsePort(appState.serverBuf.adminPort)

	Container(Attrs(FixWidth(formWidth), Grow(1), Gap(8), fillBg(Th.PanelBg), Pad(10), Corners(8)), func() {
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("srv_title"), FontWeight(WeightBold))
		})
		Container(Attrs(Viewport, Grow(1), Gap(6)), func() {
			ScrollOnInput()
			ScrollBars()
			field(T("srv_addr"), &c.ServerAddr)
			c.ServerPort = parsePort(appState.serverPortBuf)
			field(T("srv_port"), &appState.serverPortBuf)
			optionRow(T("srv_auth_method"), []string{"token", "oidc"}, &c.Auth.Method)
			field(T("srv_token"), &c.Auth.Token)
			if c.Auth.Method == "oidc" {
				field(T("srv_oidc_id"), &c.Auth.OidcClientId)
				field(T("srv_oidc_secret"), &c.Auth.OidcClientSecret)
				field(T("srv_oidc_audience"), &c.Auth.OidcAudience)
				field(T("srv_oidc_endpoint"), &c.Auth.OidcTokenEndpoint)
				field(T("srv_oidc_scope"), &c.Auth.OidcScope)
			}
			field(T("srv_user"), &c.User)
			checkBox(T("srv_tls"), &c.TLS.Enable)
			if c.TLS.Enable {
				field(T("srv_tls_cert"), &c.TLS.CertFile)
				field(T("srv_tls_key"), &c.TLS.KeyFile)
				field(T("srv_tls_ca"), &c.TLS.TrustedCaFile)
				field(T("srv_tls_servername"), &c.TLS.ServerName)
			}
			optionRow(T("srv_transport_protocol"), []string{"tcp", "kcp", "websocket"}, &c.Transport.Protocol)
			field(T("srv_pool_count"), &appState.serverBuf.poolCount)
			field(T("srv_heartbeat_interval"), &appState.serverBuf.heartbeatInterval)
			field(T("srv_heartbeat_timeout"), &appState.serverBuf.heartbeatTimeout)
			field(T("srv_dial_timeout"), &appState.serverBuf.dialServerTimeout)
			field(T("srv_dial_keepalive"), &appState.serverBuf.dialServerKeepAlive)
			field(T("srv_connect_local_ip"), &c.Transport.ConnectServerLocalIP)
			field(T("srv_proxy_url"), &c.Transport.ProxyURL)
			checkBox(T("srv_login_fail_exit"), &c.LoginFailExit)
			field(T("srv_dns"), &c.DNSServer)
			field(T("srv_nat_hole"), &c.NatHoleStunServer)
			field(T("srv_admin_addr"), &c.Admin.Addr)
			field(T("srv_admin_port"), &appState.serverBuf.adminPort)
			field(T("srv_admin_user"), &c.Admin.User)
			field(T("srv_admin_pwd"), &c.Admin.Pwd)
			field(T("srv_start"), &c.Start)
		})
	})
}

// ProxyTab 代理页：左侧列表 + 右侧详情编辑（两栏），各自独立滚动。
// ProxyTab: the proxy page — a list on the left and the detail editor on the right, each
// scrolling independently.
func ProxyTab() {
	Container(Attrs(Row, Grow(1), Expand, Gap(10)), func() {
		ProxyListPanel()
		ProxyEditorPanel()
	})
}

// ProxyListPanel 代理列表（固定宽，可滚动，点击选中，按钮新增）。
// ProxyListPanel: proxy list (fixed width, scrollable; click to select, button to add).
func ProxyListPanel() {
	Container(Attrs(FixWidth(300), Grow(1), Expand, Gap(8), fillBg(Th.PanelBg), Pad(10), Corners(8)), func() {
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("proxy_list_title"), FontWeight(WeightBold))
			Filler(1)
			if btn(T("add")) {
				addProxy()
			}
		})
		Container(Attrs(Viewport, Grow(1)), func() {
			ScrollOnInput()
			ScrollBars()
			for i := range appState.cfg.Proxies {
				p := &appState.cfg.Proxies[i]
				ContainerWithKey(i, Attrs(Row, CrossMid, Expand, FixHeight(40), Gap(8)), func() {
					if IsClicked() {
						appState.selected = i
					}
					sel := appState.selected == i
					Container(Attrs(Row, CrossMid, Expand, Grow(1), Gap(8), Pad2(0, 8),
						fillBg(rowBg(i, p))), func() {
						// 选中态用真边框（单色描边）而非「外层填充+inset」模拟边框：
						// 后者在橙/粉等高饱和主题下 1px 边界会混叠成上下两色（双色观感）。
						// Selected state uses a real single-color border instead of the old
						// "outer fill + inset" fake border, which aliased into a two-tone edge
						// under saturated themes (orange/pink).
						if sel {
							ModAttrs(BorderWidth(2), BorderColorVec(Th.RowSelectedBorder))
						} else if IsHovered() {
							ModAttrs(fillBg(Th.RowHoverBg))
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

// rowBg 斑马纹：返回该行的 HSL 四元组（来自主题的 RowBgA/B）。
// rowBg: zebra striping — returns the row's HSL quadruplet from the theme's RowBgA/B.
func rowBg(i int, p *Proxy) [4]float32 {
	if i%2 == 1 {
		return Th.RowBgB
	}
	return Th.RowBgA
}

// ProxyEditorPanel 选中代理的详情编辑表单（包含 frp 全部类型相关字段）。
// ProxyEditorPanel: edit form for the selected proxy (covers all type-relevant frp fields).
func ProxyEditorPanel() {
	sel := appState.selected
	var p *Proxy
	if sel >= 0 && sel < len(appState.cfg.Proxies) {
		p = &appState.cfg.Proxies[sel]
	}
	Container(Attrs(FixWidth(formWidth), Grow(1), Expand, Gap(8), fillBg(Th.PanelBg), Pad(10), Corners(8)), func() {
		// 标题行与下方 field() 输入框右对齐：field() 的输入框宽度按
		// `formWidth - 20 - 110 - 8 - 8` 计算，行内无 Filler，故输入框右缘相对内容右缘
		// 天然留有 8px 余量；此处给标题行补 8px 右内边距，让右上角删除按钮与输入框右缘对齐，
		// 否则按钮会贴着面板右边、而输入框却留有间隔，视觉不一致。
		// Align the title row's right edge with the field() inputs below: a field() input's
		// width is formWidth - 20 - 110 - 8 - 8 and its Row has no Filler, so the input's
		// right edge naturally sits 8px inside the content's right edge. Add 8px right
		// padding here so the top-right Delete button lines up with the inputs instead of
		// hugging the panel edge while the inputs keep a gap.
		Container(Attrs(Row, CrossMid, Gap(8), Expand, Pad4(0, 8, 0, 0)), func() {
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
		// 切换选中代理时同步所有字符串缓冲。
		// Sync all string buffers when the selected proxy changes.
		if appState.edit.idx != sel {
			appState.edit.idx = sel
			appState.edit.localPort = portDisplay(p.LocalPort)
			appState.edit.remotePort = portDisplay(p.RemotePort)
			appState.edit.customDomainsBuf = joinList(p.CustomDomains)
			appState.edit.allowUsersBuf = joinList(p.AllowUsers)
			appState.edit.pluginParamsBuf = joinPluginParams(p.PluginParams)
			appState.edit.hcInterval = portDisplay(p.HealthCheck.Interval)
			appState.edit.hcTimeout = portDisplay(p.HealthCheck.Timeout)
			appState.edit.hcMaxFailed = portDisplay(p.HealthCheck.MaxFailed)
		}
		// 把缓冲写回模型。
		// Write buffers back to the model.
		p.LocalPort = parsePort(appState.edit.localPort)
		p.RemotePort = parsePort(appState.edit.remotePort)
		p.CustomDomains = splitList(appState.edit.customDomainsBuf)
		p.AllowUsers = splitList(appState.edit.allowUsersBuf)
		p.PluginParams = splitPluginParams(appState.edit.pluginParamsBuf)
		p.HealthCheck.Interval = parsePort(appState.edit.hcInterval)
		p.HealthCheck.Timeout = parsePort(appState.edit.hcTimeout)
		p.HealthCheck.MaxFailed = parsePort(appState.edit.hcMaxFailed)

		Container(Attrs(Viewport, Grow(1), Gap(6)), func() {
			ScrollOnInput()
			ScrollBars()
			field(T("f_name"), &p.Name)
			optionRow(T("f_type"), proxyTypes, &p.Type)
			// 通用字段 / common
			field(T("f_local_ip"), &p.LocalIP)
			field(T("f_local_port"), &appState.edit.localPort)
			field(T("f_remote_port"), &appState.edit.remotePort)
			// http/https/tcpmux
			if p.Type == "http" || p.Type == "https" || p.Type == "tcpmux" {
				field(T("f_custom_domains"), &appState.edit.customDomainsBuf)
				field(T("f_subdomain"), &p.Subdomain)
			}
			if p.Type == "http" {
				field(T("f_locations"), &p.Locations)
				field(T("f_http_user"), &p.HTTPUser)
				field(T("f_http_pwd"), &p.HTTPPwd)
				field(T("f_host_header_rewrite"), &p.HostHeaderRewrite)
			}
			// stcp/xtcp/sudp
			if p.Type == "stcp" || p.Type == "xtcp" || p.Type == "sudp" {
				optionRow(T("f_role"), []string{"server", "visitor"}, &p.Role)
				field(T("f_sk"), &p.SK)
				if p.Role == "visitor" {
					field(T("f_server_name"), &p.ServerName)
				}
				field(T("f_allow_users"), &appState.edit.allowUsersBuf)
			}
			if p.Type == "tcpmux" {
				field(T("f_multiplexing"), &p.Multiplexing)
			}
			// 通用开关 / common toggles
			checkBox(T("f_use_compression"), &p.UseCompression)
			checkBox(T("f_use_encryption"), &p.UseEncryption)
			checkBox(T("f_proxy_protocol"), &p.ProxyProtocol)
			field(T("f_bandwidth"), &p.BandWidthLimit)
			field(T("f_group"), &p.Group)
			field(T("f_group_key"), &p.GroupKey)
			// 插件 / plugin
			field(T("f_plugin"), &p.Plugin)
			if p.Plugin != "" {
				field(T("f_plugin_params"), &appState.edit.pluginParamsBuf)
			}
			// 存活检测 / healthCheck
			Label(T("f_healthcheck"), FontWeight(WeightBold))
			optionRow(T("f_hc_type"), []string{"tcp", "http"}, &p.HealthCheck.Type)
			field(T("f_hc_interval"), &appState.edit.hcInterval)
			field(T("f_hc_timeout"), &appState.edit.hcTimeout)
			field(T("f_hc_max_failed"), &appState.edit.hcMaxFailed)
			if p.HealthCheck.Type == "http" {
				field(T("f_hc_path"), &p.HealthCheck.Path)
				field(T("f_hc_url"), &p.HealthCheck.URL)
			}
		})
	})
}

// ToolsPanel 工具页：多配置预设 + 连通性/延迟测试 + 开机自启。
// ToolsPanel: the tools page — multi-profile management + connectivity/latency tests +
// autostart.
// profileActionRow 一行「标签 + 输入框 + 操作按钮」：用于工具页的「新建/重命名预设」。
// 输入框宽度从面板可用宽扣掉标签列、按钮估算宽与间距后钉死，避免在卡片内与按钮同排时
// 沿用 field 的全局 formWidth 计算（未计入卡片内边距与按钮），导致输入框过宽、按钮被挤出。
// profileActionRow lays out one "label + input + action button" row, used by the Tools
// page for new/rename profile. The input width is pinned from the available panel width
// minus the label column, an estimated button width and gaps, so it doesn't overflow
// (field's global formWidth math ignores the card padding and the button).
func profileActionRow(labelKey, btnKey string, buf *string, onClick func()) {
	// 一行「标签 + 输入框(fill) + 按钮」：输入框用 Grow(1) 吃掉剩余空间，
	// 按钮被顶到卡片最右边，消除按钮右侧大片留白。工具页卡片宽度确定、无拖拽侧栏，
	// 用 Grow(1) 不会触发 Shirei 的伸缩反馈环（与 field 的固定宽场景不同）。
	// One "label + input(fill) + button" row: the input uses Grow(1) to consume the
	// remaining space, pushing the button to the card's right edge (no whitespace after it).
	// The Tools card has a fixed width and no resizable sidebar, so Grow(1) is safe here.
	Container(Attrs(Row, CrossMid, Gap(6), MinHeight(30), Expand), func() {
		Container(Attrs(FixWidth(formLabelW), NoClip), func() {
			Label(T(labelKey))
		})
		inputBox(buf, 0, true)
		if btn(T(btnKey)) && strings.TrimSpace(*buf) != "" {
			onClick()
		}
	})
}

// autostartCache 缓存开机自启状态，避免工具页每帧读注册表/.desktop/plist（约 60 次/秒）。
// 仅在启停自启后失效，下次渲染重新读真实源；外部（如用户手动改注册表）的变更需点一次启停才刷新。
// autostartCache caches the autostart state so ToolsPanel doesn't read the registry/.desktop/
// plist every frame (~60×/s). It's invalidated only after an enable/disable toggle, so the next
// render re-reads the real source; an external change (e.g. the user edits the registry) refreshes
// on the next toggle.
var (
	autostartCache      bool
	autostartCacheValid bool
)

// isAutostartEnabledCached 返回缓存的自启状态，仅在失效或首次时读真实源。
// isAutostartEnabledCached returns the cached autostart state, reading the real source only when
// invalidated or on first call.
func isAutostartEnabledCached() bool {
	if !autostartCacheValid {
		autostartCache = isAutostartEnabled()
		autostartCacheValid = true
	}
	return autostartCache
}

// invalidateAutostartCache 在启停自启后使缓存失效。
// invalidateAutostartCache invalidates the autostart cache after a toggle.
func invalidateAutostartCache() { autostartCacheValid = false }

func ToolsPanel() {
	// 整页单一卡片（PanelBg），与「服务端」「代理」页同一风格；各组用加粗小标题区分，
	// 不再用内嵌子卡片（RowBgA 浅色块），避免与其它页面风格脱节。
	// 三大类（配置预设 / 网络测试 / 开机自启）各自包成一个单元：单元内标题与内容间距小、
	// 单元之间间距大（Viewport 的 Gap），层次更清晰，不再挤成一团。
	// A single page-wide card (PanelBg), matching the Server/Proxy pages; groups are separated
	// by bold sub-headers instead of nested sub-cards. The three top-level groups (profiles /
	// network tests / autostart) are each wrapped in a unit: tight gap inside a unit, large gap
	// between units (the Viewport's Gap), so the hierarchy reads clearly.
	Container(Attrs(FixWidth(formWidth), Grow(1), Gap(10), fillBg(Th.PanelBg), Pad(10), Corners(8)), func() {
		Container(Attrs(Viewport, Grow(1), Expand, Gap(24)), func() {
			ScrollOnInput()
			ScrollBars()

			// 多配置预设 / multi-config profiles
			Container(Attrs(Expand, Gap(8)), func() {
				// 标题行：左侧「配置预设」加粗，右侧顶住右边放「删除预设」按钮
				// （与「服务端」页标题+右侧按钮同一布局）。删除预设不在底部列表区，移到标题右侧。
				// Header row: bold "profiles" on the left; the "delete profile" button is pinned to
				// the right (same layout as other pages' title + right button). The delete button
				// moves from the bottom area up to the title's right.
				Container(Attrs(Row, Expand, CrossMid, Gap(8)), func() {
					Label(T("tool_profiles"), FontWeight(WeightBold))
					Filler(1)
					if btn(T("tool_profile_delete")) {
						DeleteProfile(activeProfile)
					}
				})
				Container(Attrs(Gap(6), Expand), func() {
					// 预设切换：每个预设一个按钮，当前预设用强调色高亮；横向排列、排满自动换行。
					// Profile switch: one button per profile; the current one is highlighted with the
					// accent; laid out horizontally and wrapped.
					Container(Attrs(Row, Expand, CrossMid, Gap(6), Wrap), func() {
						for _, name := range ListProfilesCached() {
							n := name
							cur := n == activeProfile
							Container(Attrs(Row, CrossMid, Pad2(4, 10), Corners(4), NoClip,
								fillBg(Th.ButtonBg), BorderWidth(1), BorderColorVec(Th.ButtonBg)), func() {
								if cur {
									ModAttrs(fillBg(Th.Accent), BorderColorVec(Th.Accent))
								} else if IsHovered() {
									ModAttrs(fillBg(Th.ButtonBgHover))
								}
								st := ProcessButtonEvents(false)
								Label(n, TextColorVec(Th.ButtonText))
								if st.Clicked && !cur {
									requestSwitchProfile(n)
								}
							})
						}
					})
					profileActionRow("tool_new_profile", "tool_profile_create", &appState.profileNewBuf, func() {
						NewProfile(strings.TrimSpace(appState.profileNewBuf))
						appState.profileNewBuf = ""
					})
					profileActionRow("tool_profile_rename", "tool_profile_rename_btn", &appState.profileRenameBuf, func() {
						RenameProfile(activeProfile, strings.TrimSpace(appState.profileRenameBuf))
						appState.profileRenameBuf = ""
					})
				})
			})

			// 网络测试 / network tests
			Container(Attrs(Expand, Gap(8)), func() {
				Label(T("tool_net"), FontWeight(WeightBold))
				Container(Attrs(Gap(8), Expand), func() {
					// 连通性测试：按钮单独一行，结果显示在按钮右侧。
					// Connectivity: button on its own row, result shown to its right.
					Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
						if btn(T("tool_connectivity_test")) && !appState.netTest.testingConn.Load() {
							triggerConnectivity()
						}
						if r := netConnResult(); r != "" {
							Label(r, TextColorVec(Th.TextSecondary))
						}
					})
					// 延迟测试：按钮单独一行，结果显示在按钮右侧。
					// Latency: button on its own row, result shown to its right.
					Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
						if btn(T("tool_latency_test")) && !appState.netTest.testingLatency.Load() {
							triggerLatency()
						}
						if r := netLatencyTxt(); r != "" {
							Label(r, TextColorVec(Th.TextSecondary))
						}
					})
				})
			})

			// 开机自启 / autostart
			Container(Attrs(Expand, Gap(8)), func() {
				Label(T("tool_autostart"), FontWeight(WeightBold))
				Container(Attrs(Gap(8), Expand), func() {
					enabled := isAutostartEnabledCached()
					Label(Tf("tool_autostart_status", boolText(enabled)), TextColorVec(Th.TextSecondary))
					Container(Attrs(Row, CrossMid, Gap(8)), func() {
						if btn(T("tool_autostart_on")) {
							if err := enableAutostart(); err != nil {
								pushAppLogErr(Tf("log_autostart_fail", err.Error()))
							} else {
								pushAppLog(T("log_autostart_on"))
								invalidateAutostartCache() // 启停后使自启状态缓存失效 / invalidate the cache after toggling
							}
						}
						if btn(T("tool_autostart_off")) {
							if err := disableAutostart(); err != nil {
								pushAppLogErr(Tf("log_autostart_fail", err.Error()))
							} else {
								pushAppLog(T("log_autostart_off"))
								invalidateAutostartCache() // 启停后使自启状态缓存失效 / invalidate the cache after toggling
							}
						}
					})
				})
			})

			// 诊断支持 / diagnostics
			Container(Attrs(Expand, Gap(8)), func() {
				Label(T("tool_diag"), FontWeight(WeightBold))
				Container(Attrs(Gap(8), Expand), func() {
					Label(Tf("tool_diag_hint"), TextColorVec(Th.TextSecondary))
					if btn(T("tool_export_diag")) {
						triggerExportDiagnostics()
					}
				})
			})

			// 安全 / security
			Container(Attrs(Expand, Gap(8)), func() {
				Label(T("tool_security"), FontWeight(WeightBold))
				Container(Attrs(Gap(8), Expand), func() {
					// frpc 完整性校验：按钮单独一行，结果（哈希或告警）显示在按钮右侧。
					// frpc integrity: button on its own row, result (hash or warning) to its right.
					Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
						if btn(T("tool_frpc_check")) {
							ig := CheckFRPCIntegrity()
							appState.frpcInteg = frpcIntegrityText(ig)
							if ig.HasPin && !ig.Matched {
								pushAppLog(Tf("log_frpc_integrity_warn", ig.Path))
							}
						}
						if appState.frpcInteg != "" {
							Label(appState.frpcInteg, TextColorVec(Th.TextSecondary))
						}
					})
					Label(T("tool_frpc_check_hint"), TextColorVec(Th.TextSecondary))
					// 清除凭据：按钮单独一行；破坏性操作经确认弹窗二次确认。
					// Clear credentials: buttons on one row; destructive ops go through a confirm dialog.
					Label(T("tool_clear_creds_hint"), TextColorVec(Th.TextSecondary))
					Container(Attrs(Row, CrossMid, Gap(8)), func() {
						if btn(T("tool_clear_creds")) {
							openConfirm(T("confirm_msg_clear_active"), func() {
								if _, err := ClearCredentialsProfile(activeProfile); err != nil {
									pushAppLogErr(Tf("log_clear_creds_fail", err.Error()))
								} else {
									pushAppLog(T("log_cleared_creds"))
								}
							})
						}
						if btn(T("tool_clear_creds_all")) {
							openConfirm(T("confirm_msg_clear_all"), func() {
								n, err := ClearCredentialsAll()
								if err != nil {
									pushAppLogErr(Tf("log_clear_creds_fail", err.Error()))
								} else {
									pushAppLog(Tf("log_cleared_creds_all", n))
								}
							})
						}
					})
				})
			})
		})
	})
}

// boolText 把布尔转成本地化的「开/关」文案。
// boolText renders a bool as the localized on/off text.
func boolText(b bool) string {
	if b {
		return T("on")
	}
	return T("off")
}

// LogPanel 运行日志区：只读逐行显示，可滚动、可选中复制。
// LogPanel: runtime log area — read-only per-line display, scrollable, selectable + copy.
// logPanelSnap / logPanelGen 缓存日志快照，仅在日志代次变化（有新日志追加）时重建，
// 避免每帧拷贝 1000 条字符串（约 8KB/帧分配）。
// logPanelSnap / logPanelGen cache the rendered log snapshot, rebuilding it only when the log
// generation changes (new lines appended), so we don't copy 1000 strings (~8KB) every frame.
var (
	logPanelSnap []string
	logPanelGen  uint64 = ^uint64(0) // 初值取最大值，强制首帧拷贝 / max so the first frame always copies
)

func LogPanel() {
	// 仅在日志代次变化时才重建快照，避免每帧拷贝整段日志缓冲（见 logGen 的代次计数）。
	// Rebuild the snapshot only when the log generation changed; otherwise reuse last frame's.
	g := logGen()
	if g != logPanelGen || logPanelSnap == nil {
		logPanelSnap = logLinesSnapshot()
		logPanelGen = g
	}
	// 统一日志缓冲按到达顺序追加，直接快照后渲染即可（无需按来源拼接或按时间重算）。
	// The unified buffer is already time-ordered by arrival; snapshot and render directly.
	lines := logPanelSnap

	hovering := false
	Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(6), fillBg(Th.PanelBg), Corners(8)), func() {
		Container(Attrs(Row, CrossMid, Gap(8), Expand), func() {
			Label(T("log_title"), FontWeight(WeightBold))
			Filler(1)
			// 复制成功后的瞬时提示，显示在「复制」按钮左侧：带 HH:MM:SS 前缀，
			// 3 秒到期由本渲染循环原地移除；3 秒内再次复制会覆盖刷新（前缀时间同步更新，
			// 用户能确认"这次"复制到了），不新开定时器/goroutine。
			// Transient "copied" hint left of the Copy button: HH:MM:SS prefix, auto-removed
			// on 3s expiry by this render loop; repeated copies overwrite it (time prefix
			// refreshes so the user confirms each copy). No timer/goroutine spawned.
			if copyHintVisible() {
				Label(appState.logCopyHint, TextColorVec(Th.TextSecondary))
				RequestNextFrame() // 维持刷新直到到期，确保到期帧能移除 / keep redrawing until expiry
			} else if appState.logCopyHint != "" {
				appState.logCopyHint = "" // 到期移除 / expired → remove
				RequestNextFrame()
			}
			if btn(T("log_copy")) {
				copyLogSelection()
			}
			if btn(T("log_clear")) {
				clearLog()
			}
		})
		Container(Attrs(Viewport, Grow(1)), func() {
			ScrollOnInput()
			ScrollBars()
			st := GetScrollingState()
			atBottom := st.Offset[1] >= st.MaxOffset[1]-2
			if st.ActiveThisFrame && st.OffsetDelta[1] < -0.5 {
				appState.logStick = false
			} else if !st.Needed || atBottom {
				appState.logStick = true
			}
			if appState.logStick && st.Needed {
				SetScrollOffset(Vec2{0, st.MaxOffset[1]})
				if !atBottom {
					RequestNextFrame()
				}
			}
			if IsHovered() {
				hovering = true
			}
			if GetFrameInput().Mouse == MouseRelease {
				appState.logDrag = false
			}
			for i := range lines {
				idx := i
				ContainerWithKey(idx, Attrs(Row, CrossMid, Expand, FixHeight(20), Gap(4), Pad2(0, 6)), func() {
					if inLogSel(idx) {
						ModAttrs(fillBg(Th.HoverBg))
					}
					if IsClicked() {
						if GetInputState().Modifiers&ModShift != 0 {
							appState.logSelB = idx
						} else {
							appState.logSelA = idx
							appState.logSelB = idx
							appState.logDrag = true
						}
					} else if appState.logDrag && IsHovered() {
						appState.logSelB = idx
					}
					Label(lines[idx], TextColorVec(Th.TextSecondary))
				})
			}
		})
		if hovering && GetFrameInput().Key == KeyC && GetInputState().Modifiers&ModCtrl != 0 {
			copyLogSelection()
		}
	})
}

// logLinesSnapshot 在锁保护下复制统一日志缓冲，供界面渲染与选中复制安全读取
// （后台 goroutine 可能正在追加）。
// logLinesSnapshot copies the unified log buffer under the lock for safe rendering/copy
// (a background goroutine may be appending concurrently).
func logLinesSnapshot() []string {
	logMu.Lock()
	defer logMu.Unlock()
	out := make([]string, len(appState.logLines))
	copy(out, appState.logLines)
	return out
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
	lines := logLinesSnapshot()
	if len(lines) == 0 {
		return
	}
	a, b := appState.logSelA, appState.logSelB
	if a < 0 {
		a, b = 0, len(lines)-1
	}
	if a > b {
		a, b = b, a
	}
	var sb strings.Builder
	for i := a; i <= b; i++ {
		sb.WriteString(lines[i])
		sb.WriteByte('\n')
	}
	RequestTextCopy(sb.String())
	// 不再写一条「已复制日志」到日志区（复制是只读动作，刷日志纯属多余）。
	// 改为在「复制」按钮左侧显示一条带 HH:MM:SS 前缀的瞬时提示，3 秒后由渲染循环移除；
	// 连续复制会覆盖刷新（前缀时间同步更新，用户能确认"这次"复制到了）。不新开定时器/goroutine，
	// 由 LogPanel 每帧检查 logCopyHintUntil 来决定保留/移除，避免额外并发复杂度。
	// Instead of a log line we show a transient HH:MM:SS-prefixed hint left of the Copy button,
	// removed after 3s by the render loop. Repeated copies overwrite (time prefix refreshes so
	// the user can confirm each copy). No timer/goroutine — LogPanel checks logCopyHintUntil
	// each frame to keep/remove it.
	setCopyHint()
	RequestNextFrame()
}

// setCopyHint 设置「复制成功」瞬时提示：带 HH:MM:SS 前缀 + 文案，并把到期时刻设为当前+3 秒。
// 仅写 appState 字段（appState.logCopyHint / logCopyHintUntil），不触碰 UI host 或剪贴板，
// 故可在单元测试中直接调用。连续复制会覆盖写入——前缀时间同步刷新、到期时刻顺延 3 秒，
// 既避免提示叠加，又让用户能确认"这次"复制确实生效了。
// setCopyHint sets the transient "copied" hint: HH:MM:SS prefix + message, expiry = now+3s.
// It only writes appState fields (no UI host / clipboard access) so it is unit-testable.
// Repeated copies overwrite it — the time prefix refreshes and the expiry slides 3s forward,
// so hints never stack and the user can confirm each copy took effect.
func setCopyHint() {
	now := time.Now()
	appState.logCopyHint = now.Format("15:04:05") + " " + T("log_copied_hint")
	appState.logCopyHintUntil = now.Add(3 * time.Second)
}

// copyHintVisible 由渲染循环每帧调用：仅当提示非空且未到期时才显示。
// 到期判断与置空解耦——渲染处看到 false 即把 logCopyHint 置空，从而在不引入定时器/goroutine
// 的前提下实现"3 秒后自动移除"。
// copyHintVisible is polled every frame by the render loop: shown only while non-empty and
// unexpired. The expiry check is decoupled from clearing — the renderer sets logCopyHint to ""
// when this returns false, achieving "auto-remove after 3s" without a timer/goroutine.
func copyHintVisible() bool {
	return appState.logCopyHint != "" && time.Now().Before(appState.logCopyHintUntil)
}

// clearLog 清空界面上的统一日志显示（GUI + frpc 混合缓冲）；磁盘文件日志不受影响，
// 始终保留供排障。加锁保护，与后台 goroutine 的追加互斥。
// clearLog clears the on-screen unified log (both GUI and frpc mixed); the on-disk file logs
// are untouched and kept for troubleshooting. Locked against concurrent appends.
func clearLog() {
	logMu.Lock()
	appState.logLines = nil
	logMu.Unlock()
	appState.logSelA = -1
	appState.logSelB = -1
	bumpLog()
	pushAppLog(T("log_cleared"))
}
