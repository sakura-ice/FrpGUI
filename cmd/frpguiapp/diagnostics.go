// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// diagnostics.go：一键导出诊断信息包（zip），降低用户支持成本。
//
// 导出内容（均为脱敏/只读副本，绝不改动用户原文件）：
//   - build-info.txt：版本、commit、构建时间、GOOS/GOARCH、Go 版本；
//   - settings.redacted.json：用户偏好（lang/font/loglevel/active_profile，本身不含密钥）；
//   - frpc.redacted.toml：当前配置，token/secret/password/SK 等敏感字段已脱敏为固定占位符；
//   - logs/：日志目录下所有 .log（程序日志 + frpc 日志，按月分目录）。
//
// 设计约束 / Design：
//   - 读取配置一律经 getConfig() 取快照，绝不持有 appState.cfg，符合「后台只读快照」契约；
//   - 敏感字段只脱敏「展示值」，原文件与内存中的配置不受影响；脱敏名单是硬编码白名单，
//     覆盖 Auth/Admin 字段、Proxy 的 SK/HTTPPwd/GroupKey，以及 PluginParams 中命中凭据
//     模式的键（导出用宽松的 isSecretParamKeyRelaxed，清除用严格的 isSecretParamKey——二者
//     分开：导出宁可多脱敏也绝不漏脱敏，清除则须精确以免误清空正常字段）；新增密钥字段须
//     同步加入 redactConfig 与 clearSecretsInConfig，否则会继续以明文导出或漏清。
//
// diagnostics.go: one-click export of a diagnostics bundle (zip) to lower support cost.
// The bundle (all redacted / read-only copies — the user's originals are never touched):
//   - build-info.txt: version, commit, build time, GOOS/GOARCH, Go version;
//   - settings.redacted.json: user prefs (lang/font/loglevel/active_profile; no secrets);
//   - frpc.redacted.toml: the current config with token/secret/password/SK masked;
//   - logs/: every .log under the log dir (app + frpc, month-partitioned).
//
// The bundle reads the config only via getConfig() (never holding appState.cfg); redaction
// only masks the displayed values — originals on disk and in memory are untouched. The secret
// list is a hardcoded allowlist; new secret fields must be added to redactConfig or they'd keep
// exporting in clear text.
package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// redactedMask 是敏感字段在诊断导出中的固定占位符。
// redactedMask is the fixed placeholder for sensitive fields in the diagnostics export.
const redactedMask = "***REDACTED***"

// redactConfig 返回一份配置副本，其中已知的密钥/凭证字段已脱敏。
// 注意：Proxy 是值类型，逐元素复制到新切片，因此不会改动原 Proxies 的元素；
// PluginParams 等 map 仅被读取、不被改写，故共享底层 map 也安全。
// redactConfig returns a copy of the config with known secret/credential fields masked.
// Proxy is a value type copied element-by-element into a fresh slice, so the original proxies
// are untouched; maps like PluginParams are only read, never written, so sharing them is safe.
func redactConfig(c Config) Config {
	r := c
	r.Auth.Token = redactedMask
	r.Auth.OidcClientSecret = redactedMask
	r.Admin.Pwd = redactedMask
	if len(c.Proxies) > 0 {
		r.Proxies = make([]Proxy, len(c.Proxies))
		for i, p := range c.Proxies {
			p.SK = redactedMask
			p.HTTPPwd = redactedMask
			p.GroupKey = redactedMask
			// 代理插件参数中的凭据键（如 plugin_password / plugin_token / plugin_sk 等）
			// 同样脱敏，否则诊断包会明文泄漏；新建 map 不改动原 PluginParams。
			// Credential keys inside proxy plugin params (plugin_password / plugin_token /
			// plugin_sk …) are masked too, or the diagnostics bundle would leak them. A fresh
			// map is used so the original PluginParams is untouched.
			if len(p.PluginParams) > 0 {
				np := make(map[string]string, len(p.PluginParams))
				for k, v := range p.PluginParams {
					if isSecretParamKeyRelaxed(k) {
						np[k] = redactedMask
					} else {
						np[k] = v
					}
				}
				p.PluginParams = np
			}
			r.Proxies[i] = p
		}
	}
	return r
}

// buildInfoText 汇总构建与运行环境信息，供诊断包首部说明。
// buildInfoText summarizes build and runtime environment info for the bundle header.
func buildInfoText() string {
	var b strings.Builder
	b.WriteString("FrpGUI diagnostics bundle\n")
	b.WriteString("Generated: " + time.Now().Format(time.RFC3339) + "\n")
	b.WriteString("GOOS:   " + runtime.GOOS + "\n")
	b.WriteString("GOARCH: " + runtime.GOARCH + "\n")
	b.WriteString("Go:     " + runtime.Version() + "\n")
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			b.WriteString("Version: " + v + "\n")
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision", "vcs.time", "vcs.modified":
				b.WriteString(s.Key + ": " + s.Value + "\n")
			}
		}
	}
	return b.String()
}

// addZipFile 向 zip 写入一个内联文件（内容已在内存）。
// addZipFile writes one in-memory file into the zip.
func addZipFile(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// exportDiagnostics 生成诊断信息 zip 包到 dest（缺省补 .zip 后缀）。
// 失败返回 error；调用方负责把成功/失败记入日志。本函数只读，不改动用户原文件。
// exportDiagnostics builds the diagnostics zip at dest (appends .zip if missing). It returns an
// error on failure; the caller logs success/failure. The function is read-only and never mutates
// the user's original files.
func exportDiagnostics(dest string) error {
	if !strings.HasSuffix(strings.ToLower(dest), ".zip") {
		dest += ".zip"
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	// 构建信息 / build info
	if err := addZipFile(zw, "build-info.txt", []byte(buildInfoText())); err != nil {
		return err
	}
	// 用户偏好（脱敏副本：偏好本身不含密钥，但统一以 redacted 命名，明确「可对外」语义）
	// User prefs (redacted copy: prefs hold no secrets, but the redacted name signals "safe to
	// share").
	if prefsPath != "" {
		if data, e := os.ReadFile(prefsPath); e == nil {
			if err := addZipFile(zw, "settings.redacted.json", data); err != nil {
				return err
			}
		}
	}
	// 配置（敏感字段脱敏）/ config (secrets masked)
	redacted := redactConfig(getConfig())
	if data, e := redacted.MarshalTOML(); e == nil {
		if err := addZipFile(zw, "frpc.redacted.toml", data); err != nil {
			return err
		}
	}
	// 日志（程序 + frpc，按月目录）/ logs (app + frpc, month-foldered)
	logsRoot := logsDir()
	_ = filepath.Walk(logsRoot, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".log") {
			return nil
		}
		rel, e := filepath.Rel(logsRoot, p)
		if e != nil {
			return nil
		}
		data, e := os.ReadFile(p)
		if e != nil {
			return nil
		}
		return addZipFile(zw, filepath.Join("logs", filepath.ToSlash(rel)), data)
	})
	return nil
}
