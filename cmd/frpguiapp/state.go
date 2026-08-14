// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// state.go：跨帧应用状态、全局字体/语言、以及通用的小工具函数。
// state.go: cross-frame app state, global font/language, and small helpers.
package main

import (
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
// uiFamilies 返回当前选中的字体族；空字符串表示交回 Shirei 默认回退链。
// 字体选择是「热载入」的：修改 appFontFamily 后调用 RequestNextFrame 即可即时生效，
// 因为根容器与下拉浮层每帧重建时会重新读取本函数。
// uiFamilies returns the currently selected font family; an empty string falls back to
// Shirei's default chain. Font choice is hot-reloaded: after mutating appFontFamily, a
// RequestNextFrame re-applies it, since the root container and dropdown rebuild each frame.
//
// uiFamilies 返回界面首选字体族。Shirei 的默认回退链在 Windows 上不含简体中文字体，
// 中文会掉到日文字体 MS Gothic 导致部分汉字（如「详」）缺失。因此 Windows 下显式
// 指定「微软雅黑」（系统已注册、覆盖完整）；其他平台交回 Shirei 默认回退
// （macOS 有 Hiragino/Heiti、Linux 有 Noto，中文正常）。
// uiFamilies returns the preferred UI font families. Shirei's default fallback chain on
// Windows lacks a Simplified Chinese font, so CJK glyphs fall back to the Japanese MS Gothic
// font, which is missing some Han characters (e.g. "详"). On Windows we therefore pin
// "Microsoft YaHei" (registered, full coverage). Other platforms keep Shirei's default
// fallback (macOS Hiragino/Heiti, Linux Noto, both render CJK fine).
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
