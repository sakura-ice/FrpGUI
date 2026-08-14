// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// logger.go：异步、分级、按天分目录的文件日志系统。
//
// 设计要点 / Design：
//   - 非阻塞：所有写入经带缓冲 channel 派发到后台 goroutine，调用方永不阻塞
//     （通道满则丢弃并计数，避免拖慢主程序）。
//     Non-blocking: every write is dispatched through a buffered channel to a background
//     goroutine; the caller never blocks (full channel → drop + count, so the main program
//     is never slowed).
//   - 分级：DEBUG < INFO < WARN < ERROR；低于设定级别的条目被过滤。
//     frpc 这类外部进程的原始输出用 Record 绕过过滤，始终落盘。
//     Leveled: DEBUG<INFO<WARN<ERROR; entries below the configured level are filtered.
//     Raw output of external processes (frpc) uses Record to bypass filtering and is always
//     persisted.
//   - 按天分目录：<logsDir>/<YYYY-MM-DD>/{app,frpc}.log；跨零点自动新建当日目录与文件。
//     Day-partitioned: <logsDir>/<YYYY-MM-DD>/{app,frpc}.log, auto rollover at midnight.
//   - 两个实例：appFileLog（程序自身）/ frpcFileLog（frpc 子进程输出），互不干扰。
//     Two instances: appFileLog (the app itself) / frpcFileLog (frpc subprocess output).
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LogLevel 日志级别；数值越小越详细。
// LogLevel is the log severity; lower values are more verbose.
type LogLevel int32

const (
	// LevelDebug 最详细，含内部调试信息。 / Most verbose — internal debug info.
	LevelDebug LogLevel = iota
	// LevelInfo 常规运行信息（默认级别）。 / Normal runtime info (default level).
	LevelInfo
	// LevelWarn 需要注意但不影响运行的告警。 / Attention-worthy but non-fatal warnings.
	LevelWarn
	// LevelError 错误，可能导致功能不可用。 / Errors likely to break functionality.
	LevelError
)

// ParseLogLevel 把配置字符串解析为 LogLevel；无法识别或为空时回退 INFO。
// ParseLogLevel parses a config string into a LogLevel; unknown/empty falls back to INFO.
func ParseLogLevel(s string) LogLevel {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "DEBUG":
		return LevelDebug
	case "INFO", "":
		return LevelInfo
	case "WARN", "WARNING":
		return LevelWarn
	case "ERROR":
		return LevelError
	default:
		return LevelInfo
	}
}

// String 返回级别文本（用于日志行前缀）。
// String returns the level text used as a log-line prefix.
func (l LogLevel) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

// logEntry 单条待写日志。 / A single pending log entry.
type logEntry struct {
	ts    time.Time
	level LogLevel
	msg   string
}

// FileLogger 异步文件日志器。详见包注释。
// FileLogger is the async file logger (see package doc).
type FileLogger struct {
	name  string // 文件名前缀（不含日期与扩展名）/ file name prefix (no date/extension)
	dir   string // 基础日志目录 / base log directory
	ch    chan logEntry
	quit  chan struct{}
	wg    sync.WaitGroup
	once  sync.Once
	mu    sync.RWMutex // 保护 level（允许运行时调整级别）/ guards level (runtime-adjustable)
	level LogLevel
	wmu   sync.Mutex // 保护写缓冲（frpc 的 stdout/stderr 并发 Write）/ guards write buffer
	wbuf  []byte
	drops uint64 // 因通道满而丢弃的条目数（仅统计，关闭时写入 stderr 诊断）
}

// NewFileLogger 创建并启动一个异步日志器。
// NewFileLogger creates and starts an async logger.
func NewFileLogger(name, dir string, level LogLevel) *FileLogger {
	l := &FileLogger{
		name:  name,
		dir:   dir,
		level: level,
		ch:    make(chan logEntry, 4096),
		quit:  make(chan struct{}),
	}
	l.wg.Add(1)
	go l.run()
	return l
}

// SetLevel 运行时调整级别（线程安全）。
// SetLevel changes the level at runtime (thread-safe).
func (l *FileLogger) SetLevel(level LogLevel) {
	l.mu.Lock()
	l.level = level
	l.mu.Unlock()
}

func (l *FileLogger) getLevel() LogLevel {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.level
}

// run 后台写入循环：按天开文件、写行、定时 flush、退出排空。
// run is the background write loop: opens the day's file, writes lines, flushes periodically,
// and drains on exit.
func (l *FileLogger) run() {
	defer l.wg.Done()
	var f *os.File
	var bw *bufio.Writer
	var curDate string

	// openFor 确保当前日期的文件已打开；跨日则切换目录与文件。失败时回退到 stderr。
	// openFor ensures the file for the current date is open, rolling over at midnight; on
	// failure it falls back to stderr.
	openFor := func(t time.Time) bool {
		date := t.Format("2006-01-02")
		if date == curDate && f != nil {
			return true
		}
		if bw != nil {
			_ = bw.Flush()
		}
		if f != nil {
			_ = f.Sync()
			_ = f.Close()
		}
		folder := filepath.Join(l.dir, date)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "[%s] mkdir logs dir err: %v\n", l.name, err)
			f, bw, curDate = nil, nil, ""
			return false
		}
		path := filepath.Join(folder, l.name+".log")
		nf, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[%s] open log err: %v\n", l.name, err)
			f, bw, curDate = nil, nil, ""
			return false
		}
		f, bw = nf, bufio.NewWriter(nf)
		curDate = date
		return true
	}

	flush := func() {
		if bw != nil {
			_ = bw.Flush()
		}
		if f != nil {
			_ = f.Sync()
		}
	}

	writeEntry := func(e logEntry) {
		if openFor(e.ts) {
			fmt.Fprintf(bw, "%s [%s] %s\n", e.ts.Format("2006-01-02 15:04:05.000"), e.level.String(), e.msg)
		}
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case e := <-l.ch:
			writeEntry(e)
		case <-ticker.C:
			// 周期 flush，避免进程异常退出时丢失近 1 秒内的日志。
			// Periodic flush so a crash loses at most ~1s of recent logs.
			flush()
		case <-l.quit:
			// 排空剩余条目后关闭文件。
			// Drain remaining entries, then close the file.
			for {
				select {
				case e := <-l.ch:
					writeEntry(e)
				default:
					flush()
					if f != nil {
						_ = f.Close()
					}
					return
				}
			}
		}
	}
}

// log 非阻塞写入（带级别过滤）；通道满则丢弃并计数，确保永不阻塞调用方。
// log enqueues non-blockingly with level filtering; drops (and counts) if the channel is full
// so the caller is never blocked.
func (l *FileLogger) log(level LogLevel, msg string) {
	if level < l.getLevel() {
		return
	}
	e := logEntry{ts: time.Now(), level: level, msg: msg}
	select {
	case l.ch <- e:
	default:
		atomic.AddUint64(&l.drops, 1)
	}
}

// Record 绕过级别过滤强制记录一条（用于 frpc 外部进程的原始输出，始终落盘）。
// Record forces a write regardless of level (used for raw external frpc output, always persisted).
func (l *FileLogger) Record(msg string) {
	e := logEntry{ts: time.Now(), level: LevelInfo, msg: msg}
	select {
	case l.ch <- e:
	default:
		atomic.AddUint64(&l.drops, 1)
	}
}

// Debug/Info/Warn/Error 分级写入便捷方法。
// Debug/Info/Warn/Error are leveled convenience writers.
func (l *FileLogger) Debug(msg string) { l.log(LevelDebug, msg) }
func (l *FileLogger) Info(msg string)  { l.log(LevelInfo, msg) }
func (l *FileLogger) Warn(msg string)  { l.log(LevelWarn, msg) }
func (l *FileLogger) Error(msg string) { l.log(LevelError, msg) }

// Write 实现 io.Writer，供 frpc 子进程的 stdout/stderr 直接接入：按行拆分
// （保留半行直到遇见换行），每行以 Record 强制落盘（frpc 输出本身已含其自有级别，不做级别过滤）。
// Write implements io.Writer for frpc's stdout/stderr: it splits on newlines (buffering partial
// lines until a newline arrives) and Records each line (frpc keeps its own levels, so no filtering).
func (l *FileLogger) Write(p []byte) (int, error) {
	l.wmu.Lock()
	l.wbuf = append(l.wbuf, p...)
	for {
		idx := bytes.IndexByte(l.wbuf, '\n')
		if idx < 0 {
			break
		}
		line := strings.TrimRight(string(l.wbuf[:idx]), "\r")
		l.wbuf = l.wbuf[idx+1:]
		if line != "" {
			l.Record(line)
		}
	}
	l.wmu.Unlock()
	return len(p), nil
}

// Close 优雅关闭：排空并 flush 所有待写日志后返回（幂等）。
// Close shuts down gracefully: drains and flushes all pending entries, then returns (idempotent).
func (l *FileLogger) Close() {
	l.once.Do(func() {
		close(l.quit)
	})
	l.wg.Wait()
	if d := atomic.LoadUint64(&l.drops); d > 0 {
		fmt.Fprintf(os.Stderr, "[%s] log dropped %d entries (channel full)\n", l.name, d)
	}
}

// --- 全局日志器与初始化 / Global loggers and init ----------------------------------------------

var appFileLog *FileLogger  // 程序自身日志 / the app's own log
var frpcFileLog *FileLogger // frpc 子进程日志 / frpc subprocess log

// appLogLevel 当前生效的日志级别（来自 settings.json 的 log_level，默认 INFO）。
// appLogLevel is the active level (from settings.json log_level, default INFO).
var appLogLevel = "INFO"

// logsDir 返回日志根目录：
//   - Windows：程序所在目录的 logs（便携，随程序同目录）。
//     Windows: <exeDir>/logs (portable, colocated with the exe).
//   - 其它平台：遵循 XDG 规范，使用用户缓存目录下的 FrpGUI/logs。
//     Other platforms: follow the XDG convention, <UserCacheDir>/FrpGUI/logs.
func logsDir() string {
	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			return filepath.Join(filepath.Dir(exe), "logs")
		}
		return "logs"
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "FrpGUI", "logs")
}

// initLogging 初始化两个全局日志器（在 main 中、任何 pushAppLog 之前调用）。
// initLogging initializes the two global loggers (call from main, before any pushAppLog).
func initLogging(level LogLevel) {
	dir := logsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "create logs dir err: %v\n", err)
	}
	appFileLog = NewFileLogger("app", dir, level)
	frpcFileLog = NewFileLogger("frpc", dir, level)
	logAppInfo("日志系统已初始化 / logging initialized, level=" + level.String() + ", dir=" + dir)
}

// shutdownLogging 优雅关闭两个日志器（退出前调用，确保落盘）。
// shutdownLogging gracefully closes both loggers (call before exit to ensure flush).
func shutdownLogging() {
	if appFileLog != nil {
		appFileLog.Close()
	}
	if frpcFileLog != nil {
		frpcFileLog.Close()
	}
}

// --- 程序自身日志便捷转发（文件侧）。若日志器尚未初始化则安全跳过。 ---
// Convenience forwarders for the app's own log (file side); safe no-ops before init.
func logAppDebug(msg string) {
	if appFileLog != nil {
		appFileLog.Debug(msg)
	}
}
func logAppInfo(msg string) {
	if appFileLog != nil {
		appFileLog.Info(msg)
	}
}
func logAppWarn(msg string) {
	if appFileLog != nil {
		appFileLog.Warn(msg)
	}
}
func logAppError(msg string) {
	if appFileLog != nil {
		appFileLog.Error(msg)
	}
}
