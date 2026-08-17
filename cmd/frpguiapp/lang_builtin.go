// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 内嵌兜底语言包：简体中文、繁体中文、英文。
//
// 与主题的「内置 minimal/dark + 同名文件覆盖」模式一致——即便用户删光了所有 lang/*.toml，
// 这三套也始终编译进二进制、永远可选可用；若磁盘上存在同名 <code>.toml，则覆盖内置版本
// （同名则覆盖）。其余 13 种语言仍纯文件扩展（删了就从菜单消失），与旧行为一致。
//
// Built-in fallback language packs: Simplified Chinese, Traditional Chinese, English.
// Mirroring the theme model (built-in minimal/dark + same-name file override): even if the user
// deletes every lang/*.toml, these three are compiled into the binary and always selectable; a
// same-named <code>.toml on disk overrides the built-in. The other 13 languages stay pure file
// extensions (gone from the menu if deleted), as before.
package main

import "embed"

// builtinLangCodes 是内嵌兜底语言的固定集合（按字母序），始终出现在语言菜单里。
// builtinLangCodes is the fixed set of embedded fallback languages, always present in the menu.
var builtinLangCodes = []string{
	"en",
	"zh-CN",
	"zh-TW",
}

// builtinLangFS 内嵌的语言包 TOML。内容与仓库根 lang/ 下同名文件一致；构建脚本会在编译前
// 从 lang/ 同步覆盖这三份，保证「仓库根 lang/ 为唯一来源」，内嵌只是它的编译期快照。
// builtinLangFS embeds the language-pack TOMLs, identical to the same-named files under repo-root
// lang/. The build script syncs these three from lang/ before compiling, keeping repo-root lang/
// as the single source of truth and the embed as a compile-time snapshot.
//
//go:embed builtinlang/en.toml builtinlang/zh-CN.toml builtinlang/zh-TW.toml
var builtinLangFS embed.FS

// builtinLangBytes 取内嵌语言包的原始 TOML；不存在返回 (nil, false)。
// builtinLangBytes returns the embedded pack's raw TOML; (nil, false) if absent.
func builtinLangBytes(code string) ([]byte, bool) {
	b, err := builtinLangFS.ReadFile("builtinlang/" + code + ".toml")
	if err != nil {
		return nil, false
	}
	return b, true
}
