// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// config_test.go：配置模型与 TOML 往返的确定性测试（阶段2：测试深度）。
// 重点验证「写盘→读回」无损，尤其是自定义 Proxy.MarshalTOML/UnmarshalTOML 的
// 插件参数扁平化（plugin_<k>）与 healthCheck 子表还原——这些是最容易在重构中悄悄丢字段的地方。
// config_test.go: deterministic tests for the config model and TOML round-trip.
// Focus: write→read losslessness, especially the custom Proxy TOML (plugin_<k> flattening
// and healthCheck sub-table) — the spots most likely to silently drop fields during refactors.

package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sampleConfig 构造一份覆盖服务端全部常见字段与 8 类代理（含插件与 healthCheck）的配置，
// 作为往返测试的输入基准。
// sampleConfig builds a config exercising all common server fields and all 8 proxy types
// (plus plugin params and healthCheck) as the round-trip baseline.
func sampleConfig() Config {
	return Config{
		ServerAddr: "frp.example.com",
		ServerPort: 7000,
		Auth: Auth{
			Method:            "oidc",
			Token:             "secret-token",
			OidcClientId:      "cid",
			OidcClientSecret:  "csecret",
			OidcAudience:      "aud",
			OidcTokenEndpoint: "https://idp/token",
			OidcScope:         "openid",
		},
		User:              "alice",
		TLS:               TLS{Enable: true, CertFile: "/c.pem", KeyFile: "/k.pem", TrustedCaFile: "/ca.pem", ServerName: "svc"},
		Transport:         Transport{Protocol: "kcp", PoolCount: 5, HeartbeatInterval: 30, HeartbeatTimeout: 90, DialServerTimeout: 10, DialServerKeepAlive: 15, ConnectServerLocalIP: "192.168.1.2", ProxyURL: "socks5://x"},
		LoginFailExit:     true,
		DNSServer:         "8.8.8.8",
		NatHoleStunServer: "stun.eve",
		Admin:             Admin{Addr: "127.0.0.1", Port: 7400, User: "admin", Pwd: "pw"},
		Start:             "web,ssh",
		Metadatas:         map[string]string{"k": "v", "env": "prod"},
		Proxies: []Proxy{
			{Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 6000, UseCompression: true, UseEncryption: true, HealthCheck: HealthCheck{Type: "tcp", Interval: 10, Timeout: 3, MaxFailed: 3}},
			{Name: "web", Type: "http", LocalPort: 80, CustomDomains: []string{"a.com", "b.com"}, Subdomain: "web", Locations: "/,/api", UseCompression: true, HTTPUser: "u", HTTPPwd: "p", HostHeaderRewrite: "a.com", Group: "g", GroupKey: "gk"},
			{Name: "dns", Type: "udp", LocalPort: 53, RemotePort: 6001},
			{Name: "stcp-s", Type: "stcp", Role: "server", SK: "sk1", AllowUsers: []string{"user1", "user2"}},
			{Name: "stcp-v", Type: "stcp", Role: "visitor", ServerName: "stcp-s", SK: "sk1"},
			{Name: "xtcp-s", Type: "xtcp", Role: "server", SK: "sk2", AllowUsers: []string{"u3"}},
			{Name: "xtcp-v", Type: "xtcp", Role: "visitor", ServerName: "xtcp-s", SK: "sk2"},
			{Name: "mq", Type: "tcpmux", LocalPort: 1883, Multiplexing: "httpconnect", CustomDomains: []string{"mq.example.com"}, Subdomain: "mq"},
			{Name: "game", Type: "sudp", LocalPort: 1000, RemotePort: 7001, SK: "sk3"},
			{Name: "sf", Type: "tcp", LocalPort: 8080, RemotePort: 8081, Plugin: "static_file", PluginParams: map[string]string{"localPath": "/var/www", "httpUser": "su", "httpPasswd": "sp"}},
		},
	}
}

// TestConfigRoundTrip 验证完整配置经 SaveConfig→LoadConfig 后逐字段无损。
// TestConfigRoundTrip verifies a full config survives SaveConfig→LoadConfig unchanged field by field.
func TestConfigRoundTrip(t *testing.T) {
	src := sampleConfig()
	dir := t.TempDir()
	p := filepath.Join(dir, "frpc.toml")
	if err := SaveConfig(p, src); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	got, loaded, err := LoadConfig(p)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !loaded {
		t.Fatal("expected loaded=true")
	}
	if !reflect.DeepEqual(src, got) {
		t.Errorf("round-trip mismatch\n--- src ---\n%+v\n--- got ---\n%+v", src, got)
	}
}

// TestProxyOnlyNonEmptyEmitted 验证最小代理只输出 name/type，不写一堆零值字段，
// 从而 frpc.toml 干净、diff 可读。
// TestProxyOnlyNonEmptyEmitted verifies a minimal proxy emits only name/type, keeping the
// frpc.toml clean and diff-friendly.
func TestProxyOnlyNonEmptyEmitted(t *testing.T) {
	p := Proxy{Name: "min", Type: "tcp"}
	b, err := p.MarshalTOML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, k := range []string{"localIP", "remotePort", "localPort", "plugin", "healthCheck", "useCompression", "useEncryption"} {
		if strings.Contains(s, k) {
			t.Errorf("unexpected key %q in minimal proxy TOML:\n%s", k, s)
		}
	}
	if !strings.Contains(s, "name = 'min'") {
		t.Errorf("missing name in:\n%s", s)
	}
	if !strings.Contains(s, "type = 'tcp'") {
		t.Errorf("missing type in:\n%s", s)
	}
}

// TestProxyPluginFlattenRoundTrip 验证插件参数被扁平化为 plugin_<k> 且能还原。
// TestProxyPluginFlattenRoundTrip verifies plugin params flatten to plugin_<k> and restore.
func TestProxyPluginFlattenRoundTrip(t *testing.T) {
	p := Proxy{Name: "sf", Type: "tcp", LocalPort: 8080, Plugin: "static_file",
		PluginParams: map[string]string{"localPath": "/var/www", "httpUser": "su", "httpPasswd": "sp"}}
	b, _ := p.MarshalTOML()
	s := string(b)
	if !strings.Contains(s, "plugin = 'static_file'") {
		t.Errorf("missing plugin field:\n%s", s)
	}
	for _, k := range []string{"plugin_localPath", "plugin_httpUser", "plugin_httpPasswd"} {
		if !strings.Contains(s, k) {
			t.Errorf("plugin param not flattened (%q):\n%s", k, s)
		}
	}
	var got Proxy
	if err := got.UnmarshalTOML(b); err != nil {
		t.Fatal(err)
	}
	if got.Plugin != "static_file" {
		t.Errorf("plugin lost: %q", got.Plugin)
	}
	if !reflect.DeepEqual(got.PluginParams, p.PluginParams) {
		t.Errorf("plugin params mismatch: got %v want %v", got.PluginParams, p.PluginParams)
	}
}

// TestProxyHealthCheckRoundTrip 验证 healthCheck 子表经 TOML 往返无损。
// TestProxyHealthCheckRoundTrip verifies the healthCheck sub-table survives a TOML round-trip.
func TestProxyHealthCheckRoundTrip(t *testing.T) {
	p := Proxy{Name: "ssh", Type: "tcp", LocalPort: 22,
		HealthCheck: HealthCheck{Type: "tcp", Interval: 10, Timeout: 3, MaxFailed: 3}}
	b, _ := p.MarshalTOML()
	var got Proxy
	if err := got.UnmarshalTOML(b); err != nil {
		t.Fatal(err)
	}
	if got.HealthCheck != p.HealthCheck {
		t.Errorf("healthCheck mismatch: got %+v want %+v", got.HealthCheck, p.HealthCheck)
	}
}

// TestDefaultConfig 验证默认配置合理性（首次启动直接生成可用 frpc.toml）。
// TestDefaultConfig sanity-checks the default config used to generate frpc.toml on first launch.
func TestDefaultConfig(t *testing.T) {
	d := DefaultConfig()
	if d.ServerAddr != "127.0.0.1" || d.ServerPort != 7000 {
		t.Errorf("default server wrong: %+v", d)
	}
	if d.Auth.Method != "token" {
		t.Errorf("default auth method = %q want token", d.Auth.Method)
	}
}
