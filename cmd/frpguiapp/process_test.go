// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestFindFrpcLocatesExtractedBinary 验证解压到子目录的 frpc 也能被定位，
// 覆盖用户把官方包解压为 frp_xxx 文件夹的常见场景。测试在临时目录注入伪 frpc，
// 通过 findFrpcInDir 直接断言，不再依赖运行环境是否恰好有 frpc。
// TestFindFrpcLocatesExtractedBinary verifies that an frpc extracted into a subdirectory is
// still located, covering the common case where the user unpacks the official archive into a
// frp_xxx folder. The test injects a fake frpc into a temp dir and asserts via findFrpcInDir,
// so it no longer depends on whether frpc happens to be present in the environment.
func TestFindFrpcLocatesExtractedBinary(t *testing.T) {
	dir := t.TempDir()
	// 把 frpc 放在子目录（模拟官方包解压为 frp_0.62.0_windows_amd64 这类文件夹）。
	// Put frpc in a subdir, simulating the official archive unpacked into an frp_xxx folder.
	sub := filepath.Join(dir, "frp_0.62.0_windows_amd64")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "frpc"
	if runtime.GOOS == "windows" {
		name = "frpc.exe"
	}
	bin := filepath.Join(sub, name)
	if err := os.WriteFile(bin, []byte("#!fake-frpc\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := findFrpcInDir(dir)
	if err != nil {
		t.Fatalf("findFrpcInDir failed: %v", err)
	}
	if got != bin {
		t.Errorf("findFrpcInDir = %q, want %q", got, bin)
	}
	t.Logf("found frpc at: %s", got)
}

// TestFormatFrpcLine 验证 frpc 原始行经规整后，界面统一缓冲所需的格式：
//  1. 去掉 ANSI 转义（frpc 默认带颜色码）；
//  2. 去掉行首「YYYY-MM-DD 」日期，仅留「HH:MM:SS.mmm …」，与 GUI 日志的 HH:MM:SS 前缀风格一致；
//  3. 既无 ANSI 也无日期的普通行原样保留。
//
// TestFormatFrpcLine verifies the normalization frpc raw lines need for the unified UI
// buffer: (1) strip ANSI escapes; (2) drop the leading "YYYY-MM-DD " date so only
// "HH:MM:SS.mmm …" remains, matching the GUI log's HH:MM:SS prefix style; (3) pass
// ordinary lines with neither ANSI nor a date through unchanged.
func TestFormatFrpcLine(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "ansi_and_date",
			in:   "\x1b[1;34m2026-08-17 01:23:45.678 [I] [proxy.go:123] [ssh] start proxy success\x1b[0m",
			want: "01:23:45.678 [I] [proxy.go:123] [ssh] start proxy success",
		},
		{
			name: "date_no_ansi",
			in:   "2026-08-17 01:23:45.678 [W] login failed",
			want: "01:23:45.678 [W] login failed",
		},
		{
			name: "ansi_no_date",
			in:   "\x1b[31merror: cannot connect\x1b[0m",
			want: "error: cannot connect",
		},
		{
			name: "plain_no_decoration",
			in:   "just a plain message",
			want: "just a plain message",
		},
		{
			name: "numeric_only_not_date",
			// 行首不是「YYYY-MM-DD 」格式（第 5、8 字符非短横线），不应误删。
			// The leading run is not a "YYYY-MM-DD " (chars 5 and 8 aren't '-'), so nothing is dropped.
			in:   "12345-67-89012 leftover",
			want: "12345-67-89012 leftover",
		},
		{
			name: "short_does_not_panic",
			in:   "ab",
			want: "ab",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := formatFrpcLine(c.in)
			if got != c.want {
				t.Errorf("formatFrpcLine(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// TestExitStatus 验证进程退出错误到状态代码的映射：
//   - 零错误 → 已停止；
//   - 非零错误 + 主动停止（Windows 下 Kill 必然非零）→ 已停止，而非误报「连接失败」；
//   - 非零错误 + 非主动停止（崩溃/异常）→ 连接失败。
//
// 这是修复「用户主动停止 frpc 后状态误报连接失败」的核心契约。
// TestExitStatus verifies the process-exit error → status-code mapping: a zero error and a
// non-zero error with an intentional stop both yield "stopped" (the latter fixes the
// Windows Kill→exit-code-1 mis-report of "conn_failed"); only a non-zero error without an
// intentional stop (a crash/abnormal exit) becomes "conn_failed".
func TestExitStatus(t *testing.T) {
	exitErr := &exec.ExitError{}
	cases := []struct {
		name        string
		err         error
		intentional bool
		want        string
	}{
		{name: "clean_exit", err: nil, intentional: false, want: "stopped"},
		{name: "clean_exit_intentional", err: nil, intentional: true, want: "stopped"},
		{name: "nonzero_intentional_stop", err: exitErr, intentional: true, want: "stopped"},
		{name: "nonzero_crash", err: exitErr, intentional: false, want: "conn_failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := exitStatus(c.err, c.intentional)
			if got != c.want {
				t.Errorf("exitStatus(err=%v, intentional=%v) = %q, want %q", c.err, c.intentional, got, c.want)
			}
		})
	}
}
