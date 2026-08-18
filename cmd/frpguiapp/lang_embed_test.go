package main

import (
	"strings"
	"testing"
)

// TestEmbeddedFallbackHasNewKeys 覆盖「只分发 exe、不带 lang/ 文件夹」的部署场景：
// 当磁盘上找不到同名 <code>.toml 时，程序回退到编译期内嵌的兜底包（zh-CN/zh-TW/en）。
// 这些用户单独运行 exe 也必须看到正确文案，而非 "!key"。本轮新增的导入相关键
// （info_title / import_running_prompt / import_idle_success / import_overwrite / status_import_failed）
// 必须同步进内嵌兜底包，否则会回退显示原始键名。
//
// TestEmbeddedFallbackHasNewKeys covers the "ship exe only, no lang/ folder" deployment: when no
// same-named on-disk <code>.toml exists, the app falls back to the compile-time embedded fallback
// packs (zh-CN/zh-TW/en). Those users running the bare exe must still see real text, not "!key".
// The import-related keys added this round must be present in the embedded fallback too.
//
// 注意：本测试在 cmd/frpguiapp 包目录下运行，该目录没有 lang/ 子目录，且 cwd 亦非仓库根，
// 因此 loadLang 必然走内嵌兜底分支，正好验证内嵌快照是否含所需键。
// Note: this test runs inside cmd/frpguiapp, which has no lang/ subdir and cwd is not the repo
// root, so loadLang necessarily takes the embedded-fallback branch — exactly what we want to verify.
func TestEmbeddedFallbackHasNewKeys(t *testing.T) {
	need := []string{
		"info_title",
		"import_running_prompt",
		"import_idle_success",
		"import_overwrite",
		"status_import_failed",
	}
	for _, code := range []string{"zh-CN", "zh-TW", "en"} {
		loadLang(code)
		for _, k := range need {
			got := T(k)
			if strings.HasPrefix(got, "!") {
				t.Errorf("%s: embedded fallback missing key %q (resolved to %q)", code, k, got)
			}
		}
	}
}
