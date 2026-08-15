// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：FrpGUI 配置管理
// 负责 frpc.toml 的数据结构建模与读写（第二阶段：配置管理）
// Package main: FrpGUI configuration management
// Models frpc.toml data structures and handles read/write (Stage 2: config management)
package main

import (
	"os"
	"path/filepath"
	"strconv"

	toml "github.com/pelletier/go-toml/v2"
)

// Auth 对应 frpc.toml 中的 [auth] 表，存放鉴权方式与服务端 Token。
// Auth maps to the [auth] table in frpc.toml: auth method and server token.
type Auth struct {
	Method string `toml:"method,omitempty"` // 鉴权方式，frp 默认 token / Auth method, frp default is "token"
	Token  string `toml:"token,omitempty"`  // 服务端鉴权 Token / Server auth token
}

// Proxy 对应 frpc.toml 中的 [[proxies]] 一项，描述一条内网穿透代理规则。
// Proxy maps to one [[proxies]] entry in frpc.toml: one reverse-tunnel proxy rule.
type Proxy struct {
	Name       string `toml:"name"`                // 代理名称，需唯一 / Proxy name, must be unique
	Type       string `toml:"type"`                // 代理类型：tcp/udp/http/https/stcp/xtcp 等 / Proxy type: tcp/udp/http/https/stcp/xtcp, etc.
	LocalIP    string `toml:"localIP,omitempty"`   // 本地服务 IP / Local service IP
	LocalPort  int    `toml:"localPort,omitempty"`  // 本地服务端口 / Local service port
	RemotePort int    `toml:"remotePort,omitempty"` // 服务端暴露端口 / Port exposed on the server side
	Subdomain  string `toml:"subdomain,omitempty"`  // 子域名（http/https 类型可选） / Subdomain (optional for http/https)
}

// Config 对应整个 frpc.toml 的结构。
// Config maps to the entire frpc.toml structure.
type Config struct {
	ServerAddr string  `toml:"serverAddr"` // 服务端地址 / Server address
	ServerPort int     `toml:"serverPort"` // 服务端端口 / Server port
	Auth       Auth    `toml:"auth"`       // 鉴权配置 / Auth configuration
	Proxies    []Proxy `toml:"proxies"`    // 代理规则列表 / List of proxy rules
}

// DefaultConfig 返回一份合理的默认配置，便于首次启动直接生成可用 frpc.toml。
// DefaultConfig returns a sensible default config so a usable frpc.toml can be generated
// on first launch.
func DefaultConfig() Config {
	return Config{
		ServerAddr: "127.0.0.1",
		ServerPort: 7000,
		Auth:       Auth{Method: "token", Token: ""},
		Proxies:    []Proxy{},
	}
}

// LoadConfig 读取并解析 frpc.toml。
// 返回值：配置、是否成功加载已有文件、错误。
// 文件不存在时返回默认配置且 loaded=false（交由调用方决定生成新文件）。
// LoadConfig reads and parses frpc.toml.
// Returns: config, whether an existing file was loaded, and any error.
// If the file is missing, it returns the default config with loaded=false (the caller
// decides whether to generate a new file).
func LoadConfig(path string) (cfg Config, loaded bool, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), false, nil
		}
		return Config{}, false, err
	}
	var c Config
	if err := toml.Unmarshal(data, &c); err != nil {
		return Config{}, false, err
	}
	return c, true, nil
}

// SaveConfig 将配置序列化并写入 frpc.toml。
// SaveConfig serializes the config and writes it to frpc.toml.
func SaveConfig(path string, cfg Config) error {
	data, err := toml.Marshal(cfg)
	if err != nil {
		return err
	}
	// 原子写：先写临时文件再 rename，避免写到一半被杀（崩溃/任务管理器/断电）导致
	// frpc.toml 被截断、下次启动解析失败、配置丢失。权限 0600 与 settings.json 一致，
	// 降低同机其它用户读取其中明文 token 的风险。
	// Atomic write: temp file + rename, so a kill mid-write can't truncate frpc.toml and
	// lose the config on next startup. Mode 0600 (matching settings.json) limits who can
	// read the plaintext token on a shared machine.
	return atomicWriteFile(path, data, 0o600)
}

// atomicWriteFile 先把数据写入同目录临时文件，fsync，再以 rename 原子替换目标。
// rename 在同文件系统上是原子的，因此调用方永远读到完整的旧文件或完整的新文件，
// 不会读到半截。临时文件以目标名为前缀（便于辨识与清理），rename 失败则删除临时文件。
// atomicWriteFile writes to a temp file in the same dir, fsyncs, then renames it over the
// target. rename is atomic on the same filesystem, so callers never see a half-written file.
// The temp file is prefixed with the target name (easy to spot/clean up); on rename failure
// the temp is removed.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// 任一失败路径都要清理临时文件 / clean up the temp on any failure path
	cleanup := func(orig error) error {
		tmp.Close()
		os.Remove(tmpName)
		return orig
	}
	if _, err := tmp.Write(data); err != nil {
		return cleanup(err)
	}
	if err := tmp.Sync(); err != nil {
		return cleanup(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// portString 把整型端口转为输入框用的字符串，集中处理避免散落 strconv。
// portString converts an integer port to the string used by the input box, centralized to
// avoid scattering strconv calls.
func portString(p int) string { return strconv.Itoa(p) }
