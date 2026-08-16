// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"testing"
)

// TestClearCredentialsProfile 验证单预设凭据清除：敏感字段置空、结构与其余字段保留、
// 其它预设不受影响；当前激活预设还会同步重载进内存（putConfig）。
// TestClearCredentialsProfile verifies per-profile clearing: sensitive fields blanked, structure
// and other fields kept, other profiles untouched; the active profile is also reloaded into
// memory (putConfig).
func TestClearCredentialsProfile(t *testing.T) {
	dir := t.TempDir()
	profileDir = dir
	activeProfile = "default"

	// 写入带凭据的 default 预设，以及一个含凭据的 work 预设（用于验证互不影响）。
	// Write a credentialed "default" profile plus a credentialed "work" profile (to prove
	// they don't affect each other).
	def := DefaultConfig()
	def.ServerAddr = "1.2.3.4" // 用于验证非敏感字段被保留 / proves non-secret fields survive
	def.Auth.Token = "tok-default"
	def.Auth.OidcClientSecret = "oidc-default"
	def.Admin.Pwd = "pwd-default"
	def.Proxies = []Proxy{{Name: "p1", Type: "tcp", SK: "sk-default", HTTPPwd: "hp-default", GroupKey: "gk-default"}}
	if err := SaveConfig(profileFilePath("default"), def); err != nil {
		t.Fatal(err)
	}
	work := DefaultConfig()
	work.Auth.Token = "tok-work"
	if err := SaveConfig(profileFilePath("work"), work); err != nil {
		t.Fatal(err)
	}

	changed, err := ClearCredentialsProfile("default")
	if !changed || err != nil {
		t.Fatalf("changed=%v err=%v", changed, err)
	}

	// default：敏感字段清空，ServerAddr 保留。
	// default: secrets blanked, ServerAddr retained.
	re, _, err := LoadConfig(profileFilePath("default"))
	if err != nil {
		t.Fatal(err)
	}
	if re.Auth.Token != "" || re.Auth.OidcClientSecret != "" || re.Admin.Pwd != "" {
		t.Errorf("default auth not cleared: %+v", re.Auth)
	}
	if re.ServerAddr != "1.2.3.4" {
		t.Errorf("non-secret field lost: ServerAddr=%q", re.ServerAddr)
	}
	if len(re.Proxies) != 1 || re.Proxies[0].SK != "" || re.Proxies[0].HTTPPwd != "" || re.Proxies[0].GroupKey != "" {
		t.Errorf("proxy secrets not cleared: %+v", re.Proxies)
	}
	if re.Proxies[0].Name != "p1" || re.Proxies[0].Type != "tcp" {
		t.Errorf("proxy structure lost: %+v", re.Proxies[0])
	}

	// work：不受影响，仍含原 token。
	// work: untouched, still holds its original token.
	wk, _, _ := LoadConfig(profileFilePath("work"))
	if wk.Auth.Token != "tok-work" {
		t.Errorf("work profile wrongly modified: token=%q", wk.Auth.Token)
	}

	// 内存中的激活配置也应被同步清空（putConfig 路径）。
	// The in-memory active config must also be blanked (putConfig path).
	g := getConfig()
	if g.Auth.Token != "" {
		t.Errorf("in-memory active config not cleared: token=%q", g.Auth.Token)
	}
}

// TestClearCredentialsAll 验证一次性清空所有预设。
// TestClearCredentialsAll verifies clearing every profile at once.
func TestClearCredentialsAll(t *testing.T) {
	dir := t.TempDir()
	profileDir = dir
	activeProfile = "default"

	for _, name := range []string{"default", "a", "b"} {
		c := DefaultConfig()
		c.Auth.Token = "tok-" + name
		c.Proxies = []Proxy{{Name: "x", Type: "udp", SK: "sk-" + name}}
		if err := SaveConfig(profileFilePath(name), c); err != nil {
			t.Fatal(err)
		}
	}

	n, err := ClearCredentialsAll()
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("cleared count = %d, want 3", n)
	}
	for _, name := range []string{"default", "a", "b"} {
		re, _, err := LoadConfig(profileFilePath(name))
		if err != nil {
			t.Fatal(err)
		}
		if re.Auth.Token != "" || re.Proxies[0].SK != "" {
			t.Errorf("profile %q not cleared: %+v", name, re)
		}
	}
}

// TestClearCredentialsPluginParams 验证插件参数中的凭据键被清空、非密钥键保留。
// TestClearCredentialsPluginParams verifies credential plugin-param keys are blanked while
// non-secret keys survive.
func TestClearCredentialsPluginParams(t *testing.T) {
	dir := t.TempDir()
	profileDir = dir
	activeProfile = "default"
	c := DefaultConfig()
	c.Proxies = []Proxy{{
		Name:         "web",
		Type:         "http",
		Plugin:       "static_file",
		PluginParams: map[string]string{"plugin_password": "hunter2", "plugin_token": "t", "localPath": "/srv"},
	}}
	if err := SaveConfig(profileFilePath("default"), c); err != nil {
		t.Fatal(err)
	}
	if _, err := ClearCredentialsProfile("default"); err != nil {
		t.Fatal(err)
	}
	re, _, _ := LoadConfig(profileFilePath("default"))
	pp := re.Proxies[0].PluginParams
	if pp["plugin_password"] != "" || pp["plugin_token"] != "" {
		t.Errorf("plugin credentials not cleared: %v", pp)
	}
	if pp["localPath"] != "/srv" {
		t.Errorf("non-secret plugin param wrongly cleared: %v", pp)
	}
}

// TestIsSecretParamKey 验证凭据键判定：命中常见密钥键、不误伤 localPath/task_name 等。
// TestIsSecretParamKey verifies the credential-key matcher: hits common secret keys, no
// false positives on localPath/task_name etc.
func TestIsSecretParamKey(t *testing.T) {
	secret := []string{"plugin_password", "plugin_token", "api_key", "auth", "credential", "my_sk", "secret_key"}
	plain := []string{"localPath", "remote_port", "local_ip", "task_name", "disk_path", "mykeyboard", "httpPwd"}
	for _, k := range secret {
		if !isSecretParamKey(k) {
			t.Errorf("should be secret: %q", k)
		}
	}
	for _, k := range plain {
		if isSecretParamKey(k) {
			t.Errorf("false positive: %q", k)
		}
	}
}

// TestSanitizeFileName 验证文件名净化：剥离目录成分与 ".."，杜绝穿越。
// TestSanitizeFileName verifies filename sanitization strips directory parts and "..".
func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"../../evil": "evil",
		"a/b/c":      "c",
		"../x.toml":  "x.toml",
		"normal.txt": "normal.txt",
		"dir\\sub":   "sub",
		"/abs/path":  "path",
	}
	for in, want := range cases {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
