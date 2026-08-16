// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestComputeSHA256 用两个已知向量验证哈希正确性（空串与 "abc"）。
// TestComputeSHA256 verifies hashing against two known vectors (empty and "abc").
func TestComputeSHA256(t *testing.T) {
	cases := []struct {
		content string
		want    string
	}{
		{"", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	}
	for _, c := range cases {
		f := filepath.Join(t.TempDir(), "f.bin")
		if err := os.WriteFile(f, []byte(c.content), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := computeSHA256(f)
		if err != nil {
			t.Fatalf("computeSHA256(%q): %v", c.content, err)
		}
		if got != c.want {
			t.Errorf("computeSHA256(%q) = %s, want %s", c.content, got, c.want)
		}
	}
}

// TestLoadPinnedHash 覆盖基准文件解析：缺失、纯哈希、sha256sum 形式、注释/空行、大小写归一。
// TestLoadPinnedHash covers baseline parsing: absent, bare hash, sha256sum form, comments/blank
// lines, and case normalization.
func TestLoadPinnedHash(t *testing.T) {
	dir := t.TempDir()

	// 缺失文件返回 ("", nil)。loadPinnedHash 会在传入的二进制路径后追加 ".sha256"，
	// 故这里传入 "nope"（对应 nope.sha256），该文件不存在即返回空。
	// Absent file returns ("", nil). loadPinnedHash appends ".sha256" to the passed binary
	// path, so we pass "nope" (→ nope.sha256), which doesn't exist → empty result.
	if h, err := loadPinnedHash(filepath.Join(dir, "nope")); h != "" || err != nil {
		t.Fatalf("absent: got %q err %v", h, err)
	}

	// 纯哈希（含大小写混合，应被小写化）。写入 a.sha256，但传入二进制路径 a。
	// Bare hash (mixed case, should be lowercased). Write a.sha256 but pass the binary path a.
	p1 := filepath.Join(dir, "a")
	os.WriteFile(p1+".sha256", []byte("AbC123DEF\n"), 0o644)
	if h, err := loadPinnedHash(p1); h != "abc123def" || err != nil {
		t.Fatalf("bare: got %q err %v", h, err)
	}

	// sha256sum 形式："hash  filename"。
	// sha256sum form: "hash  filename".
	p2 := filepath.Join(dir, "b")
	os.WriteFile(p2+".sha256", []byte("deadbeef  FrpGUI.exe\n"), 0o644)
	if h, err := loadPinnedHash(p2); h != "deadbeef" || err != nil {
		t.Fatalf("sha256sum form: got %q err %v", h, err)
	}

	// 注释与空行被跳过，取首个有效行。
	// Comments and blank lines are skipped; the first valid line wins.
	p3 := filepath.Join(dir, "c")
	os.WriteFile(p3+".sha256", []byte("# baseline\n\nfeedface\n"), 0o644)
	if h, err := loadPinnedHash(p3); h != "feedface" || err != nil {
		t.Fatalf("comment skip: got %q err %v", h, err)
	}
}

// TestFRPCIntegrityText 用注入的语言表验证四种结果的文案构造（不依赖磁盘上的语言包）。
// TestFRPCIntegrityText verifies the four result texts via an injected language table (no
// dependency on on-disk language packs).
func TestFRPCIntegrityText(t *testing.T) {
	saved := langStrings
	defer func() { langStrings = saved }()
	langStrings = map[string]string{
		"tool_frpc_no_pin":   "SHA256: %s (no baseline)",
		"tool_frpc_matched":  "SHA256: %s (ok)",
		"tool_frpc_mismatch": "WARN %s mismatch",
		"tool_frpc_err":      "err %s",
	}
	if got := frpcIntegrityText(FRPCIntegrity{Hash: "h1"}); got != "SHA256: h1 (no baseline)" {
		t.Errorf("no-pin: %q", got)
	}
	if got := frpcIntegrityText(FRPCIntegrity{Hash: "h2", HasPin: true, Matched: true}); got != "SHA256: h2 (ok)" {
		t.Errorf("matched: %q", got)
	}
	if got := frpcIntegrityText(FRPCIntegrity{Hash: "h3", HasPin: true, Matched: false}); got != "WARN h3 mismatch" {
		t.Errorf("mismatch: %q", got)
	}
	if got := frpcIntegrityText(FRPCIntegrity{Err: os.ErrNotExist}); got != "err file does not exist" {
		t.Errorf("err: %q", got)
	}
}
