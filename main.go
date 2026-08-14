// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：FrpGUI 程序入口（配置管理 + 进程控制/日志 + 图形界面）
// Package main: FrpGUI entry point (config management + process control/logging + GUI)
package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/sqweek/dialog"

	app "go.hasen.dev/shirei/app"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// iconPNG 为窗口图标源（标题栏/任务栏/Alt-Tab 显示）。通过 go:embed 内联到
// 可执行文件，运行时无需依赖外部图标文件即可生效；Shirei 用 image 解码 PNG
// 生成 HICON。注意：.ico 无法被标准 image 解码，故窗口图标用 PNG，EXE 文件图标
// 另由 resource.syso（见 icon.rc）提供多尺寸 ICO。
// iconPNG is the window icon source (title bar / taskbar / Alt-Tab). Embedded
// via go:embed so it works at runtime without an external file; Shirei decodes
// the PNG into an HICON. (.ico can't be decoded by the std image package, so the
// window icon uses PNG; the EXE file icon uses a multi-size .ico via resource.syso.)
//go:embed icon/icon.png
var iconPNG []byte

// configPath 为运行时配置文件名（与程序同目录，已被 .gitignore 排除）。
// configPath is the runtime config file name (colocated with the exe, excluded by .gitignore).
const configPath = "frpc.toml"

// appState 保存跨帧的应用状态。
// appState holds application state that persists across frames.
var appState = struct {
	cfg           Config
	loaded        bool
	selected      *Proxy // 当前选中的代理规则（nil 表示未选） / Currently selected proxy rule (nil = none)
	cfgName       string // 当前已加载配置的文件名（控制区第二行「已加载：」后面的内容） / Currently loaded config file name (content after "已加载：" in control panel row 2)
	serverPortBuf string // 服务端端口的字符串缓冲（TextInput 只接受 *string） / String buffer for the server port (TextInput only accepts *string)
	edit          proxyEdit
	appLog        []string // 程序自身自检/事件日志（与 frpc 进程日志分离，始终显示在 GUI） / App's own self-check/event log, separate from frpc process logs
	logLines []string // 合并后的日志行（程序日志 + frpc 日志），供选中复制 / merged log lines (app + frpc) for selection + copy
	logSelA  int      // 选中行起点（行级选中）；-1 表示无选中 / selection anchor; -1 = none
	logSelB  int      // 选中行终点 / selection focus
	logDrag  bool     // 是否正在鼠标拖选日志行 / whether a log row drag-selection is in progress
	logStick bool     // 日志是否处于「钉住底部」模式（用户上滑查看历史时取消，滚回底部恢复） / whether the log is pinned to the bottom (unpinned when the user scrolls up, re-pinned at bottom)
	selfCheck     bool     // 启动自检是否已执行（仅首帧执行一次） / Whether the startup self-check has run (once, on the first frame)
}{}

// frpc 为后台 frpc 子进程管理器。
// frpc is the background frpc subprocess manager.
var frpc = newFrpcManager()

// uiFamilies 返回界面首选字体族。Shirei 的默认回退链在 Windows 上不含简体中文字体，
// 中文会掉到日文字体 MS Gothic 导致部分汉字（如「详」）缺失。因此 Windows 下显式
// 指定「微软雅黑」（系统已注册、覆盖完整）；其他平台交回 Shirei 默认回退
// （macOS 有 Hiragino/Heiti、Linux 有 Noto，中文正常）。
// uiFamilies returns the preferred UI font families. Shirei's default fallback chain on
// Windows lacks a Simplified Chinese font, so CJK glyphs fall back to the Japanese MS Gothic
// font, which is missing some Han characters (e.g. "详"). On Windows we therefore pin
// "Microsoft YaHei" (registered, full coverage). Other platforms keep Shirei's default
// fallback (macOS Hiragino/Heiti, Linux Noto, both render CJK fine).
// appFontFamily 当前选中的全局 UI 字体族名（"" = 使用 Shirei 默认回退链）。
// appFontFamily is the active global UI font family ("" = Shirei's default fallback chain).
var appFontFamily string

// uiFamilies 返回当前选中的字体族；空字符串表示交回 Shirei 默认回退链。
// 字体选择是「热载入」的：修改 appFontFamily 后调用 RequestNextFrame 即可即时生效，
// 因为根容器与下拉浮层每帧重建时会重新读取本函数。
// uiFamilies returns the currently selected font family; an empty string falls back to
// Shirei's default chain. Font choice is hot-reloaded: after mutating appFontFamily, a
// RequestNextFrame re-applies it, since the root container and dropdown rebuild each frame.
func uiFamilies() []string {
	if appFontFamily != "" {
		return []string{appFontFamily}
	}
	return nil
}

// setFont 热载入指定的全局 UI 字体（family 为空表示恢复 Shirei 默认回退链）。
// setFont hot-reloads the given global UI font (empty family restores Shirei's default chain).
func setFont(f string) {
	appFontFamily = f
	RequestNextFrame()
}

// uiFontAttrs 返回需要固定在容器上的字体属性（CJK 字体 + 全局字号 13）。
// 根容器与脱离根子树的浮动容器（如下拉菜单 Popup）都需各自 pin 一次，
// 因为 Popup 由 Shirei 在独立渲染遍（PopupsHost）执行，不会继承根容器的字体设置——
// 否则菜单项会退化到默认回退链，缺失部分简体汉字（如「简」「载」「导」）。
// uiFontAttrs returns the font attributes to pin on a container (CJK font + global size 13).
// Both the root container and floating containers detached from its subtree (e.g. the dropdown
// Popup) must pin it independently, since Popup runs in a separate render pass (PopupsHost) and
// does not inherit the root container's font setting.
func uiFontAttrs() []AttrsFn {
	if fams := uiFamilies(); fams != nil {
		return []AttrsFn{AmendTextStyle(Fonts(fams...), FontSize(13))}
	}
	return nil
}

// proxyEdit 选中代理的编辑缓冲：把整型端口桥接为 TextInput 所需的字符串。
// proxyEdit is the edit buffer for the selected proxy: bridges integer ports to the
// string that TextInput requires.
type proxyEdit struct {
	ptr        *Proxy // 当前桥接的代理指针，用于检测切换 / Pointer to the proxied proxy, used to detect selection change
	localPort  string
	remotePort string
}

// ioResult 是一次导入/导出文件选择的结果，由后台 goroutine 经 ioCh 回传主线程处理，
// 避免在非 GUI 线程直接修改界面状态。
// ioResult carries one import/export file-selection result; a background goroutine sends it
// back to the GUI main thread via ioCh to avoid mutating UI state off the GUI thread.
type ioResult struct {
	kind string // "import" 或 "export" / "import" or "export"
	path string
	err  error
}

// ioCh 用于把文件选择结果安全地交还 GUI 主线程。
// ioCh safely hands file-selection results back to the GUI main thread.
var ioCh = make(chan ioResult, 1)

// appLang 记录当前界面语言（"zh-CN" / "en"），供语言菜单切换与热重载使用。
// appLang records the active UI language ("zh-CN" / "en") for the language menu's
// switching and hot-reload.
var appLang = "zh-CN"

// setLang 切换并热重载界面语言包（无需重启程序）。
// setLang switches to and hot-reloads the given UI language without restarting the app.
func setLang(l string) {
	appLang = l
	loadLang(appLang)
	RequestNextFrame()
}

// reloadLang 重新载入当前语言包，用于手动热重载（编辑 lang 文件后即时生效）。
// reloadLang re-reads the current language pack for a manual hot-reload (e.g. after
// editing a lang file on disk).
func reloadLang() {
	loadLang(appLang)
	RequestNextFrame()
}

func main() {
	// 载入界面语言包：默认 zh-CN，可用环境变量 FRPGUI_LANG 切换（如 en）。
	// Load the UI language pack: default zh-CN, overridable via FRPGUI_LANG (e.g. "en").
	appLang = os.Getenv("FRPGUI_LANG")
	if appLang == "" {
		appLang = "zh-CN"
	}
	loadLang(appLang)

	// 默认全局字体：Windows 下 pin 微软雅黑（覆盖完整），其它平台交回 Shirei 默认回退。
	// Default global font: pin Microsoft YaHei on Windows (full CJK coverage); other
	// platforms keep Shirei's default fallback.
	if runtime.GOOS == "windows" {
		appFontFamily = "Microsoft YaHei"
	}

	cfg, loaded, err := LoadConfig(configPath)
	appState.cfg = cfg
	appState.loaded = loaded
	appState.serverPortBuf = portDisplay(cfg.ServerPort)
	if loaded {
		appState.cfgName = filepath.Base(configPath)
	} else {
		appState.cfgName = T("status_default_cfg")
	}
	if err != nil {
		pushAppLog(Tf("log_cfg_err", err.Error()))
	}

	// 设置窗口图标（标题栏/任务栏/Alt-Tab）。必须在 Run 之前调用。
	// Set the window icon. Must be called before Run.
	app.SetupIconBytes(iconPNG)

	app.SetupWindow(T("app_title"), 1200, 900)
	app.Run(RootView)
}

// portDisplay 把整型端口转为输入框用的字符串，0 显示为空白（未设置）。
// portDisplay converts an integer port to the string used by the input box; 0 shows as
// empty (unset).
func portDisplay(p int) string {
	if p == 0 {
		return ""
	}
	return strconv.Itoa(p)
}

// parsePort 解析端口输入字符串，空白或非法均视为 0（未设置）。
// parsePort parses the port input string; blank or invalid input is treated as 0 (unset).
func parsePort(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if v, e := strconv.Atoi(s); e == nil {
		return v
	}
	return 0
}

// pushAppLog 追加一条程序自身日志（自检/关键事件），仅在 GUI 主线程调用，无需加锁。
// pushAppLog appends one app-owned log line (self-check/key events); call only on the GUI
// main thread, so no locking is needed.
func pushAppLog(line string) {
	appState.appLog = append(appState.appLog, line)
	// 程序自身日志同样上限 1000 行，与 frpc 日志一致，避免无限增长。
	// Cap the app's own log at 1000 lines, matching the frpc log, to bound growth.
	if len(appState.appLog) > 1000 {
		appState.appLog = appState.appLog[len(appState.appLog)-1000:]
	}
}

// runSelfCheck 程序启动自检：确认 frpc 是否可用、配置是否就绪，结果写入日志区。
// runSelfCheck runs startup self-checks: confirms frpc availability and config readiness,
// writing the results to the log panel.
func runSelfCheck() {
	pushAppLog(T("log_startup"))
	if path, err := findFrpc(); err != nil {
		pushAppLog(Tf("log_frpc_missing_warn", err.Error()))
	} else {
		pushAppLog(Tf("log_frpc_found", path))
	}
	if appState.loaded {
		pushAppLog(Tf("log_cfg_loaded", configPath))
	} else {
		pushAppLog(Tf("log_cfg_default", configPath))
	}
}

// RootView 是 Shirei 即时模式的根视图，每帧重绘。
// RootView is the Shirei immediate-mode root view, redrawn every frame.
func RootView() {
	if !appState.selfCheck {
		runSelfCheck()
		appState.selfCheck = true
	}
	// 处理文件选择结果（若有），统一在主线程应用，避免跨线程改状态。
	// Apply any pending file-selection result on the main thread to avoid cross-thread state changes.
	select {
	case r := <-ioCh:
		handleIO(r)
	default:
	}

	// 根容器统一指定 UI 字体，确保中文在所有控件（标签/按钮/输入框）中完整显示。
	// Pin the UI font on the root container so CJK renders fully across all widgets
	// (labels/buttons/inputs).
	rootAttrs := []AttrsFn{Viewport, Background(220, 10, 97, 1)}
	// 根容器统一指定 UI 字体，确保中文在所有控件（标签/按钮/输入框）中完整显示。
	// Pin the UI font on the root container so CJK renders fully across all widgets
	// (labels/buttons/inputs).
	rootAttrs = append(rootAttrs, uiFontAttrs()...)

	Container(Attrs(rootAttrs...), func() {
		MenuBar()
		// 主体左右分栏：左=固定宽度控制区（代理列表动态占高、代理详情钉底），右=自适应高度运行日志
		// Main body splits left/right: left = fixed-width control area (proxy list grows,
		// proxy editor pinned to bottom); right = auto-height run log.
		Container(Attrs(Row, Grow(1), Expand, Clip), func() {
			// 左栏：固定宽度，竖向排布；代理列表用 Grow 动态占满剩余高度（过长内部滚动），
			// 代理详情固定高度钉在底部。左栏整体高度不足时自然由上方窗口裁切（常见尺寸下不会触发）。
			// Left column: fixed width, stacked vertically; the proxy list uses Grow to fill the
			// remaining height dynamically (scrolls internally when long), and the proxy editor is
			// fixed-height and pinned to the bottom.
			Container(Attrs(FixWidth(350), Expand, Clip, Pad(10), Gap(10)), func() {
				ControlPanel()
				ServerPanel()
				ProxyListPanel()   // Grow(1)：动态高度 / dynamic height
				ProxyEditorPanel() // FixHeight：固定在底部 / pinned to the bottom
			})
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
}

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

// ControlPanel 控制区：启动/停止 + 配置状态 + 导入/导出配置。
// ControlPanel: start/stop controls + config status + import/export config.
func ControlPanel() {
	Container(Attrs(Gap(8), Background(0, 0, 100, 1), Pad(10), Corners(8), Expand), func() {
		// 第一行：运行状态（标题黑 + 内容原色，运行中变绿）靠左，启停按钮靠右。
		// Row 1: run status (black title + current-color content, green when running) on the left,
		// start/stop button on the right.
		Container(Attrs(Row, Expand, CrossMid, Gap(10)), func() {
			// 标题「状态：」与内容各为一个控件，黑 + 原色；运行中时内容转绿。
			// Title "状态：" and content are separate controls (black + current color);
			// content turns green while frpc is running.
			Container(Attrs(Row, CrossMid, Gap(0)), func() {
				Label(T("status_prefix"), TextColor(0, 0, 0, 1))
				statusTxt := frpc.Status()
				statusCol := [4]float32{0, 0, 35, 1} // 原色（深灰，HSL）
				switch {
				case frpc.IsRunning():
					statusCol = [4]float32{135, 60, 40, 1} // 运行中的绿色
				case frpc.StatusCode() == "start-failed" || frpc.StatusCode() == "conn-failed":
					statusCol = [4]float32{0, 70, 45, 1} // 错误态红色（启动失败 / 连接失败）
				}
				Label(statusTxt, TextColor(statusCol[0], statusCol[1], statusCol[2], statusCol[3]))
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
				Label(T("status_loaded_title"), TextColor(0, 0, 0, 1)) // 黑色标题「已加载：」
				Label(appState.cfgName, TextColor(0, 0, 35, 1))        // 原色内容（文件名）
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

// triggerImport 在后台弹出导入配置文件选择器，结果经 ioCh 回传主线程。
// triggerImport opens the import config file picker on a background goroutine; the result
// is sent back to the main thread via ioCh.
func triggerImport() {
	go func() {
		path, err := dialog.File().
			Title(T("dlg_import_title")).
			Filter("TOML 配置文件", "toml").
			Load()
		ioCh <- ioResult{kind: "import", path: path, err: err}
	}()
}

// triggerExport 在后台弹出导出配置文件选择器，结果经 ioCh 回传主线程。
// triggerExport opens the export config file picker on a background goroutine; the result
// is sent back to the main thread via ioCh.
func triggerExport() {
	go func() {
		path, err := dialog.File().
			Title(T("dlg_export_title")).
			Filter("TOML 配置文件", "toml").
			Save()
		ioCh <- ioResult{kind: "export", path: path, err: err}
	}()
}

// handleIO 在主线程应用一次文件选择结果（导入或导出）。
// handleIO applies one file-selection result (import or export) on the main thread.
func handleIO(r ioResult) {
	if r.err != nil {
		if r.err == dialog.ErrCancelled {
			return
		}
		pushAppLog(Tf("log_op_failed", r.err.Error()))
		return
	}
	switch r.kind {
	case "import":
		cfg, _, err := LoadConfig(r.path)
		if err != nil {
			pushAppLog(Tf("status_import_failed", err.Error()))
			return
		}
		appState.cfg = cfg
		appState.serverPortBuf = portDisplay(cfg.ServerPort)
		appState.selected = nil
		appState.edit.ptr = nil
		appState.loaded = true
		appState.cfgName = filepath.Base(r.path)
		pushAppLog(Tf("log_imported", r.path))
	case "export":
		p := r.path
		if !strings.HasSuffix(strings.ToLower(p), ".toml") {
			p += ".toml"
		}
		if err := SaveConfig(p, appState.cfg); err != nil {
			pushAppLog(Tf("status_export_failed", err.Error()))
			return
		}
		appState.cfgName = filepath.Base(p)
		pushAppLog(Tf("log_exported", p))
	}
}

// startFrpc 保存最新配置后再启动 frpc 子进程。
// startFrpc saves the latest config before launching the frpc subprocess.
func startFrpc() {
	saveNow()
	pushAppLog(T("log_starting"))
	if err := frpc.Start(configPath); err != nil {
		pushAppLog(Tf("log_start_failed", err.Error()))
	}
}

// ServerPanel 服务器配置表单。
// ServerPanel: server configuration form.
func ServerPanel() {
	c := &appState.cfg
	Container(Attrs(Gap(8), Background(0, 0, 100, 1), Pad(10), Corners(8), Expand), func() {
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
	Container(Attrs(Gap(8), Background(0, 0, 100, 1), Pad(10), Corners(8), Grow(1), Expand), func() {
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
				if appState.selected == p {
					inset = 1
				}
				ContainerWithKey(p, Attrs(Row, CrossMid, Expand, FixHeight(40), Gap(8),
					Pad2(inset, inset)), func() { // 选中时外层内缩 1px，露出细描边 / selected: outer inset 1px reveals thin border
					if IsClicked() {
						appState.selected = p
					}
					if appState.selected == p {
						ModAttrs(Background(0, 0, 30, 1)) // 选中：外层显示描边色 / selected: outer shows border color
					}
					Container(Attrs(Row, CrossMid, Expand, Grow(1), Gap(8), Pad2(0, 8),
						Background(220, 8, rowBg(i, p), 1)), func() { // 内层保留斑马背景 + 左右 8px 内边距；Expand 纵向撑满、Grow 横向铺满
						if IsHovered() {
							ModAttrs(Background(220, 8, 86, 1)) // 统一悬浮色：固定比奇偶斑马底色都深 / unified hover color, darker than both zebra bases
						}
						Label(p.Name)
						Filler(1)
						Label(p.Type, TextColor(0, 0, 45, 1))
					})
				})
			}
		})
	})
}

// rowBg 斑马纹：偶数行浅(L=97)、奇数行略深(L=91)，两行都明显区别于面板底色(L=100)，
// 浅色行也带一层很淡的背景、比奇数行更浅。背景不因选中而改变，选中态改用向内边框线标识。
// rowBg: zebra striping — even rows light (L=97), odd rows slightly darker (L=91);
// both are clearly distinct from the panel base (L=100), and the light row still
// carries a faint tint (lighter than the odd row). Background does not change on
// selection; the selected state is instead marked with an inward border line.
func rowBg(i int, p *Proxy) float32 {
	if i%2 == 1 {
		return 91
	}
	return 97
}

// ProxyEditorPanel 选中代理的详情编辑表单（固定高度、内容可滚动）。
// ProxyEditorPanel: edit form for the selected proxy's details (fixed height, scrollable).
func ProxyEditorPanel() {
	p := appState.selected
	Container(Attrs(Gap(8), Background(0, 0, 100, 1), Pad(10), Corners(8), FixHeight(300), Expand), func() {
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
		// 切换选中代理时同步端口字符串缓冲
		// When the selected proxy changes, sync the port string buffers.
		if appState.edit.ptr != p {
			appState.edit.ptr = p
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

// addProxy 追加一条默认代理并立即选中。
// addProxy appends a default proxy and selects it immediately.
func addProxy() {
	appState.cfg.Proxies = append(appState.cfg.Proxies, Proxy{
		Name:    "new_proxy",
		Type:    "tcp",
		LocalIP: "127.0.0.1",
	})
	appState.selected = &appState.cfg.Proxies[len(appState.cfg.Proxies)-1]
}

// removeSelected 删除当前选中的代理规则。
// removeSelected deletes the currently selected proxy rule.
func removeSelected() {
	if appState.selected == nil {
		return
	}
	for i := range appState.cfg.Proxies {
		if &appState.cfg.Proxies[i] == appState.selected {
			appState.cfg.Proxies = append(appState.cfg.Proxies[:i], appState.cfg.Proxies[i+1:]...)
			appState.selected = nil
			appState.edit.ptr = nil
			return
		}
	}
}

// saveNow 保存配置到 frpc.toml 并更新状态栏。
// saveNow saves the config to frpc.toml and updates the status hint.
func saveNow() {
	if err := SaveConfig(configPath, appState.cfg); err != nil {
		pushAppLog(Tf("status_save_failed", err.Error()))
		return
	}
	pushAppLog(T("log_saved"))
	appState.loaded = true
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
	// Merge the app's own log with the frpc process log (each capped at 1000 lines upstream).
	lines := make([]string, 0, len(appState.appLog)+len(frpc.LogLines()))
	lines = append(lines, appState.appLog...)
	lines = append(lines, frpc.LogLines()...)
	appState.logLines = lines

	hovering := false
	Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(6), Background(0, 0, 100, 1), Corners(8)), func() {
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
						ModAttrs(Background(0, 0, 88, 1)) // 选中行：中性浅灰高亮 / selected line: neutral light-gray highlight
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
					Label(lines[idx], TextColor(0, 0, 25, 1))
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
