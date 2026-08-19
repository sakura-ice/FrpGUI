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
	"fmt"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	. "go.hasen.dev/shirei"
	app "go.hasen.dev/shirei/app"
)

// framePanic 标记上一帧是否发生过 panic：发生后后续帧只渲染错误提示，避免反复崩溃刷屏。
// framePanic marks whether the previous frame panicked; later frames then render only an error
// notice instead of re-entering the full UI, preventing a panic spam loop.
var framePanic atomic.Bool

// iconPNG 为窗口图标源（标题栏/任务栏/Alt-Tab 显示）。通过 go:embed 内联到
// 可执行文件，运行时无需依赖外部图标文件即可生效；Shirei 用 image 解码 PNG
// 生成 HICON。注意：.ico 无法被标准 image 解码，故窗口图标用 PNG，EXE 文件图标
// 另由 resource.syso（见 icon_windows.rc）提供多尺寸 ICO。
// iconPNG is the window icon source (title bar / taskbar / Alt-Tab). Embedded
// via go:embed so it works at runtime without an external file; Shirei decodes
// the PNG into an HICON. (.ico can't be decoded by the std image package, so the
// window icon uses PNG; the EXE file icon uses a multi-size .ico via resource.syso.)
//
//go:embed icon/icon.png
var iconPNG []byte

func main() {
	// 顶层兜底：捕获 main 启动期（app.Run 之前或退出路径）的未处理 panic，落盘堆栈后退出，
	// 避免崩溃即丢失现场（帧回调里的 panic 由下方的帧循环 recover 单独处理，不会到这里）。
	// Top-level catch: capture any unhandled panic during main's startup (before app.Run or on
	// the exit path), persist the stack, then exit — a crash never loses the context. A panic
	// inside a frame callback is handled by the frame-loop recover below and won't reach here.
	defer func() {
		if r := recover(); r != nil {
			writeCrashLog("main", r)
			// 兜底清理：即使 panic 发生在下方退出清理 defer 注册之前（如初始化期），
			// 也先停掉 frpc 子进程（避免孤儿进程占用端口）、冲刷并关闭日志器（避免丢日志），
			// 再退出。frpc.Stop 与 shutdownLogging 均幂等，与 Run 返回后的正常清理互不冲突。
			// Fallback cleanup: even if the panic fired before the exit-cleanup defer below was
			// registered (e.g. during init), stop the frpc child (no orphan holding ports) and
			// flush/close the loggers (no lost logs) before exiting. Both are idempotent and
			// coexist with the normal post-Run cleanup.
			appQuitting.Store(true) // 退出在即：停止后台 goroutine 触发重绘 / mark quitting so background goroutines stop redrawing
			_ = frpc.Stop()
			shutdownLogging()
			os.Exit(1)
		}
	}()

	// 单实例锁：先于一切初始化获取。若已被另一实例持有，则激活已有窗口并退出，
	// 避免多开争写同一 frpc.toml/settings.json（截断损坏）与双 frpc 冲突。
	// Single-instance lock: acquire before any init. If another instance holds it, activate
	// the existing window and exit, preventing multi-open from racing on the same files.
	if !acquireSingleInstance() {
		activateExistingInstance()
		return
	}

	// 初始化并读取用户偏好（语言 + 字体）：优先用持久化选择，否则按操作系统区域推断默认语言。
	// Init and read user prefs (language + font): prefer the persisted choice, else infer the
	// default language from the OS locale.
	initPrefs()
	p := loadPrefs()
	appLang = p.Lang
	if appLang == "" {
		appLang = detectOSLang()
	}

	// 初始化文件日志系统：级别取自 settings.json 的 log_level（默认 INFO），
	// 若配置文件缺省该字段则回写默认 INFO，确保配置文件中始终包含该选项。
	// Init the file logger: level from settings.json log_level (default INFO); if the config
	// lacks it, write the default INFO back so the option is always present.
	appLogLevel = p.LogLevel
	if appLogLevel == "" {
		appLogLevel = "INFO"
		if p.LogLevel == "" {
			savePrefs(prefs{Lang: p.Lang, Font: p.Font, LogLevel: appLogLevel})
		}
	}
	initLogging(ParseLogLevel(appLogLevel))
	langs := enumerateLangs()
	if m := matchLang(appLang, langs); m != "" {
		appLang = m
	} else if d := defaultLang(langs); d != "" {
		appLang = d
	} else {
		appLang = "zh-CN"
	}
	loadLang(appLang)

	// 主题：loadPrefs 已恢复 appTheme（缺省 "minimal"）。先钳成确实存在的主题，
	// 再按当前主题填充语义配色 Th（深色主题 dark 自动用 buildDark），使首帧即用正确配色渲染
	// （setTheme 之后切换同理，同样调用 applyTheme）。
	// Theme: loadPrefs restored appTheme ("minimal"). Clamp to an existing theme, then fill Th
	// from it (the dark theme auto-uses buildDark) so the first frame renders right
	// (setTheme later does the same via applyTheme).
	ensureTheme()
	applyTheme()

	// 默认全局字体：优先偏好，否则平台默认（Windows 钉雅黑，其它交回 Shirei 默认回退链）。
	// Default global font: prefer prefs, else the platform default (YaHei on Windows, else
	// Shirei's default fallback chain).
	appFontFamily = p.Font
	if appFontFamily == "" {
		appFontFamily = defaultFontFamily()
	}
	// 启动时扫描一次系统字体并缓存，之后字体弹窗只读取缓存，不再每帧全量扫描。
	// Scan system fonts once at startup and cache them; the font picker then reads the cache
	// instead of re-scanning every frame.
	scanFontFamilies()
	// Shirei 的后台字体扫描此时通常尚未结束，会再自动重扫一次，使首次字体列表就完整
	// （无需用户手动点「刷新字体列表」）。
	// Shirei's background font scan usually hasn't finished yet; re-scan automatically once it
	// does, so the first font list is already complete (no manual "Rescan Fonts" needed).
	waitForBackgroundFontScanAndRescan()

	// 初始化多配置预设：计算 profiles/ 目录、确保 default 预设存在，并把 configPath
	// 指向当前激活预设（偏好里记录的，否则 default）。必须在 LoadConfig 之前。
	// Init multi-config profiles: compute the profiles/ dir, ensure a default profile exists,
	// and point configPath at the active profile (from prefs, else "default"). Must run before
	// LoadConfig.
	initProfiles()

	cfg, loaded, err := LoadConfig(configPath)
	putConfig(cfg)
	appState.loaded = loaded
	// 回填所有字符串缓冲（服务端端口、连接池/心跳/admin 端口等），让输入框显示磁盘真实值。
	// Refill every string buffer (server port, pool/heartbeat/admin ports…) so inputs show
	// the on-disk values.
	loadConfigBuffers()
	markCfgClean() // 以刚加载的配置为自动保存基线，避免立刻回写相同内容
	appState.cfgName = activeProfile
	if err != nil {
		pushAppLogWarn(Tf("log_cfg_err", err.Error()))
	}

	// 设置窗口图标（标题栏/任务栏/Alt-Tab）。必须在 Run 之前调用。
	// Set the window icon. Must be called before Run.
	app.SetupIconBytes(iconPNG)

	app.SetupWindow(T("app_title"), 1200, 900)
	// 默认居中到主显示器中心（调用须在 Run 之前；跨平台由 Shirei 后端处理）。
	// Open centered on the primary monitor by default (must be called before Run; the
	// Shirei backend handles per-platform placement).
	app.CenterWindow()
	// 启动系统托盘（Windows：运行中关闭→最小化到托盘，未运行关闭→直接退出）。
	// 须在 Run 之前调用——主窗口句柄由托盘 goroutine 轮询取得后子类化。
	// Start the system tray (Windows: close while running → minimize to tray; close
	// while stopped → quit directly). Call before Run; the tray goroutine polls for
	// the main window handle then subclasses.
	initTray()
	// 退出清理：无论走哪条退出路径（Windows 托盘退出、非 Windows 关窗即退出、或异常），
	// 都在 Run 返回后兜底——先停掉 frpc 子进程（避免成为孤儿进程继续占用端口/连接），
	// 再优雅关闭日志器（排空并落盘所有待写条目）。Stop/shutdownLogging 均幂等，与托盘退出
	// 分支的调用互不冲突。
	// Exit cleanup: on every exit path (Windows tray quit, non-Windows close-to-quit, or a
	// crash), after Run returns we stop the frpc child (so it can't orphan and keep holding
	// ports/connections) and gracefully close the loggers (drain + flush pending entries).
	// Both are idempotent and coexist with the tray-quit branch's own calls.
	defer func() {
		appQuitting.Store(true) // 退出在即：停止后台 goroutine 触发重绘 / mark quitting so background goroutines stop redrawing
		_ = frpc.Stop()
		shutdownLogging()
	}()
	// 信号兜底：kill / 终端中断(Ctrl+C) / 桌面会话注销或系统关机时，系统会向进程投递
	// SIGINT/SIGTERM/SIGHUP。注册处理器后统一走与关窗相同的清理逻辑（frpc.Stop +
	// shutdownLogging），避免在这些异常终止路径下丢失日志或残留孤儿 frpc。Stop/shutdownLogging
	// 均幂等，与下方 defer 及 Windows 托盘退出分支互不冲突；收到任一信号后即显式 os.Exit(0)，
	// 因为 os/signal 拦截后不会触发默认终止，需自行退出以免进程残留。
	// 注意：macOS 经 Cocoa 的 Quit（exit()）不经过 POSIX 信号，仍依赖 Run 返回后的 defer；
	// 本处理器覆盖的是信号类终止路径（kill / 注销 / 关机）。
	// Signal fallback: SIGINT/SIGTERM/SIGHUP are delivered on kill, Ctrl+C, session logout, and
	// system shutdown. We funnel them through the same idempotent cleanup as window-close, so an
	// abnormal-but-signaled termination still flushes logs and stops the frpc child. Cocoa's Quit
	// (exit()) on macOS bypasses POSIX signals and still relies on the post-Run defer above.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigCh
		appQuitting.Store(true) // 退出在即：停止后台 goroutine 触发重绘 / mark quitting so background goroutines stop redrawing
		_ = frpc.Stop()
		shutdownLogging()
		os.Exit(0)
	}()
	// 帧循环顶层兜底：任一帧回调 panic 时记录堆栈并跳过本帧，避免整个 GUI 崩溃；
	// 置 framePanic 后后续帧只渲染错误提示，防止反复 panic 刷屏。
	// Frame-loop top-level guard: on any per-frame callback panic, log the stack and skip
	// the frame instead of crashing the GUI; once framePanic is set, later frames render a
	// minimal error notice to avoid a panic spam loop.
	app.Run(func() {
		if framePanic.Load() {
			Container(Attrs(Row, Expand, CrossMid, Pad(20)), func() {
				Label(T("ui_render_error"))
			})
			return
		}
		defer func() {
			if r := recover(); r != nil {
				framePanic.Store(true)
				// 把帧回调里的 panic 堆栈落盘，便于用户提交支持（不重新抛出——主线程
				// 重新 panic 会让整个程序崩溃，这里置帧错误态后跳过本帧即可）。
				// Persist the frame-callback panic stack so the user can attach it to a
				// support request (don't re-throw — re-panicking on the main thread would
				// crash the whole app; setting the frame-error state and skipping the frame
				// is enough).
				writeCrashLog("RootView", r)
				pushAppLogErr(Tf("log_render_error", fmt.Sprint(r)))
			}
		}()
		RootView()
	})
}
