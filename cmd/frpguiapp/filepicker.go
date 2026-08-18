// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// filepicker.go：自绘文件选择弹窗，替代 sqweek/dialog，从而去掉 cgo 依赖，使 Win/macOS/
// Linux 三平台都能打出纯 Go 单二进制（sqweek/dialog 在 Linux 走 GTK、macOS 走 Cocoa，均依赖
// cgo，导致无法纯 Go 交叉编译，每个平台都要本机 C 工具链）。本选择器用于「导入/导出配置」两个 TOML 选择器，以及诊断包导出（.zip）选择器，
// 功能窄，自绘完全够用：目录优先列出、可进入子目录/返回上级、文件名可输入、
// 导入模式仅显示 .toml、导出模式自动补 .toml 后缀、诊断模式导出 .zip。渲染模式与字体选择弹窗(fontPickerPopup)
// 一致：Popup 遮罩 + 居中卡片，运行于主线程（由 RootView 在检测到 pendingIO 时打开）。
// filepicker.go: a self-drawn file picker replacing sqweek/dialog to drop the cgo dependency,
// so Win/macOS/Linux all ship as pure-Go single binaries (sqweek/dialog uses GTK on Linux and
// Cocoa on macOS, both cgo — blocking pure-Go cross-compilation). Used for the two TOML config
// config import/export pickers. Mirrors fontPickerPopup: a Popup backdrop + centered card on
// the main thread.
package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// ioPicker* 是自绘文件选择弹窗的运行态。全部由主线程读写（弹窗在 RootView 每帧渲染，
// 点击回调也在主线程），无并发问题。
// ioPicker* holds the self-drawn file picker's runtime state. All touched on the main thread
// (the popup renders every frame in RootView, clicks run on the main thread) — no concurrency.
var (
	ioPickerOpen  bool
	ioPickerKind  string // "import" | "export" | "diag"
	ioPickerDir   string
	ioPickerName  string
	ioPickerError string

	// ioPickerListCache / ioPickerListDir 缓存当前目录的列表，避免每帧 os.ReadDir（exe 目录
	// 含大量 DLL 时会造成 UI 卡顿）。仅在进入子目录/返回上级/重新打开时失效重读。
	// ioPickerListCache / ioPickerListDir cache the current directory listing so we don't call
	// os.ReadDir every frame (which would stutter when the exe dir holds many DLLs). The cache is
	// invalidated only on navigation or re-open.
	ioPickerListCache []fsEntry
	ioPickerListDir   string
)

// sanitizeFileName 净化用户输入的文件名：filepath.Base 剥离任何目录成分与 ".."，再去掉
// 残留的路径分隔符，确保 filepath.Join(dir, name) 不会逃出 dir（防穿越）。
// sanitizeFileName cleans a user-typed filename: filepath.Base strips any directory parts and
// "..", then any leftover separators are removed so filepath.Join(dir, name) can't escape dir.
func sanitizeFileName(name string) string {
	name = filepath.Base(name)
	name = strings.ReplaceAll(name, "/", "")
	name = strings.ReplaceAll(name, "\\", "")
	return name
}

// fsEntry 是目录列表中的一项。
// fsEntry is one item in the directory listing.
type fsEntry struct {
	name  string
	isDir bool
}

// ioComputerRoot 是「此电脑」虚拟根的哨兵值（Windows 专用）。它不可能是真实路径，
// ioPickerList 特判它来列出所有可用驱动器；os.ReadDir 永不会收到该值。
// ioComputerRoot is the sentinel for the virtual "This PC" root (Windows only). It can never
// be a real path; ioPickerList special-cases it to list every available drive, and os.ReadDir
// is never handed this value.
const ioComputerRoot = "::computer::"

// isDriveRoot 判断 dir 是否为某个驱动器根（如 Windows 的 D:\）。非 Windows 平台
// filepath.VolumeName 恒为空，故该函数恒返回 false——「此电脑」虚拟根只在 Windows 可达。
// isDriveRoot reports whether dir is a drive root (e.g. D:\ on Windows). On non-Windows
// filepath.VolumeName is always empty, so this is always false — the virtual "This PC" root
// is only reachable on Windows.
func isDriveRoot(dir string) bool {
	vol := filepath.VolumeName(dir)
	if vol == "" {
		return false
	}
	return strings.EqualFold(filepath.Dir(dir), dir)
}

// ioPickerDirLabel 返回目录行的展示文案；在「此电脑」虚拟根处显示本地化标签，其余原样显示。
// ioPickerDirLabel returns the directory-line caption; at the "This PC" virtual root it shows
// a localized label, otherwise the path verbatim.
func ioPickerDirLabel(dir string) string {
	if dir == ioComputerRoot {
		return T("io_computer")
	}
	return dir
}

// openIOPicker 打开自绘文件选择弹窗（由 RootView 在主线程调用，承接原 pendingIO 流程）。
// 初始目录取程序所在目录（与 findFrpc 一致，跨平台稳定；GUI/启动器打开时 CWD 不可靠）。
// 诊断导出（diag）模式例外：直接定位到日志目录，并预填默认文件名，避免用户面对弹窗
// 不知该做什么（诊断包会把日志与配置一起打进 .zip，用户只需选保存位置）。
// openIOPicker opens the self-drawn picker (called on the main thread by RootView, taking over
// the old pendingIO flow). Initial dir is the executable's directory (stable cross-platform,
// matching findFrpc; CWD is unreliable when launched from a GUI/launcher). The diagnostics
// export (diag) mode is the exception: it jumps straight to the log directory and pre-fills a
// default filename, so the user isn't left staring at the popup wondering what to do (the
// bundle already packs logs + config into a .zip; they only pick where to save it).
func openIOPicker(kind string) {
	ioPickerKind = kind
	ioPickerName = ""
	ioPickerError = ""
	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	if kind == "diag" {
		// 诊断包以日志目录为上下文，直接打开到这里；目录若尚未生成则先建好，
		// 避免弹窗首帧就报「读取目录失败」。
		// Diagnostics use the log dir as context; jump here directly. If it doesn't
		// exist yet, create it so the popup doesn't open on a read error.
		if ld := logsDir(); ld != "" {
			_ = os.MkdirAll(ld, 0o755)
			dir = ld
		}
		ioPickerName = "frpgui-diagnostics.zip"
	}
	ioPickerDir = dir
	ioPickerListDir = "" // 失效缓存，首帧重新读取 / invalidate cache; re-read on first frame
	ioPickerOpen = true
}

func ioPickerClose() {
	ioPickerOpen = false
}

// ioPickerList 读取目录内容：目录优先、各自按名排序；导入模式仅列 .toml 文件，导出模式列全部。
// ioPickerList reads a directory: dirs first, each group sorted by name; import mode lists only
// .toml files, export mode lists everything.
func ioPickerList(dir string) []fsEntry {
	if dir == ioComputerRoot {
		return listDrives()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		ioPickerError = Tf("io_error_read", err.Error())
		return nil
	}
	var dirs, files []fsEntry
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, fsEntry{name: e.Name(), isDir: true})
		} else if ioPickerKind == "import" {
			if strings.EqualFold(filepath.Ext(e.Name()), ".toml") {
				files = append(files, fsEntry{name: e.Name(), isDir: false})
			}
		} else {
			files = append(files, fsEntry{name: e.Name(), isDir: false})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].name < dirs[j].name })
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	return append(dirs, files...)
}

// listDrives 在「此电脑」虚拟根下列出所有可用驱动器（Windows）。非 Windows 平台
// windowsDrives() 返回 nil，列表为空（该虚拟根本就不会被到达）。
// listDrives lists every available drive at the "This PC" virtual root (Windows). On
// non-Windows windowsDrives() returns nil, so the list is empty (that root is never reached).
func listDrives() []fsEntry {
	var drives []fsEntry
	for _, d := range windowsDrives() {
		drives = append(drives, fsEntry{name: d, isDir: true})
	}
	sort.Slice(drives, func(i, j int) bool { return drives[i].name < drives[j].name })
	return drives
}

// ioPickerCachedList 返回目录列表；仅当目录与上一次不同（导航/重新打开）时才重读，
// 否则返回缓存，避免每帧 os.ReadDir 在文件多的目录造成 UI 卡顿。
// ioPickerCachedList returns the directory listing; it only re-reads when the dir differs from
// the last call (navigation / re-open), otherwise serves the cache — avoiding a per-frame
// os.ReadDir stutter in file-heavy directories.
func ioPickerCachedList(dir string) []fsEntry {
	if dir != ioPickerListDir {
		ioPickerListDir = dir
		ioPickerListCache = ioPickerList(dir)
	}
	return ioPickerListCache
}

// ioPickerConfirm 按当前模式确认选择：导入须为已存在的文件；导出自动补 .toml 后缀，再交给
// handleIO 应用（与主线程同源，安全）。
// ioPickerConfirm applies the choice per mode: import requires an existing file; export appends
// .toml if missing, then hands off to handleIO (same main thread, safe).
func ioPickerConfirm() {
	name := strings.TrimSpace(ioPickerName)
	if name == "" {
		ioPickerError = T("io_error_empty")
		return
	}
	// 防御：确认只可能在「此电脑」虚拟根之外触发（该处确认按钮已禁用）；此处兜底，
	// 避免把文件名拼到哨兵路径下、在 CWD 内写出 ::computer::\xxx 这类非法文件。
	// Defense: confirm can only fire outside the "This PC" root (its button is disabled there);
	// this guards against joining a filename under the sentinel and writing an illegal file in CWD.
	if ioPickerDir == ioComputerRoot {
		ioPickerError = T("io_error_empty")
		return
	}
	// 净化文件名（剥离任何路径成分与 ".."），再与当前目录拼接，避免写入/读取目录外文件。
	// Sanitize the filename (strip any path parts and "..") before joining with the current dir,
	// so we never write/read outside the directory.
	name = sanitizeFileName(name)
	if name == "" {
		ioPickerError = T("io_error_empty")
		return
	}
	path := filepath.Join(ioPickerDir, name)
	// 防御性二次校验：解析后的绝对路径必须仍位于当前目录内（防穿越）。由于 name 已无分隔符，
	// 正常情况必然成立；此处仅兜底极端边界。
	// Defense-in-depth: the resolved absolute path must still sit inside the current dir. Because
	// name has no separators, this always holds normally; it guards only exotic edge cases.
	if abs, err := filepath.Abs(path); err == nil {
		if dirAbs, err := filepath.Abs(ioPickerDir); err == nil {
			if abs != dirAbs && !strings.HasPrefix(abs, dirAbs+string(os.PathSeparator)) {
				ioPickerError = T("io_error_traversal")
				return
			}
		}
	}
	if ioPickerKind == "import" {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			ioPickerError = T("io_error_notfound")
			return
		}
	} else if ioPickerKind == "diag" {
		// 诊断包导出为 .zip
		// Diagnostics bundle exports as .zip
		if !strings.EqualFold(filepath.Ext(path), ".zip") {
			path += ".zip"
		}
	} else {
		// 配置导出为 .toml
		// Config exports as .toml
		if !strings.EqualFold(filepath.Ext(path), ".toml") {
			path += ".toml"
		}
	}
	handleIO(ioResult{kind: ioPickerKind, path: path, err: nil})
	ioPickerClose()
}

// ioPickerCancel 取消选择，仍以「已取消」语义通知 handleIO（避免误判为操作失败）。
// ioPickerCancel cancels; still notifies handleIO as "cancelled" so it isn't mistaken for a failure.
func ioPickerCancel() {
	handleIO(ioResult{kind: ioPickerKind, path: "", err: errCancelled})
	ioPickerClose()
}

// ioPickerPopup 渲染自绘文件选择弹窗（Popup 遮罩 + 居中卡片）。点击遮罩任意处=取消。
// ioPickerPopup renders the self-drawn picker (Popup backdrop + centered card). Clicking the
// backdrop anywhere cancels.
func ioPickerPopup() {
	if !ioPickerOpen {
		return
	}
	Popup(func() {
		winW := GetHost().WindowSize[0]
		winH := GetHost().WindowSize[1]
		boxW, boxH := float32(460), float32(520)
		// 暗色遮罩：覆盖整个窗口，点击任意处取消。
		// Dim backdrop: covers the whole window; clicking anywhere cancels.
		Container(Attrs(FixWidth(winW), FixHeight(winH), NoClip, fillBg(Th.OverlayBg)), func() {
			ModAttrs(FloatVec(Vec2{0, 0}))
			if IsClicked() {
				ioPickerCancel()
			}
		})
		// 卡片：固定尺寸并居中；标题 + 当前目录 + 上级/文件名 + 可滚动列表 + 按钮。
		// Card: fixed-size and centered; title + current dir + up/filename + scrollable list + buttons.
		attrs := []AttrsFn{FixWidth(boxW), FixHeight(boxH), Corners(8),
			Pad(12), Gap(8), fillBg(Th.PanelBg),
			BorderWidth(1), BorderColorVec(Th.PanelBorder), NoClip}
		attrs = append(attrs, uiFontAttrs()...)
		Container(Attrs(attrs...), func() {
			ModAttrs(FloatVec(Vec2{(winW - boxW) / 2, (winH - boxH) / 2}))
			title := T("dlg_import_title")
			if ioPickerKind == "export" {
				title = T("dlg_export_title")
			} else if ioPickerKind == "diag" {
				title = T("dlg_diag_title")
			}
			Label(title, FontWeight(WeightBold), FontSize(16))
			// 诊断模式额外给出用途说明，避免用户面对弹窗不知要做什么
			// (Diagnostics mode also shows a purpose hint, so the popup's intent is obvious).
			if ioPickerKind == "diag" {
				Label(T("dlg_diag_hint"), FontSize(12), TextColorVec(Th.TextSecondary))
			}
			// 当前目录（单行展示，Clip 防溢出，过长由滚动/省略处理）。
			// Current directory (single line, clipped against overflow).
			Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Pad2(4, 6), Gap(6),
				fillBg(Th.RowBgA), Corners(4), Clip), func() {
				Label(ioPickerDirLabel(ioPickerDir), FontSize(12))
			})
			// 顶部行：上级按钮（左） + 文件名输入框（右，固定宽，不依赖侧栏宽度）。
			// Top row: up button (left) + filename input (right, fixed width, not tied to sidebar).
			Container(Attrs(Row, Expand, Gap(6), CrossMid), func() {
				if btn(T("io_up")) {
					if ioPickerDir == ioComputerRoot {
						// 已在「此电脑」顶层，无更上级 / already at the top-level "This PC" view; nothing above
					} else if isDriveRoot(ioPickerDir) {
						// 从驱动器根（如 D:\）上溯到「此电脑」，才能切换到其它盘（C:/E: 等）
						// from a drive root (e.g. D:\) climb to "This PC" so other drives (C:, E:, …) become reachable
						ioPickerDir = ioComputerRoot
						ioPickerName = ""
						ioPickerError = ""
					} else if parent := filepath.Dir(ioPickerDir); parent != ioPickerDir {
						ioPickerDir = parent
						ioPickerName = ""
						ioPickerError = ""
					}
				}
				Filler(1)
				// 诊断模式是「另存为」语义：输入框即输出 .zip 名，加标签明确，避免被误当成选源文件。
				// Diagnostics is a "save as" dialog: the input is the output .zip name; the label
				// makes that explicit so it isn't mistaken for picking a source file.
				if ioPickerKind == "diag" {
					Label(T("dlg_diag_saveas"), FontSize(12), TextColorVec(Th.TextSecondary))
				}
				const inW float32 = 240
				inCfg := TextInputConfigFromAttrs(DefaultTextInputAttrs())
				inCfg.FontSize = 13
				inCfg.MinWidth = 72
				inCfg.NoAutoFocus = true
				inCfg.TextColor = Th.TextPrimary
				inCfg.CaretColor = Th.TextPrimary
				inCfg.Padding = Vec4{4, 4, 4, 4} // 与下方 PadVec 完全一致，保证文本垂直居中
				inBoxH := inCfg.FontSize + inCfg.Padding[1] + inCfg.Padding[3]
				Container(Attrs(FixWidth(inW), FixHeight(inBoxH), Focusable, Corners(6),
					fillBg(Th.PanelBg), BorderWidth(1), BorderColorVec(Th.PanelBorder),
					PadVec(inCfg.Padding), Clip), func() {
					if IsHovered() {
						ModAttrs(BorderWidth(2), BorderColorVec(Th.FieldHoverBorder))
					}
					st := ProcessTextInput(&ioPickerName, inCfg)
					if st.HasFocus {
						ModAttrs(BorderColorVec(Th.FieldHoverBorder))
					}
					DrawTextInputPlain(st, inCfg)
				})
			})
			// 文件列表（可滚动；Grow+MaxHeight 钳定视口，ScrollBars 才有效）。
			// File list (scrollable; Grow + MaxHeight clamp the viewport so ScrollBars work).
			Container(Attrs(Expand, Grow(1), MaxHeight(boxH-220), Pad2(4, 0), Gap(2),
				fillBg(Th.RowBgA), Corners(4), Clip), func() {
				ScrollOnInput()
				ScrollBars()
				for _, e := range ioPickerCachedList(ioPickerDir) {
					entry := e // 捕获循环变量，供点击回调使用
					label := e.name
					if e.isDir {
						label += "/"
					}
					if ioPickerKind == "diag" {
						// 纯「另存为」：列表仅作展示（显示将自动打包的日志），不可点击/悬停，
						// 避免被误当成「勾选要导出的日志文件」——诊断包会全量收集所有 .log。
						// Pure "save as": the list is display-only (shows the logs that will be
						// bundled automatically), never clickable/hoverable, so it isn't mistaken
						// for "tick which logs to export" — the bundle collects every .log anyway.
						Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Pad2(4, 8), Gap(8),
							fillBg(Th.PanelBg), NoClip), func() {
							Label(label, TextColorVec(Th.TextSecondary))
						})
						continue
					}
					Container(Attrs(Row, Expand, CrossAlign(AlignMiddle), Pad2(4, 8), Gap(8),
						fillBg(Th.PanelBg), NoClip), func() {
						if IsHovered() {
							ModAttrs(fillBg(Th.RowHoverBg))
						}
						if IsClicked() {
							if entry.isDir {
								if ioPickerDir == ioComputerRoot {
									// 从「此电脑」点驱动器直接进入该盘根（不能用 Join，会拼出非法路径）
									// from "This PC" clicking a drive enters that drive root directly (Join would make an invalid path)
									ioPickerDir = entry.name
								} else {
									ioPickerDir = filepath.Join(ioPickerDir, entry.name)
								}
								ioPickerName = ""
								ioPickerError = ""
							} else {
								ioPickerName = entry.name
							}
						}
						Label(label)
					})
				}
			})
			// 错误提示（若有）。
			// Error hint (when present).
			if ioPickerError != "" {
				Label(ioPickerError, TextColorVec(Th.StatusError))
			}
			// 底部按钮：确认（左）、取消（右），二者之间留 8px 间距（与通用确认弹窗一致）；
			// 确认文案随模式（打开/保存），「此电脑」虚拟根下无可选文件时禁用。
			// Bottom buttons: confirm (left), cancel (right), with an 8px gap (matching the generic
			// confirm dialog); the confirm label follows mode (Open/Save) and is disabled at the
			// virtual "This PC" root where no file is selectable.
			confirmLabel := T("io_open")
			if ioPickerKind == "export" {
				confirmLabel = T("io_save")
			}
			Container(Attrs(Row, Expand, Gap(8)), func() {
				Filler(1)
				// 确认（左）：此电脑虚拟根下无文件可确认，禁用
				// Confirm (left): disabled at the "This PC" root (no file to pick there).
				if ioPickerDir == ioComputerRoot {
					Container(Attrs(Row, CrossMid, Pad2(6, 14), Corners(4),
						fillBg(Th.RowBgA), BorderColorVec(Th.PanelBorder), BorderWidth(1), NoClip), func() {
						Label(confirmLabel, TextColorVec(Th.TextMuted))
					})
				} else if btn(confirmLabel) {
					ioPickerConfirm()
				}
				// 取消（右）
				// Cancel (right)
				if btn(T("io_cancel")) {
					ioPickerCancel()
				}
			})
		})
	})
}
