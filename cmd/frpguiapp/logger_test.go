// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestFileLogger_BasicAndLevels(t *testing.T) {
	dir := t.TempDir()
	l := NewFileLogger("app", dir, LevelWarn) // 仅 WARN/ERROR 落盘
	l.Info("should-be-filtered")
	l.Warn("warned")
	l.Error("errored")
	l.Debug("debug-filtered")
	l.Record("raw-record") // Record 绕过级别，始终记录
	l.Close()

	month := time.Now().Format("2006-01")
	day := time.Now().Format("2006-01-02")
	path := filepath.Join(dir, month, "app-"+day+".log")
	content := readFile(t, path)

	for _, want := range []string{"[WARN] warned", "[ERROR] errored", "raw-record"} {
		if !strings.Contains(content, want) {
			t.Errorf("missing %q in:\n%s", want, content)
		}
	}
	for _, dont := range []string{"should-be-filtered", "debug-filtered"} {
		if strings.Contains(content, dont) {
			t.Errorf("unexpected %q in:\n%s", dont, content)
		}
	}
}

func TestFileLogger_DailyFolderAndDrain(t *testing.T) {
	dir := t.TempDir()
	l := NewFileLogger("frpc", dir, LevelDebug)
	for i := 0; i < 50; i++ {
		l.Info("line")
	}
	l.Close() // 必须排空通道后再返回

	month := time.Now().Format("2006-01")
	day := time.Now().Format("2006-01-02")
	path := filepath.Join(dir, month, "frpc-"+day+".log")
	content := readFile(t, path)
	if cnt := strings.Count(content, "line"); cnt != 50 {
		t.Errorf("expected 50 lines, got %d", cnt)
	}
}

func TestParseLogLevel(t *testing.T) {
	cases := map[string]LogLevel{
		"debug":   LevelDebug,
		"INFO":    LevelInfo,
		"":        LevelInfo,
		"warn":    LevelWarn,
		"warning": LevelWarn,
		"ERROR":   LevelError,
		"unknown": LevelInfo,
	}
	for in, want := range cases {
		if got := ParseLogLevel(in); got != want {
			t.Errorf("ParseLogLevel(%q)=%v want %v", in, got, want)
		}
	}
}
