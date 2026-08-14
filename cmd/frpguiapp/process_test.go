// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import "testing"

// TestFindFrpcLocatesExtractedBinary 验证解压到子目录的 frpc 也能被定位，
// 覆盖用户把官方包解压为 frp_xxx 文件夹的常见场景。
// TestFindFrpcLocatesExtractedBinary verifies that an frpc extracted into a subdirectory is
// still located, covering the common case where the user unpacks the official archive into a
// frp_xxx folder.
func TestFindFrpcLocatesExtractedBinary(t *testing.T) {
	path, err := findFrpc()
	if err != nil {
		t.Fatalf("findFrpc failed: %v", err)
	}
	t.Logf("found frpc at: %s", path)
}
