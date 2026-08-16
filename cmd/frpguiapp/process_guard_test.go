// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// process_guard_test.go：frpc 子进程管理器的守卫行为测试（阶段2：测试深度）。
// 仅测「未启动」状态下的确定性守卫（不真正拉起 frpc，避免依赖外部二进制）；
// 真正的启动/停止集成由手动与 CI 跨平台构建共同保证。
// process_guard_test.go: guard-behavior tests for the frpc subprocess manager. Only the
// deterministic "not running" guards are covered here (no real frpc launch, so no external
// binary dependency); actual start/stop integration is covered by manual runs + CI cross-build.

package main

import "testing"

// TestFrpcManagerGuards 验证全新管理器处于 stopped、Stop 在非运行态报错。
// TestFrpcManagerGuards verifies a fresh manager is stopped and Stop errors when not running.
func TestFrpcManagerGuards(t *testing.T) {
	if frpc.IsRunning() {
		t.Fatal("fresh manager should not be running")
	}
	if frpc.StatusCode() != "stopped" {
		t.Errorf("initial status = %q, want stopped", frpc.StatusCode())
	}
	if err := frpc.Stop(); err == nil {
		t.Error("Stop on a non-running manager should return an error")
	}
}
