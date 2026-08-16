// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// secretConfig 构造一份含各类凭证的配置，用于验证脱敏。
// secretConfig builds a config carrying several kinds of credentials to verify redaction.
func secretConfig() Config {
	return Config{
		ServerAddr: "example.com",
		ServerPort: 7000,
		Auth: Auth{
			Method:           "token",
			Token:            "super-secret-token",
			OidcClientSecret: "oidc-secret",
		},
		Admin: Admin{
			User: "admin",
			Pwd:  "admin-pwd",
		},
		Proxies: []Proxy{
			{
				Name:         "ssh",
				Type:         "tcp",
				LocalPort:    22,
				SK:           "proxy-sk",
				HTTPPwd:      "http-pwd",
				GroupKey:     "group-key",
				PluginParams: map[string]string{"localPath": "/tmp"},
			},
		},
	}
}

// TestRedactConfig 验证敏感字段被脱敏，且原配置不被改动、非敏感字段保留。
// TestRedactConfig verifies secrets are masked, the original is untouched, and non-secrets remain.
func TestRedactConfig(t *testing.T) {
	orig := secretConfig()
	red := redactConfig(orig)

	if red.Auth.Token != redactedMask {
		t.Errorf("Auth.Token not redacted: %q", red.Auth.Token)
	}
	if red.Auth.OidcClientSecret != redactedMask {
		t.Errorf("Auth.OidcClientSecret not redacted: %q", red.Auth.OidcClientSecret)
	}
	if red.Admin.Pwd != redactedMask {
		t.Errorf("Admin.Pwd not redacted: %q", red.Admin.Pwd)
	}
	if red.Proxies[0].SK != redactedMask {
		t.Errorf("Proxy.SK not redacted: %q", red.Proxies[0].SK)
	}
	if red.Proxies[0].HTTPPwd != redactedMask {
		t.Errorf("Proxy.HTTPPwd not redacted: %q", red.Proxies[0].HTTPPwd)
	}
	if red.Proxies[0].GroupKey != redactedMask {
		t.Errorf("Proxy.GroupKey not redacted: %q", red.Proxies[0].GroupKey)
	}

	// 非敏感字段保留 / non-secrets preserved
	if red.ServerAddr != "example.com" {
		t.Errorf("ServerAddr changed: %q", red.ServerAddr)
	}
	if red.Auth.Method != "token" {
		t.Errorf("Auth.Method changed: %q", red.Auth.Method)
	}
	if red.Proxies[0].PluginParams["localPath"] != "/tmp" {
		t.Errorf("PluginParams mutated: %v", red.Proxies[0].PluginParams)
	}

	// 原配置未被改动 / original untouched
	if orig.Auth.Token != "super-secret-token" {
		t.Errorf("original Auth.Token mutated: %q", orig.Auth.Token)
	}
	if orig.Proxies[0].SK != "proxy-sk" {
		t.Errorf("original Proxy.SK mutated: %q", orig.Proxies[0].SK)
	}
}

// TestExportDiagnostics 验证诊断包生成、包含预期条目、且配置已脱敏。
// TestExportDiagnostics verifies the bundle is produced with expected entries and a redacted config.
func TestExportDiagnostics(t *testing.T) {
	putConfig(secretConfig())
	dest := filepath.Join(t.TempDir(), "diag.zip")

	if err := exportDiagnostics(dest); err != nil {
		t.Fatalf("exportDiagnostics: %v", err)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("zip not created: %v", err)
	}

	zr, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()

	want := map[string]bool{
		"build-info.txt":     false,
		"frpc.redacted.toml": false,
	}
	sawRedactedSecret := false
	for _, f := range zr.File {
		if f.Name == "build-info.txt" || f.Name == "frpc.redacted.toml" {
			want[f.Name] = true
		}
		if f.Name == "frpc.redacted.toml" {
			rc, _ := f.Open()
			buf := make([]byte, 1<<16)
			n, _ := rc.Read(buf)
			rc.Close()
			content := string(buf[:n])
			if strings.Contains(content, "super-secret-token") {
				t.Errorf("frpc.redacted.toml leaks Auth.Token:\n%s", content)
			}
			if strings.Contains(content, redactedMask) {
				sawRedactedSecret = true
			}
		}
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("missing zip entry: %s", name)
		}
	}
	if !sawRedactedSecret {
		t.Errorf("frpc.redacted.toml does not contain redaction marker")
	}
}

// TestBuildInfoText 验证构建信息非空且含 GOOS/Go 版本。
// TestBuildInfoText verifies build info is non-empty and carries GOOS / Go version.
func TestBuildInfoText(t *testing.T) {
	s := buildInfoText()
	for _, want := range []string{"GOOS:", "Go:"} {
		if !strings.Contains(s, want) {
			t.Errorf("buildInfoText missing %q:\n%s", want, s)
		}
	}
}
