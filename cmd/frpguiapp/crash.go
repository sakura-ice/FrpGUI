// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// crash.go：崩溃可观测——把未捕获的 panic 堆栈落盘到日志目录，降低用户支持成本。
//
// 设计要点 / Design：
//   - 程序内有两个崩溃层面：其一是在 Shirei 帧回调里发生的 panic，由 main.go 的帧循环
//     recover 捕获（置 framePanic 后只渲染错误提示），本文件负责把它也写成崩溃日志；
//     其二是后台 goroutine（网络测试、frpc 泵/等待）里发生的 panic，Go 默认会让整个
//     进程崩溃且只打到 stderr，这里用 recoverPanic 把这类 panic 拦下并落盘，避免进程整体
//     崩溃，同时把证据留下来。
//   - writeCrashLog 写入 <logsDir>/crash-<ts>.log，含时间、位置、构建信息（版本/commit/
//     GOOS/GOARCH）与完整堆栈；同一时刻多 goroutine 同时崩溃时由 crashMu 串行化，避免日志
//     错乱。崩溃日志写盘失败（如磁盘只读）时静默降级到 stderr，不影响主流程。
//
// There are two crash surfaces: (1) a panic inside a Shirei frame callback, caught by the
// frame-loop recover in main.go (which sets framePanic and renders only an error notice) — this
// file also persists it as a crash log; (2) a panic inside a background goroutine (net tests,
// frpc pump/wait) which by default crashes the whole process and only hits stderr — recoverPanic
// here catches it, persists it, and keeps the process alive. writeCrashLog writes
// <logsDir>/crash-<ts>.log with the time, location, build info (version/commit/GOOS/GOARCH) and
// full stack; crashMu serializes concurrent crashes so the log isn't garbled. If the write fails
// (e.g. read-only disk) it degrades silently to stderr.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// crashLogDirFn 解析崩溃日志目录；默认用 logsDir()，测试可覆盖到临时目录以保证用例隔离。
// crashLogDirFn resolves the crash-log directory; defaults to logsDir() but is overridable in
// tests so cases stay sandboxed.
var crashLogDirFn = logsDir

// crashMu 串行化崩溃日志写入，避免多个 goroutine 同时崩溃时日志内容交错。
// crashMu serializes crash-log writes so simultaneous goroutine crashes don't interleave.
var crashMu sync.Mutex

// crashSeq 为进程内的崩溃序号，保证同一毫秒内多处同时崩溃时文件名不互相覆盖
// （否则多 goroutine 同时 panic 会丢失彼此的堆栈）。
// crashSeq is an in-process crash sequence so simultaneous crashes in the same millisecond
// don't overwrite each other (otherwise concurrent goroutine panics would lose each other's
// stacks).
var crashSeq int64

// crashReport 构建一份人类可读的崩溃报告（纯文本，便于复制提交支持）。
// crashReport builds a human-readable crash report (plain text, easy to copy into a support
// ticket).
func crashReport(where string, r interface{}) string {
	var b strings.Builder
	b.WriteString("FrpGUI crash report\n")
	b.WriteString("Time:    " + time.Now().Format(time.RFC3339) + "\n")
	b.WriteString("Where:   " + where + "\n")
	b.WriteString("Panic:   " + fmt.Sprintf("%v", r) + "\n")
	b.WriteString("GOOS:    " + runtime.GOOS + "\n")
	b.WriteString("GOARCH:  " + runtime.GOARCH + "\n")
	b.WriteString("Go:      " + runtime.Version() + "\n")
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			b.WriteString("Version: " + v + "\n")
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision", "vcs.time", "vcs.modified":
				b.WriteString(s.Key + ": " + s.Value + "\n")
			}
		}
	}
	b.WriteString("\nStack:\n")
	buf := make([]byte, 1<<16)
	n := runtime.Stack(buf, false)
	b.Write(buf[:n])
	return b.String()
}

// writeCrashLog 把一次崩溃落盘到 <crashLogDirFn()>/crash-<ts>.log，并同步打到 stderr。
// 任何一步失败都静默降级（仅 stderr），绝不让崩溃日志逻辑本身引发二次崩溃。
// writeCrashLog persists one crash to <crashLogDirFn()>/crash-<ts>.log and mirrors it to stderr.
// Every step degrades silently (stderr only) so the crash-logging logic can never itself trigger
// a second crash.
func writeCrashLog(where string, r interface{}) {
	report := crashReport(where, r)
	// 无论如何都把堆栈打到 stderr，确保即使落盘失败也有迹可寻。
	// Always mirror the stack to stderr so it's not lost even if the file write fails.
	fmt.Fprintf(os.Stderr, "[FATAL] %s: %v\n%s\n", where, r, report)

	crashMu.Lock()
	defer crashMu.Unlock()
	dir := crashLogDirFn()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	ts := time.Now()
	seq := atomic.AddInt64(&crashSeq, 1)
	name := fmt.Sprintf("crash-%s-%d.log", ts.Format("20060102-150405.000"), seq)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[FATAL] write crash log failed: %v (target %s)\n", err, path)
		return
	}
	fmt.Fprintf(os.Stderr, "[FATAL] crash log written: %s\n", path)
}

// recoverPanic 供后台 goroutine 用 defer 调用：捕获 panic 并落盘，但不重新抛出——
// 在 goroutine 里重新 panic 仍会让整个进程崩溃，所以这里只记录、让 goroutine 安静退出。
// 帧循环等需要「捕获后继续」的场景请直接用 writeCrashLog + 自身的恢复逻辑。
// recoverPanic is meant to be deferred inside background goroutines: it catches the panic, logs
// it, but does NOT re-throw — re-panicking inside a goroutine would still crash the whole process,
// so here we only record and let the goroutine exit quietly. For "catch then continue" cases
// (e.g. the frame loop), call writeCrashLog together with your own recovery logic instead.
func recoverPanic(where string) {
	if r := recover(); r != nil {
		writeCrashLog(where, r)
	}
}
