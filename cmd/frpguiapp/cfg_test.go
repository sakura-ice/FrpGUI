// Copyright (c) 2026 Mirai. All rights reserved.
// SPDX-License-Identifier: MIT

package main

import (
	"sync"
	"testing"
)

// TestConfigAccessorRoundTrip 验证 putConfig / getConfig 整份替换的读写一致性。
// TestConfigAccessorRoundTrip verifies whole-value replace via putConfig/getConfig is consistent.
func TestConfigAccessorRoundTrip(t *testing.T) {
	orig := getConfig()
	defer putConfig(orig)

	c := Config{ServerAddr: "host.example", ServerPort: 1234}
	putConfig(c)
	got := getConfig()
	if got.ServerAddr != "host.example" || got.ServerPort != 1234 {
		t.Errorf("round-trip mismatch: %+v", got)
	}
}

// TestConfigConcurrentReads 验证多 goroutine 并发 getConfig 快照读取在 -race 下无竞争
// （putConfig 与 getConfig 由 cfgMu 守护）。
// TestConfigConcurrentReads verifies concurrent getConfig() snapshot reads race cleanly under
// -race (putConfig and getConfig are guarded by cfgMu).
func TestConfigConcurrentReads(t *testing.T) {
	putConfig(Config{ServerAddr: "x", Proxies: []Proxy{{Name: "p", Type: "tcp"}}})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = getConfig()
		}()
	}
	wg.Wait()
}
