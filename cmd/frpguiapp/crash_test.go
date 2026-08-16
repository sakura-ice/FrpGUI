// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestCrashReportContent 验证崩溃报告含关键信息（panic 值、GOOS、堆栈）。
// TestCrashReportContent verifies the crash report carries the essentials (panic value, GOOS, stack).
func TestCrashReportContent(t *testing.T) {
	rep := crashReport("unit.test", "boom")
	for _, want := range []string{"unit.test", "boom", "GOOS:", "Stack:"} {
		if !strings.Contains(rep, want) {
			t.Errorf("crash report missing %q\n---\n%s", want, rep)
		}
	}
}

// TestWriteCrashLog 验证崩溃堆栈被落盘到指定目录，且内容含 panic 值（用临时目录隔离）。
// TestWriteCrashLog verifies the crash stack is persisted to the target dir and contains the
// panic value (sandboxed to a temp dir).
func TestWriteCrashLog(t *testing.T) {
	dir := t.TempDir()
	orig := crashLogDirFn
	crashLogDirFn = func() string { return dir }
	defer func() { crashLogDirFn = orig }()

	writeCrashLog("unit.test", "kaboom")

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read crash dir: %v", err)
	}
	var found string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "crash-") && strings.HasSuffix(e.Name(), ".log") {
			found = e.Name()
		}
	}
	if found == "" {
		t.Fatalf("no crash-*.log written in %s", dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, found))
	if err != nil {
		t.Fatalf("read crash log: %v", err)
	}
	if !strings.Contains(string(data), "kaboom") {
		t.Errorf("crash log missing panic value:\n%s", string(data))
	}
}

// TestRecoverPanicNoPropagate 验证后台 goroutine 的 panic 被 recoverPanic 拦下，
// 不会向上传播导致测试（进程）崩溃。
// TestRecoverPanicNoPropagate verifies a goroutine panic is caught by recoverPanic and does not
// propagate (which would crash the test process).
func TestRecoverPanicNoPropagate(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer recoverPanic("unit.goroutine")
		panic("explode")
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("goroutine did not finish — panic likely propagated")
	}
}

// TestCrashLogConcurrentWrites 验证多个 goroutine 同时崩溃时 writeCrashLog 不 panic
// （crashMu 串行化；本测试在 -race 下运行以确认无数据竞争）。
// TestCrashLogConcurrentWrites verifies concurrent crash logging doesn't panic (crashMu
// serializes; run under -race to confirm no data race).
func TestCrashLogConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	orig := crashLogDirFn
	crashLogDirFn = func() string { return dir }
	defer func() { crashLogDirFn = orig }()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			writeCrashLog("concurrent", n)
		}(i)
	}
	wg.Wait()

	entries, _ := os.ReadDir(dir)
	if len(entries) != 8 {
		t.Errorf("expected 8 crash logs, got %d", len(entries))
	}
}
