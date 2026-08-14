// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：FrpGUI 配置管理
// 负责 frpc.toml 的数据结构建模与读写（第二阶段：配置管理）
// Package main: FrpGUI configuration management
// Models frpc.toml data structures and handles read/write (Stage 2: config management)
package main

import (
	"os"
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
	return os.WriteFile(path, data, 0644)
}

// portString 把整型端口转为输入框用的字符串，集中处理避免散落 strconv。
// portString converts an integer port to the string used by the input box, centralized to
// avoid scattering strconv calls.
func portString(p int) string { return strconv.Itoa(p) }
