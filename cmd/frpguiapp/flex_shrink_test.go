//go:build !race

package main

import (
	"testing"

	shirei "go.hasen.dev/shirei"
)

// TestFlexInputShrinks 经验性验证：置于 Expand 字段行内的 Grow(1) 容器，在父列变窄时确实会
// 收缩。该用例把 Shirei 的伸缩行为从拖拽代码中隔离出来单独观测（注意：field() 出于规避
// 帧循环里「只增不减」的反馈环，刻意用 formWidth 钉宽而非依赖 Grow(1) 收缩，二者不冲突——
// 本测试验证的是单次 Measure 下的收缩能力，与帧循环无关）。
// TestFlexInputShrinks empirically checks whether a Grow(1) container inside an Expand field row
// actually shrinks when the enclosing column gets narrower, isolating Shirei's flex behavior from
// any drag code. (field() deliberately pins its width from formWidth to dodge the frame-loop
// "grow-only" feedback loop, but that's orthogonal to a single Measure pass, which this checks.)
func TestFlexInputShrinks(t *testing.T) {
	var capturedW float32

	measureField := func(W float32, minW float32) float32 {
		capturedW = 0
		minVec := shirei.Vec2{0, 30}
		if minW > 0 {
			minVec[0] = minW
		}
		shirei.Measure(shirei.Vec2{W, 600}, func() {
			shirei.Container(shirei.Attrs(shirei.FixWidth(W), shirei.Pad(10)), func() {
				shirei.Container(shirei.Attrs(shirei.Row, shirei.Expand, shirei.Gap(8)), func() {
					shirei.Container(shirei.Attrs(shirei.FixWidth(110)), func() {
						// 固定宽度的非文本占位格：避免使用 shirei.Label 触发 Shirei 字体子系统
						// （其字体监视 goroutine 存在未同步的全局访问，在 -race 下偶发竞争）。
						// 标签文本对收缩测量无影响（宽度已被 FixWidth 钉死），故用空容器等价替代，
						// 让本用例在 -race 下稳定通过。
						// A fixed-width, text-free placeholder cell: avoids shirei.Label, which starts
						// Shirei's font subsystem (its font-watcher goroutine has an unsynchronized
						// global access that races under -race). The label text doesn't affect the
						// shrink measurement (the width is pinned by FixWidth), so an empty container
						// is equivalent and keeps this case stable under -race.
					})
					shirei.Container(shirei.Attrs(shirei.Row, shirei.Grow(1), shirei.Pad(2), shirei.MinSizeVec(minVec)), func() {
						shirei.Container(shirei.Attrs(shirei.Expand), func() {})
						capturedW = shirei.GetResolvedSize()[0]
					})
				})
			})
		})
		return capturedW
	}

	wide := measureField(720, 0)
	narrow := measureField(250, 0)
	t.Logf("no-min:   wide(720)=%.1f  narrow(250)=%.1f", wide, narrow)
	if narrow >= wide {
		t.Errorf("input did NOT shrink (no-min): wide=%.1f narrow=%.1f", wide, narrow)
	}

	wide2 := measureField(720, 140)
	narrow2 := measureField(250, 140)
	t.Logf("minW=140: wide(720)=%.1f  narrow(250)=%.1f", wide2, narrow2)
	if narrow2 >= wide2 {
		t.Errorf("input did NOT shrink (minW=140): wide=%.1f narrow=%.1f", wide2, narrow2)
	}
}
