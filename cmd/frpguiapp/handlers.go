// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// handlers.go：文件导入/导出、启动 frpc、代理增删、配置保存等事件处理。
// handlers.go: event handlers — config import/export, frpc start, proxy add/remove, save.
package main

import (
	"errors"
	"hash/fnv"
	"path/filepath"
	"strings"
	"time"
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
			// 无法正确解析/加载：弹窗提示错误（不再只写日志）。
			// Cannot parse/load: popup an error notice (not just a log line).
			openInfo(Tf("status_import_failed", err.Error()))
			return
		}
		// 派生预设名：取导入文件 basename 去 .toml，再按预设名白名单规整（防穿越/非法名）。
		// Derive the profile name: strip .toml from the imported file's basename, then
		// sanitize per the profile-name whitelist (blocks traversal / illegal names).
		base := strings.TrimSuffix(filepath.Base(r.path), ".toml")
		name := sanitizeProfileName(base)
		if name == "" {
			name = "imported"
		}
		// 在 profiles/ 下创建同名配置文件（用已解析加载的配置，保证磁盘格式一致）。
		// Create a same-named config in profiles/ from the parsed config (canonical on-disk form).
		overwritten := profileFileExists(name)
		if err := SaveConfig(profileFilePath(name), cfg); err != nil {
			openInfo(Tf("status_import_failed", err.Error()))
			return
		}
		pushAppLog(Tf("log_imported", r.path))
		if overwritten {
			pushAppLogWarn(Tf("import_overwrite", name))
		}
		if frpc.IsRunning() {
			// 运行中：弹窗提示导入成功，并询问是否停止并切换到新导入的配置。
			// Running: popup "import succeeded" and ask whether to stop and switch to it.
			openConfirm(Tf("import_running_prompt", name), func() {
				SwitchProfile(name)
			})
		} else {
			// 未运行：直接切换到新导入的配置，并弹窗提示导入成功。
			// Not running: switch to the new config immediately and popup "import succeeded".
			SwitchProfile(name)
			openInfo(Tf("import_idle_success", name))
		}
	case "export":
		p := r.path
		if !strings.HasSuffix(strings.ToLower(p), ".toml") {
			p += ".toml"
		}
		if err := SaveConfig(p, appState.cfg); err != nil {
			pushAppLogErr(Tf("status_export_failed", err.Error()))
			return
		}
		// 导出不改「已加载」指向：导出是另存为，不应切换当前配置档案（见 issue）。
		// Export must NOT change the loaded-config indicator: export is "save as" and
		// must not switch the active profile.
		pushAppLog(Tf("log_exported", p))
	case "diag":
		if err := exportDiagnostics(r.path); err != nil {
			pushAppLogErr(Tf("log_diag_fail", err.Error()))
			return
		}
		pushAppLog(Tf("log_diag_exported", r.path))
	}
}

// startFrpc 启动前强制把当前配置落盘，再启动 frpc 子进程。
// 自动保存是防抖的（约 400ms 节流）：若用户刚编辑就立刻点启动，防抖可能还没触发；显式
// 保存确保 frpc 读到最新配置。保存成功即更新自动保存基线，避免紧接着的防抖比对把它当成
// 「改动」再次落盘。
// startFrpc force-persists the current config before launching frpc. Auto-save is debounced
// (~400ms): an immediate Start right after an edit might beat the debounce, so an explicit
// save guarantees frpc reads the latest. A successful save also updates the auto-save baseline
// so the next debounced check won't re-write it as a "change".
func startFrpc() {
	if err := SaveConfig(configPath, appState.cfg); err != nil {
		pushAppLogErr(Tf("status_save_failed", err.Error()))
		return
	}
	markCfgClean()
	pushAppLog(T("log_starting"))
	if err := frpc.Start(configPath); err != nil {
		if errors.Is(err, errFrpcActive) {
			pushAppLogErr(T("frpc_already_active"))
		} else {
			pushAppLogErr(Tf("log_start_failed", err.Error()))
		}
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
	cfgDirty = true // 结构性改动：标记配置脏 / structural change: mark config dirty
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
	cfgDirty = true // 结构性改动：标记配置脏 / structural change: mark config dirty
}

// --- 配置自动保存（防抖） / Config auto-save (debounced) ---
// 服务端页与代理页的编辑直接 mutate appState.cfg（field/checkBox/optionRow 绑定的都是它的
// 字段指针），因此无需逐控件接线脏标记：每帧用哈希比对当前配置与「最近落盘基线」，不同则
// 原子落盘。落盘用 SaveConfig 的同一 MarshalTOML 路径，保证与磁盘完全一致。静默执行，不刷屏。
// Server/proxy edits mutate appState.cfg in place (field/checkBox/optionRow bind to its field
// pointers), so no per-widget dirty wiring is needed: each frame we hash the current config
// and compare it with the "last-persisted baseline"; on a diff we write atomically via the
// same MarshalTOML path SaveConfig uses, guaranteeing on-disk consistency. Silent, no log spam.

// cfgSavedHash 是最近一次成功落盘的配置哈希；与当前 appState.cfg 比较即可判断是否有未保存改动。
// cfgSavedHash is the hash of the last successfully persisted config; comparing it with the
// current appState.cfg reveals unsaved changes.
var cfgSavedHash uint64

// cfgDirty 标记配置可能已改动（任一编辑路径触发），供 autoSaveConfig 跳过「每 400ms 全量
// 序列化」——仅在脏时才会真正算哈希并比较。markCfgClean 在建立落盘基线时清掉它，因此
// 加载/切换/导入后不会把相同内容再次回写。
// cfgDirty marks that the config may have changed (set by any edit path) so autoSaveConfig can
// skip the per-400ms full MarshalTOML: it only hashes and compares when dirty. markCfgClean
// clears it when baselining, so a load/switch/import doesn't rewrite identical content.
var cfgDirty bool

// noteCfgEdit 标记配置已改动，触发下一轮自动保存检查。由字段控件在值真正变化时调用。
// noteCfgEdit marks the config dirty, arming the next auto-save check. Called by field widgets
// only when the value actually changes.
func noteCfgEdit() { cfgDirty = true }

// cfgAutoCheckAt 上次自动保存检查的时间戳（unix 纳秒），用于节流（约 400ms 比对一次）。
// cfgAutoCheckAt is the timestamp (unix nano) of the last auto-save check, throttling checks
// to roughly every 400ms.
var cfgAutoCheckAt int64

// configHash 基于 MarshalTOML 计算配置哈希（复用 SaveConfig 的序列化路径，保证与落盘一致）。
// configHash hashes the config via MarshalTOML (reusing SaveConfig's serialization so it
// matches what hits disk).
func configHash(c Config) uint64 {
	b, err := c.MarshalTOML()
	if err != nil {
		return 0
	}
	h := fnv.New64a()
	h.Write(b)
	return h.Sum64()
}

// markCfgClean 以当前配置为基线，避免刚加载/切换预设/导入后立刻把相同内容回写磁盘。
// markCfgClean baselines the current config so a fresh load/switch/import doesn't immediately
// rewrite identical content to disk.
func markCfgClean() {
	cfgSavedHash = configHash(appState.cfg)
	cfgDirty = false // 建立落盘基线后视为干净 / baselined → clean
}

// autoSaveConfig 每帧由 RootView 调用：节流到约 400ms 比对一次 appState.cfg，若与基线不同
// 则原子落盘并更新基线。配置仅在 GUI 主线程原地修改，故此处读取无竞争。
// autoSaveConfig is called every frame from RootView: throttled to ~400ms, it hashes
// appState.cfg and, if it differs from the baseline, writes atomically and updates the
// baseline. Config is only mutated in-place on the GUI main thread, so reading it here is race-free.
func autoSaveConfig() {
	now := time.Now().UnixNano()
	if now-cfgAutoCheckAt < int64(400*time.Millisecond) {
		return
	}
	cfgAutoCheckAt = now
	// 无改动时直接跳过：避免每 400ms 对整份配置做全量 MarshalTOML（代理多时主线程 CPU 偏高）。
	// Skip when clean: avoids a full MarshalTOML of the whole config every 400ms (which spikes
	// main-thread CPU when there are many proxies).
	if !cfgDirty {
		return
	}
	h := configHash(appState.cfg)
	if h == cfgSavedHash {
		cfgDirty = false // 哈希与基线一致，确认已无未保存改动 / hash matches baseline: nothing unsaved
		return
	}
	if err := SaveConfig(configPath, appState.cfg); err != nil {
		// 自动保存失败静默处理：不刷屏；启动 frpc（会重读配置）或用户手动导出时会暴露问题。
		// Silent on failure: no log spam; a failed save surfaces when frpc starts (re-reads
		// config) or the user exports manually.
		return
	}
	cfgSavedHash = h
	cfgDirty = false
}
