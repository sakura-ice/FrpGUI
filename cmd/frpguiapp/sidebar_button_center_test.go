package main

import (
	"testing"

	. "go.hasen.dev/shirei"
)

// TestSidebarButtonVerticalCenterExact 用与 RootView 完全一致的嵌套结构
// （root Column + 菜单占位 + 主体 Row + 左栏/手柄区/右栏）验证折叠按钮是否垂直居中。
// Mirrors RootView's exact nesting to check the button is vertically centered.
func TestSidebarButtonVerticalCenterExact(t *testing.T) {
	sideBarWidth = 400
	ResetInputSession()
	GetHost().WindowSize = Vec2{900, 600}

	var handleZoneId, buttonWrapId ContainerId

	build := func() {
		// root Container：无显式方向（与 RootView 一致，默认 Column）
		Container(Attrs(Viewport, Background(220, 10, 97, 1)), func() {
			// 菜单占位：约 30px 高，模拟 MenuBar 占掉的高度
			Container(Attrs(FixHeight(30), Expand), func() {})
			// 主体左右分栏
			Container(Attrs(Row, Grow(1), Expand, Clip), func() {
				Container(Attrs(FixWidth(sideBarWidth), NoAnimate, Expand, Clip, Pad(10)), func() {
					Label("sidebar")
				})
				handleZoneId = ContainerWithKey(1, Attrs(Row, FixWidth(22), Expand, CrossMid), func() {
					Container(Attrs(FixWidth(4), Expand, Background(0, 0, 90, 1)), func() {})
					buttonWrapId = ContainerWithKey(2, Attrs(Grow(1), CrossMid), func() {
					Container(Attrs(Row, CrossMid, Pad2(20, 5),
						Background(0, 0, 87, 1), BorderColor(0, 0, 87, 1), BorderWidth(1), NoClip), func() {
						Label("◀", FontSize(12))
					})
					})
				})
				Container(Attrs(Grow(1), Expand, Clip, Pad(10)), func() {
					Label("log")
				})
			})
		})
	}

	RunFrameFn(func() { build() })

	hz := GetResolvedRectOf(handleZoneId)
	bw := GetResolvedRectOf(buttonWrapId)
	hzCenter := hz.Origin[1] + hz.Size[1]/2
	bwCenter := bw.Origin[1] + bw.Size[1]/2
	t.Logf("handleZone rect=%+v (centerY=%.1f)", hz, hzCenter)
	t.Logf("buttonWrap rect=%+v (centerY=%.1f)", bw, bwCenter)
	diff := bwCenter - hzCenter
	if diff > 2 || diff < -2 {
		t.Errorf("button NOT vertically centered: handleCenterY=%.1f buttonCenterY=%.1f diff=%.1f (button height=%.1f)", hzCenter, bwCenter, diff, bw.Size[1])
	} else {
		t.Logf("OK centered, diff=%.1f", diff)
	}
}

// TestCollapsedExpandButtonVerticalCenter 验证折叠态 22px 窄条的展开按钮（▶）垂直居中。
// 关键坑：窄条必须是 Row（其 cross 轴是竖直方向，CrossMid 才管垂直居中）；
// 若用默认 Column，CrossMid 只管水平居中，按钮会贴顶。
// Verifies the collapsed strip's expand button (▶) is vertically centered. The strip must be
// a Row (cross axis = vertical, so CrossMid centers vertically); a default Column would only
// center horizontally and pin the button to the top.
func TestCollapsedExpandButtonVerticalCenter(t *testing.T) {
	ResetInputSession()
	GetHost().WindowSize = Vec2{900, 600}

	var stripId, btnId ContainerId

	build := func() {
		Container(Attrs(Viewport, Background(220, 10, 97, 1)), func() {
			Container(Attrs(FixHeight(30), Expand), func() {}) // 菜单占位 / menubar placeholder
			Container(Attrs(Row, Grow(1), Expand, Clip), func() {
				// 折叠态窄条：Row + CrossMid（修复写法）
				stripId = ContainerWithKey(1, Attrs(Row, FixWidth(22), Expand, Pad(2), CrossMid), func() {
					btnId = ContainerWithKey(2, Attrs(Row, CrossMid, Pad2(20, 5),
						Background(0, 0, 92, 1), BorderColor(0, 0, 92, 1), BorderWidth(1), NoClip), func() {
						Label("▶", FontSize(12))
					})
				})
				Container(Attrs(Grow(1), Expand, Clip, Pad(10)), func() {
					Label("log")
				})
			})
		})
	}

	RunFrameFn(func() { build() })

	strip := GetResolvedRectOf(stripId)
	btn := GetResolvedRectOf(btnId)
	stripCenter := strip.Origin[1] + strip.Size[1]/2
	btnCenter := btn.Origin[1] + btn.Size[1]/2
	diff := btnCenter - stripCenter
	t.Logf("strip rect=%+v centerY=%.1f", strip, stripCenter)
	t.Logf("button rect=%+v centerY=%.1f diff=%.1f", btn, btnCenter, diff)
	if diff > 2 || diff < -2 {
		t.Errorf("collapsed expand button NOT vertically centered: stripCenterY=%.1f btnCenterY=%.1f diff=%.1f", stripCenter, btnCenter, diff)
	} else {
		t.Logf("OK centered, diff=%.1f", diff)
	}
}
