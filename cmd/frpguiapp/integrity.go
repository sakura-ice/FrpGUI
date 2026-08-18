// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// integrity.go：frpc 二进制完整性校验（供应链可观测性）。
//
// 设计 / Design：
//   - computeSHA256 计算任意文件的 SHA256（hex 小写）；
//   - loadPinnedHash 读取与 frpc 同目录的 frpc.sha256 基准（可由 `sha256sum` 产出，
//     或 `go run ./tools sbom` 之外单独维护），首行即期望哈希；
//   - CheckFRPCIntegrity 定位 frpc、算哈希、与基准比对：无基准时仅报告哈希（信息性），
//     有基准但不一致时 Matched=false。启动时据此仅告警、不阻断——允许用户自行更新 frpc。
//
// 敏感性与局限 / Caveat：校验基准（frpc.sha256）需由发布方随 frpc 一并分发并妥善保管；
// 本程序不内置 frpc（见项目约定），故基准也由部署侧提供。
//
// integrity.go: frpc binary integrity check (supply-chain observability).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
)

// FRPCIntegrity 描述一次 frpc 二进制完整性校验的结果。
// FRPCIntegrity describes the outcome of one frpc binary integrity check.
type FRPCIntegrity struct {
	Path    string // 实际定位到的 frpc 路径 / the located frpc path
	Hash    string // SHA256（hex 小写）/ SHA256 (lowercase hex)
	Pinned  string // 校验基准（frpc.sha256 首行），无基准时为空 / baseline (first line of frpc.sha256); empty when absent
	HasPin  bool   // 是否存在校验基准文件 / whether a baseline file exists
	Matched bool   // 有基准时是否与基准一致 / matches the baseline when one exists
	Err     error  // 定位或读取失败 / locate/read failure
}

// computeSHA256 返回文件的 SHA256（hex 小写）。
// computeSHA256 returns the file's SHA256 (lowercase hex).
func computeSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// loadPinnedHash 读取 binPath 同目录下的 binPath+".sha256" 基准文件，返回其首个有效行
// （去空白）。文件不存在时返回 ("", nil)；支持 "hash" 或 "hash  filename"（sha256sum 输出）
// 两种写法，并忽略空行与以 # 开头的注释行。
// loadPinnedHash reads the baseline file binPath+".sha256" and returns its first valid line
// (trimmed). Returns ("", nil) when the file is absent; supports both "hash" and
// "hash  filename" (sha256sum output) and ignores blank / "#"-comment lines.
func loadPinnedHash(binPath string) (string, error) {
	data, err := os.ReadFile(binPath + ".sha256")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 取首个空白前的字段（兼容 sha256sum 的 "hash  filename" 形式）。
		// Take the field before the first whitespace (sha256sum's "hash  filename" form).
		if i := strings.IndexAny(line, " \t"); i >= 0 {
			line = line[:i]
		}
		return strings.ToLower(line), nil
	}
	return "", nil
}

// CheckFRPCIntegrity 定位 frpc 并计算其 SHA256，与同级 frpc.sha256 基准（若有）比对。
// 无基准时仅报告哈希（信息性）；有基准但不一致时 Matched=false。
// CheckFRPCIntegrity locates frpc, computes its SHA256, and compares it against a sibling
// frpc.sha256 baseline when present. With no baseline it only reports the hash; with a
// baseline that doesn't match, Matched is false.
func CheckFRPCIntegrity() FRPCIntegrity {
	bin, err := findFrpc()
	if err != nil {
		return FRPCIntegrity{Err: err}
	}
	hash, err := computeSHA256(bin)
	if err != nil {
		return FRPCIntegrity{Path: bin, Err: err}
	}
	pin, perr := loadPinnedHash(bin)
	if perr != nil {
		return FRPCIntegrity{Path: bin, Hash: hash, Err: perr}
	}
	res := FRPCIntegrity{Path: bin, Hash: hash, Pinned: pin, HasPin: pin != ""}
	res.Matched = !res.HasPin || strings.EqualFold(res.Hash, res.Pinned)
	return res
}

// frpcIntegrityText 把校验结果渲染为面向用户的单行文案（含哈希或告警）。
// frpcIntegrityText renders the check result as a single user-facing line (hash or warning).
func frpcIntegrityText(ig FRPCIntegrity) string {
	if ig.Err != nil {
		// frpc 缺失是已知的可本地化情形，用 frpc_missing 而非把英文哨兵错误串进去；
		// 其余技术错误（哈希计算/基准读取失败）保留原样（按 Status() 约定不翻译）。
		// frpc-missing is a known localizable case — use frpc_missing rather than the raw
		// English sentinel; other technical errors (hash/pin read) stay verbatim per the
		// Status() convention of leaving technical details untranslated.
		if errors.Is(ig.Err, errFrpcNotFound) {
			return T("frpc_missing")
		}
		return Tf("tool_frpc_err", ig.Err.Error())
	}
	if !ig.HasPin {
		return Tf("tool_frpc_no_pin", ig.Hash)
	}
	if ig.Matched {
		return Tf("tool_frpc_matched", ig.Hash)
	}
	return Tf("tool_frpc_mismatch", ig.Hash)
}
