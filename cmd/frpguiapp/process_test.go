// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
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
