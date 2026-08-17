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
//
// 兜底：简体中文/繁体中文/英文三套经 embed 编译进二进制（见 lang_builtin.go），
// 即便用户删光 lang/*.toml 也始终可用；磁盘同名 .toml 覆盖内置（同名则覆盖）。
// Fallback: Simplified/Traditional Chinese/English are embedded in the binary (see lang_builtin.go)
// and always usable even if every lang/*.toml is deleted; a same-named on-disk .toml overrides
// the built-in.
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

// loadLang 载入指定语言到 langStrings：同名磁盘文件优先（用户可覆盖内置），缺失则回退
// 内嵌兜底，再不行回退内置英文，避免界面满屏 "!key"。
// loadLang loads a language into langStrings: a same-named on-disk file takes priority (user
// override), a missing file falls back to the embedded pack, and a total miss falls back to the
// embedded English pack so the UI never floods with "!key".
func loadLang(lang string) {
	// 同名磁盘文件优先（覆盖内置）。
	// A same-named on-disk file wins (overrides the built-in).
	if data, err := os.ReadFile(langFile(lang)); err == nil {
		applyLangData(data)
		return
	}
	// 文件缺失 → 内嵌兜底（简体中文/繁体中文/英文）。
	// File missing → embedded fallback (Simplified/Traditional Chinese/English).
	if b, ok := builtinLangBytes(lang); ok {
		applyLangData(b)
		return
	}
	// 既无文件也无内置（如被删除的其它语言）→ 回退内置英文。
	// Neither file nor built-in (e.g. a deleted extra language) → embedded English fallback.
	if b, ok := builtinLangBytes("en"); ok {
		applyLangData(b)
		fmt.Fprintln(os.Stderr, "load lang failed, fallback to en:", lang)
		return
	}
	fmt.Fprintln(os.Stderr, "load lang failed, no built-in pack for", lang)
}

// applyLangData 把一份语言包 TOML 解析并写入当前生效的 langStrings；解析失败仅告警。
// applyLangData parses a language-pack TOML into the active langStrings; on parse failure it warns.
func applyLangData(data []byte) {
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

// langPriority 语言菜单中固定排在最前的几种语言码：简体中文 → 繁体中文 → 英文。
// 其余语言无论来自内嵌兜底还是磁盘文件，都按字母升序排在它们之后。
// langPriority lists the language codes pinned to the top of the menu: Simplified Chinese →
// Traditional Chinese → English. All other languages (embedded or from disk) follow in ascending
// alphabetical order.
var langPriority = []string{"zh-CN", "zh-TW", "en"}

// enumerateLangs 枚举所有可用的语言码，去重并按「固定优先 + 字母序」排列。
// 简体中文/繁体中文/英文始终排在最前（即便用户删光 lang/*.toml 也如此，见内置兜底），
// 其余语言（内嵌或磁盘）按字母升序跟在后面，保证语言菜单顺序稳定、可读。
// enumerateLangs lists every available language code, deduplicated and ordered as
// "pinned priority then alphabetical". zh-CN/zh-TW/en always lead (even with every lang/*.toml
// deleted, thanks to the embedded fallback), and the rest follow in ascending alphabetical order.
func enumerateLangs() []string {
	seen := map[string]bool{}
	var codes []string
	// 内嵌兜底语言始终可用——即便用户删光了所有 lang/*.toml，也不会出现「无语言可选」。
	// Built-in fallback languages are always present, so deleting every lang/*.toml can never
	// leave the app without a selectable language.
	for _, code := range builtinLangCodes {
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	// 文件语言包（同名则覆盖内置，仅追加尚未出现的）。
	// File packs (a same-named file overrides the built-in; only newly-seen codes are appended).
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
			codes = append(codes, code)
		}
	}
	// 排列：固定优先语言按既定顺序置顶，其余按字母升序排在其后。
	// Order: pinned-priority codes go first in their fixed order; the rest follow alphabetically.
	var out, others []string
	for _, code := range codes {
		if isPriorityLang(code) {
			continue
		}
		others = append(others, code)
	}
	sort.Strings(others)
	for _, p := range langPriority {
		if seen[p] {
			out = append(out, p)
		}
	}
	out = append(out, others...)
	return out
}

// isPriorityLang 判断语言码是否属于固定优先集合（简中/繁中/英）。
// isPriorityLang reports whether a code is in the pinned-priority set (zh-CN/zh-TW/en).
func isPriorityLang(code string) bool {
	for _, p := range langPriority {
		if p == code {
			return true
		}
	}
	return false
}

// langNameOf 取语言包自身的显示名（lang_name 键）；缺失时回退到语言码。
// 用于在语言菜单里用「该语言自己的写法」列出，避免当前语言不是它时读不出来。
// langNameOf returns a pack's own display name (the lang_name key), falling back to the code.
// This lets the language menu list each pack in its own language.
func langNameOf(code string) string {
	// 先文件（同名覆盖内置），再内嵌兜底，最后回退语言码。
	// File first (same-name override), then embedded fallback, finally the code itself.
	if data, err := os.ReadFile(langFile(code)); err == nil {
		if name, ok := langNameFromData(data); ok {
			return name
		}
	}
	if b, ok := builtinLangBytes(code); ok {
		if name, ok := langNameFromData(b); ok {
			return name
		}
	}
	return code
}

// langNameFromData 从语言包 TOML 字节里取 lang_name；缺失或空白返回 ("", false)。
// langNameFromData extracts lang_name from a pack's TOML bytes; ("", false) if missing/blank.
func langNameFromData(data []byte) (string, bool) {
	var tbl map[string]string
	if err := toml.Unmarshal(data, &tbl); err != nil {
		return "", false
	}
	if n, ok := tbl["lang_name"]; ok && strings.TrimSpace(n) != "" {
		return n, true
	}
	return "", false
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
