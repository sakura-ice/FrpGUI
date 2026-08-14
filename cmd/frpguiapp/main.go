// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：FrpGUI 程序入口（配置管理 + 进程控制/日志 + 图形界面）。
// 其余源码按职责拆分到同包的 state.go / menu.go / panels.go / handlers.go / widgets.go，
// 以及已存在的 config.go / lang.go / process*.go。
// Package main: FrpGUI entry point (config management + process control/logging + GUI).
// The rest of the sources are split by responsibility into the same-package files
// state.go / menu.go / panels.go / handlers.go / widgets.go, plus the existing
// config.go / lang.go / process*.go.
package main

import (
	_ "embed"
	"path/filepath"

	app "go.hasen.dev/shirei/app"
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

func main() {
	// 初始化并读取用户偏好（语言 + 字体）：优先用持久化选择，否则按操作系统区域推断默认语言。
	// Init and read user prefs (language + font): prefer the persisted choice, else infer the
	// default language from the OS locale.
	initPrefs()
	p := loadPrefs()
	appLang = p.Lang
	if appLang == "" {
		appLang = detectOSLang()
	}
	langs := enumerateLangs()
	if m := matchLang(appLang, langs); m != "" {
		appLang = m
	} else if d := defaultLang(langs); d != "" {
		appLang = d
	} else {
		appLang = "zh-CN"
	}
	loadLang(appLang)

	// 默认全局字体：优先偏好，否则平台默认（Windows 钉雅黑，其它交回 Shirei 默认回退链）。
	// Default global font: prefer prefs, else the platform default (YaHei on Windows, else
	// Shirei's default fallback chain).
	appFontFamily = p.Font
	if appFontFamily == "" {
		appFontFamily = defaultFontFamily()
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
	// 默认居中到主显示器中心（调用须在 Run 之前；跨平台由 Shirei 后端处理）。
	// Open centered on the primary monitor by default (must be called before Run; the
	// Shirei backend handles per-platform placement).
	app.CenterWindow()
	// 启动系统托盘（Windows：当前为测试阶段，关闭按钮一律最小化到托盘，不退出；
	// 后续按 frpc 运行状态动态决定最小化/退出）。须在 Run 之前调用——主窗口句柄
	// 由托盘 goroutine 轮询取得后子类化。
	// Start the system tray (Windows: during the test phase the close button always
	// minimizes to tray and never quits; later this becomes run-state-dependent).
	// Call before Run; the tray goroutine polls for the main window handle then subclasses.
	initTray()
	app.Run(RootView)
}
