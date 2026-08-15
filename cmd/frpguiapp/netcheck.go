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
	if appState.netTest.testing {
		return
	}
	appState.netTest.testing = true
	netMu.Lock()
	appState.netTest.connResult = T("log_testing")
	netMu.Unlock()
	RequestNextFrame()
	go func() {
		addr := net.JoinHostPort(appState.cfg.ServerAddr, strconv.Itoa(appState.cfg.ServerPort))
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		netMu.Lock()
		if err != nil {
			appState.netTest.connResult = Tf("log_connectivity_fail", err.Error())
		} else {
			conn.Close()
			appState.netTest.connResult = T("log_connectivity_ok")
		}
		netMu.Unlock()
		appState.netTest.testing = false
		RequestNextFrame()
	}()
}

// triggerLatency 在后台多次 TCP 建连取平均往返时延，结果写入 appState.netTest。
// triggerLatency measures average RTT over several TCP connects in the background and
// stores the result in appState.netTest.
func triggerLatency() {
	if appState.netTest.testing {
		return
	}
	appState.netTest.testing = true
	netMu.Lock()
	appState.netTest.latencyTxt = T("log_testing")
	netMu.Unlock()
	RequestNextFrame()
	go func() {
		addr := net.JoinHostPort(appState.cfg.ServerAddr, strconv.Itoa(appState.cfg.ServerPort))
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
		appState.netTest.testing = false
		RequestNextFrame()
	}()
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
