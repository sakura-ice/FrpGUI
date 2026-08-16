// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// clear_creds.go：清除凭据入口（隐私保护）。
//
// 仅把配置中已知的敏感字段置空，保留配置结构与其余字段——便于在分享/归档预设前剥离
// token/密码。secret 集合必须与 redactConfig（diagnostics.go）保持同步：新增密钥字段时
// 两处都要加，否则要么导出仍明文、要么这里漏清。
//
// clear_creds.go: clear-credentials entry point (privacy protection).
//
// It only blanks known sensitive fields while keeping the config structure and everything else
// — handy for stripping tokens/passwords before sharing or archiving a profile. The secret set
// MUST stay in sync with redactConfig (diagnostics.go): add new secret fields to both, or the
// export stays clear-text or this clear misses them.
package main

import "regexp"

// secretParamKeyRe 匹配「看起来像凭据」的插件参数键：大小写不敏感，且以「非字母数字」字符
// （含下划线，RE2 的 \w 把下划线算作单词字符，故不能用 \b）作为边界，避免误伤 task / disk
// 等词，同时让 plugin_password / api_key / my_sk 等正常命中。
// redactConfig（导出脱敏）与 clearSecretsInConfig（清除凭据）共用同一判定，保证二者对
// 代理插件参数（plugin_password / plugin_token / plugin_sk 等）的处置一致。
// secretParamKeyRe matches plugin-param keys that look like credentials: case-insensitive, with
// a non-alphanumeric (including underscore — RE2's \w counts underscore as a word char, so \b
// can't be used) boundary so task/disk aren't hit while plugin_password / api_key / my_sk match.
var secretParamKeyRe = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9])(password|passwd|pwd|secret|token|credential|cred|auth|sk|key)(?:[^a-zA-Z0-9]|$)`)

// isSecretParamKey 报告某插件参数键是否为凭据键。
// isSecretParamKey reports whether a plugin-param key is a credential key.
func isSecretParamKey(key string) bool {
	return secretParamKeyRe.MatchString(key)
}

// clearSecretsInConfig 把配置中的敏感字段置空（保留结构与其余字段）。
// clearSecretsInConfig blanks the config's sensitive fields (structure and other fields kept).
func clearSecretsInConfig(c *Config) {
	c.Auth.Token = ""
	c.Auth.OidcClientSecret = ""
	c.Admin.Pwd = ""
	for i := range c.Proxies {
		c.Proxies[i].SK = ""
		c.Proxies[i].HTTPPwd = ""
		c.Proxies[i].GroupKey = ""
		// 代理插件参数中的凭据键（与 isSecretParamKey 同步）一并清空。
		// Credential keys inside proxy plugin params (in sync with isSecretParamKey) are
		// blanked too.
		for k := range c.Proxies[i].PluginParams {
			if isSecretParamKey(k) {
				c.Proxies[i].PluginParams[k] = ""
			}
		}
	}
}

// ClearCredentialsProfile 清空指定预设文件中的敏感字段并保存；若该预设当前激活，
// 同步重载到内存（putConfig + 回填缓冲）。返回是否发生改动与错误。
// ClearCredentialsProfile blanks the sensitive fields in the named profile and saves it; if the
// profile is active, it also reloads into memory (putConfig + refilled buffers). Returns whether
// anything changed and any error.
func ClearCredentialsProfile(name string) (bool, error) {
	p := profileFilePath(name)
	cfg, _, err := LoadConfig(p)
	if err != nil {
		return false, err
	}
	clearSecretsInConfig(&cfg)
	if err := SaveConfig(p, cfg); err != nil {
		return false, err
	}
	if name == activeProfile {
		putConfig(cfg)
		loadConfigBuffers()
	}
	return true, nil
}

// ClearCredentialsAll 清空所有预设文件中的敏感字段。返回成功清空的预设数与首个错误
// （遇错即停，已清空的不会回滚）。
// ClearCredentialsAll blanks sensitive fields across every profile. Returns the number of profiles
// cleared and the first error (stops at the first failure; already-cleared profiles are not rolled
// back).
func ClearCredentialsAll() (int, error) {
	names := ListProfiles()
	n := 0
	for _, name := range names {
		if _, err := ClearCredentialsProfile(name); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
