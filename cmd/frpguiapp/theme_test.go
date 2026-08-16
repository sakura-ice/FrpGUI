// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// theme_test.go：主题配色系统的确定性测试（阶段2：测试深度）。
// 验证 buildLight/buildDark 派生的 25 个语义角色全部有效（alpha>0，抗增删），
// 浅色=黑字亮底、深色=白字暗底，中性主题强调色为无彩灰、彩色主题带色相，
// 以及 enumerateThemes 恒含内置主题、applyTheme 按 Dark 标志正确切换明暗。
// theme_test.go: deterministic tests for theming. Verifies the 25 derived semantic roles are
// all valid (alpha>0, resilient to add/remove), light = dark text on light bg, dark = light
// text on dark bg, neutral accent is gray while colored themes carry a hue, enumerateThemes
// always includes the built-ins, and applyTheme switches mode by the Dark flag.

package main

import (
	"reflect"
	"testing"
)

// TestBuildLightIsLight 浅色中立主题：文字黑（L=0）、背景亮（L=96）、强调灰（S=0）。
// TestBuildLightIsLight: neutral light theme has dark text, light bg, gray accent.
func TestBuildLightIsLight(t *testing.T) {
	th := buildLight(themeDef{Hue: 0, Sat: 0})
	if l := th.TextPrimary[2]; l != 0 {
		t.Errorf("TextPrimary L=%v want 0 (dark text)", l)
	}
	if l := th.RootBg[2]; l != 96 {
		t.Errorf("RootBg L=%v want 96", l)
	}
	if s := th.Accent[1]; s != 0 {
		t.Errorf("neutral accent sat=%v want 0 (gray)", s)
	}
}

// TestBuildLightColoredHasTint 浅色彩色主题：强调色带色相与主饱和度。
// TestBuildLightColoredHasTint: colored light theme's accent carries the hue and saturation.
func TestBuildLightColoredHasTint(t *testing.T) {
	th := buildLight(themeDef{Hue: 210, Sat: 60})
	if s := th.Accent[1]; s == 0 {
		t.Errorf("colored accent sat=0 want >0")
	}
	if h := th.Accent[0]; h != 210 {
		t.Errorf("colored accent hue=%v want 210", h)
	}
}

// TestBuildDarkIsDark 深色中立主题：文字白（L=95）、背景暗（L=14）、强调深灰（L=50）。
// TestBuildDarkIsDark: neutral dark theme has light text, dark bg, deep-gray accent.
func TestBuildDarkIsDark(t *testing.T) {
	th := buildDark(themeDef{Hue: 0, Sat: 0})
	if l := th.TextPrimary[2]; l != 95 {
		t.Errorf("dark TextPrimary L=%v want 95", l)
	}
	if l := th.RootBg[2]; l != 14 {
		t.Errorf("dark RootBg L=%v want 14", l)
	}
	if l := th.Accent[2]; l != 50 {
		t.Errorf("neutral dark accent L=%v want 50 (not washed out)", l)
	}
}

// TestAllThemeRolesHaveAlpha 用反射遍历 theme 的全部 [4]float32 角色，断言 alpha>0。
// 这样新增/删除语义角色时测试会自动覆盖，不会漏掉某个未初始化的颜色导致界面不可见。
// TestAllThemeRolesHaveAlpha reflects over every [4]float32 role in theme and asserts alpha>0,
// so adding/removing a role is automatically covered and no uninitialized color ships invisible.
func TestAllThemeRolesHaveAlpha(t *testing.T) {
	neutral := buildLight(themeDef{Hue: 0, Sat: 0})
	colored := buildLight(themeDef{Hue: 200, Sat: 60})
	dark := buildDark(themeDef{Hue: 0, Sat: 0})
	darkColored := buildDark(themeDef{Hue: 200, Sat: 60})
	for _, th := range []theme{neutral, colored, dark, darkColored} {
		v := reflect.ValueOf(th)
		typ := v.Type()
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if f.Type != reflect.TypeOf([4]float32{}) {
				continue
			}
			col := v.Field(i).Interface().([4]float32)
			if col[3] <= 0 {
				t.Errorf("theme role %s has alpha<=0 (color=%v)", f.Name, col)
			}
		}
	}
}

// TestEnumerateThemesHasBuiltins 内置 minimal/dark 任何情况下都可用。
// TestEnumerateThemesHasBuiltins: the built-in minimal/dark are always available.
func TestEnumerateThemesHasBuiltins(t *testing.T) {
	all := enumerateThemes()
	has := func(id string) bool {
		for _, x := range all {
			if x == id {
				return true
			}
		}
		return false
	}
	if !has("minimal") || !has("dark") {
		t.Fatalf("enumerateThemes missing builtins: %v", all)
	}
}

// TestApplyThemeSwitchesMode applyTheme 按 Dark 标志切换明暗（TextPrimary L 0↔95）。
// TestApplyThemeSwitchesMode: applyTheme switches light/dark by the Dark flag.
func TestApplyThemeSwitchesMode(t *testing.T) {
	defer func() { appTheme = "minimal"; applyTheme() }()
	appTheme = "minimal"
	applyTheme()
	lightTextL := Th.TextPrimary[2]
	appTheme = "dark"
	applyTheme()
	darkTextL := Th.TextPrimary[2]
	if lightTextL != 0 || darkTextL != 95 {
		t.Errorf("applyTheme mode mismatch: light text L=%v dark text L=%v", lightTextL, darkTextL)
	}
}
