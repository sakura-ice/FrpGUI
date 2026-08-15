// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// state.go：跨帧应用状态、全局字体/语言、以及通用的小工具函数。
// state.go: cross-frame app state, global font/language, and small helpers.
package main

import (
	"runtime"
	"sort"
	"strconv"
	"strings"

	. "go.hasen.dev/shirei"
)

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

// appFontFamily 当前选中的全局 UI 字体族名（"" = 使用 Shirei 默认回退链）。
// appFontFamily is the active global UI font family ("" = Shirei's default fallback chain).
//
// 字体选择是「热载入」的：修改 appFontFamily 后调用 RequestNextFrame 即可即时生效，
// 因为根容器与下拉浮层每帧重建时会重新读取 uiFamilies()。
// Font choice is "hot-reloaded": after mutating appFontFamily, a RequestNextFrame re-applies
// it, since the root container and dropdown rebuild each frame and re-read uiFamilies().
//
// 默认值的取舍见 defaultFontFamily()：仅在 Windows 上钉「微软雅黑」（Shirei 默认回退链
// 在 Windows 不含简体中文，会掉到日文字体缺字）；其它平台交回 Shirei 默认回退链
// （macOS 有 Hiragino/Heiti、Linux 有 Noto，中文正常）。不再按 GOOS 写死一长串字体列表——
// 全部可用字体由 availableFontFamilies() 经 Shirei 的系统字体扫描动态枚举。
// The default is chosen by defaultFontFamily(): only on Windows do we pin "Microsoft YaHei"
// (Shirei's default chain lacks Simplified Chinese on Windows and drops glyphs via a JP font);
// other platforms keep Shirei's default chain (macOS Hiragino/Heiti, Linux Noto, both fine).
// We no longer hardcode a per-GOOS font list — every available family is enumerated at runtime
// by availableFontFamilies() via Shirei's system-font scan.
var appFontFamily string

// uiFamilies 返回当前选中的字体族；空字符串表示交回 Shirei 默认回退链。
// uiFamilies returns the currently selected font family; an empty string falls back to
// Shirei's default chain.
func uiFamilies() []string {
	if appFontFamily != "" {
		return []string{appFontFamily}
	}
	return nil
}

// setFont 热载入指定的全局 UI 字体（family 为空表示恢复 Shirei 默认回退链），并持久化选择。
// setFont hot-reloads the given global UI font (empty family restores Shirei's default chain)
// and persists the choice.
func setFont(f string) {
	appFontFamily = f
	persistPrefs()
	RequestNextFrame()
}

// availableFontFamilies 枚举系统已注册的全部字体族（去重、按字母排序），供字体选择弹窗使用。
// 数据来自 Shirei 的后台系统字体扫描（AllFontFaces），跨平台且完整——无需我们自己按
// GOOS 写目录扫描，也不该写死某几个字体。
// availableFontFamilies enumerates every registered font family (deduplicated, alphabetically
// sorted) for the font picker. Data comes from Shirei's background system-font scan
// (AllFontFaces): cross-platform and complete, so we don't hand-roll a GOOS-specific walker
// or hardcode a few families.
func availableFontFamilies() []string {
	faces := AllFontFaces()
	seen := map[string]bool{}
	var out []string
	for _, f := range faces {
		if f.Family == "" || seen[strings.ToLower(f.Family)] {
			continue
		}
		seen[strings.ToLower(f.Family)] = true
		out = append(out, f.Family)
	}
	sort.Strings(out)
	return out
}

// defaultFontFamily 返回平台恰当的默认字体族。仅在 Windows 上钉「微软雅黑」
// （Shirei 默认回退链在 Windows 不含简体中文，会掉到日文字体导致缺字）；其它平台返回 ""
// 交回 Shirei 默认回退链（本就覆盖 CJK）。这里只针对 Windows 做一次平台判断——
// 这是「默认缺字补救」，而非之前那个写死一长串字体菜单的错误做法。
// defaultFontFamily returns the platform-appropriate default family. Only on Windows do we pin
// "Microsoft YaHei" (Shirei's default chain lacks Simplified Chinese there and drops glyphs via
// a JP font); other platforms return "" to keep Shirei's chain (which already covers CJK). This
// is the targeted Windows glyph-missing workaround, not the old mistake of a hardcoded list.
func defaultFontFamily() string {
	if runtime.GOOS == "windows" {
		return "Microsoft YaHei"
	}
	return ""
}

// uiFontAttrs 返回需要固定在容器上的字体属性（CJK 字体 + 全局字号 13）。
// 根容器与脱离根子树的浮动容器（如下拉菜单 Popup）都需各自 pin 一次，
// 因为 Popup 由 Shirei 在独立渲染遍（PopupsHost）执行，不会继承根容器的字体设置——
// 否则菜单项会退化到默认回退链，缺失部分简体汉字（如「简」「载」「导」）。
// uiFontAttrs returns the font attributes to pin on a container (CJK font + global size 13 +
// the theme's default text color). Pinning the text color here makes every Label that does not
// set its own color inherit Th.TextPrimary (black in light mode, white in dark mode), so the
// whole UI — including popups, which run in a separate render pass (PopupsHost) and do not
// inherit the root container — flips its text color with the mode. Both the root container and
// floating containers detached from its subtree must pin it independently.
func uiFontAttrs() []AttrsFn {
	mods := []TextStyleFn{TextColorVec(Th.TextPrimary), FontSize(13)}
	if fams := uiFamilies(); fams != nil {
		mods = append(mods, Fonts(fams...))
	}
	return []AttrsFn{AmendTextStyle(mods...)}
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

// appTheme 记录当前主题 id，决定配色的色相/饱和度。
// 硬编码保底内置仅 minimal（浅色默认）与 dark（深色）两个，永远存在；
// 其余彩色主题均为 theme/<id>.toml 文件扩展（丢一份即多一套，放文件即生效）。
// appTheme records the active theme id, setting the palette's hue/sat. Only "minimal" (light
// default) and "dark" are hard-coded fallbacks that always exist; the colored themes are
// theme/<id>.toml file extensions (drop a file to add one, no code change).
var appTheme = "minimal"

// Th 是当前生效主题的语义配色变量；applyTheme 每次切换主题都会重写它。
// 面板通过 Th.Xxx 引用颜色，因此 setTheme 在下一帧自动生效（热重载），无需重启。
// Th is the active theme's semantic palette; applyTheme rewrites it on every switch.
// Panels reference colors via Th.Xxx, so setTheme takes effect next frame (hot reload).
var Th = buildLight(defaultThemeDefs()["minimal"])

// setLang 切换并热重载界面语言包（无需重启程序），并持久化选择。
// setLang switches to and hot-reloads the given UI language without restarting the app, and
// persists the choice.
func setLang(l string) {
	appLang = l
	loadLang(appLang)
	persistPrefs()
	RequestNextFrame()
}

// reloadLang 重新载入当前语言包，用于手动热重载（编辑 lang 文件后即时生效）。
// reloadLang re-reads the current language pack for a manual hot-reload (e.g. after
// editing a lang file on disk).
func reloadLang() {
	loadLang(appLang)
	RequestNextFrame()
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
// 同时以 INFO 级别写入文件日志（非阻塞）。
// pushAppLog appends one app-owned log line (self-check/key events); call only on the GUI
// main thread, so no locking is needed. It also writes the line to the file log at INFO level
// (non-blocking).
func pushAppLog(line string) {
	appState.appLog = append(appState.appLog, line)
	// 程序自身日志同样上限 1000 行，与 frpc 日志一致，避免无限增长。
	// Cap the app's own log at 1000 lines, matching the frpc log, to bound growth.
	if len(appState.appLog) > 1000 {
		appState.appLog = appState.appLog[len(appState.appLog)-1000:]
	}
	logAppInfo(line)
}

// pushAppLogWarn 追加一条告警级日志（GUI + 文件 WARN 级）。
// pushAppLogWarn appends a warning (GUI + file at WARN level).
func pushAppLogWarn(line string) {
	pushAppLog(line)
	logAppWarn(line)
}

// pushAppLogErr 追加一条错误级日志（GUI + 文件 ERROR 级）。
// pushAppLogErr appends an error (GUI + file at ERROR level).
func pushAppLogErr(line string) {
	pushAppLog(line)
	logAppError(line)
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
