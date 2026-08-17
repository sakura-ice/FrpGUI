// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// build.go：跨平台构建助手（纯 Go，无外部依赖、无 cgo）。
// 用法 / Usage:
//
//	go run ./tools                 # 按当前系统构建 / build for the host OS
//	go run ./tools windows         # 交叉构建 Windows (FrpGUI.exe)
//	go run ./tools linux           # 交叉构建 Linux
//	go run ./tools darwin          # 交叉构建 macOS
//	go run ./tools sha256          # 仅重算 build/checksums.sha256（签名后调用）
//
// 除 macOS（cocoabackend 经 AppKit 走 cgo，须 CGO_ENABLED=1）外，其余目标 CGO_ENABLED=0
// （自绘文件选择器已取代 sqweek/dialog，无 cgo 依赖），Windows 额外加 -H windowsgui（隐藏控制台窗口）。
// All targets except macOS use CGO_ENABLED=0 (the self-drawn picker replaced sqweek/dialog, so no
// cgo); macOS needs CGO_ENABLED=1 (cocoabackend uses AppKit via cgo), and Windows additionally gets
// -H windowsgui (hide the console window).
//
// 每次构建（含资产复制）完成后，构建脚本会顺手写出 build/checksums.sha256（覆盖所有已构建的
// FrpGUI / FrpGUI.exe 产物，以及仓库根的 sbom.json），使校验和在「打包时」一并产出，无需另行
// 手动计算。CI 在签名（会改变二进制哈希）后再次调用 `go run ./tools sha256` 重算。
// After every build (assets included) this script also writes build/checksums.sha256 covering all
// built FrpGUI / FrpGUI.exe artifacts plus the repo-root sbom.json, so the SHA lands with the build
// artifacts — no separate manual step. CI re-runs `go run ./tools sha256` after signing (which
// changes the binary hashes).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// cgoForTarget 返回该目标系统的 CGO_ENABLED 取值。
// cgoForTarget returns the CGO_ENABLED value for the target OS.
func cgoForTarget(goos string) string {
	if goos == "darwin" {
		return "CGO_ENABLED=1" // cocoabackend 经 AppKit 走 cgo / cocoabackend uses AppKit via cgo
	}
	return "CGO_ENABLED=0" // win32backend / x11backend / waylandbackend 均为纯 Go
}

// copyAsset 将运行时资产（目录或单文件）从仓库根复制到构建输出目录，
// 使产物自带 lang/、theme/ 等，可直接从 build/<平台>-amd64/ 运行，无需从仓库根启动。
// copyAsset mirrors a runtime asset (a dir or a single file) from the repo root into the
// build output dir so the artifact is self-contained (lang/, theme/, ...) and runnable
// straight from build/<platform>-amd64/ without the repo root as cwd.
func copyAsset(rel, outDir string) {
	src := rel
	dst := filepath.Join(outDir, rel)
	info, err := os.Stat(src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "跳过资产（不存在）/ skip asset (missing): %s: %v\n", rel, err)
		return
	}
	if info.IsDir() {
		if err := copyDir(src, dst); err != nil {
			fmt.Fprintf(os.Stderr, "复制资产目录失败 / copy asset dir failed: %s: %v\n", rel, err)
			os.Exit(1)
		}
		fmt.Printf("复制资产 / asset: %s/ -> %s\n", rel, dst)
		return
	}
	if err := copyFile(src, dst); err != nil {
		fmt.Fprintf(os.Stderr, "复制资产文件失败 / copy asset file failed: %s: %v\n", rel, err)
		os.Exit(1)
	}
	fmt.Printf("复制资产 / asset: %s -> %s\n", rel, dst)
}

// copyDir 递归复制目录（保持文件权限）。
// copyDir recursively copies a directory, preserving file modes.
func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(s, d); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(s, d); err != nil {
			return err
		}
	}
	return nil
}

// copyFile 复制单个文件（保持权限）。
// copyFile copies a single file, preserving its mode.
func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}

// syncBuiltinLangs 在编译前把仓库根 lang/ 下的三套兜底语言包（en/zh-CN/zh-TW）同步进
// cmd/frpguiapp/builtinlang/，供 //go:embed 编译进二进制。这样「仓库根 lang/ 为唯一来源」，
// 内嵌只是它的编译期快照——改语言包只改一处，构建自动同步。根 lang/ 缺失某份（不应发生）
// 则报错退出。
// syncBuiltinLangs mirrors the three fallback packs (en/zh-CN/zh-TW) from repo-root lang/ into
// cmd/frpguiapp/builtinlang/ before compiling, so //go:embed bakes them into the binary. Repo-root
// lang/ stays the single source of truth; the embed is just a compile-time snapshot — edit once.
func syncBuiltinLangs() {
	const dstDir = "cmd/frpguiapp/builtinlang"
	for _, code := range []string{"en", "zh-CN", "zh-TW"} {
		src := filepath.Join("lang", code+".toml")
		dst := filepath.Join(dstDir, code+".toml")
		if err := copyFile(src, dst); err != nil {
			fmt.Fprintf(os.Stderr, "同步内嵌语言包失败 / sync builtin lang failed: %s: %v\n", code, err)
			os.Exit(1)
		}
	}
	fmt.Println("同步内嵌语言包 / synced builtin langs: en, zh-CN, zh-TW")
}

// sha256File 返回单文件的 SHA-256 十六进制串。
// sha256File returns the hex SHA-256 of a single file.
func sha256File(p string) (string, error) {
	f, err := os.Open(p)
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

// writeChecksums 计算 build/ 下所有 FrpGUI / FrpGUI.exe 产物（及仓库根 sbom.json，若存在）
// 的 SHA-256，写入 build/checksums.sha256。供「打包时一并生成校验和」以及 CI 签名后重算使用。
// 条目均相对于仓库根（build/<平台>-amd64/FrpGUI、sbom.json），与 sha256sum 默认格式一致。
// writeChecksums computes SHA-256 of every FrpGUI / FrpGUI.exe artifact under build/ (and the
// repo-root sbom.json if present), writing build/checksums.sha256. Used both for "emit checksums
// alongside the build" and to re-compute after CI signing changes the binaries. Entries are
// repo-root-relative (build/<platform>-amd64/FrpGUI, sbom.json), matching sha256sum's format.
func writeChecksums() {
	const buildRoot = "build"
	de, err := os.ReadDir(buildRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "未找到 build/ 目录，跳过校验和 / no build dir, skip checksums: %v\n", err)
		return
	}
	type art struct{ abs, rel string }
	var files []art
	for _, d := range de {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(buildRoot, d.Name())
		for _, name := range []string{"FrpGUI", "FrpGUI.exe"} {
			p := filepath.Join(dir, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				rel, _ := filepath.Rel(".", p)
				files = append(files, art{p, rel})
			}
		}
	}
	// 若存在仓库根的 sbom.json（SBOM 步骤已生成），一并纳入校验和。
	// Include the repo-root sbom.json if the SBOM step already produced it.
	if fi, err := os.Stat("sbom.json"); err == nil && !fi.IsDir() {
		files = append(files, art{"sbom.json", "sbom.json"})
	}
	if len(files) == 0 {
		fmt.Println("无构建产物，跳过校验和 / no artifacts, skip checksums")
		return
	}
	var sb strings.Builder
	for _, f := range files {
		h, err := sha256File(f.abs)
		if err != nil {
			fmt.Fprintf(os.Stderr, "校验和计算失败 / checksum failed: %s: %v\n", f.abs, err)
			os.Exit(1)
		}
		fmt.Fprintf(&sb, "%s  %s\n", h, f.rel)
	}
	out := filepath.Join(buildRoot, "checksums.sha256")
	if err := os.WriteFile(out, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入校验和失败 / write checksums failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("已生成校验和 / checksums: %s (%d 个产物)\n", out, len(files))
}

func main() {
	target := ""
	if len(os.Args) > 1 {
		target = os.Args[1]
	}
	// sbom 子命令走独立的 SBOM 生成逻辑（见 sbom.go），不参与交叉构建。
	// The sbom subcommand delegates to the SBOM generator (sbom.go), not the cross-build.
	if target == "sbom" {
		out := "sbom.json"
		if len(os.Args) > 2 {
			out = os.Args[2]
		}
		if err := runSBOM(out); err != nil {
			fmt.Fprintf(os.Stderr, "SBOM 生成失败 / SBOM failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	// sha256 / checksum 子命令：仅重算 build/checksums.sha256（CI 签名后调用），不触发构建。
	// The sha256 / checksum subcommand only re-emits build/checksums.sha256 (used after CI
	// signing); it does not trigger a build.
	if target == "sha256" || target == "checksum" {
		writeChecksums()
		return
	}
	goos := target
	if goos == "" {
		goos = runtime.GOOS
	}
	switch goos {
	case "windows", "linux", "darwin":
	default:
		fmt.Fprintf(os.Stderr, "不支持的目标系统 / unsupported target: %s\n", goos)
		os.Exit(2)
	}
	goarch := "amd64" // 当前仅构建 amd64（GUI 未做 386/arm 适配）/ only amd64 is built today

	// 编译前先把三套兜底语言包同步进内嵌目录（保证 embed 与仓库根 lang/ 一致）。
	// Sync the three fallback packs into the embed dir before compiling (keep embed == repo-root lang/).
	syncBuiltinLangs()

	// 构建产物统一输出到 build/<goos>-<goarch>/ 子目录，按平台区分，避免污染仓库根目录；
	// 该目录已被 .gitignore 的 build/ 规则忽略，不会误提交。
	// All artifacts go to build/<goos>-<goarch>/ so they're grouped by platform and stay out of
	// the repo root; build/ is ignored by .gitignore.
	outDir := filepath.Join("build", goos+"-"+goarch)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "创建输出目录失败 / mkdir failed: %v\n", err)
		os.Exit(1)
	}
	out := filepath.Join(outDir, "FrpGUI")
	if goos == "windows" {
		out += ".exe"
	}
	// -s -w 去除符号表/调试信息；-H windowsgui 仅 Windows 隐藏控制台。
	// -trimpath 是 go build 自身标志（非链接器标志），必须单独传，否则链接器会报
	// 「flag provided but not defined: -trimpath」导致构建失败。
	// -s -w strip the symbol table / DWARF; -H windowsgui hides the console (Windows only).
	// -trimpath is a go build flag (not a linker flag) and must be passed separately, otherwise
	// the linker rejects it with "flag provided but not defined: -trimpath".
	ldflags := "-s -w"
	if goos == "windows" {
		ldflags += " -H windowsgui"
	}

	cmd := exec.Command("go", "build",
		"-trimpath",
		"-ldflags="+ldflags,
		"-o", out,
		"./cmd/frpguiapp",
	)
	cmd.Env = append(os.Environ(),
		"GOOS="+goos,
		"GOARCH="+goarch,
		// Windows/Linux 后端（win32backend / x11backend / waylandbackend）均为纯 Go，可
		// CGO_ENABLED=0 打出无 CGO 单二进制。macOS 的 cocoabackend 经 AppKit 走 cgo（Shirei
		// 框架约束，非本应用代码），必须 CGO_ENABLED=1，且需在 macOS 上（含 Xcode Command
		// Line Tools）构建——无法在本机纯 Go 交叉编译。
		// Windows/Linux backends are pure Go (CGO_ENABLED=0 fine). macOS cocoabackend uses
		// AppKit via cgo (a Shirei constraint, not our code), so it needs CGO_ENABLED=1 and must
		// be built on macOS (with Xcode CLT) — no pure-Go cross-compile.
		cgoForTarget(goos),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	fmt.Printf("构建 / building %s -> %s ...\n", goos, out)
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "构建失败 / build failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("完成 / done: %s\n", out)

	// 复制运行时资产（lang/、theme/、frpc.example.toml）到产物目录，使构建产物自带
	// 这些目录/文件，可直接从 build/<平台>-amd64/ 运行（应用按 exe 同级查找 lang/theme）。
	// Mirror runtime assets (lang/, theme/, frpc.example.toml) next to the binary so the
	// artifact is runnable straight from build/<platform>-amd64/ (the app resolves lang/
	// theme relative to the executable).
	for _, asset := range []string{"lang", "theme", "frpc.example.toml"} {
		copyAsset(asset, outDir)
	}

	// 打包时一并生成校验和（build/checksums.sha256），使 sha 随构建产物产出，无需另行手动计算。
	// Emit checksums alongside the build artifacts (build/checksums.sha256) so the SHA lands with
	// the build — no separate manual step needed.
	writeChecksums()
}
