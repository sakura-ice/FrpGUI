// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// logbuf_test.go：统一日志缓冲契约的回归测试。
// 重点守住用户提出的行为：GUI 日志与 frpc 日志混在同一个「按到达顺序追加」的缓冲里，
// 界面通过 logLinesSnapshot() 直接按序渲染，不再按来源拼接、也不再按时间重算。
// 因此这里断言快照是「保序的副本」——一旦有人把缓冲拆回两个源、或在渲染时重排，
// 这份契约就会被打破。
// logbuf_test.go: regression tests for the unified log buffer contract.
// The key behavior the user asked for: GUI and frpc logs live in one arrival-ordered
// buffer, and the panel renders it straight from logLinesSnapshot() — no per-source
// concatenation, no recompute. We assert the snapshot is an order-preserving copy; if
// someone splits the buffer back into two sources or re-sorts at render time, this breaks.

package main

import (
	"testing"
)

// TestLogLinesSnapshotOrderPreserving 验证快照是保序副本：顺序一致、且独立于原缓冲
// （改副本不影响原缓冲，避免渲染路径误改日志）。
// TestLogLinesSnapshotOrderPreserving verifies the snapshot is an order-preserving copy:
// same order as the buffer, and independent of it (mutating the copy must not mutate the
// source, so the render path can't corrupt the log).
func TestLogLinesSnapshotOrderPreserving(t *testing.T) {
	// 还原：测试隔离全局缓冲。
	// Restore: isolate the global buffer for the test.
	orig := appState.logLines
	defer func() { appState.logLines = orig }()

	// 模拟 GUI 行（带 HH:MM:SS 前缀）与 frpc 行（HH:MM:SS.mmm）交错按到达顺序进入同一缓冲。
	// Simulate GUI lines (HH:MM:SS prefix) and frpc lines (HH:MM:SS.mmm) interleaved into
	// the same buffer in arrival order.
	appState.logLines = []string{
		"01:00:00 starting gui",
		"01:00:00.123 [I] frpc boot",
		"01:00:01 gui event",
		"01:00:01.456 [W] frpc warn",
	}

	snap := logLinesSnapshot()

	// 顺序必须一致（不再按来源分组）。
	// Order must match (no longer grouped by source).
	if len(snap) != len(appState.logLines) {
		t.Fatalf("snapshot length = %d, want %d", len(snap), len(appState.logLines))
	}
	for i := range appState.logLines {
		if snap[i] != appState.logLines[i] {
			t.Errorf("snapshot[%d] = %q, want %q (order broken or regrouped)", i, snap[i], appState.logLines[i])
		}
	}

	// 副本独立：改快照不应影响原缓冲。
	// Independence: mutating the snapshot must not affect the source buffer.
	snap[0] = "TAMPERED"
	if appState.logLines[0] == "TAMPERED" {
		t.Errorf("logLinesSnapshot returned the backing slice, not a copy (mutation leaked)")
	}
}
