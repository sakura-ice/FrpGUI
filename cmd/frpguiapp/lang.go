// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：界面文案的加载与查询（集中管理，便于做多语言包）。
// Package main: UI text loading and lookup (centralized for multilingual language packs).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// langStrings 为当前语言包的键值表；界面文案全部经 T() 取用，不写死在代码里。
// langStrings is the key-value table for the active language pack; all UI text is fetched via
// T() instead of being hardcoded in the source.
var langStrings = map[string]string{}

// loadLang 载入指定语言文件（如 "zh-CN"）到 langStrings；失败则在终端告警并保持现状。
// loadLang loads a language file (e.g. "zh-CN") into langStrings; on failure it warns on the
// terminal and keeps the current state.
func loadLang(lang string) {
	path := langFile(lang)
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "load lang failed:", err)
		return
	}
	var tbl map[string]string
	if err := toml.Unmarshal(data, &tbl); err != nil {
		fmt.Fprintln(os.Stderr, "parse lang failed:", err)
		return
	}
	langStrings = tbl
}

// langFile 解析语言文件路径：优先 exe 同目录的 lang/<lang>.toml，回退当前目录。
// langFile resolves the language file path: prefer <exe_dir>/lang/<lang>.toml, fall back to
// the current directory.
func langFile(lang string) string {
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "lang", lang+".toml"); fileExists(p) {
			return p
		}
	}
	return filepath.Join("lang", lang+".toml")
}

// fileExists 判断文件是否存在且非目录。
// fileExists reports whether the path exists and is not a directory.
func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// T 取界面文案；键缺失时返回 "!key" 以便在开发期发现漏翻。
// T fetches UI text; if the key is missing it returns "!key" so untranslated keys surface
// during development.
func T(key string) string {
	if v, ok := langStrings[key]; ok {
		return v
	}
	return "!" + key
}

// Tf 取带占位符的界面文案并按 fmt.Sprintf 填充（%s 等由代码提供）。
// Tf fetches UI text with placeholders and fills them via fmt.Sprintf (%s etc. supplied by
// the code).
func Tf(key string, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}
