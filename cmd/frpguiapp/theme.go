// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// theme.go：主题配色系统——把散落在各面板的硬编码 HSL 颜色集中为「语义角色」。
// 设计上只有一个维度「主题」：每个主题自带它应当呈现的明暗走向——
//
//	· 浅色主题（浅色/minimal、蓝色/blue、绿色/green、粉色/pink、橙色/orange、咖啡/coffee、
//	  薄荷/mint）用「马卡龙」淡色背景 + 黑色文字（HSL 的 L 值大即亮）；
//	· 深色主题（dark）用低亮度背景 + 白色文字，仅此一套（中性灰暗色，即「浅色」的深色版）。
//
// 不再单独区分「模式」：彩色主题只提供浅色（深色下不好看，故不提供），独立的「深色」主题
// 满足暗色需求。每个主题只需声明 hue + sat（中性主题用 0/0），由 buildLight/buildDark 派生
// 全部 25 个语义角色，无需为每种配色各写一份长调色板；深色主题额外用 Dark:true 标记。
//
// 「放文件即生效」：在 theme/<id>.toml 丢一份声明即多一套浅色主题，无需改代码；
// 主题菜单会动态枚举（照搬 lang.go 的语言包枚举模式）。内置 minimal 与 dark 始终可用。
//
// theme.go: color theming. Hardcoded HSL colors are centralized into "semantic roles". There
// is a single "theme" dimension; each theme carries its own light/dark intent. Light themes
// (minimal/blue/green/pink/orange/coffee/mint) use macaron pastel backgrounds + black text;
// the dark theme is one neutral-gray dark palette (the dark variant of "minimal"). A theme
// declares only hue + sat; buildLight/buildDark derive all 25 semantic roles. The dark theme
// is flagged with Dark:true. Drop a theme/<id>.toml to add a light theme with no code change;
// the theme menu enumerates them dynamically. "minimal" and "dark" are always built in.
package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	. "go.hasen.dev/shirei"
)

// theme 是一套完整的语义配色；每个字段是一个 HSL 四元组 [H,S,L,A]（与 Shirei 的 Background
// 参数顺序一致，可直接 BackgroundVec(字段)）。
// theme is a full semantic palette; each field is an HSL quadruplet [H,S,L,A] (matching
// Shirei's Background argument order, so it can be used directly as BackgroundVec(field)).
type theme struct {
	Name string // 显示名（来自 toml 的 theme_name） / display name (from theme_name)
	// 背景类 / backgrounds
	RootBg        [4]float32 // 视口/窗口底色 / viewport background
	MenuBarBg     [4]float32 // 顶部菜单栏底色 / top menu bar background
	PanelBg       [4]float32 // 面板/卡片底色 / panel/card surface
	PanelBorder   [4]float32 // 面板/卡片描边 / panel/card border
	ButtonBg      [4]float32 // 按钮常态底 / button rest background
	ButtonBgHover [4]float32 // 按钮悬停底 / button hover background
	ButtonText    [4]float32 // 按钮文字色 / button text
	// 文字类 / text
	TextPrimary   [4]float32 // 主文字（标题、正文） / primary text
	TextSecondary [4]float32 // 次文字（日志行等） / secondary text
	TextMuted     [4]float32 // 弱文字（文件名、代理类型） / muted text
	// 交互反馈 / interactive feedback
	HoverBg           [4]float32 // 通用悬停高亮（菜单项、日志选中行） / generic hover (menu rows, selected log)
	RowHoverBg        [4]float32 // 代理列表行悬停 / proxy row hover
	RowSelectedBorder [4]float32 // 代理列表选中行外边框 / proxy row selected border
	RowBgA            [4]float32 // 代理列表斑马纹 A（偶数行） / zebra A (even)
	RowBgB            [4]float32 // 代理列表斑马纹 B（奇数行） / zebra B (odd)
	// 保留/预留色角色（曾用于左栏拖拽/折叠，当前 UI 为顶部标签页未直接引用） / reserved legacy roles
	DragLineBg    [4]float32 // 拖拽线常态 / drag line rest
	DragLineHover [4]float32 // 拖拽线悬停（也是强调色） / drag line hover (also accent)
	StripBg       [4]float32 // 折叠态窄条底 / collapsed strip background
	// 遮罩与边框 / overlay & borders
	OverlayBg        [4]float32 // 弹窗暗色遮罩 / dialog dim backdrop
	FieldHoverBorder [4]float32 // 输入框悬停外圈边框 / input hover ring
	BorderSubtle     [4]float32 // 浅描边（下拉浮层、卡片） / subtle border
	Accent           [4]float32 // 强调色（当前复用拖拽线悬停蓝） / accent
	// 状态文字色 / status text
	StatusIdle    [4]float32 // 空闲/原色 / idle (default)
	StatusRunning [4]float32 // 运行中（绿） / running (green)
	StatusError   [4]float32 // 错误（红） / error (red)
}

// themeDef 是主题的可编辑定义：只需声明一个主色相 hue（0-360）与主饱和度 sat（0-100），
// 以及可选的浅/深模式下蒙在交互色上的额外饱和度（用于让有色主题在浅色下更「马卡龙」、
// 在深色下更明艳）。中性主题（如「浅色」）用 hue=0 sat=0 即可，交互色退化为无彩灰阶。
// themeDef is the editable theme definition: just a primary hue + sat, plus optional extra
// saturation layered onto interaction colors per mode. A neutral theme uses hue=0 sat=0.
type themeDef struct {
	Name        string  // 显示名 / display name
	Hue         float32 // 主色相 0-360 / primary hue
	Sat         float32 // 主饱和度 0-100 / primary saturation
	LightTint   float32 // 浅色模式下追加到交互色的饱和度（默认 6）/ extra sat in light mode (default 6)
	DarkTint    float32 // 深色模式下追加到交互色的饱和度（默认 18）/ extra sat in dark mode (default 18)
	DarkAccentL float32 // 深色模式下彩色主题强调色的亮度 L（中性主题固定用 50，更暗不发白） / accent L in dark mode for colored themes
	Dark        bool    // 该主题是否以深色呈现（仅内置 "dark" 为 true；其余浅色主题为 false） / render dark?
}

// defaultThemeDefs 仅保留「硬编码保底」的两个内置主题：浅色（minimal，浅色默认）与
// 深色（dark）。二者永远存在——即便用户删光了所有 theme/*.toml，也不会出现「没有主题可用」。
// 其余彩色主题（蓝/绿/粉/橙/咖啡/薄荷）改为纯文件扩展：放一份 theme/<id>.toml 即生效，
// 取色完全由文件里的 hue/sat 决定，用户可照已有的 blue.toml 等范例自制。
// defaultThemeDefs holds only the two hard-coded fallback themes: minimal (light default) and
// dark. Both always exist, so deleting every theme/*.toml can never leave the app without a
// theme. The colored themes are pure file extensions: a theme/<id>.toml (hue/sat decided there)
// appears automatically; users copy an existing example like blue.toml to roll their own.
func defaultThemeDefs() map[string]themeDef {
	return map[string]themeDef{
		"minimal": {Name: "Light", Hue: 0, Sat: 0, LightTint: 0, DarkTint: 0, DarkAccentL: 64},
		"dark":    {Name: "Dark", Hue: 0, Sat: 0, Dark: true, DarkAccentL: 64},
	}
}

// clamp01 把任意浮点钳到 [0,1]；alpha 通道用。
// clamp01 clamps a float to [0,1] for the alpha channel.
func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// buildLight 由主题定义派生「浅色模式」完整调色板：马卡龙淡色背景 + 黑色文字。
// 背景统一用极高亮度（L 接近 100）的淡彩色，文字用纯黑（L=0 附近），保证可读性。
// buildLight derives the light-mode palette from a theme def: macaron pastel backgrounds
// (very high L) with black text (L near 0).
func buildLight(d themeDef) theme {
	a := d.LightTint // 浅色模式下交互色的额外饱和度 / extra interaction sat in light mode
	neutral := d.Sat == 0
	// 彩色主题的背景才带一缕淡彩（cf=1）；中性主题（浅色）cf=0，背景纯灰、无暖调（避免深灰偏咖啡）。
	// Only colored themes get a faint background tint (cf=1); neutral themes use cf=0 → pure
	// gray backgrounds with no warm cast (so dark gray never reads as coffee/brown).
	cf := float32(0)
	if !neutral {
		cf = 1
	}
	// 交互色：中性主题不加饱和增量（强调色/选中边保持纯灰）；彩色主题加 rb 让边框/输入框
	// 悬停圈更清晰，但「选中/强调填充」用 accentSat（仅 d.Sat+light_tint，不加 bump），保持
	// 马卡龙柔和浅彩、不把饱和度顶到 100，避免深重色块与满屏浅色按钮形成刺眼「双色」对比。
	// Interaction colors: neutral themes stay gray; colored themes add rb for sharper borders /
	// input hover rings, but the selected/accent FILL uses accentSat (just d.Sat+light_tint, no
	// bump) so it reads as a soft macaron pastel rather than a deep saturated block that clashes
	// with the pastel buttons around it.
	rb := float32(0)
	if !neutral {
		rb = 18
	}
	// 选中/强调填充：浅色模式走马卡龙浅彩——中性主题用浅灰（70），彩色主题用更淡的柔和浅彩
	// （L≈76、饱和仅 d.Sat+light_tint）：L 从 70 再提一档，让红/粉等高饱和色在白底上更素雅、
	// 不再显浓重；深色文字对比仍充足。不再用 L=50 的深重色块。
	// Selected/accent fill: light mode uses macaron pastels — neutral gets light gray (62);
	// colored themes get an even softer pastel (L≈76, saturation only d.Sat+light_tint): bumped
	// from 70 so high-saturation hues (red/pink) read lighter on white, not heavy; dark text still
	// has enough contrast. No longer the deep L=50 block.
	accentL := float32(76)
	accentSat := d.Sat + a*cf // 仅基础饱和 + 浅色微 tint，不加 bump / base sat + light tint only
	selBorderL := float32(60)
	fieldBorderL := float32(52)
	if neutral {
		accentL = 70
		accentSat = 0
		selBorderL = 64
		fieldBorderL = 59
	}
	return theme{
		Name:              d.Name,
		RootBg:            hsl(d.Hue, d.Sat+4*cf, 96, 1),
		MenuBarBg:         hsl(d.Hue, d.Sat+10*cf, 88, 1),
		PanelBg:           hsl(d.Hue, d.Sat+6*cf, 100, 1),
		PanelBorder:       hsl(d.Hue, d.Sat+12*cf, 70, 0.22),
		ButtonBg:          hsl(d.Hue, d.Sat+a, 93, 1),
		ButtonBgHover:     hsl(d.Hue, d.Sat+a, 86, 1),
		ButtonText:        hsl(d.Hue, d.Sat, 18, 1),
		TextPrimary:       hsl(d.Hue, d.Sat, 0, 1),
		TextSecondary:     hsl(d.Hue, d.Sat, 25, 1),
		TextMuted:         hsl(d.Hue, d.Sat, 38, 1),
		HoverBg:           hsl(d.Hue, d.Sat+a, 90, 1),
		RowHoverBg:        hsl(d.Hue, d.Sat+a+4*cf, 89, 1),
		RowSelectedBorder: hsl(d.Hue, d.Sat+a*cf+rb, selBorderL, 1),
		RowBgA:            hsl(d.Hue, d.Sat+6*cf, 97, 1),
		RowBgB:            hsl(d.Hue, d.Sat+6*cf, 93, 1),
		DragLineBg:        hsl(d.Hue, d.Sat+10*cf, 85, 1),
		DragLineHover:     hsl(d.Hue, accentSat, accentL, 1),
		StripBg:           hsl(d.Hue, d.Sat+a*cf, 91, 1),
		OverlayBg:         hsl(d.Hue, d.Sat, 0, 0.4),
		FieldHoverBorder:  hsl(d.Hue, d.Sat+a*cf+rb, fieldBorderL, 0.5),
		BorderSubtle:      hsl(d.Hue, d.Sat+8*cf, 60, 0.16),
		Accent:            hsl(d.Hue, accentSat, accentL, 1),
		StatusIdle:        hsl(d.Hue, d.Sat, 35, 1),
		StatusRunning:     hsl(135, 50, 38, 1),
		StatusError:       hsl(0, 70, 45, 1),
	}
}

// buildDark 由主题定义派生「深色模式」完整调色板：低亮度背景 + 白色文字。
// 背景用极低亮度（L 在 14-30 之间），文字用纯白（L 接近 95），交互色比浅色更明艳。
// buildDark derives the dark-mode palette from a theme def: low-lightness backgrounds with
// white text; interaction colors are more vivid than in light mode.
func buildDark(d themeDef) theme {
	a := d.DarkTint // 深色模式下交互色的额外饱和度 / extra interaction sat in dark mode
	neutral := d.Sat == 0
	cf := float32(0)
	if !neutral {
		cf = 1
	}
	// 选中/强调亮度：深色模式用户要求更深（不再发白），故中性主题取 50，彩色主题沿用 DarkAccentL。
	// Selected/accent lightness: dark mode wants a DARKER gray (no longer washed-out) → 50 for
	// neutral; colored dark themes use DarkAccentL.
	accentL := float32(50)
	selBorderL := float32(58)
	if !neutral {
		accentL = d.DarkAccentL
		if accentL == 0 {
			accentL = 64
		}
		selBorderL = accentL + 8
	}
	// 同 buildLight：中性主题背景纯灰、更深（黑+深灰），彩色主题带淡彩。
	// Same as buildLight: neutral backgrounds pure gray and deeper (black + dark gray); colored
	// themes get a faint tint.
	bump := float32(0)
	rb := float32(0)
	if !neutral {
		bump = 20
		rb = 20
	}
	return theme{
		Name:              d.Name,
		RootBg:            hsl(d.Hue, d.Sat+4*cf, 14, 1),
		MenuBarBg:         hsl(d.Hue, d.Sat+8*cf, 20, 1),
		PanelBg:           hsl(d.Hue, d.Sat+6*cf, 18, 1),
		PanelBorder:       hsl(d.Hue, d.Sat+10*cf, 100, 0.14),
		ButtonBg:          hsl(d.Hue, d.Sat+a, 32, 1),
		ButtonBgHover:     hsl(d.Hue, d.Sat+a, 42, 1),
		ButtonText:        hsl(d.Hue, d.Sat, 92, 1),
		TextPrimary:       hsl(d.Hue, d.Sat, 95, 1),
		TextSecondary:     hsl(d.Hue, d.Sat, 78, 1),
		TextMuted:         hsl(d.Hue, d.Sat, 60, 1),
		HoverBg:           hsl(d.Hue, d.Sat+a, 30, 1),
		RowHoverBg:        hsl(d.Hue, d.Sat+a+4*cf, 28, 1),
		RowSelectedBorder: hsl(d.Hue, d.Sat+a*cf+rb, selBorderL, 1),
		RowBgA:            hsl(d.Hue, d.Sat+6*cf, 23, 1),
		RowBgB:            hsl(d.Hue, d.Sat+6*cf, 18, 1),
		DragLineBg:        hsl(d.Hue, d.Sat+8*cf, 35, 1),
		DragLineHover:     hsl(d.Hue, d.Sat+a*cf+bump, accentL, 1),
		StripBg:           hsl(d.Hue, d.Sat+a*cf, 26, 1),
		OverlayBg:         hsl(d.Hue, d.Sat, 0, 0.55),
		FieldHoverBorder:  hsl(d.Hue, d.Sat+a*cf+rb, 100, 0.4),
		BorderSubtle:      hsl(d.Hue, d.Sat+8*cf, 100, 0.1),
		Accent:            hsl(d.Hue, d.Sat+a*cf+bump, accentL, 1),
		StatusIdle:        hsl(d.Hue, d.Sat, 75, 1),
		StatusRunning:     hsl(135, 55, 55, 1),
		StatusError:       hsl(0, 75, 60, 1),
	}
}

// hsl 构造一个 HSL 四元组 [H,S,L,A]（HSL 0-360/0-100/0-100，A 0-1），直接供 BackgroundVec 使用。
// hsl builds an HSL quadruplet [H,S,L,A] (HSL in 0-360/0-100/0-100, A in 0-1) for BackgroundVec.
//
// 必须把 S/L 钳到 [0,100]：主题推导里 RowSelectedBorder / FieldHoverBorder 等会叠加 rb(18) 等
// 增量，对高饱和主题（如橙 sat=80 → 80+12+18=110）会超 100。Shirei 的 HSLAColor 在 S>100 时
// 中间量 temp1 变负，而取色用 uint8(负*255) 会发生回绕，导致色相整体错乱（粉→黄、橙→粉）。
// 因此在此统一钳制，所有语义角色都不会再向 Shirei 传入非法的 HSL。
// Must clamp S/L to [0,100]: theme roles like RowSelectedBorder add an rb(18) bump that pushes
// saturation past 100 for vivid themes (e.g. orange 80+12+18=110). Shirei's HSLAColor turns a
// negative intermediate into a wrapped uint8, corrupting the hue (pink→yellow, orange→pink).
// Clamping here guarantees every role stays within valid HSL.
func hsl(h, s, l, a float32) [4]float32 {
	if s > 100 {
		s = 100
	} else if s < 0 {
		s = 0
	}
	if l > 100 {
		l = 100
	} else if l < 0 {
		l = 0
	}
	if h < 0 {
		h += 360
	} else if h >= 360 {
		h -= 360
	}
	return [4]float32{h, s, l, clamp01(a)}
}

// themeFileData 对应一份主题 toml 的结构：只需 theme_name + 色相/饱和度，可省略。
// themeFileData matches a theme toml: theme_name + hue/sat (all optional).
type themeFileData struct {
	ThemeName   string  `toml:"theme_name"`
	Hue         float32 `toml:"hue"`
	Sat         float32 `toml:"sat"`
	LightTint   float32 `toml:"light_tint"`
	DarkTint    float32 `toml:"dark_tint"`
	DarkAccentL float32 `toml:"dark_accent_l"`
}

// activeTheme 为当前生效主题的派生结果（applyTheme 写入），仅作存档，面板实际引用 Th。
// activeTheme is the derived active theme (written by applyTheme), kept for reference;
// panels reference Th instead.
var activeTheme = buildLight(defaultThemeDefs()["minimal"])

// themeDefOf 取主题定义：先取内置默认，再叠加 toml 文件中声明的字段（缺省字段沿用内置）。
// themeDefOf returns a theme def: built-in default, overlaid with any toml-declared fields.
func themeDefOf(id string) themeDef {
	d, ok := defaultThemeDefs()[id]
	if !ok {
		d = defaultThemeDefs()["minimal"]
	}
	p := themeFile(id)
	data, err := os.ReadFile(p)
	if err != nil {
		return d
	}
	var tf themeFileData
	if err := toml.Unmarshal(data, &tf); err != nil {
		return d
	}
	if tf.ThemeName != "" {
		d.Name = tf.ThemeName
	}
	// go-toml 对未出现字段给零值；用「文件是否声明」无法区分，故仅覆盖非零（hue/sat 允许为 0，
	// 但只有 neutral 主题才为 0，且 neutral 必然内置提供——文件里再写 0 也无害）。直接覆盖即可。
	// go-toml yields zero for absent fields; overlay them directly (a file declaring 0 for the
	// neutral theme is harmless since neutral is built in anyway).
	d.Hue = tf.Hue
	d.Sat = tf.Sat
	if tf.LightTint != 0 {
		d.LightTint = tf.LightTint
	}
	if tf.DarkTint != 0 {
		d.DarkTint = tf.DarkTint
	}
	if tf.DarkAccentL != 0 {
		d.DarkAccentL = tf.DarkAccentL
	}
	return d
}

// themeDirs 返回候选的主题目录（按优先级），与 langDirs 一致。
// themeDirs returns candidate theme directories (priority order), matching langDirs.
func themeDirs() []string {
	dirs := []string{}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Dir(exe)
		dirs = append(dirs, filepath.Join(base, "theme"))
		dirs = append(dirs, filepath.Join(base, "..", "Resources", "theme"))
	}
	dirs = append(dirs, "theme")
	return dirs
}

// themeFile 解析主题文件路径：在各候选目录查找 <id>.toml，返回首个存在的。
// themeFile resolves the theme file path: first existing <id>.toml among candidate dirs.
func themeFile(id string) string {
	for _, dir := range themeDirs() {
		if p := filepath.Join(dir, id+".toml"); fileExists(p) {
			return p
		}
	}
	return filepath.Join("theme", id+".toml")
}

// builtinThemeOrder 定义「硬编码保底」内置主题在「主题」菜单中的固定展示顺序：
// 浅色（默认主题）置顶，深色紧随其后；其余彩色主题均为 theme/*.toml 文件扩展，
// 不在本表中，由 enumerateThemes 扫描目录后按字母排序排在最后。
// builtinThemeOrder fixes the display order of the hard-coded fallback themes in the Theme
// menu: minimal (default) on top, dark right beneath it. The colored themes are file
// extensions (theme/*.toml), scanned and appended last in alphabetical order.
var builtinThemeOrder = []string{
	"minimal", // 默认主题置顶 / default theme on top
	"dark",    // 深色紧随浅色 / dark right beneath Light
}

// enumerateThemes 枚举所有可用主题：内置集合按 builtinThemeOrder 固定顺序输出（恒在），
// 外加 theme/*.toml 文件名（去重、按字母排序排在最后）。
// enumerateThemes lists available themes: built-ins in builtinThemeOrder (always present),
// plus every theme/*.toml basename (deduped, sorted, appended last).
func enumerateThemes() []string {
	seen := map[string]bool{}
	out := []string{}
	defs := defaultThemeDefs()
	// 先按固定顺序输出内置主题（仅输出确实定义在 defaultThemeDefs 中的）。
	for _, id := range builtinThemeOrder {
		if _, ok := defs[id]; ok {
			seen[id] = true
			out = append(out, id)
		}
	}
	// 任何未在固定顺序中显式列出的内置主题兜底追加（理论上不会发生）。
	for id := range defs {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	// 文件主题 theme/*.toml（去重、排序）排在最后。
	for _, dir := range themeDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var fileIDs []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".toml") {
				continue
			}
			id := strings.TrimSuffix(name, ".toml")
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			fileIDs = append(fileIDs, id)
		}
		sort.Strings(fileIDs)
		out = append(out, fileIDs...)
	}
	return out
}

// themeNameOf 取主题显示名：优先用语言包 theme_<id>（内置 minimal/dark 已翻译），
// 缺失时回退到主题定义里的 Name（文件主题用 toml 的 theme_name；内置兜底为英文名）。
// themeNameOf returns a theme's display name: prefer the language pack theme_<id> (built-in
// minimal/dark are translated), falling back to the def's Name (file themes use toml theme_name;
// the built-in fallback is the English name).
func themeNameOf(id string) string {
	if name := T("theme_" + id); !strings.HasPrefix(name, "!") {
		return name
	}
	return themeDefOf(id).Name
}

// applyTheme 按当前主题生成语义配色 Th：深色主题（Dark:true，仅内置 "dark"）用 buildDark，
// 其余浅色主题用 buildLight。setTheme 切换后调用，下一帧面板自动热重载。
// applyTheme generates Th from the active theme: buildDark for a dark-flagged theme (only the
// built-in "dark"), buildLight otherwise. Called on setTheme; panels hot-reload next frame.
func applyTheme() {
	d := themeDefOf(appTheme)
	if d.Dark {
		Th = buildDark(d)
	} else {
		Th = buildLight(d)
	}
	activeTheme = Th
}

// setTheme 切换主题（色相/饱和度）并热重载（无需重启），同时持久化选择。
// setTheme switches the theme (hue/sat), hot-reloads, and persists the choice.
func setTheme(id string) {
	appTheme = id
	applyTheme()
	persistPrefs()
	RequestNextFrame()
}

// ensureTheme 在启动时把 appTheme 钳制成一个确实存在的主题（内置或文件），避免脏数据。
// ensureTheme clamps appTheme to an existing theme (built-in or file) at startup, guarding
// against stale prefs.
func ensureTheme() {
	for _, id := range enumerateThemes() {
		if id == appTheme {
			return
		}
	}
	appTheme = "minimal"
}
