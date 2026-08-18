package main

import (
	"strings"
	"sync"
	"testing"
)

// TestFontScanConcurrentSafe 校验字体缓存的读写在并发下无数据竞争：waitForBackgroundFontScanAnd
// Rescan 的轮询 goroutine 与 UI 线程的「刷新字体列表」都会写缓存，必须靠 fontScanMu 互斥。
// 这里并发调用扫描/读取路径，配合 `go test -race` 暴露潜在竞争。
// TestFontScanConcurrentSafe checks the font caches are race-free: the polling goroutine and the
// UI-thread "Rescan Fonts" both write the cache, guarded by fontScanMu. Concurrent calls here,
// run under `go test -race`, would expose any missing lock.
func TestFontScanConcurrentSafe(t *testing.T) {
	scanFontFamilies() // 先确保缓存非空
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			scanFontFamilies()
			_ = availableFontFamilies()
			_ = fallbackFonts()
			_ = uiFamilies()
		}()
	}
	wg.Wait()
}

// TestUIFamiliesDedupPinned 校验 uiFamilies 不会把钉定字体重复放入回退链
// （如钉雅黑时，候选链里仍含雅黑，应被去重）。
// TestUIFamiliesDedupPinned checks uiFamilies doesn't duplicate the pinned family in the fallback
// chain (e.g. when YaHei is pinned, it still appears in candidates and must be deduped).
func TestUIFamiliesDedupPinned(t *testing.T) {
	old := appFontFamily
	defer func() { appFontFamily = old }()

	appFontFamily = "Microsoft YaHei"
	fam := uiFamilies()
	for i := 1; i < len(fam); i++ { // 索引 0 是钉定字体本身，从 1 起检查回退链
		if strings.EqualFold(fam[i], "Microsoft YaHei") {
			t.Fatalf("pinned family duplicated in fallback chain: %v", fam)
		}
	}
}
