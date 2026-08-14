// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// handlers.go：文件导入/导出、启动 frpc、代理增删、配置保存等事件处理。
// handlers.go: event handlers — config import/export, frpc start, proxy add/remove, save.
package main

import (
	"path/filepath"
	"strings"

	"github.com/sqweek/dialog"
)

// triggerImport 在后台弹出导入配置文件选择器，结果经 ioCh 回传主线程。
// triggerImport opens the import config file picker on a background goroutine; the result
// is sent back to the main thread via ioCh.
func triggerImport() {
	go func() {
		path, err := dialog.File().
			Title(T("dlg_import_title")).
			Filter("TOML 配置文件", "toml").
			Load()
		ioCh <- ioResult{kind: "import", path: path, err: err}
	}()
}

// triggerExport 在后台弹出导出配置文件选择器，结果经 ioCh 回传主线程。
// triggerExport opens the export config file picker on a background goroutine; the result
// is sent back to the main thread via ioCh.
func triggerExport() {
	go func() {
		path, err := dialog.File().
			Title(T("dlg_export_title")).
			Filter("TOML 配置文件", "toml").
			Save()
		ioCh <- ioResult{kind: "export", path: path, err: err}
	}()
}

// handleIO 在主线程应用一次文件选择结果（导入或导出）。
// handleIO applies one file-selection result (import or export) on the main thread.
func handleIO(r ioResult) {
	if r.err != nil {
		if r.err == dialog.ErrCancelled {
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
		appState.cfg = cfg
		appState.serverPortBuf = portDisplay(cfg.ServerPort)
		appState.selected = nil
		appState.edit.ptr = nil
		appState.loaded = true
		appState.cfgName = filepath.Base(r.path)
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
// addProxy appends a default proxy and selects it immediately.
func addProxy() {
	appState.cfg.Proxies = append(appState.cfg.Proxies, Proxy{
		Name:    "new_proxy",
		Type:    "tcp",
		LocalIP: "127.0.0.1",
	})
	appState.selected = &appState.cfg.Proxies[len(appState.cfg.Proxies)-1]
}

// removeSelected 删除当前选中的代理规则。
// removeSelected deletes the currently selected proxy rule.
func removeSelected() {
	if appState.selected == nil {
		return
	}
	for i := range appState.cfg.Proxies {
		if &appState.cfg.Proxies[i] == appState.selected {
			appState.cfg.Proxies = append(appState.cfg.Proxies[:i], appState.cfg.Proxies[i+1:]...)
			appState.selected = nil
			appState.edit.ptr = nil
			return
		}
	}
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
