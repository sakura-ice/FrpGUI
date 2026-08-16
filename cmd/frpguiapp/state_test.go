// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// state_test.go：纯解析/格式化辅助函数的确定性测试（阶段2：测试深度）。
// 这些函数把 int/string/列表/插件参数字典在「界面输入」与「配置模型」之间桥接，
// 任一解析错误都会让输入框或代理字段静默丢值，故需单测兜底。
// state_test.go: deterministic tests for the pure parse/format helpers. These bridge int/
// string/list/plugin-param between UI input and the config model; a parse bug silently drops
// a field, so they warrant unit coverage.

package main

import (
	"reflect"
	"testing"
)

// TestSplitJoinList 逗号/空白分隔列表的解析与拼接（空串→nil，去空白）。
// TestSplitJoinList: comma/whitespace list parse + join (empty→nil, trimmed).
func TestSplitJoinList(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a, b, c", []string{"a", "b", "c"}},
		{"  x ,y ", []string{"x", "y"}},
		{"single", []string{"single"}},
	}
	for _, c := range cases {
		if got := splitList(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitList(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	if got := joinList([]string{"a", "b"}); got != "a, b" {
		t.Errorf("joinList = %q, want \"a, b\"", got)
	}
	if got := joinList(nil); got != "" {
		t.Errorf("joinList(nil) = %q, want \"\"", got)
	}
}

// TestParsePortPortDisplay 端口解析（空/非法→0，0→空白）。
// TestParsePortPortDisplay: port parse (blank/invalid→0, 0→empty string).
func TestParsePortPortDisplay(t *testing.T) {
	if got := parsePort(""); got != 0 {
		t.Errorf("parsePort(\"\") = %d, want 0", got)
	}
	if got := parsePort("abc"); got != 0 {
		t.Errorf("parsePort(\"abc\") = %d, want 0", got)
	}
	if got := parsePort("7000"); got != 7000 {
		t.Errorf("parsePort(\"7000\") = %d, want 7000", got)
	}
	if got := portDisplay(0); got != "" {
		t.Errorf("portDisplay(0) = %q, want \"\"", got)
	}
	if got := portDisplay(7000); got != "7000" {
		t.Errorf("portDisplay(7000) = %q, want \"7000\"", got)
	}
}

// TestSplitJoinPluginParams 插件参数字典解析与往返（顺序无关）。
// TestSplitJoinPluginParams: plugin-param map parse + round-trip (order-independent).
func TestSplitJoinPluginParams(t *testing.T) {
	in := "localPath=/var/www, httpUser=su"
	got := splitPluginParams(in)
	want := map[string]string{"localPath": "/var/www", "httpUser": "su"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitPluginParams = %v, want %v", got, want)
	}
	// 往返一致性（join 排序后再次 split 应还原）
	joined := joinPluginParams(want)
	if !reflect.DeepEqual(splitPluginParams(joined), want) {
		t.Errorf("plugin params round trip mismatch: %q", joined)
	}
	if got := splitPluginParams(""); got != nil {
		t.Errorf("splitPluginParams(\"\") = %v, want nil", got)
	}
}
