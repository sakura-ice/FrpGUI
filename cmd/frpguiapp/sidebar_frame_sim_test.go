package main

import (
	"testing"

	. "go.hasen.dev/shirei"
	. "go.hasen.dev/shirei/widgets"
)

// inputWrapAttrs mirrors the FIXED field() geometry: the input wrapper width is
// pinned from the global sideBarWidth (not Grow-filled), which is what lets the
// box shrink when the sidebar narrows.
func inputWrapAttrs() AttrSet {
	const (
		labelW   float32 = 110
		gapW     float32 = 8
		inPadW   float32 = 4
		sidePadW float32 = 40
	)
	inW := sideBarWidth - sidePadW - labelW - gapW - inPadW
	if inW < 72 {
		inW = 72
	}
	return Attrs(FixWidth(inW), Corners(6), Pad(2), Background(0, 0, 100, 1))
}

// TestSidebarInputShrinksInFrameLoop drives the REAL Shirei frame loop
// (RunFrameFn, with its settle pass and previous-frame size fallback) to check
// whether narrowing the sidebar column actually propagates down to shrink the
// text-input box. This isolates layout propagation from the drag hit-testing.
func TestSidebarInputShrinksInFrameLoop(t *testing.T) {
	ResetInputSession()
	GetHost().WindowSize = Vec2{900, 600}

	buf := "example"

	var sidebarId, inputWrapId ContainerId

	build := func() {
		Container(Attrs(Row, Grow(1), Expand, Clip), func() {
			sidebarId = ContainerWithKey(1, Attrs(
				FixWidth(sideBarWidth), NoAnimate, Expand,
				Clip, Pad(10), Gap(10)), func() {
				// replica of field(): label + input wrapper (width pinned from sideBarWidth)
				Container(Attrs(Row, Expand, CrossMid, Gap(8), MinHeight(34)), func() {
					Container(Attrs(FixWidth(110), NoClip), func() {
						Label("Server Address")
					})
					inputWrapId = ContainerWithKey(2, inputWrapAttrs(), func() {
						attrs := DefaultTextInputAttrs()
						attrs.NoAutoFocus = true
						attrs.FontSize = 13
						attrs.MinWidth = 72
						TextInputExt(&buf, attrs)
					})
				})
			})
			Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(10)), func() {
				Label("log")
			})
		})
	}

	// settle a few frames at the wide width
	for i := 0; i < 3; i++ {
		RunFrameFn(build)
	}
	wideSide := GetResolvedRectOf(sidebarId).Size[0]
	wideInput := GetResolvedRectOf(inputWrapId).Size[0]
	t.Logf("wide:  sideBarWidth=%.0f  sidebar=%.1f  inputWrap=%.1f", sideBarWidth, wideSide, wideInput)

	// now narrow the sidebar and settle
	sideBarWidth = 260
	for i := 0; i < 4; i++ {
		RunFrameFn(build)
	}
	narrowSide := GetResolvedRectOf(sidebarId).Size[0]
	narrowInput := GetResolvedRectOf(inputWrapId).Size[0]
	t.Logf("narrow: sideBarWidth=%.0f  sidebar=%.1f  inputWrap=%.1f", sideBarWidth, narrowSide, narrowInput)

	if narrowSide >= wideSide {
		t.Errorf("sidebar did NOT narrow: wide=%.1f narrow=%.1f", wideSide, narrowSide)
	}
	if narrowInput >= wideInput {
		t.Errorf("input did NOT shrink in real frame loop: wide=%.1f narrow=%.1f", wideInput, narrowInput)
	}
}

// TestSidebarDragNarrows simulates the actual drag handler (press on the handle,
// move left, release) through the real frame loop and checks that sideBarWidth
// decreases and the input box follows.
func TestSidebarDragNarrows(t *testing.T) {
	ResetInputSession()
	GetHost().WindowSize = Vec2{900, 600}

	buf := "example"
	sideBarWidth = 400
	sideBarCollapsed = false
	sideBarDragging = false
	sideBarDragOffset = 0

	var handleId, inputWrapId ContainerId

	build := func() {
		Container(Attrs(Row, Grow(1), Expand, Clip), func() {
			_ = ContainerWithKey(1, Attrs(
				FixWidth(sideBarWidth), NoAnimate, Expand,
				Clip, Pad(10), Gap(10)), func() {
				Container(Attrs(Row, Expand, CrossMid, Gap(8), MinHeight(34)), func() {
					Container(Attrs(FixWidth(110), NoClip), func() {
						Label("Server Address")
					})
					inputWrapId = ContainerWithKey(2, inputWrapAttrs(), func() {
						attrs := DefaultTextInputAttrs()
						attrs.NoAutoFocus = true
						attrs.FontSize = 13
						attrs.MinWidth = 72
						TextInputExt(&buf, attrs)
					})
				})
			})
			// drag handle with the REAL drag logic
			handleId = ContainerWithKey(3, Attrs(FixWidth(6), Expand, Background(0, 0, 90, 1)), func() {
				hovered := IsHovered()
				if hovered {
					ModAttrs(Background(210, 60, 55, 1))
				}
				if hovered && IsClicked() {
					sideBarDragging = true
					sideBarDragOffset = GetInputState().MousePoint[0] - sideBarWidth
				}
				if sideBarDragging {
					sideBarWidth = GetInputState().MousePoint[0] - sideBarDragOffset
					if sideBarWidth < sideBarMinWidth {
						sideBarWidth = sideBarMinWidth
					} else if sideBarWidth > sideBarMaxWidth {
						sideBarWidth = sideBarMaxWidth
					}
					RequestNextFrame()
					if GetFrameInput().Mouse == MouseRelease {
						sideBarDragging = false
					}
				}
			})
			Container(Attrs(Grow(1), Expand, Clip, Pad(10), Gap(10)), func() {
				Label("log")
			})
		})
	}

	// settle
	for i := 0; i < 3; i++ {
		RunFrameFn(build)
	}
	startInput := GetResolvedRectOf(inputWrapId).Size[0]
	hr := GetResolvedRectOf(handleId)
	t.Logf("pre-drag: sideBarWidth=%.0f handleRect=%+v inputWrap=%.1f", sideBarWidth, hr, startInput)

	// press on the handle
	hire := hr.Origin[0] + hr.Size[0]/2
	hy := hr.Origin[1] + hr.Size[1]/2
	GetInputState().MousePoint = Vec2{hire, hy}
	GetFrameInput().Mouse = MouseClick
	RunFrameFn(build)
	t.Logf("after press: sideBarDragging=%v dragOffset=%.1f", sideBarDragging, sideBarDragOffset)

	// drag left by 120px over two frames
	for _, dx := range []float32{-60, -120} {
		GetInputState().MousePoint = Vec2{hire + dx, hy}
		GetFrameInput().Mouse = 0
		RunFrameFn(build)
		t.Logf("after drag dx=%.0f: sideBarWidth=%.1f", dx, sideBarWidth)
	}

	// release
	GetFrameInput().Mouse = MouseRelease
	RunFrameFn(build)
	endInput := GetResolvedRectOf(inputWrapId).Size[0]
	t.Logf("after release: sideBarWidth=%.1f inputWrap %.1f -> %.1f", sideBarWidth, startInput, endInput)

	if sideBarDragging {
		t.Errorf("drag still active after release")
	}
	if sideBarWidth >= 400 {
		t.Errorf("drag did not narrow the sidebar: sideBarWidth=%.1f", sideBarWidth)
	}
	if endInput >= startInput {
		t.Errorf("input did NOT shrink during drag: start=%.1f end=%.1f", startInput, endInput)
	}
}
