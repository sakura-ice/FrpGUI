// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// autosave_test.go：配置自动保存（防抖哈希比对）的回归测试。
// 覆盖：基线化后无改动不落盘、改动后落盘、400ms 节流跳过、节流窗口过后再次落盘。
// autosave_test.go: regression tests for debounced hash-based config auto-save.
// Covers: no write when unchanged after baselining, write on change, 400ms throttle
// skip, and write again once the throttle window has elapsed.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// readFileOrEmpty 读取文件内容；文件不存在时返回空串（不报错）。
// readFileOrEmpty reads a file, returning "" if it does not exist.
func readFileOrEmpty(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// TestAutoSaveConfig 验证自动保存的基线化、落盘、节流逻辑。
// TestAutoSaveConfig verifies auto-save baselining, write-on-change, and throttling.
func TestAutoSaveConfig(t *testing.T) {
	// 隔离全局状态，结束后还原，避免污染其它测试。
	// Isolate globals and restore them afterwards so other tests aren't polluted.
	origPath := configPath
	origCfg := appState.cfg
	origHash := cfgSavedHash
	origCheck := cfgAutoCheckAt
	origDirty := cfgDirty
	defer func() {
		configPath = origPath
		appState.cfg = origCfg
		cfgSavedHash = origHash
		cfgAutoCheckAt = origCheck
		cfgDirty = origDirty
	}()

	configPath = filepath.Join(t.TempDir(), "frpc.toml")
	appState.cfg = Config{ServerAddr: "s.example.com", ServerPort: 7000, User: "base"}

	// 基线化：以当前配置为落盘基线，避免刚加载就回写相同内容。
	// Baseline: current config is the persisted baseline, so a fresh load won't rewrite it.
	markCfgClean()

	// 基线化后无改动 → 自动保存不应产生任何落盘（文件不应存在）。
	// No change after baselining → auto-save must not write anything (file stays absent).
	autoSaveConfig()
	if got := readFileOrEmpty(t, configPath); got != "" {
		t.Fatalf("expected no file after baselined no-op, got content: %q", got)
	}

	// 改动配置（绕过节流：把上次检查时间清零，使其看起来已过期）。
	// 真实编辑会经字段控件/putConfig 把 cfgDirty 置位；这里直接置位以贴合新契约：
	// autoSaveConfig 仅在「脏」时才哈希比对、落盘。
	// Change the config; bypass throttle by zeroing the last-check time so it looks stale.
	// A real edit sets cfgDirty via the field widgets/putConfig; set it here to honor the new
	// contract: autoSaveConfig only hashes and writes when dirty.
	appState.cfg.User = "alpha"
	cfgDirty = true
	cfgAutoCheckAt = 0
	autoSaveConfig()

	got := readFileOrEmpty(t, configPath)
	if !strings.Contains(got, "alpha") {
		t.Fatalf("expected file to contain 'alpha' after change, got: %q", got)
	}

	// 节流：假装刚刚检查过（cfgAutoCheckAt 设为现在），即便配置再变（同样置脏）也不应落盘。
	// Throttle: pretend we just checked (cfgAutoCheckAt = now); even a further change (also
	// marked dirty) must not hit disk within the 400ms window.
	appState.cfg.User = "beta"
	cfgDirty = true
	cfgAutoCheckAt = time.Now().UnixNano()
	autoSaveConfig()
	if got := readFileOrEmpty(t, configPath); strings.Contains(got, "beta") {
		t.Fatalf("expected throttle to suppress write, but file contains 'beta': %q", got)
	}
	if !strings.Contains(got, "alpha") {
		t.Fatalf("throttled write must not clobber 'alpha', got: %q", got)
	}

	// 节流窗口过后（把检查时间设为 500ms 前）→ 再次改动（置脏）应落盘。
	// After the throttle window (set last-check 500ms in the past) → a (dirty) change writes again.
	appState.cfg.User = "gamma"
	cfgDirty = true
	cfgAutoCheckAt = time.Now().Add(-500 * time.Millisecond).UnixNano()
	autoSaveConfig()
	if got := readFileOrEmpty(t, configPath); !strings.Contains(got, "gamma") {
		t.Fatalf("expected file to contain 'gamma' after throttle window, got: %q", got)
	}
}

// TestConfigHashStable 验证同一配置哈希稳定、不同配置哈希不同，
// 这是「防抖比对」正确性的前提。
// TestConfigHashStable verifies the hash is stable for identical configs and differs
// for changed configs — the precondition for correct debounced comparison.
func TestConfigHashStable(t *testing.T) {
	a := Config{ServerAddr: "h", ServerPort: 7000, User: "u"}
	b := Config{ServerAddr: "h", ServerPort: 7000, User: "u"}
	c := Config{ServerAddr: "h", ServerPort: 7000, User: "v"}

	if ha, hb := configHash(a), configHash(b); ha == 0 || ha != hb {
		t.Fatalf("identical configs must hash equal and non-zero: ha=%d hb=%d", ha, hb)
	}
	if ha, hc := configHash(a), configHash(c); ha == hc {
		t.Fatalf("different configs must hash differently: ha=%d hc=%d", ha, hc)
	}
}
