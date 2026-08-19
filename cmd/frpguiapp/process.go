// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：第三阶段——frpc 子进程管理与实时日志采集
// Package main: Stage 3 — frpc subprocess management and live log collection
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sync"
	"sync/atomic"

	shirei "go.hasen.dev/shirei"
)

// FrpcManager 管理后台 frpc 子进程并采集其输出日志。
// FrpcManager manages the background frpc subprocess and collects its output logs.
type FrpcManager struct {
	mu           sync.Mutex
	starting     int32 // 原子标志：保证 Start 串行化，消除 check-then-act 竞态（见 Start）/ atomic flag serializing Start to kill the check-then-act race (see Start)
	cmd          *exec.Cmd
	running      bool
	stopping     bool   // 标记「用户主动停止」：使进程退出后状态归「已停止」而非「连接失败」/ marks a user-initiated stop so the post-exit status is "stopped", not "conn_failed"
	statusCode   string // 状态代码：stopped / running / start_failed / conn_failed（文案经 T() 翻译） / status code, translated via T() at display time
	statusDetail string // 错误详情（技术信息，附在状态文案之后，不翻译）/ technical error detail appended after the label (untranslated)
}

// newFrpcManager 创建管理器，初始状态为「已停止」。
// newFrpcManager creates a manager with the initial status "stopped".
func newFrpcManager() *FrpcManager {
	return &FrpcManager{statusCode: "stopped"}
}

// errFrpcNotFound 是 findFrpc / findFrpcInDir 在找不到 frpc 时返回的中性哨兵错误。
// 它不携带任何面向用户的中文/日文文案——具体的提示由调用方按当前语言取 T("frpc_missing")
// 渲染，从而保证「未找到 frpc」这类提示能随语言包本地化，而不是被写死在错误字符串里。
// errFrpcNotFound is the neutral sentinel returned by findFrpc / findFrpcInDir when frpc is
// absent. It carries no user-facing Chinese/Japanese text — callers render the localized
// prompt via T("frpc_missing") for the active language, so the "frpc not found" notice is
// translated instead of being baked into the error string.
var errFrpcNotFound = errors.New("frpc executable not found")

// errFrpcActive 是 Start 在「正在启动或已在运行 / 已运行」时返回的中性哨兵错误，由调用方
// 取 T("frpc_already_active") 本地化；不携带任何面向用户的中文文案。
// errFrpcActive is the neutral sentinel returned by Start when frpc is already starting/running;
// callers render T("frpc_already_active") so the message stays localized.
var errFrpcActive = errors.New("frpc already active")

// errFrpcNotRunning 是 Stop 在 frpc 未运行时返回的中性哨兵错误，由调用方取 T("frpc_not_running")
// 本地化；不携带任何面向用户的中文文案。
// errFrpcNotRunning is the neutral sentinel returned by Stop when frpc is not running; callers
// render T("frpc_not_running") so the message stays localized.
var errFrpcNotRunning = errors.New("frpc not running")

// findFrpc 定位 frpc 可执行文件：优先程序所在目录，其次其一层子目录（兼容解压到 frp_xxx
// 文件夹的场景），最后回退 PATH。注意：搜索根取「程序所在目录」而非当前工作目录——从 GUI /
// 启动器（.app、桌面快捷方式）打开时 CWD 往往不是程序目录，依赖 CWD 会让 frpc 找不到。
// findFrpc locates the frpc executable: first the executable's own directory, then one level of
// its subdirectories (for the frp_xxx extracted-folder case), finally fall back to PATH. NOTE:
// the search root is the executable's directory, not the current working directory — when
// launched from a GUI/launcher (.app, desktop shortcut) the CWD is usually not the program
// directory, so relying on it would make frpc unfindable.
func findFrpc() (string, error) {
	if exe, err := os.Executable(); err == nil {
		if p, err := findFrpcInDir(filepath.Dir(exe)); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath("frpc" + frpcExeSuffix()); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("%w", errFrpcNotFound)
}

// frpcExeSuffix 按平台返回 frpc 可执行文件后缀（Windows 为 .exe）。
// frpcExeSuffix returns frpc's executable suffix per platform (".exe" on Windows).
func frpcExeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// findFrpcInDir 在 dir 及其直接子目录中查找 frpc（含子目录以覆盖 frp_xxx 解压场景），
// 找不到时返回错误。抽成独立函数以便单元测试注入临时目录。
// findFrpcInDir looks for frpc in dir and its direct subdirs (subdirs cover the frp_xxx
// extracted-folder case); returns an error if not found. Split out so tests can inject a temp dir.
func findFrpcInDir(dir string) (string, error) {
	name := "frpc" + frpcExeSuffix()
	// 候选搜索位置：dir 自身 + 其所有直接子目录。
	// Candidate search locations: dir itself + all its direct subdirs.
	candidates := []string{filepath.Join(dir, name)}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				candidates = append(candidates, filepath.Join(dir, e.Name(), name))
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("%w", errFrpcNotFound)
}

// Start 启动 frpc 子进程，使用 configPath 指定的配置文件。
// Start launches the frpc subprocess using the config file at configPath.
//
// 并发安全：先用原子 CAS 抢占 starting 标志，保证任意时刻至多一个 Start 在「检查→置位」
// 的整个窗口内独占推进，从根本上消除旧的 check-then-act 竞态（两次并发 Start 曾各起一个
// frpc、后者覆盖 m.cmd、前者沦为孤儿进程）。CAS 失败后恢复标志并由调用方决定如何处理。
// Concurrency: an atomic CAS on starting serializes Start so at most one Start advances through
// the whole check→set window, eliminating the old check-then-act race (two concurrent Starts
// used to spawn two frpc processes, the latter overwriting m.cmd and orphaning the former).
func (m *FrpcManager) Start(configPath string) error {
	if !atomic.CompareAndSwapInt32(&m.starting, 0, 1) {
		return fmt.Errorf("%w", errFrpcActive)
	}
	defer atomic.StoreInt32(&m.starting, 0)

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return fmt.Errorf("%w", errFrpcActive)
	}
	m.mu.Unlock()

	bin, err := findFrpc()
	if err != nil {
		// 状态详情本地化：frpc 缺失有专门翻译键；其余（理论上不会走到）技术错误原样附在后面。
		// Localize the status detail: frpc-missing has a dedicated translated key; other
		// (theoretically unreachable) technical errors are appended untranslated.
		if errors.Is(err, errFrpcNotFound) {
			m.setStatus("start_failed", T("frpc_missing"))
		} else {
			m.setStatus("start_failed", err.Error())
		}
		return err
	}

	// 启动前做一次完整性自检（仅告警、不阻断：允许用户自行更新 frpc）。若部署侧随 frpc
	// 提供了 frpc.sha256 基准且二进制与之不符，说明可能被替换或损坏，记入日志以便溯源。
	// Pre-launch integrity self-check (warn only, never blocks — the user may have updated
	// frpc). A baseline shipped as frpc.sha256 that doesn't match signals tampering or
	// corruption; we log it for traceability rather than refuse to start.
	if ig := CheckFRPCIntegrity(); ig.HasPin && !ig.Matched {
		pushAppLog(Tf("log_frpc_integrity_warn", ig.Path))
	}

	cmd := exec.Command(bin, "-c", configPath)
	hideConsole(cmd) // Windows 下阻止 frpc 弹出独立控制台窗口 / On Windows, prevent frpc from spawning its own console window
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.setStatus("start_failed", err.Error())
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.setStatus("start_failed", err.Error())
		return err
	}

	if err := cmd.Start(); err != nil {
		m.setStatus("start_failed", err.Error())
		return err
	}

	m.mu.Lock()
	m.cmd = cmd
	m.running = true
	m.stopping = false // 新一轮启动清除旧的主动停止标记 / clear any stale stop flag for a fresh run
	m.mu.Unlock()
	m.setStatus("running", "")

	// 两个 goroutine 分别读取 stdout / stderr 并推送日志；各自 recover，避免泵出错时
	// 拖垮整个 GUI 进程（崩溃堆栈由 writeCrashLog 落盘）。
	// Two goroutines read stdout / stderr respectively and push logs; each recovers so a pump
	// error can't take down the whole GUI (the stack is persisted by writeCrashLog).
	go func() {
		defer recoverPanic("frpc.pump")
		m.pump(stdout)
	}()
	go func() {
		defer recoverPanic("frpc.pump")
		m.pump(stderr)
	}()

	// 等待进程退出，更新运行状态
	// Wait for the process to exit and update the run status.
	go func() {
		defer recoverPanic("frpc.wait")
		err := cmd.Wait()
		m.mu.Lock()
		m.running = false
		m.cmd = nil
		stopping := m.stopping
		m.mu.Unlock()
		if err != nil {
			// 进程非零退出：用户主动停止（Windows 下 Kill 必然非零）归「已停止」，
			// 其余视为崩溃/异常 →「连接失败」。日志仍如实记录退出错误，便于排障。
			// Non-zero exit: a user-initiated stop (Kill is always non-zero on Windows)
			// collapses to "stopped"; anything else is a crash/abnormal exit → "conn_failed".
			// The log still records the raw exit error verbatim for troubleshooting.
			m.appendLog(Tf("log_frpc_exited", err.Error()))
		}
		m.setStatus(exitStatus(err, stopping), "")
	}()
	return nil
}

// exitStatus 依据进程退出错误与是否主动停止，决定应显示的状态代码。
// 关键修复：用户主动停止时（Windows 下 Kill 使进程以退出码 1 结束），cmd.Wait()
// 必然返回非 nil 错误，旧逻辑会误报「连接失败」；此处把「主动停止」与「崩溃异常」
// 区分开——前者归「已停止」，后者才归「连接失败」。Linux/macOS 通过 SIGTERM 优雅
// 退出（退出码 0），Wait() 返回 nil，两种平台路径都正确收敛到「已停止」。
// exitStatus maps a process-exit error and an intentional-stop flag to the status code to
// show. Fix: a user-initiated stop (Kill makes the process exit non-zero on Windows) used to
// be mis-reported as "conn_failed"; here we separate "intentional stop" from "abnormal
// crash" — the former becomes "stopped", only the latter becomes "conn_failed". On
// Linux/macOS SIGTERM exits cleanly (code 0) so Wait() returns nil, and both platform paths
// correctly converge on "stopped".
func exitStatus(err error, intentional bool) string {
	if err == nil {
		return "stopped"
	}
	if intentional {
		return "stopped"
	}
	return "conn_failed"
}

// pump 逐行读取进程输出并追加到日志。
// pump reads process output line by line and appends each line to the log.
func (m *FrpcManager) pump(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m.appendLog(sc.Text())
	}
}

// Stop 终止 frpc 子进程。
// Stop terminates the frpc subprocess.
func (m *FrpcManager) Stop() error {
	m.mu.Lock()
	cmd := m.cmd
	running := m.running
	if running {
		// 标记为主动停止：退出后状态归「已停止」而非「连接失败」。
		// Mark an intentional stop so the post-exit status is "stopped", not "conn_failed".
		m.stopping = true
	}
	m.mu.Unlock()
	if !running || cmd == nil || cmd.Process == nil {
		return fmt.Errorf("%w", errFrpcNotRunning)
	}
	// 优先优雅退出（SIGTERM / 平台等价方式），失败再强杀；具体策略见 stop_{windows,other}.go。
	// Prefer a graceful stop (SIGTERM / platform equivalent), falling back to a hard kill;
	// the strategy lives in stop_{windows,other}.go.
	if err := stopProcess(cmd); err != nil {
		return err
	}
	m.appendLog(T("log_frpc_stop_signal"))
	return nil
}

// appendLog 把 frpc 输出行规整后追加到统一日志缓冲（保留最近 1000 条）。由后台 goroutine
// 调用，仅用 logMu 保护缓冲写入、不调用 WithFrameLock（避免与 GUI 帧锁嵌套死锁），
// 最后 RequestNextFrame 触发即时模式重绘以实时显示。
// appendLog normalizes a frpc output line and appends it to the unified log buffer (keeping at
// most 1000 recent). Called from background goroutines; it guards the buffer with logMu only
// and never calls WithFrameLock (which would deadlock with the GUI frame lock), then
// RequestNextFrame triggers an immediate-mode redraw to display the log live.
func (m *FrpcManager) appendLog(line string) {
	// frpc 输出自带 ANSI 转义与「YYYY-MM-DD HH:MM:SS.mmm」时间戳；统一缓冲只保留时间部分
	// （HH:MM:SS.mmm），与 GUI 日志的 HH:MM:SS 前缀风格一致，并按到达顺序追加——界面天然
	// 按时间混合。文件日志仍记录原始行（含完整日期，便于排障）。
	// frpc output carries ANSI escapes and a "YYYY-MM-DD HH:MM:SS.mmm" stamp; the unified
	// buffer keeps only the time part (HH:MM:SS.mmm) to match the GUI log's HH:MM:SS prefix,
	// and appends in arrival order, so the UI shows a natural time mix. The file log still
	// records the raw line (full date, for troubleshooting).
	entry := formatFrpcLine(line)
	logMu.Lock()
	appState.logLines = append(appState.logLines, entry)
	if len(appState.logLines) > 1000 {
		appState.logLines = appState.logLines[len(appState.logLines)-1000:]
	}
	logGenCounter++ // 日志代次自增，供 LogPanel 判断快照是否过期 / bump log generation for LogPanel staleness check
	logMu.Unlock()
	// 同时落入 frpc 文件日志（始终记录，不受程序日志级别过滤影响）。
	// Also persist to the frpc file log (always recorded, independent of the app's level filter).
	if frpcFileLog != nil {
		frpcFileLog.Record(line) // 原始行（含完整日期） / raw line (full date)
	}
	shirei.RequestNextFrame() // bumpLog() 已等同于此处调用，去重只保留一次 / bumpLog() duplicated this call; keep only one
}

// ansiEscapeRE 匹配 ANSI 转义序列（如 frpc 输出中的颜色码 \x1b[1;34m…\x1b[0m）。
// ansiEscapeRE matches ANSI escape sequences (e.g. frpc's color codes).
var ansiEscapeRE = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// formatFrpcLine 把 frpc 原始行规整为界面用的统一时间前缀格式：先去掉 ANSI 转义，
// 再若行首为「YYYY-MM-DD 」日期则去掉，仅留「HH:MM:SS.mmm …」，与 GUI 日志前缀风格一致。
// formatFrpcLine normalizes a raw frpc line for the unified UI buffer: strip ANSI escapes,
// then drop a leading "YYYY-MM-DD " date so only "HH:MM:SS.mmm …" remains, matching the
// GUI log prefix style.
func formatFrpcLine(line string) string {
	s := ansiEscapeRE.ReplaceAllString(line, "")
	if len(s) >= 11 && s[4] == '-' && s[7] == '-' {
		s = s[11:] // 去掉 "YYYY-MM-DD "
	}
	return s
}

// setStatus 更新运行状态并触发重绘。前后台共用：仅用自有锁改数据，
// 不调用 WithFrameLock（嵌套调用会死锁整个 GUI）；RequestNextFrame 为原子操作，线程安全。
// setStatus updates the run status and triggers a redraw. Shared by foreground and background:
// it only mutates data under its own lock and never calls WithFrameLock (nested calls would
// deadlock the whole GUI); RequestNextFrame is atomic and thread-safe.
func (m *FrpcManager) setStatus(code string, detail string) {
	m.mu.Lock()
	m.statusCode = code
	m.statusDetail = detail
	m.mu.Unlock()
	shirei.RequestNextFrame()
}

// Status 返回当前状态文案：按当前语言翻译状态代码，若有错误详情则附在后面（技术信息不翻译）。
// Status returns the localized status label: the status code is translated via T() for the
// active language, and any technical error detail is appended (untranslated).
func (m *FrpcManager) Status() string {
	m.mu.Lock()
	code := m.statusCode
	detail := m.statusDetail
	m.mu.Unlock()
	label := T("status_" + code)
	if detail == "" {
		return label
	}
	sep := "："
	if appLang == "en" {
		sep = ": "
	}
	return label + sep + detail
}

// StatusCode 返回当前状态代码（stopped / running / start_failed / conn_failed），
// 供 UI 判断错误态（红色）等，避免依赖翻译后的文案。
// StatusCode returns the status code so the UI can detect error states (e.g. red color)
// without depending on the translated label text.
func (m *FrpcManager) StatusCode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusCode
}

// IsRunning 是否运行中。
// IsRunning reports whether frpc is running.
func (m *FrpcManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}
