// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// filepicker_test.go：文件选择弹窗的纯逻辑回归测试（导航/卷根判定/虚拟根标签）。
// filepicker_test.go: unit tests for the file picker's pure logic (navigation / drive-root
// detection / virtual-root label).
package main

import (
	"runtime"
	"testing"
)

// isDriveRoot 的本地卷根判定（Windows 专属概念）。
// isDriveRoot must detect local drive roots (a Windows-only concept).
func TestIsDriveRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		cases := []struct {
			dir  string
			want bool
		}{
			{`C:\`, true},
			{`D:\`, true},
			{`C:\foo`, false},
			{`D:\CodeProjects\FrpGUI`, false},
		}
		for _, c := range cases {
			if got := isDriveRoot(c.dir); got != c.want {
				t.Errorf("isDriveRoot(%q) = %v, want %v", c.dir, got, c.want)
			}
		}
		// 非 Windows 平台绝不应把任何路径当成「卷根」，否则「此电脑」虚拟根会被错误到达。
		// Off Windows nothing should look like a drive root, or the "This PC" root would be
		// reached incorrectly.
	} else if isDriveRoot("/") {
		t.Error("isDriveRoot(\"/\") should be false on non-Windows")
	}
}

// ioPickerDirLabel 在「此电脑」虚拟根处返回本地化标签，其余路径原样返回。
// ioPickerDirLabel returns a localized label at the "This PC" root and the path verbatim elsewhere.
func TestIoPickerDirLabel(t *testing.T) {
	if got := ioPickerDirLabel(ioComputerRoot); got != T("io_computer") {
		t.Errorf("label at computer root = %q, want %q", got, T("io_computer"))
	}
	const p = `D:\foo\bar`
	if got := ioPickerDirLabel(p); got != p {
		t.Errorf("label verbatim = %q, want %q", got, p)
	}
}

// listDrives 在 Windows 上应至少枚举到一个驱动器（本机必有系统盘）。
// listDrives should enumerate at least one drive on Windows (a machine always has a system volume).
func TestListDrives(t *testing.T) {
	if runtime.GOOS != "windows" {
		return
	}
	drives := listDrives()
	if len(drives) == 0 {
		t.Error("listDrives returned no drives on Windows")
	}
	for _, d := range drives {
		if !d.isDir {
			t.Errorf("drive entry %q should be a directory", d.name)
		}
	}
}
