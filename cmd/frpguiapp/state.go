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
	"sync"
	"sync/atomic"
	"time"

	. "go.hasen.dev/shirei"
)

// cfgMu 保护 appState.cfg 的「整体替换」与「跨线程读取」。
//
// 即时模式（IMGUI）下，配置在 GUI 主线程上原地读写（ServerPanel/ProxyEditorPanel 等直接
// 改 appState.cfg 的字段），这是单写者不变式：所有写入都发生在主线程的渲染/按钮回调中，
// 彼此天然串行，不存在并发写。cfgMu 守护的是两条跨线程边界：
//  1. 整体替换：导入配置、切换预设、首次加载等通过 putConfig() 原子替换；
//  2. 快照读取：后台 goroutine（诊断导出等）通过 getConfig() 取一份值拷贝，绝不持有原结构。
//
// 后台 goroutine 切勿直接读 appState.cfg——必须走 getConfig()，否则可能与主线程的原地写产生
// 数据竞争。当前 netcheck 等已在主线程拷贝所需字段，故本锁在运行时处于无竞争态；它提供的是
// 可观测的契约与对未来后台读取的安全保障。
//
// cfgMu guards the "whole-value replace" and "cross-thread read" of appState.cfg.
// Under immediate mode the config is mutated in place on the GUI main thread (ServerPanel/
// ProxyEditorPanel write appState.cfg fields directly) — a single-writer invariant: every write
// happens in a main-thread render/button callback, serialized by nature, so there is no concurrent
// write. cfgMu guards two cross-thread boundaries: (1) whole-value replacement via putConfig()
// (import / profile switch / first load); (2) snapshot reads via getConfig() for background
// goroutines (diagnostics export, etc.), which never hold the original struct. Background
// goroutines MUST NOT read appState.cfg directly — use getConfig() or they race the main thread's
// in-place writes. netcheck already copies fields on the main thread, so the lock is uncontended
// at runtime; it provides an observable contract and safety for future background reads.
var cfgMu sync.RWMutex

// getConfig 返回当前配置的快照副本（值拷贝）。供后台 goroutine 与需要脱离主线程读配置的场景
// 安全使用。
// 注意：Config 是值拷贝，但其中的切片/映射字段（Proxies、Proxy.PluginParams、Metadatas 等）
// 仍以引用共享底层数组/字典——因此调用方「切勿」改写这些切片/映射元素或按键增删，否则会改动
// appState.cfg 本体。标量字段（端口、开关等）是独立副本，可安全读取。
// getConfig returns a snapshot copy of the current config (by value), safe for background
// goroutines and off-main-thread reads.
// IMPORTANT: Config is copied by value, but its slice/map fields (Proxies, Proxy.PluginParams,
// Metadatas, …) still share the underlying array/dict by reference — so the caller MUST NOT
// mutate those slice elements or add/remove map keys, or it will alter appState.cfg itself.
// Scalar fields (ports, flags, …) are independent copies and safe to read.
func getConfig() Config {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return appState.cfg
}

// putConfig 原子替换当前配置（整体赋值）。导入、切换预设、首次加载等「整份替换」必须走这里，
// 而不是直接写 appState.cfg，从而让跨线程的快照读取（getConfig）永远看到完整一致的值。
// putConfig atomically replaces the current config (whole assignment). Every "replace the whole
// config" path (import, profile switch, first load) must go through here instead of writing
// appState.cfg directly, so snapshot reads via getConfig() always see a consistent whole value.
func putConfig(c Config) {
	cfgMu.Lock()
	appState.cfg = c
	cfgMu.Unlock()
	cfgDirty = true // 整份替换视为改动，触发自动保存检查（markCfgClean 会随后清掉） / whole replace = changed; markCfgClean clears it
}

// appState 保存跨帧的应用状态。
// appState holds application state that persists across frames.
var appState = struct {
	cfg           Config
	loaded        bool
	selected      int       // 当前选中的代理规则索引（-1 表示未选）；用索引而非指针，避免切片扩容后指针悬空 / selected proxy index (-1 = none); index (not pointer) avoids dangling refs after slice growth
	cfgName       string    // 当前已加载配置的文件名（控制区第二行「已加载：」后面的内容） / Currently loaded config file name (content after "已加载：" in control panel row 2)
	serverPortBuf string    // 服务端端口的字符串缓冲（TextInput 只接受 *string） / String buffer for the server port (TextInput only accepts *string)
	serverBuf     serverBuf // 服务端整数字段（连接池/心跳等）的字符串缓冲 / string buffers for server int fields (pool/heartbeat/etc.)
	edit          proxyEdit
	logLines      []string // 统一日志缓冲：GUI 日志与 frpc 日志按到达顺序混合追加（GUI 行带 HH:MM:SS 前缀，
	// frpc 行规整为 HH:MM:SS.mmm），由 logMu 保护（后台 goroutine 也会追加）；仅供界面显示与选中复制。
	logSelA          int          // 选中行起点（行级选中）；-1 表示无选中 / selection anchor; -1 = none
	logSelB          int          // 选中行终点 / selection focus
	logDrag          bool         // 是否正在鼠标拖选日志行 / whether a log row drag-selection is in progress
	logStick         bool         // 日志是否处于「钉住底部」模式（用户上滑查看历史时取消，滚回底部恢复） / whether the log is pinned to the bottom (unpinned when the user scrolls up, re-pinned at bottom)
	logCopyHint      string       // 复制日志后的瞬时提示（显示在「复制」按钮左侧，含 HH:MM:SS 前缀）；3 秒后由渲染循环自动移除 / transient "copied" hint shown left of the Copy button (with HH:MM:SS prefix); auto-removed by the render loop after 3s
	logCopyHintUntil time.Time    // 提示到期时刻；主线程读写（仅按钮回调与渲染路径触及），遵循单写者不变式，无需加锁 / hint expiry moment; main-thread only (button callback + render path), single-writer invariant, no lock needed
	selfCheck        bool         // 启动自检是否已执行（仅首帧执行一次） / Whether the startup self-check has run (once, on the first frame)
	activeTab        string       // 当前顶部标签页：server / proxy / tools / log / current top tab
	profileNewBuf    string       // 新建预设名输入缓冲 / new-profile name input buffer
	profileRenameBuf string       // 重命名预设名输入缓冲 / rename-profile name input buffer
	netTest          netTestState // 连通性/延迟测试的状态与结果 / connectivity/latency test state + result
	frpcInteg        string       // frpc 完整性校验结果文案（工具页展示，主线程读写） / frpc integrity check result text (Tools panel; main-thread only)
}{
	selected:  -1, // 默认未选中任何代理 / no proxy selected by default
	edit:      proxyEdit{idx: -1},
	activeTab: "server", // 默认进入「服务端」标签页 / start on the Server tab
}

// netTestState 保存连通性/延迟测试的最新结果与进行中标记。
// netTestState holds the latest connectivity/latency test result and an in-progress flag.
type netTestState struct {
	// testingConn / testingLatency 分别是连通性与延迟测试的「进行中」原子 CAS 守卫，
	// 各自独立，使两类测试可同时进行（旧的单一 testing 标志会让一种测试静默吞掉另一种）。
	// testingConn / testingLatency are the in-progress CAS guards for the connectivity and
	// latency tests respectively; they are independent, so both tests can run at once (the
	// old single "testing" flag silently swallowed one test while the other was running).
	testingConn    atomic.Bool
	testingLatency atomic.Bool
	connResult     string  // 连通性测试结论文案 / connectivity verdict text
	latencyMs      float64 // 延迟测试结果（毫秒） / latency result in milliseconds
	latencyTxt     string  // 延迟测试结论文案 / latency verdict text
}

// formWidth 为当前标签页内容区表单的可用宽度（每帧由 RootView 按窗口宽度钳制）。
// Shirei 的伸缩布局在容器变窄时不会从已增长的子节点回收尺寸，故表单输入框宽度必须
// 由这里显式给定（FixWidth），而非用 Grow(1) 填充——这是上一轮已厘清的约束。
// formWidth is the available width of the current tab's form column (clamped per frame by
// RootView from the window width). Shirei's flex never reclaims grown children when the
// container narrows, so input widths must be pinned here (FixWidth) rather than filled with
// Grow(1) — a constraint clarified in an earlier round.
var formWidth float32 = 680

// frpc 为后台 frpc 子进程管理器。
// frpc is the background frpc subprocess manager.
var frpc = newFrpcManager()

// logMu 保护统一日志缓冲 appState.logLines：pushAppLog（主线程）与 frpc.appendLog（后台
// goroutine）都会追加，且 LogPanel/copyLogSelection/clearLog 会并发读取，必须加锁。
// logMu guards the unified log buffer appState.logLines: both pushAppLog (main thread) and
// frpc.appendLog (background goroutine) append, and LogPanel/copyLogSelection/clearLog read
// it concurrently, so locking is required.
var logMu sync.Mutex

// logGenCounter 是「日志代次」：每次追加日志（pushAppLog / FrpcManager.appendLog）自增，
// 供 LogPanel 判断快照是否过期（仅在代次变化时才重建快照，避免每帧拷贝整段缓冲）。
// logGenCounter is the log generation, bumped on every append (pushAppLog / FrpcManager.appendLog),
// so LogPanel can tell whether its snapshot is stale (rebuild only when the generation changes,
// avoiding a per-frame copy of the whole buffer).
var logGenCounter uint64

// logGen 返回当前日志代次（在 logMu 保护下读取）。
// logGen returns the current log generation (read under logMu).
func logGen() uint64 {
	logMu.Lock()
	defer logMu.Unlock()
	return logGenCounter
}

// bumpLog 请求一次日志重绘（线程安全：Shirei 的 RequestNextFrame 为原子操作）。
// 由后台 goroutine 调用也能安全触发即时模式重绘，使 frpc 日志实时显示。
// bumpLog requests a log redraw (thread-safe: Shirei's RequestNextFrame is atomic). Safe to
// call from background goroutines so frpc logs show live.
func bumpLog() {
	RequestNextFrame()
}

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

// fallbackFonts 返回当前系统真实存在的「字形覆盖」回退字体族（按候选顺序），惰性计算。
// fallbackFonts returns the glyph-coverage fallback families present on this system (candidate
// order), computed lazily if the font scan hasn't run yet.
func fallbackFonts() []string {
	fontScanMu.RLock()
	cached := cachedFallbackFamilies
	fontScanMu.RUnlock()
	if cached == nil {
		scanFontFamilies() // 内部走 WLock，安全 / takes WLock internally
		fontScanMu.RLock()
		cached = cachedFallbackFamilies
		fontScanMu.RUnlock()
	}
	return cached
}

// uiFamilies 返回钉定字体（若有）在前、字形覆盖回退链在后的字体族列表；两者经 Shirei 的
// Fonts() 拼成「按字形回退」链。钉定字体缺字（如雅黑无韩文/泰文）时，自动落到覆盖字体上，
// 避免语言菜单里韩语/泰语等条目整条空白。未钉定且系统无候选覆盖字体时返回 nil，交回 Shirei
// 默认回退链（macOS/Linux 本就覆盖各语种）。
// uiFamilies returns the pinned family (if any) followed by the glyph-coverage fallback chain;
// Shirei's Fonts() joins them into a per-glyph fallback chain. When the pinned font lacks glyphs
// (e.g. YaHei has no Hangul/Thai), missing runs fall through to a coverage family, so Korean/Thai
// language-menu entries no longer render blank. When unpinned and no candidate exists, returns nil
// to use Shirei's default chain (macOS/Linux already cover all scripts).
func uiFamilies() []string {
	fallbacks := fallbackFonts()
	if appFontFamily != "" {
		// 去掉回退链里与钉定字体同名的项，避免重复（如钉雅黑时候选链里还有雅黑）。
		// Drop the pinned family from the fallback chain to avoid duplicates.
		out := []string{appFontFamily}
		low := strings.ToLower(appFontFamily)
		for _, f := range fallbacks {
			if strings.ToLower(f) != low {
				out = append(out, f)
			}
		}
		return out
	}
	if len(fallbacks) > 0 {
		return fallbacks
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

// cachedFontFamilies 缓存系统字体族列表（启动时扫描一次，可由「刷新字体列表」按钮按需重扫）。
// 字体枚举开销较大（遍历系统全部字体），绝不应每帧执行——弹窗渲染只读取此缓存。
// cachedFontFamilies caches the system font families (scanned once at startup, re-scannable on
// demand via the "Rescan Fonts" button). Enumerating fonts is expensive (walks every system
// face) and must never run per frame — the picker only reads this cache.
var cachedFontFamilies []string

// cachedFallbackFamilies 缓存「字形覆盖」回退字体族（见 computeFallbacks），随字体扫描更新。
// cachedFallbackFamilies caches the glyph-coverage fallback families (see computeFallbacks);
// refreshed together with the font scan.
var cachedFallbackFamilies []string

// fontScanMu 保护字体缓存（cachedFontFamilies / cachedFallbackFamilies）的读写：UI 主线程的
// 「刷新字体列表」按钮与 waitForBackgroundFontScanAndRescan 的轮询 goroutine 都可能对缓存做写
// 操作，需要互斥避免数据竞争。读路径（availableFontFamilies / fallbackFonts）走 RLock。
// fontScanMu guards the font caches against concurrent writes from the UI-thread "Rescan Fonts"
// button and the waitForBackgroundFontScanAndRescan polling goroutine. Read paths take RLock.
var fontScanMu sync.RWMutex

// glyphCoverageCandidates 是各语种「字形覆盖」回退字体的候选清单。钉定单一 UI 字体（如微软
// 雅黑）会锁死整条回退链，而雅黑不含韩文 Hangul / 泰文 Thai 字形，导致语言菜单里韩语/泰语等
// 条目整条空白。这里列出能补这些缺口的系统字体（主要面向 Windows；macOS/Linux 用 Shirei 默认
// 链即可）。只有系统里真实存在的才会被采用，故其它平台自动跳过、无副作用。
// glyphCoverageCandidates lists candidate glyph-coverage fallback families. Pinning a single UI
// font (e.g. Microsoft YaHei) locks the fallback chain; YaHei lacks Hangul/Thai glyphs, so Korean/
// Thai language-menu entries render blank. These families fill those gaps (mainly Windows; macOS/
// Linux rely on Shirei's default chain). Only families actually present are used, so other
// platforms skip them harmlessly.
// glyphCoverageCandidates 是各语种「字形覆盖」回退字体的候选清单。钉定单一 UI 字体（如微软
// 雅黑）会锁死整条回退链，而雅黑不含韩文 Hangul / 泰文 Thai / 阿拉伯文等字形，导致用这些语种
// 做的语言包在菜单里整条空白。这里列出能补缺口的系统字体（主要面向 Windows；macOS/Linux 用
// Shirei 默认链即可）。只有系统里真实存在的才会被采用，故其它平台自动跳过、无副作用。
// glyphCoverageCandidates lists candidate glyph-coverage fallback families. Pinning a single UI
// font (e.g. Microsoft YaHei) locks the fallback chain; YaHei lacks Hangul/Thai/Arabic glyphs,
// so language packs in those scripts render blank. These families fill the gaps (mainly Windows;
// macOS/Linux rely on Shirei's default chain). Only families actually present are used, so other
// platforms skip them harmlessly.
//
// 目的：让「对方做了语言包」的冷门语种，至少文字能显示出来（不刻意做语言包，但显示不能缺字）。
// 列表尽量广覆盖主要活语言使用的文字区块；顺序仅影响「哪个字体渲染某段文字」的视觉一致性，
// 不影响「能否显示」（只要链中任一字体含该字形即可）。
// Goal: let cold languages (whose pack someone else authored) at least render — packs aren't
// forced, but display must not drop glyphs. The list covers the major living-language scripts;
// order only affects which font renders a run, not whether it renders.
var glyphCoverageCandidates = []string{
	"Microsoft YaHei",      // 简体中文 / Simplified Chinese
	"Microsoft JhengHei",   // 繁体中文 / Traditional Chinese
	"Yu Gothic UI",         // 日文（Win10+ UI 注册名）/ Japanese (Win10+ UI name)
	"Yu Gothic",            // 日文（部分系统注册名）/ Japanese (alt registration)
	"Malgun Gothic",        // 韩文 Hangul
	"Nirmala UI",           // 天城文/孟加拉/泰米尔/泰卢固/卡纳达/马拉雅拉姆/古吉拉特/旁遮普/奥里亚/僧伽罗等 Indic + Sinhala
	"Leelawadee UI",        // 泰文/老挝文/高棉文 Thai, Lao, Khmer
	"Segoe UI",             // 拉丁/西里尔/希腊/阿拉伯/希伯来/越南 Latin, Cyrillic, Greek, Arabic, Hebrew, Vietnamese
	"Tahoma",               // 广泛兜底：泰/越/阿/西里尔/希伯来 broad fallback: Thai, Vietnamese, Arabic, Cyrillic, Hebrew
	"Ebrima",               // 埃塞俄比亚文（阿姆哈拉）Ethiopic (Amharic)
	"Nyala",                // 埃塞俄比亚文 Ethiopic
	"Plantagenet Cherokee", // 切诺基文 Cherokee
	"Gadugi",               // 切诺基/加拿大原住民文字 Cherokee / Canadian Aboriginal
	"Mongol Baiti",         // 蒙古文 Mongolian
	"Microsoft Himalaya",   // 藏文 Tibetan
	"Microsoft Yi Baiti",   // 彝文 Yi
}

// computeFallbacks 从已枚举的字体族中挑出真实存在的候选覆盖字体（按候选顺序）。
// computeFallbacks picks the candidate coverage families that actually exist (in candidate order).
func computeFallbacks(avail []string) []string {
	have := map[string]bool{}
	for _, f := range avail {
		have[strings.ToLower(f)] = true
	}
	var out []string
	for _, c := range glyphCoverageCandidates {
		if have[strings.ToLower(c)] {
			out = append(out, c)
		}
	}
	return out
}

// scanFontFamilies 重新枚举系统字体族并写入缓存（去重 + 字母排序），同时更新覆盖回退链。
// 仅应在启动时与用户主动点击「刷新字体列表」时调用，不要放进渲染路径。
// scanFontFamilies re-enumerates and caches the system font families (dedup + alphabetize) and
// refreshes the coverage fallback chain. Call it only at startup and on "Rescan Fonts" — never
// inside a render path.
func scanFontFamilies() {
	fontScanMu.Lock()
	defer fontScanMu.Unlock()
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
	cachedFontFamilies = out
	cachedFallbackFamilies = computeFallbacks(out)
}

// waitForBackgroundFontScanAndRescan 等 Shirei 的后台系统字体扫描（包初始化时启动，
// fonts.go 的 backgroundSystemFontScan 在独立 goroutine 里遍历全部系统字体目录）完成后再
// 自动重扫一次，使字体列表首次就完整。否则启动时 scanFontFamilies() 早于后台遍历结束，只会
// 拿到「关键字体」小集合，用户必须手动点「刷新字体列表」才能看到全部字体。
// 轮询 AllFontFaces() 的条目数：后台扫描以每批 32 个发布，批间间隔亚毫秒；当连续 3 次（≈600ms）
// 计数不增长，即可判定扫描结束，重扫并退出。设 12s 硬上限兜底极慢机器。
// waitForBackgroundFontScanAndRescan re-scans automatically once Shirei's background font scan
// (started at package init; fonts.go backgroundSystemFontScan walks all system font dirs on its
// own goroutine) finishes, so the family list is complete from the first paint. Without it, the
// startup scan runs before that walk ends and only sees the small critical set, forcing the user
// to click "Rescan Fonts". It polls AllFontFaces()'s entry count: the scan publishes in batches
// of 32 with sub-ms gaps, so 3 consecutive unchanged reads (~600ms) means it's done — then rescan
// and return. A 12s hard cap covers very slow machines.
// appQuitting 标记程序正在退出。各后台 goroutine（如字体扫描轮询）应在退出后停止触发
// 重绘，避免对已销毁的窗口调用 RequestNextFrame。
// appQuitting marks that the app is shutting down; background goroutines (e.g. the font-scan
// poller) should stop requesting redraws once it's set, to avoid RequestNextFrame on a torn-down
// window.
var appQuitting atomic.Bool

func waitForBackgroundFontScanAndRescan() {
	go func() {
		prev, stable := -1, 0
		deadline := time.Now().Add(12 * time.Second)
		for {
			if appQuitting.Load() {
				return // 已退出：不再触发重绘 / quitting: don't redraw a torn-down window
			}
			n := len(AllFontFaces())
			if n == prev {
				stable++
			} else {
				stable, prev = 0, n
			}
			if stable >= 3 || time.Now().After(deadline) {
				scanFontFamilies() // 内部走 WLock，与 UI 线程「刷新」互斥 / WLock-guarded vs UI rescan
				if appQuitting.Load() {
					return // 重扫完成但已退出，放弃重绘 / rescanned but quitting — skip the redraw
				}
				RequestNextFrame() // 已打开的字体弹窗可即时刷新列表 / refresh any open picker
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}()
}

// availableFontFamilies 返回已缓存的系统字体族列表；若尚未扫描则惰性扫描一次（兜底，
// 正常情况下启动即已扫描）。不触发额外扫描，故可安全地被弹窗每帧调用。
// availableFontFamilies returns the cached font-family list; if not yet scanned it scans once
// lazily (a fallback — normally startup already scanned). It never triggers an extra scan, so
// it's safe to call every frame from the picker.
func availableFontFamilies() []string {
	fontScanMu.RLock()
	cached := cachedFontFamilies
	fontScanMu.RUnlock()
	if cached == nil {
		scanFontFamilies() // 内部走 WLock，安全 / takes WLock internally
		fontScanMu.RLock()
		cached = cachedFontFamilies
		fontScanMu.RUnlock()
	}
	return cached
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
// 用 idx（索引）而非指针标识当前桥接的代理，避免切片扩容后指针悬空。
// proxyEdit is the edit buffer for the selected proxy: bridges integer ports to the
// string that TextInput requires. It identifies the proxied proxy by index (not pointer)
// to avoid dangling references after the slice grows.
type proxyEdit struct {
	idx              int // 当前桥接的代理索引（-1 表示无）；用于检测选中项切换 / proxied proxy index (-1 = none); detects selection change
	localPort        string
	remotePort       string
	customDomainsBuf string // customDomains（逗号分隔）输入缓冲 / customDomains (comma-separated) buffer
	allowUsersBuf    string // allowUsers（逗号分隔）输入缓冲 / allowUsers (comma-separated) buffer
	pluginParamsBuf  string // 插件参数（每行 key=value）输入缓冲 / plugin params (one key=value per line) buffer
	hcInterval       string // healthCheck.interval 缓冲 / healthCheck.interval buffer
	hcTimeout        string // healthCheck.timeout 缓冲 / healthCheck.timeout buffer
	hcMaxFailed      string // healthCheck.maxFailed 缓冲 / healthCheck.maxFailed buffer
}

// serverBuf 服务端整数字段（连接池/心跳/超时/admin 端口）的字符串缓冲，
// 与 proxyEdit 同理把 int 桥接为 TextInput 所需的字符串。
// serverBuf holds string buffers for the server's integer fields (pool/heartbeat/timeout/
// admin port), bridging ints to the string TextInput requires, like proxyEdit.
type serverBuf struct {
	poolCount           string
	heartbeatInterval   string
	heartbeatTimeout    string
	dialServerTimeout   string
	dialServerKeepAlive string
	adminPort           string
}

// loadConfigBuffers 用当前 appState.cfg 回填所有字符串缓冲（服务端端口、服务端整数字段）。
// 在首次加载配置、导入配置、切换预设后调用，确保输入框显示的是磁盘上的真实值。
// loadConfigBuffers refills every string buffer (server port + server ints) from the current
// appState.cfg. Call after first load, config import, or profile switch so inputs show the
// on-disk values.
func loadConfigBuffers() {
	// 通过 getConfig() 取快照读取，避免与 putConfig 的整份替换产生竞争。
	// Read via getConfig() so we never race the whole-value replacement in putConfig.
	c := getConfig()
	appState.serverPortBuf = portDisplay(c.ServerPort)
	appState.serverBuf.poolCount = portDisplay(c.Transport.PoolCount)
	appState.serverBuf.heartbeatInterval = portDisplay(c.Transport.HeartbeatInterval)
	appState.serverBuf.heartbeatTimeout = portDisplay(c.Transport.HeartbeatTimeout)
	appState.serverBuf.dialServerTimeout = portDisplay(c.Transport.DialServerTimeout)
	appState.serverBuf.dialServerKeepAlive = portDisplay(c.Transport.DialServerKeepAlive)
	appState.serverBuf.adminPort = portDisplay(c.Admin.Port)
}

// ioResult 是一次导入/导出文件选择的结果，由主线程的 runIODialog 构造后直接交给 handleIO 处理。
// ioResult carries one import/export file-selection result, built on the main thread by
// runIODialog and passed straight to handleIO.
type ioResult struct {
	kind string // "import" 或 "export" / "import" or "export"
	path string
	err  error
}

// pendingIO 标记待在主线程弹出的文件选择类型（"import"/"export"/""）。由菜单按钮置位，
// RootView 在主线程序列检测到后同步弹出原生对话框并应用结果——确保原生对话框运行于主线程。
// pendingIO marks the file-picker type to open on the main thread ("import"/"export"/""). Set
// by menu buttons and consumed by RootView, which shows the native dialog synchronously — so
// the native picker always runs on the main thread.
var pendingIO string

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

// joinList 把字符串切片用逗号+空格拼接（用于 customDomains/allowUsers 的展示与编辑）。
// joinList joins a string slice with ", " (used to display/edit customDomains/allowUsers).
func joinList(xs []string) string {
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		x = strings.TrimSpace(x)
		if x != "" {
			out = append(out, x)
		}
	}
	return strings.Join(out, ", ")
}

// splitList 把逗号/空白分隔的字符串拆成切片（逆操作；空串返回 nil）。
// splitList splits a comma/whitespace separated string into a slice (inverse; empty → nil).
func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// joinPluginParams 把插件参数字典渲染成「k=v, k2=v2」单行文本（用于单行编辑框）。
// joinPluginParams renders the plugin-param map as a single "k=v, k2=v2" line (for a
// single-line input box).
func joinPluginParams(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+m[k])
	}
	return strings.Join(parts, ", ")
}

// splitPluginParams 解析「k=v, k2=v2」单行文本为字典（空串返回 nil）。
// splitPluginParams parses a "k=v, k2=v2" single line into a map (empty → nil).
func splitPluginParams(s string) map[string]string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			continue
		}
		out[k] = strings.TrimSpace(v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// pushAppLog 追加一条程序自身日志（自检/关键事件），仅在 GUI 主线程调用，无需加锁。
// 同时以 INFO 级别写入文件日志（非阻塞）。
// pushAppLog appends one app-owned log line (self-check/key events); call only on the GUI
// main thread, so no locking is needed. It also writes the line to the file log at INFO level
// (non-blocking).
func pushAppLog(line string) {
	// 统一日志缓冲：GUI 自身日志加 HH:MM:SS 前缀后，按到达顺序追加到与 frpc 日志相同的
	// 缓冲；界面因此天然按时间混合、无需重算，也不存在跨天排序问题（仅显示最近 1000 条，
	// 更早的去磁盘文件看，那里带完整日期）。
	// Unified buffer: the app's own log gets an HH:MM:SS prefix and is appended in arrival
	// order to the same buffer frpc uses, so the UI shows a natural time-ordered mix with no
	// recompute and no cross-day sort issue (only the last 1000 lines are kept on screen;
	// older ones go to the dated file log).
	entry := time.Now().Format("15:04:05") + " " + line
	logMu.Lock()
	appState.logLines = append(appState.logLines, entry)
	if len(appState.logLines) > 1000 {
		appState.logLines = appState.logLines[len(appState.logLines)-1000:]
	}
	logGenCounter++ // 日志代次自增，供 LogPanel 判断快照是否过期 / bump log generation for LogPanel staleness check
	logMu.Unlock()
	bumpLog()        // 请求日志重绘 / request a log redraw
	logAppInfo(line) // 文件日志保留完整日期时间戳 / file log keeps the full date-time stamp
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
		// log_frpc_missing_warn 已含「未找到 frpc」提示；%s 用本地化键 frpc_missing 兜底，
		// 不再把写死的中文错误串进去，保证整条提示随语言包切换。
		// log_frpc_missing_warn already says "frpc not found"; its %s is filled with the
		// localized frpc_missing key instead of a hardcoded Chinese error string, so the
		// whole line follows the active language pack.
		pushAppLog(Tf("log_frpc_missing_warn", T("frpc_missing")))
	} else {
		pushAppLog(Tf("log_frpc_found", path))
	}
	if appState.loaded {
		pushAppLog(Tf("log_cfg_loaded", configPath))
	} else {
		pushAppLog(Tf("log_cfg_default", configPath))
	}
}
