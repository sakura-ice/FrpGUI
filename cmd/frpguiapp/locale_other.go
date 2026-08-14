// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// locale_other.go：非 Windows 平台无系统专属接口，区域检测交由 detectOSLang 的环境变量分支。
// locale_other.go: non-Windows platforms have no system-specific interface; locale detection
// falls back to env vars in detectOSLang.
//go:build !windows

package main

// osLangFromSystem 非 Windows 下保持默认（返回 ""）；区域检测由 detectOSLang 的环境变量分支处理。
// osLangFromSystem stays default (returns "") on non-Windows; locale detection is handled by
// the env-var branch in detectOSLang.
func osLangFromSystem() string { return "" }
