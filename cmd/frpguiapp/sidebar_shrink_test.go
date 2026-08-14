package main

import (
	"testing"

	shirei "go.hasen.dev/shirei"
)

// TestSidebarInputShrinks empirically checks whether a Grow(1) container
// inside an Expand field row actually shrinks when the enclosing sidebar column
// gets narrower. This isolates Shirei's flex behavior from the drag code.
func TestSidebarInputShrinks(t *testing.T) {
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
						shirei.Label("Server Address")
					})
					shirei.Container(shirei.Attrs(shirei.Row, shirei.Grow(1), shirei.Pad(2), shirei.MinSizeVec(minVec)), func() {
						// mimic the text input's internal Expand filler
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
