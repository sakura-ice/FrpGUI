// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// handlers.go：文件导入/导出、启动 frpc、代理增删、配置保存等事件处理。
// handlers.go: event handlers — config import/export, frpc start, proxy add/remove, save.
package main

import (
	"errors"
	"path/filepath"
	"strings"
)

// errCancelled 表示文件选择被用户取消（替代原 sqweek/dialog.ErrCancelled）。
// errCancelled marks a user-cancelled file selection (replaces the old sqweek/dialog.ErrCancelled).
var errCancelled = errors.New("cancelled")

// triggerImport 标记需要在主线程打开导入配置文件选择器；实际弹窗由 RootView 在
// 主线程打开（自绘 IMGUI 弹窗，运行于主线程，且已无 cgo 依赖）。
// triggerImport flags that the import file picker should open on the main thread; the actual
// popup is opened by RootView on the main thread (a self-drawn IMGUI popup, no cgo dependency).
func triggerImport() {
	pendingIO = "import"
}

// triggerExport 标记需要在主线程打开导出配置文件选择器。
// triggerExport flags that the export file picker should open on the main thread.
func triggerExport() {
	pendingIO = "export"
}

// triggerExportDiagnostics 标记需要在主线程打开「导出诊断信息包」选择器（保存为 .zip）。
// triggerExportDiagnostics flags that the "export diagnostics bundle" picker (.zip) should open
// on the main thread.
func triggerExportDiagnostics() {
	pendingIO = "diag"
}

// handleIO 在主线程应用一次文件选择结果（导入或导出）。
// handleIO applies one file-selection result (import or export) on the main thread.
func handleIO(r ioResult) {
	if r.err != nil {
		if r.err == errCancelled {
			return
		}
		pushAppLogErr(Tf("log_op_failed", r.err.Error()))
		return
	}
	switch r.kind {
	case "import":
		cfg, _, err := LoadConfig(r.path)
		if err != nil {
			pushAppLogErr(Tf("status_import_failed", err.Error()))
			return
		}
		putConfig(cfg)
		appState.serverPortBuf = portDisplay(cfg.ServerPort)
		loadConfigBuffers()
		appState.selected = -1
		appState.edit.idx = -1
		appState.loaded = true
		appState.cfgName = activeProfile
		pushAppLog(Tf("log_imported", r.path))
	case "export":
		p := r.path
		if !strings.HasSuffix(strings.ToLower(p), ".toml") {
			p += ".toml"
		}
		if err := SaveConfig(p, appState.cfg); err != nil {
			pushAppLogErr(Tf("status_export_failed", err.Error()))
			return
		}
		appState.cfgName = filepath.Base(p)
		pushAppLog(Tf("log_exported", p))
	case "diag":
		if err := exportDiagnostics(r.path); err != nil {
			pushAppLogErr(Tf("log_diag_fail", err.Error()))
			return
		}
		pushAppLog(Tf("log_diag_exported", r.path))
	}
}

// startFrpc 保存最新配置后再启动 frpc 子进程。
// startFrpc saves the latest config before launching the frpc subprocess.
func startFrpc() {
	saveNow()
	pushAppLog(T("log_starting"))
	if err := frpc.Start(configPath); err != nil {
		pushAppLogErr(Tf("log_start_failed", err.Error()))
	}
}

// addProxy 追加一条默认代理并立即选中。
// addProxy appends a default proxy and selects it immediately (by index).
func addProxy() {
	appState.cfg.Proxies = append(appState.cfg.Proxies, Proxy{
		Name:    "new_proxy",
		Type:    "tcp",
		LocalIP: "127.0.0.1",
	})
	appState.selected = len(appState.cfg.Proxies) - 1
}

// removeSelected 删除当前选中的代理规则（按索引定位，避免指针悬空）。
// removeSelected deletes the currently selected proxy rule, located by index to avoid
// stale pointers after the slice is resized.
func removeSelected() {
	i := appState.selected
	if i < 0 || i >= len(appState.cfg.Proxies) {
		return
	}
	appState.cfg.Proxies = append(appState.cfg.Proxies[:i], appState.cfg.Proxies[i+1:]...)
	appState.selected = -1
	appState.edit.idx = -1
}

// saveNow 保存配置到 frpc.toml 并更新状态栏。
// saveNow saves the config to frpc.toml and updates the status hint.
func saveNow() {
	if err := SaveConfig(configPath, appState.cfg); err != nil {
		pushAppLogErr(Tf("status_save_failed", err.Error()))
		return
	}
	pushAppLog(T("log_saved"))
	appState.loaded = true
}
