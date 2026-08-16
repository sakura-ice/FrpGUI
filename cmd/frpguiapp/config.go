// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：FrpGUI 配置管理
// 负责 frpc.toml 的数据结构建模与读写（第二阶段：配置管理）
// Package main: FrpGUI configuration management
// Models frpc.toml data structures and handles read/write (Stage 2: config management)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// ===== 服务端（common）配置 =====

// Auth 对应 frpc.toml 中的 [auth] 表：鉴权方式与服务端 Token / OIDC 参数。
// Auth maps to the [auth] table in frpc.toml: auth method, server token, and OIDC params.
type Auth struct {
	Method            string `toml:"method,omitempty"`            // 鉴权方式：token / oidc
	Token             string `toml:"token,omitempty"`             // token 鉴权密钥
	OidcClientId      string `toml:"oidcClientId,omitempty"`      // OIDC client id
	OidcClientSecret  string `toml:"oidcClientSecret,omitempty"`  // OIDC client secret
	OidcAudience      string `toml:"oidcAudience,omitempty"`      // OIDC audience
	OidcTokenEndpoint string `toml:"oidcTokenEndpoint,omitempty"` // OIDC token endpoint
	OidcScope         string `toml:"oidcScope,omitempty"`         // OIDC scope
}

// TLS 对应 frpc.toml 中的 [tls] 表：客户端 TLS 连接服务端。
// TLS maps to the [tls] table: client-side TLS to the server.
type TLS struct {
	Enable        bool   `toml:"enable,omitempty"`        // 是否启用 TLS（默认 false）
	CertFile      string `toml:"certFile,omitempty"`      // 客户端证书
	KeyFile       string `toml:"keyFile,omitempty"`       // 客户端私钥
	TrustedCaFile string `toml:"trustedCaFile,omitempty"` // 受信任的 CA
	ServerName    string `toml:"serverName,omitempty"`    // TLS 服务端名（SNI）
}

// Transport 对应 frpc.toml 中的 [transport] 表：底层传输参数。
// Transport maps to the [transport] table: low-level transport params.
type Transport struct {
	Protocol             string `toml:"protocol,omitempty"`             // tcp / kcp / websocket
	PoolCount            int    `toml:"poolCount,omitempty"`            // 连接池大小
	HeartbeatInterval    int    `toml:"heartbeatInterval,omitempty"`    // 心跳间隔（秒）
	HeartbeatTimeout     int    `toml:"heartbeatTimeout,omitempty"`     // 心跳超时（秒）
	DialServerTimeout    int    `toml:"dialServerTimeout,omitempty"`    // 连接服务端超时（秒）
	DialServerKeepAlive  int    `toml:"dialServerKeepAlive,omitempty"`  // 保活间隔（秒）
	ConnectServerLocalIP string `toml:"connectServerLocalIP,omitempty"` // 本地出口 IP
	ProxyURL             string `toml:"proxyURL,omitempty"`             // 连接服务端使用的代理
}

// Admin 对应 frpc.toml 中的 [admin] 表：frpc 自带的管理仪表盘（Web）。
// Admin maps to the [admin] table: frpc's built-in web dashboard.
type Admin struct {
	Addr string `toml:"addr,omitempty"` // 监听地址，如 127.0.0.1
	Port int    `toml:"port,omitempty"` // 监听端口
	User string `toml:"user,omitempty"` // 仪表盘用户名
	Pwd  string `toml:"pwd,omitempty"`  // 仪表盘密码
}

// HealthCheck 对应代理项里的 [healthCheck] 子表：存活检测。
// HealthCheck maps to a proxy's [healthCheck] sub-table: liveness probing.
type HealthCheck struct {
	Type      string `toml:"type,omitempty"`      // tcp / http
	Interval  int    `toml:"interval,omitempty"`  // 检测间隔（秒）
	Timeout   int    `toml:"timeout,omitempty"`   // 超时（秒）
	MaxFailed int    `toml:"maxFailed,omitempty"` // 连续失败多少次判定不健康
	Path      string `toml:"path,omitempty"`      // http 类型：探测路径
	URL       string `toml:"url,omitempty"`       // http 类型：完整探测 URL
}

// set 报告 healthCheck 是否已配置（任一字段非空即视为已启用）。
// set reports whether healthCheck is configured (any non-empty field means enabled).
func (h HealthCheck) set() bool {
	return h.Type != "" || h.Interval != 0 || h.Timeout != 0 ||
		h.MaxFailed != 0 || h.Path != "" || h.URL != ""
}

// toMap 把 healthCheck 输出为 TOML 子表所需的 map（仅非空字段）。
// toMap renders healthCheck to a map for the TOML sub-table (non-empty fields only).
func (h HealthCheck) toMap() map[string]interface{} {
	m := map[string]interface{}{}
	if h.Type != "" {
		m["type"] = h.Type
	}
	if h.Interval != 0 {
		m["interval"] = h.Interval
	}
	if h.Timeout != 0 {
		m["timeout"] = h.Timeout
	}
	if h.MaxFailed != 0 {
		m["maxFailed"] = h.MaxFailed
	}
	if h.Path != "" {
		m["path"] = h.Path
	}
	if h.URL != "" {
		m["url"] = h.URL
	}
	return m
}

// fromMap 从 TOML 子表 map 还原 healthCheck 字段。
// fromMap restores healthCheck fields from a TOML sub-table map.
func (h *HealthCheck) fromMap(m map[string]interface{}) {
	if v, ok := m["type"].(string); ok {
		h.Type = v
	}
	if v, ok := m["interval"].(int64); ok {
		h.Interval = int(v)
	}
	if v, ok := m["timeout"].(int64); ok {
		h.Timeout = int(v)
	}
	if v, ok := m["maxFailed"].(int64); ok {
		h.MaxFailed = int(v)
	}
	if v, ok := m["path"].(string); ok {
		h.Path = v
	}
	if v, ok := m["url"].(string); ok {
		h.URL = v
	}
}

// Proxy 对应 frpc.toml 中的 [[proxies]] 一项，覆盖 frp 全部常见代理类型。
// 为精确控制输出（只写与当前类型相关的字段、把插件参数扁平化为 plugin_xxx），
// 本结构实现 MarshalTOML / UnmarshalTOML，而非依赖朴素的 omitempty 反射。
// Proxy maps to one [[proxies]] entry in frpc.toml, covering all common frp proxy types.
// To precisely control output (only emit fields relevant to the current type, and flatten
// plugin params into plugin_<key>), it implements MarshalTOML / UnmarshalTOML instead of
// relying on naive omitempty reflection.
type Proxy struct {
	Name string `toml:"name"` // 代理名称，需唯一 / Proxy name, must be unique
	Type string `toml:"type"` // tcp/udp/http/https/stcp/xtcp/tcpmux/sudp

	// 通用字段 / common
	LocalIP        string   `toml:"localIP,omitempty"`
	LocalPort      int      `toml:"localPort,omitempty"`
	RemotePort     int      `toml:"remotePort,omitempty"`
	CustomDomains  []string `toml:"customDomains,omitempty"` // http/https/tcpmux
	Subdomain      string   `toml:"subdomain,omitempty"`
	Locations      string   `toml:"locations,omitempty"` // http：逗号分隔的路径前缀
	UseCompression bool     `toml:"useCompression,omitempty"`
	UseEncryption  bool     `toml:"useEncryption,omitempty"`
	BandWidthLimit string   `toml:"bandWidthLimit,omitempty"` // 如 "1MB"
	ProxyProtocol  bool     `toml:"proxyProtocol,omitempty"`

	// stcp / xtcp / sudp / tcpmux
	Role         string   `toml:"role,omitempty"`         // server / visitor
	SK           string   `toml:"sk,omitempty"`           // 访问密钥
	ServerName   string   `toml:"serverName,omitempty"`   // visitor 端指向的 server 名称
	AllowUsers   []string `toml:"allowUsers,omitempty"`   // 允许访问的用户（server 端）
	Multiplexing string   `toml:"multiplexing,omitempty"` // tcpmux

	// http 鉴权 / 改写
	HTTPUser          string `toml:"httpUser,omitempty"`
	HTTPPwd           string `toml:"httpPwd,omitempty"`
	HostHeaderRewrite string `toml:"hostHeaderRewrite,omitempty"`

	// 分组（负载均衡）
	Group    string `toml:"group,omitempty"`
	GroupKey string `toml:"groupKey,omitempty"`

	// 插件：plugin 为插件名，PluginParams 扁平化为 plugin_<key>
	// Plugin: plugin names the plugin; PluginParams flatten to plugin_<key>.
	Plugin       string            `toml:"plugin,omitempty"`
	PluginParams map[string]string `toml:"-"`

	// 存活检测 / liveness
	HealthCheck HealthCheck `toml:"healthCheck,omitempty"`
}

// toMap 把当前代理渲染为 TOML 表所需的 map：仅非空、与类型相关的字段，
// 并把 PluginParams 扁平化为 plugin_<key>，healthCheck 作为子表。
// toMap renders the proxy to a map for TOML: only non-empty, type-relevant fields,
// PluginParams flatten to plugin_<key>, and healthCheck is a sub-table.
// 抽出为独立方法，供 MarshalTOML（整表）与 Config.MarshalTOML（组合进 [[proxies]]）复用。
// Extracted so both MarshalTOML (a single table) and Config.MarshalTOML (composed into
// [[proxies]]) can reuse the exact same field-selection logic.
func (p Proxy) toMap() map[string]interface{} {
	m := map[string]interface{}{
		"name": p.Name,
		"type": p.Type,
	}
	if p.LocalIP != "" {
		m["localIP"] = p.LocalIP
	}
	if p.LocalPort != 0 {
		m["localPort"] = p.LocalPort
	}
	if p.RemotePort != 0 {
		m["remotePort"] = p.RemotePort
	}
	if len(p.CustomDomains) > 0 {
		m["customDomains"] = p.CustomDomains
	}
	if p.Subdomain != "" {
		m["subdomain"] = p.Subdomain
	}
	if p.Locations != "" {
		m["locations"] = p.Locations
	}
	if p.UseCompression {
		m["useCompression"] = true
	}
	if p.UseEncryption {
		m["useEncryption"] = true
	}
	if p.BandWidthLimit != "" {
		m["bandWidthLimit"] = p.BandWidthLimit
	}
	if p.ProxyProtocol {
		m["proxyProtocol"] = true
	}
	if p.Role != "" {
		m["role"] = p.Role
	}
	if p.SK != "" {
		m["sk"] = p.SK
	}
	if p.ServerName != "" {
		m["serverName"] = p.ServerName
	}
	if len(p.AllowUsers) > 0 {
		m["allowUsers"] = p.AllowUsers
	}
	if p.Multiplexing != "" {
		m["multiplexing"] = p.Multiplexing
	}
	if p.HTTPUser != "" {
		m["httpUser"] = p.HTTPUser
	}
	if p.HTTPPwd != "" {
		m["httpPwd"] = p.HTTPPwd
	}
	if p.HostHeaderRewrite != "" {
		m["hostHeaderRewrite"] = p.HostHeaderRewrite
	}
	if p.Group != "" {
		m["group"] = p.Group
	}
	if p.GroupKey != "" {
		m["groupKey"] = p.GroupKey
	}
	if p.Plugin != "" {
		m["plugin"] = p.Plugin
		for k, v := range p.PluginParams {
			m["plugin_"+k] = v
		}
	}
	if p.HealthCheck.set() {
		m["healthCheck"] = p.HealthCheck.toMap()
	}
	return m
}

// MarshalTOML 输出当前代理为合法 TOML 表（供 [[proxies]] 组合或直接落盘）。
// MarshalTOML emits the proxy as a valid TOML table (composed into [[proxies]] or saved
// standalone). Note: go-toml v2 does NOT invoke a slice element's MarshalTOML, so this is
// only reached via toMap() from Config.MarshalTOML — never directly by toml.Marshal(Config).
func (p Proxy) MarshalTOML() ([]byte, error) {
	return toml.Marshal(p.toMap())
}

// UnmarshalTOML 从原始 TOML 还原代理：兼容 frpc 的全部字段，并把 plugin_<key>
// 收集进 PluginParams。
// UnmarshalTOML restores the proxy from raw TOML: it understands all frp fields and
// collects plugin_<key> into PluginParams.
func (p *Proxy) UnmarshalTOML(data []byte) error {
	var m map[string]interface{}
	if err := toml.Unmarshal(data, &m); err != nil {
		return err
	}
	if v, ok := m["name"].(string); ok {
		p.Name = v
	}
	if v, ok := m["type"].(string); ok {
		p.Type = v
	}
	if v, ok := m["localIP"].(string); ok {
		p.LocalIP = v
	}
	if v, ok := m["localPort"].(int64); ok {
		p.LocalPort = int(v)
	}
	if v, ok := m["remotePort"].(int64); ok {
		p.RemotePort = int(v)
	}
	if v, ok := m["customDomains"].([]interface{}); ok {
		for _, x := range v {
			if s, ok := x.(string); ok {
				p.CustomDomains = append(p.CustomDomains, s)
			}
		}
	}
	if v, ok := m["subdomain"].(string); ok {
		p.Subdomain = v
	}
	if v, ok := m["locations"].(string); ok {
		p.Locations = v
	}
	if v, ok := m["useCompression"].(bool); ok {
		p.UseCompression = v
	}
	if v, ok := m["useEncryption"].(bool); ok {
		p.UseEncryption = v
	}
	if v, ok := m["bandWidthLimit"].(string); ok {
		p.BandWidthLimit = v
	}
	if v, ok := m["proxyProtocol"].(bool); ok {
		p.ProxyProtocol = v
	}
	if v, ok := m["role"].(string); ok {
		p.Role = v
	}
	if v, ok := m["sk"].(string); ok {
		p.SK = v
	}
	if v, ok := m["serverName"].(string); ok {
		p.ServerName = v
	}
	if v, ok := m["allowUsers"].([]interface{}); ok {
		for _, x := range v {
			if s, ok := x.(string); ok {
				p.AllowUsers = append(p.AllowUsers, s)
			}
		}
	}
	if v, ok := m["multiplexing"].(string); ok {
		p.Multiplexing = v
	}
	if v, ok := m["httpUser"].(string); ok {
		p.HTTPUser = v
	}
	if v, ok := m["httpPwd"].(string); ok {
		p.HTTPPwd = v
	}
	if v, ok := m["hostHeaderRewrite"].(string); ok {
		p.HostHeaderRewrite = v
	}
	if v, ok := m["group"].(string); ok {
		p.Group = v
	}
	if v, ok := m["groupKey"].(string); ok {
		p.GroupKey = v
	}
	if v, ok := m["plugin"].(string); ok {
		p.Plugin = v
	}
	if hc, ok := m["healthCheck"].(map[string]interface{}); ok {
		p.HealthCheck.fromMap(hc)
	}
	// 收集 plugin_<key> 参数（排除已经显式处理的字段）
	// Collect plugin_<key> params (excluding fields already handled explicitly).
	for k, v := range m {
		if !strings.HasPrefix(k, "plugin_") {
			continue
		}
		key := strings.TrimPrefix(k, "plugin_")
		if key == "" {
			continue
		}
		if p.PluginParams == nil {
			p.PluginParams = map[string]string{}
		}
		if s, ok := v.(string); ok {
			p.PluginParams[key] = s
		} else {
			p.PluginParams[key] = fmt.Sprint(v)
		}
	}
	return nil
}

// Config 对应整个 frpc.toml 的结构。
// Config maps to the entire frpc.toml structure.
type Config struct {
	ServerAddr        string            `toml:"serverAddr"` // 服务端地址 / Server address
	ServerPort        int               `toml:"serverPort"` // 服务端端口 / Server port
	Auth              Auth              `toml:"auth"`       // 鉴权配置 / Auth configuration
	User              string            `toml:"user,omitempty"`
	TLS               TLS               `toml:"tls,omitempty"`
	Transport         Transport         `toml:"transport,omitempty"`
	LoginFailExit     bool              `toml:"loginFailExit,omitempty"`
	DNSServer         string            `toml:"dnsServer,omitempty"`
	NatHoleStunServer string            `toml:"natHoleStunServer,omitempty"`
	Admin             Admin             `toml:"admin,omitempty"`
	Start             string            `toml:"start,omitempty"` // 仅启动指定代理（逗号分隔名称）/ start only these proxies (comma-separated)
	Metadatas         map[string]string `toml:"metadatas,omitempty"`
	Proxies           []Proxy           `toml:"proxies"`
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

// wireConfig 是 Config 的「公共字段镜像」（不含 Proxies）：用于 Config 自定义
// Marshal/Unmarshal 时，把服务端等公共字段仍交给 go-toml 反射处理（精确保留 omitempty
// 语义），而只手工组合 Proxies——因为 go-toml v2 不会为 []Proxy 切片元素调用
// Proxy.MarshalTOML，导致插件参数（plugin_<key>）在反射路径下被静默丢弃。
// 注意：Config 新增公共字段时，必须同步更新本镜像，否则该字段将既不被保存也不被加载。
// wireConfig is a mirror of Config's common fields (excluding Proxies). It lets Config's
// custom Marshal/Unmarshal still delegate the server-side/common fields to go-toml's
// reflection (preserving omitempty semantics exactly), and only hand-compose Proxies —
// because go-toml v2 does NOT call a slice element's MarshalTOML, which previously made
// plugin params (plugin_<key>) silently dropped under reflection. KEEP IN SYNC with Config:
// any new common field on Config must be added here too, or it won't be saved or loaded.
type wireConfig struct {
	ServerAddr        string            `toml:"serverAddr"`
	ServerPort        int               `toml:"serverPort"`
	Auth              Auth              `toml:"auth"`
	User              string            `toml:"user,omitempty"`
	TLS               TLS               `toml:"tls,omitempty"`
	Transport         Transport         `toml:"transport,omitempty"`
	LoginFailExit     bool              `toml:"loginFailExit,omitempty"`
	DNSServer         string            `toml:"dnsServer,omitempty"`
	NatHoleStunServer string            `toml:"natHoleStunServer,omitempty"`
	Admin             Admin             `toml:"admin,omitempty"`
	Start             string            `toml:"start,omitempty"`
	Metadatas         map[string]string `toml:"metadatas,omitempty"`
}

// MarshalTOML 输出完整 frpc.toml：公共字段经 wireConfig 反射，Proxies 逐条用
// Proxy.toMap() 扁平化为 [[proxies]]（plugin_<key> 不丢失）。
// MarshalTOML emits the full frpc.toml: common fields via wireConfig reflection, and
// Proxies composed per Proxy.toMap() into [[proxies]] (plugin_<key> preserved).
func (c Config) MarshalTOML() ([]byte, error) {
	wc := wireConfig{
		ServerAddr:        c.ServerAddr,
		ServerPort:        c.ServerPort,
		Auth:              c.Auth,
		User:              c.User,
		TLS:               c.TLS,
		Transport:         c.Transport,
		LoginFailExit:     c.LoginFailExit,
		DNSServer:         c.DNSServer,
		NatHoleStunServer: c.NatHoleStunServer,
		Admin:             c.Admin,
		Start:             c.Start,
		Metadatas:         c.Metadatas,
	}
	common, err := toml.Marshal(wc)
	if err != nil {
		return nil, err
	}
	if len(c.Proxies) == 0 {
		return common, nil
	}
	proxies := make([]map[string]interface{}, 0, len(c.Proxies))
	for _, p := range c.Proxies {
		proxies = append(proxies, p.toMap())
	}
	pb, err := toml.Marshal(map[string]interface{}{"proxies": proxies})
	if err != nil {
		return nil, err
	}
	// 公共段以换行结尾，拼接 [[proxies]] 段即可形成合法文档；补一个换行避免边界粘连。
	// common ends with a newline; append the [[proxies]] segment to form a valid document.
	out := append(common, '\n')
	return append(out, pb...), nil
}

// UnmarshalTOML 解析完整 frpc.toml：公共字段交 wireConfig 反射，proxies 逐条经
// Proxy.UnmarshalTOML（把 plugin_<key> 收集回 PluginParams）。
// UnmarshalTOML parses the full frpc.toml: common fields via wireConfig reflection, and
// each [[proxies]] entry via Proxy.UnmarshalTOML (collecting plugin_<key> back into
// PluginParams).
func (c *Config) UnmarshalTOML(data []byte) error {
	var m map[string]interface{}
	if err := toml.Unmarshal(data, &m); err != nil {
		return err
	}
	// 去掉 proxies 键，余下公共字段重新序列化后交给 wireConfig 反射还原。
	// Drop the proxies key; re-marshal the rest and let wireConfig reflection restore it.
	commonMap := make(map[string]interface{}, len(m))
	for k, v := range m {
		if k == "proxies" {
			continue
		}
		commonMap[k] = v
	}
	cb, err := toml.Marshal(commonMap)
	if err != nil {
		return err
	}
	var wc wireConfig
	if err := toml.Unmarshal(cb, &wc); err != nil {
		return err
	}
	c.ServerAddr = wc.ServerAddr
	c.ServerPort = wc.ServerPort
	c.Auth = wc.Auth
	c.User = wc.User
	c.TLS = wc.TLS
	c.Transport = wc.Transport
	c.LoginFailExit = wc.LoginFailExit
	c.DNSServer = wc.DNSServer
	c.NatHoleStunServer = wc.NatHoleStunServer
	c.Admin = wc.Admin
	c.Start = wc.Start
	c.Metadatas = wc.Metadatas
	c.Proxies = nil
	if raw, ok := m["proxies"].([]interface{}); ok {
		for _, item := range raw {
			pm, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			pb, err := toml.Marshal(pm)
			if err != nil {
				return err
			}
			var p Proxy
			if err := p.UnmarshalTOML(pb); err != nil {
				return err
			}
			c.Proxies = append(c.Proxies, p)
		}
	}
	return nil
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
	// 显式调用 Config.UnmarshalTOML：go-toml v2 不会为顶层目标自动分发到自定义
	// UnmarshalTOML（实验已证），必须手动调用才能走 Proxy 的 plugin_<key> 还原逻辑。
	// Call Config.UnmarshalTOML explicitly: go-toml v2 does NOT dispatch a top-level
	// destination to a custom UnmarshalTOML (verified), so we must invoke it to get the
	// proxy plugin_<key> restoration.
	var c Config
	if err := c.UnmarshalTOML(data); err != nil {
		return Config{}, false, err
	}
	return c, true, nil
}

// SaveConfig 将配置序列化并写入 frpc.toml。
// SaveConfig serializes the config and writes it to frpc.toml.
func SaveConfig(path string, cfg Config) error {
	// 显式调用 Config.MarshalTOML：保证走 Proxy.toMap() 的 plugin_<key> 扁平化逻辑
	// （go-toml v2 不会为 []Proxy 切片元素调用 Proxy.MarshalTOML）。
	// Call Config.MarshalTOML explicitly to guarantee the proxy plugin_<key> flattening
	// (go-toml v2 does not invoke a slice element's MarshalTOML).
	data, err := cfg.MarshalTOML()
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
