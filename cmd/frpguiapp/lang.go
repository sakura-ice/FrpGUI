// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：界面文案的加载与查询（集中管理，便于做多语言包）。
// Package main: UI text loading and lookup (centralized for multilingual language packs).
//
// 语言包是「放文件即生效」的：lang/<语言码>.toml。本文件负责枚举所有已安装的语言包、
// 按操作系统区域推断默认语言、以及按键名取文案。新增一国语言只需丢一个 toml，
// 无需改代码；语言菜单会动态列出每个包自己的 lang_name。
// Language packs are drop-in: lang/<code>.toml. This file enumerates installed packs,
// infers the default from the OS locale, and looks up text by key. Adding a language is just
// dropping a toml — no code change; the language menu lists each pack by its own lang_name.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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

// langDirs 返回候选的语言包目录（按优先级）。exe 同级 lang/ 优先；
// macOS .app 打包后 exe 在 Contents/MacOS/，语言文件落在 Contents/Resources/lang；
// 最后回退当前目录（开发期直接从仓库跑）。
// langDirs returns candidate language-pack directories (in priority order). The exe-sibling
// lang/ comes first; a macOS .app bundles the exe in Contents/MacOS/ with langs in
// Contents/Resources/lang; cwd is the dev fallback.
func langDirs() []string {
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(base, "lang"))
		dirs = append(dirs, filepath.Join(base, "..", "Resources", "lang"))
	}
	dirs = append(dirs, "lang")
	return dirs
}

// langFile 解析语言文件路径：在各候选目录中查找 <lang>.toml，返回首个存在的。
// langFile resolves the language file path: returns the first existing <lang>.toml among the
// candidate directories.
func langFile(lang string) string {
	for _, dir := range langDirs() {
		if p := filepath.Join(dir, lang+".toml"); fileExists(p) {
			return p
		}
	}
	return filepath.Join("lang", lang+".toml")
}

// enumerateLangs 枚举所有可用的语言码（取各 lang 目录下的 *.toml 文件名，去重并排序）。
// enumerateLangs lists every available language code (the *.toml basename in any lang dir,
// deduplicated and sorted).
func enumerateLangs() []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range langDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".toml") {
				continue
			}
			code := strings.TrimSuffix(name, ".toml")
			if code == "" || seen[code] {
				continue
			}
			seen[code] = true
			out = append(out, code)
		}
	}
	sort.Strings(out)
	return out
}

// langNameOf 取语言包自身的显示名（lang_name 键）；缺失时回退到语言码。
// 用于在语言菜单里用「该语言自己的写法」列出，避免当前语言不是它时读不出来。
// langNameOf returns a pack's own display name (the lang_name key), falling back to the code.
// This lets the language menu list each pack in its own language.
func langNameOf(code string) string {
	p := langFile(code)
	data, err := os.ReadFile(p)
	if err != nil {
		return code
	}
	var tbl map[string]string
	if err := toml.Unmarshal(data, &tbl); err != nil {
		return code
	}
	if n, ok := tbl["lang_name"]; ok && n != "" {
		return n
	}
	return code
}

// normalizeLangTag 把操作系统返回的区域串规范化为小写「语言-地区」形式。
// 例：zh_CN.UTF-8 → zh-cn；en-US → en-us。
// normalizeLangTag normalizes an OS locale string to lowercase "lang-region".
// e.g. zh_CN.UTF-8 → zh-cn; en-US → en-us.
func normalizeLangTag(raw string) string {
	if i := strings.Index(raw, "."); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.ReplaceAll(raw, "_", "-")
	return strings.ToLower(raw)
}

// matchLang 在可用语言码中匹配推断出的区域：先精确（忽略大小写），再按语言前缀，
// 都失败返回 ""。例：推断 "zh-cn" 匹配可用码 "zh-CN"；推断 "de-de" 在无德语包时失败。
// matchLang matches an inferred locale against available codes: exact (case-insensitive)
// first, then by language prefix; returns "" on no match.
func matchLang(detected string, available []string) string {
	detected = strings.ToLower(detected)
	for _, a := range available {
		if strings.ToLower(a) == detected {
			return a
		}
	}
	dlang := strings.SplitN(detected, "-", 2)[0]
	for _, a := range available {
		alang := strings.SplitN(strings.ToLower(a), "-", 2)[0]
		if alang == dlang {
			return a
		}
	}
	return ""
}

// detectOSLang 推断操作系统界面语言码（小写）。先看环境变量（mac/Linux 及部分 Windows
// 环境都设），再看平台专属接口（Windows 用 GetUserPreferredUILanguages，见 locale_*.go）。
// 仅返回区域串，是否真的有对应语言包由调用方 matchLang 决定。
// detectOSLang infers the OS UI language code (lowercase). It checks env vars first
// (set on macOS/Linux and some Windows setups), then the platform-specific interface
// (Windows GetUserPreferredUILanguages; see locale_*.go). It returns only the locale string;
// whether a matching pack exists is decided by matchLang at the call site.
func detectOSLang() string {
	for _, e := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(e); v != "" {
			return normalizeLangTag(v)
		}
	}
	if s := osLangFromSystem(); s != "" {
		return normalizeLangTag(s)
	}
	return ""
}

// defaultLang 在无法匹配时给出兜底语言：优先 en（国际中性），否则第一个可用语言，都没有返回 ""。
// defaultLang provides a fallback when no match: prefer "en" (internationally neutral), else
// the first available language, else "".
func defaultLang(available []string) string {
	for _, a := range available {
		if strings.EqualFold(a, "en") {
			return a
		}
	}
	if len(available) > 0 {
		return available[0]
	}
	return ""
}

// osLangFromSystem 由平台专属接口返回区域串；其实现按平台分别放在
// locale_windows.go（Windows，用系统 API）与 locale_other.go（非 Windows，返回 ""）中，
// 二者用 //go:build 互斥，保证每个平台恰好一个定义。
// osLangFromSystem returns the locale from a platform-specific interface; its implementations
// live in locale_windows.go (Windows, system API) and locale_other.go (non-Windows, returns "")
// under mutually exclusive //go:build tags, so exactly one definition exists per platform.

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
