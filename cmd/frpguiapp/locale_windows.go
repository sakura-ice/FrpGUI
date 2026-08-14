// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// locale_windows.go：Windows 下通过系统 API 取用户首选 UI 语言。
// locale_windows.go: on Windows, fetch the user's preferred UI language via the system API.
//go:build windows

package main

import "golang.org/x/sys/windows"

// osLangFromSystem 返回 Windows 用户首选 UI 语言（如 "en-US"、"zh-CN"）。
// osLangFromSystem returns the Windows user-preferred UI language (e.g. "en-US", "zh-CN").
func osLangFromSystem() string {
	tags, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(tags) == 0 {
		return ""
	}
	return tags[0]
}
