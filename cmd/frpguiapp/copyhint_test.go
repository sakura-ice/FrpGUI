// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestMain 在测试启动时为 T() 加载英文包，使所有测试里的文案取值确定、可断言。
// go test 在 cmd/frpguiapp 下运行，langFile 的 cwd 回退（"lang"）找不到文件，
// 故先 chdir 到仓库根（用本文件位置反推），让 loadLang 的回退路径生效。
// TestMain loads the English pack so T() is deterministic. Since go test runs inside
// cmd/frpguiapp, loadLang's cwd fallback ("lang") would miss; chdir to the repo root
// (derived from this file's path) first so the fallback resolves.
func TestMain(m *testing.M) {
	if _, file, _, ok := runtime.Caller(0); ok {
		pkgDir := filepath.Dir(file)                   // .../cmd/frpguiapp
		repoRoot := filepath.Dir(filepath.Dir(pkgDir)) // repo root
		_ = os.Chdir(repoRoot)
	}
	loadLang("en")
	os.Exit(m.Run())
}

// TestSetCopyHintFormat 验证提示带 HH:MM:SS 前缀且文案来自语言包。
// TestSetCopyHintFormat verifies the hint carries an HH:MM:SS prefix and the localized message.
func TestSetCopyHintFormat(t *testing.T) {
	appState.logCopyHint = ""
	appState.logCopyHintUntil = time.Time{}
	setCopyHint()
	if appState.logCopyHint == "" {
		t.Fatal("setCopyHint left hint empty")
	}
	// 前缀应为 8 字符的 HH:MM:SS，后接一个空格与文案。
	// The prefix should be the 8-char HH:MM:SS followed by a space and the message.
	if len(appState.logCopyHint) < 9 || appState.logCopyHint[8] != ' ' {
		t.Fatalf("hint prefix wrong: %q", appState.logCopyHint)
	}
	// 前缀形如 HH:MM:SS（8 字符 + 空格）；秒级精度，允许与断言时刻差 1 秒，
	// 只需结构正确即可。
	// The prefix looks like HH:MM:SS (8 chars + space); second-precision, so allow a
	// 1s drift vs the assertion moment — only the structure must be correct.
	if !strings.Contains(appState.logCopyHint[:8], ":") {
		t.Fatalf("hint time prefix malformed: %q", appState.logCopyHint[:8])
	}
	want := T("log_copied_hint")
	if !strings.Contains(appState.logCopyHint, want) {
		t.Errorf("hint missing localized message: got %q, want contains %q", appState.logCopyHint, want)
	}
}

// TestSetCopyHintOverwrite 验证 3 秒内再次复制会覆盖提示并将到期时刻顺延 3 秒（不叠加）。
// TestSetCopyHintOverwrite verifies a copy within 3s overwrites the hint and slides the
// expiry 3s forward (no stacking).
func TestSetCopyHintOverwrite(t *testing.T) {
	appState.logCopyHint = ""
	appState.logCopyHintUntil = time.Time{}
	setCopyHint()
	first := appState.logCopyHintUntil
	if first.Sub(time.Now()) < 2*time.Second || first.Sub(time.Now()) > 4*time.Second {
		t.Fatalf("first expiry not ~3s out: %v", first)
	}
	// 模拟 1 秒后再复制一次。
	// Simulate a second copy 1s later.
	time.Sleep(time.Second)
	setCopyHint()
	second := appState.logCopyHintUntil
	if !second.After(first) {
		t.Errorf("second copy did not slide expiry forward: first=%v second=%v", first, second)
	}
	if second.Sub(time.Now()) < 2*time.Second || second.Sub(time.Now()) > 4*time.Second {
		t.Errorf("second expiry not ~3s out: %v", second)
	}
}

// TestCopyHintVisibleDecision 验证可见性判定：未到期可见、到期不可见、空串不可见。
// TestCopyHintVisibleDecision verifies visibility: visible before expiry, hidden after,
// hidden when empty.
func TestCopyHintVisibleDecision(t *testing.T) {
	appState.logCopyHint = "12:00:00 Logs copied"
	appState.logCopyHintUntil = time.Now().Add(3 * time.Second)
	if !copyHintVisible() {
		t.Error("expected visible before expiry")
	}
	appState.logCopyHintUntil = time.Now().Add(-time.Second)
	if copyHintVisible() {
		t.Error("expected hidden after expiry")
	}
	appState.logCopyHint = ""
	if copyHintVisible() {
		t.Error("expected hidden when hint is empty")
	}
}
