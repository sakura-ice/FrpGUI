// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

// netcheck.go：连通性与延迟测试（在后台 goroutine 执行，结果写回主线程状态）。
// netcheck.go: connectivity and latency tests (run in a background goroutine, results
// written back to main-thread state).
package main

import (
	"net"
	"strconv"
	"sync"
	"time"

	. "go.hasen.dev/shirei"
)

// netMu 保护 netTest 状态在后台 goroutine 与主线程之间安全读写。
// netMu guards netTest state against concurrent access between the background goroutine
// and the main thread.
var netMu sync.Mutex

// triggerConnectivity 在后台测试到服务端的 TCP 连通性，结果写入 appState.netTest。
// triggerConnectivity tests TCP connectivity to the server in the background and stores
// the result in appState.netTest.
func triggerConnectivity() {
	// 用原子 CAS 作为「连通性测试进行中」守卫：同一测试并发触发时只有一个能通过置位，
	// 而连通性与延迟测试各有独立标志，故两者可同时进行（旧的单一 testing 标志会让一种
	// 测试在另一种运行时被静默吞掉）。
	// Atomic CAS as the connectivity in-progress guard: concurrent connectivity triggers let
	// only one pass; connectivity and latency have separate flags, so both can run at once
	// (the old single "testing" flag silently swallowed one while the other was running).
	if !appState.netTest.testingConn.CompareAndSwap(false, true) {
		return
	}
	// 在启动 goroutine 前于主线程拷贝地址，避免在后台 goroutine 里读 appState.cfg
	// （配置重载可能在主线程并发改写 cfg，产生数据竞争）。经 getConfig() 取快照，符合
	// 「后台只读快照」的并发契约。
	// Copy the address on the main thread before spawning the goroutine, so the background
	// goroutine never reads appState.cfg (a config reload could race on the main thread).
	// getConfig() yields a snapshot, honoring the "background reads only snapshots" contract.
	c := getConfig()
	addr := net.JoinHostPort(c.ServerAddr, strconv.Itoa(c.ServerPort))
	netMu.Lock()
	appState.netTest.connResult = T("log_testing")
	netMu.Unlock()
	RequestNextFrame()
	go func(addr string) {
		defer recoverPanic("netcheck.connectivity")
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		netMu.Lock()
		if err != nil {
			appState.netTest.connResult = Tf("log_connectivity_fail", err.Error())
		} else {
			conn.Close()
			appState.netTest.connResult = T("log_connectivity_ok")
		}
		netMu.Unlock()
		appState.netTest.testingConn.Store(false)
		RequestNextFrame()
	}(addr)
}

// triggerLatency 在后台多次 TCP 建连取平均往返时延，结果写入 appState.netTest。
// triggerLatency measures average RTT over several TCP connects in the background and
// stores the result in appState.netTest.
func triggerLatency() {
	// 使用独立的「延迟测试进行中」标志，与连通性测试互不阻塞（见 triggerConnectivity）。
	// Uses its own latency in-progress flag, independent of the connectivity test (see
	// triggerConnectivity), so the two tests can run concurrently.
	if !appState.netTest.testingLatency.CompareAndSwap(false, true) {
		return
	}
	// 与 triggerConnectivity 同理：主线程经 getConfig() 取快照地址，后台只读副本。
	// Same as triggerConnectivity: snapshot the address on the main thread via getConfig(),
	// so the background goroutine only reads a copy.
	c := getConfig()
	addr := net.JoinHostPort(c.ServerAddr, strconv.Itoa(c.ServerPort))
	netMu.Lock()
	appState.netTest.latencyTxt = T("log_testing")
	netMu.Unlock()
	RequestNextFrame()
	go func(addr string) {
		defer recoverPanic("netcheck.latency")
		n := 5
		var total time.Duration
		ok := 0
		var lastErr error
		for i := 0; i < n; i++ {
			start := time.Now()
			conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
			if err != nil {
				lastErr = err
				break
			}
			elapsed := time.Since(start)
			conn.Close()
			total += elapsed
			ok++
		}
		netMu.Lock()
		if ok == 0 {
			appState.netTest.latencyTxt = Tf("log_latency_fail", lastErr.Error())
		} else {
			avg := float64((total / time.Duration(ok)).Microseconds()) / 1000.0
			appState.netTest.latencyMs = avg
			appState.netTest.latencyTxt = Tf("log_latency_ok", avg)
		}
		netMu.Unlock()
		appState.netTest.testingLatency.Store(false)
		RequestNextFrame()
	}(addr)
}

// netConnResult / netLatencyTxt 安全读取测试结果（主线程渲染用）。
// netConnResult / netLatencyTxt safely read the test results (for main-thread rendering).
func netConnResult() string {
	netMu.Lock()
	defer netMu.Unlock()
	return appState.netTest.connResult
}

func netLatencyTxt() string {
	netMu.Lock()
	defer netMu.Unlock()
	return appState.netTest.latencyTxt
}
