//go:build !windows

// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// single_instance_other.go：非 Windows 平台的单实例锁（flock 锁文件）。
// 在 exe 同级创建 .frpgui.lock 并加排他非阻塞锁；锁随进程退出（fd 关闭）自动释放，
// 崩溃也不会残留（操作系统在进程死亡时释放 flock）。拿不到锁即视为已有实例在运行。
// single_instance_other.go: non-Windows single-instance lock via a flock'd lock file. Creates
// .frpgui.lock next to the exe and takes an exclusive non-blocking lock; the lock is released
// automatically when the process exits (fd closes), and a crash can't leave it stuck (the OS
// releases flock on process death). Failing to lock means another instance is already running.
package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// singleInstanceFile 持有锁文件打开句柄，使 flock 在整个进程生命周期内有效。
// singleInstanceFile holds the open lock-file handle so the flock stays valid for the
// process lifetime.
var singleInstanceFile *os.File

// acquireSingleInstance 在非 Windows 平台用 flock 实现单实例：在 exe 同级创建 .frpgui.lock
// 并尝试排他非阻塞加锁；失败（已被另一实例持有）返回 false。
// acquireSingleInstance uses flock on a lock file next to the exe for non-Windows single-run.
// Returns false if the lock is already held by another instance.
func acquireSingleInstance() bool {
	exe, err := os.Executable()
	if err != nil {
		return true // 无法定位 exe，放行（降级为非单实例）/ can't locate exe; allow (degrade)
	}
	lockPath := filepath.Join(filepath.Dir(exe), ".frpgui.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true // 无法建锁文件，放行（降级）/ can't create lock file; allow (degrade)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return false
	}
	singleInstanceFile = f
	return true
}

// activateExistingInstance 非 Windows 平台暂无跨平台「激活窗口」能力，留空。
// activateExistingInstance has no cross-platform window-activation; left empty.
func activateExistingInstance() {}
