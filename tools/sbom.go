// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// sbom.go：生成软件物料清单（SBOM，CycloneDX 1.5 JSON），无需任何外部工具——
// 仅依赖 Go 工具链自带的 `go list -m -json all`，覆盖本模块与全部依赖模块及其版本/替换。
//
// 用法 / Usage:
//
//	go run ./tools sbom            # 写到 ./sbom.json
//	go run ./tools sbom out.json   # 写到指定路径
//
// sbom.go: generate a CycloneDX 1.5 SBOM as JSON with no external tooling — only the Go
// toolchain's `go list -m -json all`, covering the main module and every dependency module
// plus its version/replace. `go run ./tools sbom [out.json]`.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

// sbomModule 是一次 `go list -m -json` 输出的子集（我们只取路径/版本/替换）。
// sbomModule is the subset of one `go list -m -json` output we care about (path/version/replace).
type sbomModule struct {
	Path    string `json:"Path"`
	Version string `json:"Version"`
	Replace *struct {
		Path    string `json:"Path"`
		Version string `json:"Version"`
	} `json:"Replace,omitempty"`
}

// sbomComponent 映射到 CycloneDX 的 component 对象。
// sbomComponent maps to a CycloneDX component object.
type sbomComponent struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Purl    string `json:"purl"`
}

// sbomDoc 是 CycloneDX 1.5 文档骨架（仅 components 列表，足够供应链透明度）。
// sbomDoc is the CycloneDX 1.5 skeleton (components only — enough for supply-chain transparency).
type sbomDoc struct {
	BomFormat   string          `json:"bomFormat"`
	SpecVersion string          `json:"specVersion"`
	Version     int             `json:"version"`
	Components  []sbomComponent `json:"components"`
}

// runSBOM 运行 `go list -m -json all`，把每个模块（含主模块）渲染为一个 CycloneDX
// component（pkg:golang purl），写出到 outPath。返回首个错误。
// runSBOM runs `go list -m -json all`, renders each module (incl. the main module) as a
// CycloneDX component (pkg:golang purl), and writes the doc to outPath. Returns the first error.
func runSBOM(outPath string) error {
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go list failed: %v\n%s", err, stderr.String())
	}

	dec := json.NewDecoder(&stdout)
	var comps []sbomComponent
	for dec.More() {
		var m sbomModule
		if err := dec.Decode(&m); err != nil {
			return err
		}
		name, version := m.Path, m.Version
		if m.Replace != nil {
			name, version = m.Replace.Path, m.Replace.Version
		}
		if version == "" {
			version = "devel" // 主模块（未打 tag）无版本 / the main module (untagged) has no version
		}
		comps = append(comps, sbomComponent{
			Type:    "library",
			Name:    name,
			Version: version,
			Purl:    "pkg:golang/" + name + "@" + version,
		})
	}

	doc := sbomDoc{
		BomFormat:   "CycloneDX",
		SpecVersion: "1.5",
		Version:     1,
		Components:  comps,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("SBOM 已生成 / SBOM written: %s (%d components)\n", outPath, len(comps))
	return nil
}
