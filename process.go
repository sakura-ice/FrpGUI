// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// 包 main：第三阶段——frpc 子进程管理与实时日志采集
// Package main: Stage 3 — frpc subprocess management and live log collection
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	shirei "go.hasen.dev/shirei"
)

// logCap 日志行数上限，防止内存无限增长。
// logCap caps the number of log lines to bound memory growth.
const logCap = 1000

// FrpcManager 管理后台 frpc 子进程并采集其输出日志。
// FrpcManager manages the background frpc subprocess and collects its output logs.
type FrpcManager struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	running bool
	status  string   // 已停止 / 运行中 / 启动失败 / 连接失败 / Status: stopped / running / start-failed / connection-failed
	log     []string // 采集到的日志行（保留最近 logCap 条） / Collected log lines (kept at most logCap recent)
}

// newFrpcManager 创建管理器，初始状态为「已停止」。
// newFrpcManager creates a manager with the initial status "已停止" (stopped).
func newFrpcManager() *FrpcManager {
	return &FrpcManager{status: "已停止"}
}

// findFrpc 定位 frpc 可执行文件：优先程序同目录，其次一层子目录（兼容解压到 frp_xxx 文件夹的场景），最后回退 PATH。
// findFrpc locates the frpc executable: first the program's own directory, then one level of
// subdirectories (for the frp_xxx extracted folder case), finally fall back to PATH.
func findFrpc() (string, error) {
	name := "frpc"
	if runtime.GOOS == "windows" {
		name = "frpc.exe"
	}
	// 候选搜索位置：当前目录 + 所有直接子目录 + PATH
	// Candidate search locations: current dir + all direct subdirs + PATH
	candidates := []string{name}
	if entries, err := os.ReadDir("."); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				candidates = append(candidates, filepath.Join(e.Name(), name))
			}
		}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}
	if p, err := exec.LookPath("frpc"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("未找到 frpc 可执行文件（请放在程序目录或子目录，或加入 PATH）")
}

// Start 启动 frpc 子进程，使用 configPath 指定的配置文件。
// Start launches the frpc subprocess using the config file at configPath.
func (m *FrpcManager) Start(configPath string) error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return fmt.Errorf("frpc 已在运行")
	}
	m.mu.Unlock()

	bin, err := findFrpc()
	if err != nil {
		m.setStatus("启动失败：" + err.Error())
		return err
	}

	cmd := exec.Command(bin, "-c", configPath)
	hideConsole(cmd) // Windows 下阻止 frpc 弹出独立控制台窗口 / On Windows, prevent frpc from spawning its own console window
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.setStatus("启动失败：" + err.Error())
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.setStatus("启动失败：" + err.Error())
		return err
	}

	if err := cmd.Start(); err != nil {
		m.setStatus("启动失败：" + err.Error())
		return err
	}

	m.mu.Lock()
	m.cmd = cmd
	m.running = true
	m.mu.Unlock()
	m.setStatus("运行中")

	// 两个 goroutine 分别读取 stdout / stderr 并推送日志
	// Two goroutines read stdout / stderr respectively and push logs.
	go m.pump(stdout)
	go m.pump(stderr)

	// 等待进程退出，更新运行状态
	// Wait for the process to exit and update the run status.
	go func() {
		err := cmd.Wait()
		m.mu.Lock()
		m.running = false
		m.cmd = nil
		m.mu.Unlock()
		if err != nil {
			m.appendLog("frpc 已退出：" + err.Error())
			m.setStatus("连接失败")
		} else {
			m.setStatus("已停止")
		}
	}()
	return nil
}

// pump 逐行读取进程输出并追加到日志。
// pump reads process output line by line and appends each line to the log.
func (m *FrpcManager) pump(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		m.appendLog(sc.Text())
	}
}

// Stop 终止 frpc 子进程。
// Stop terminates the frpc subprocess.
func (m *FrpcManager) Stop() error {
	m.mu.Lock()
	cmd := m.cmd
	running := m.running
	m.mu.Unlock()
	if !running || cmd == nil || cmd.Process == nil {
		return fmt.Errorf("frpc 未运行")
	}
	if err := cmd.Process.Kill(); err != nil {
		return err
	}
	m.appendLog("已发送停止信号")
	return nil
}

// appendLog 追加日志行（保留最近 logCap 条）。由后台 goroutine 调用，
// 仅用自有锁保护数据，不调用 WithFrameLock（避免与 GUI 帧锁嵌套死锁），
// 最后 RequestNextFrame 触发即时模式重绘以实时显示。
// appendLog appends a log line (keeping at most logCap recent). Called from background
// goroutines; it protects data with its own mutex only and never calls WithFrameLock (which
// would deadlock with the GUI frame lock), then RequestNextFrame triggers an immediate-mode
// redraw to display the log live.
func (m *FrpcManager) appendLog(line string) {
	m.mu.Lock()
	m.log = append(m.log, line)
	if len(m.log) > logCap {
		m.log = m.log[len(m.log)-logCap:]
	}
	m.mu.Unlock()
	shirei.RequestNextFrame()
}

// setStatus 更新运行状态并触发重绘。前后台共用：仅用自有锁改数据，
// 不调用 WithFrameLock（嵌套调用会死锁整个 GUI）；RequestNextFrame 为原子操作，线程安全。
// setStatus updates the run status and triggers a redraw. Shared by foreground and background:
// it only mutates data under its own lock and never calls WithFrameLock (nested calls would
// deadlock the whole GUI); RequestNextFrame is atomic and thread-safe.
func (m *FrpcManager) setStatus(s string) {
	m.mu.Lock()
	m.status = s
	m.mu.Unlock()
	shirei.RequestNextFrame()
}

// LogLines 返回当前日志副本，供 GUI 安全读取。
// LogLines returns a snapshot of the current log for safe reading by the GUI.
func (m *FrpcManager) LogLines() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.log))
	copy(out, m.log)
	return out
}

// Status 返回当前状态字符串。
// Status returns the current status string.
func (m *FrpcManager) Status() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// IsRunning 是否运行中。
// IsRunning reports whether frpc is running.
func (m *FrpcManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}
