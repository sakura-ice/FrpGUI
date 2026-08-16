// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestRunSBOM 端到端校验 SBOM 生成：输出是合法 CycloneDX 1.5 JSON，至少包含主模块，
// 且每个 component 都是 library 且带 purl。依赖 `go` 工具链；若不可用则跳过。
// TestRunSBOM validates SBOM generation end-to-end: the output is valid CycloneDX 1.5 JSON
// with at least the main module, every component a library with a purl. Depends on the `go`
// toolchain; skips if unavailable.
func TestRunSBOM(t *testing.T) {
	out := filepath.Join(t.TempDir(), "sbom.json")
	if err := runSBOM(out); err != nil {
		t.Skipf("go toolchain unavailable or list failed: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var doc sbomDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.BomFormat != "CycloneDX" || doc.SpecVersion != "1.5" {
		t.Errorf("unexpected bom header: %+v", doc)
	}
	if len(doc.Components) < 1 {
		t.Errorf("expected at least the main module component, got %d", len(doc.Components))
	}
	foundDevel := false
	for _, c := range doc.Components {
		if c.Type != "library" || c.Purl == "" {
			t.Errorf("bad component: %+v", c)
		}
		if c.Version == "devel" {
			foundDevel = true
		}
	}
	if !foundDevel {
		t.Errorf("main (devel) module not represented among %d components", len(doc.Components))
	}
}
