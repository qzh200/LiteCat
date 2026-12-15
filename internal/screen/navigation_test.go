package screen

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPanDirectionAndZoomStability(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, _ := newStateWithDoc(t, doc, "cube.litematic")
	ox, oy := canvasOrigin()
	x, y := ox+260, oy+220

	// Right-drag pans with the content following the cursor on both axes,
	// without zooming or orbiting.
	zoom0 := st.Camera.Zoom
	yaw0, pitch0 := st.Camera.Yaw, st.Camera.Pitch
	tt.PressButton(1, x, y)
	tt.Move(x, y+40)
	tt.Move(x+12, y+40)
	tt.ReleaseButton(1, x+12, y+40)
	tt.Frame()
	if st.Camera.Zoom != zoom0 {
		t.Fatalf("pan changed zoom: %v -> %v", zoom0, st.Camera.Zoom)
	}
	if st.Camera.Yaw != yaw0 || st.Camera.Pitch != pitch0 {
		t.Fatalf("pan changed orbit: yaw %v->%v pitch %v->%v", yaw0, st.Camera.Yaw, pitch0, st.Camera.Pitch)
	}
	if st.Camera.PanY <= 0 {
		t.Fatalf("downward drag should pan content down (positive PanY), got %v", st.Camera.PanY)
	}
	if st.Camera.PanX <= 0 {
		t.Fatalf("rightward drag should pan content right (positive PanX), got %v", st.Camera.PanX)
	}

	// Middle-button panning moves content with the cursor as well.
	panY0 := st.Camera.PanY
	tt.PressButton(2, x, y)
	tt.Move(x, y+40)
	tt.Frame()
	if st.Camera.PanY <= panY0 {
		t.Fatalf("middle drag down should keep PanY increasing, got %v -> %v", panY0, st.Camera.PanY)
	}
	// Wheel/scroll events during an active drag must not change zoom.
	tt.Wheel(x, y+40, 0, -120)
	tt.Frame()
	if st.Camera.Zoom != zoom0 {
		t.Fatalf("wheel during drag changed zoom: %v -> %v", zoom0, st.Camera.Zoom)
	}
	tt.ReleaseButton(2, x, y+40)
	tt.Frame()

	// Shift+left-drag pans content with the cursor too. Tester pointer events
	// drop held modifiers, so drive the handler with local events directly.
	panY0 = st.Camera.PanY
	cw, ch := canvasSize(1320, 860)
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: 100, Y: 100}, float32(cw), float32(ch))
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: 100, Y: 140, Mods: ui.Shift}, float32(cw), float32(ch))
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: 100, Y: 140, Mods: ui.Shift}, float32(cw), float32(ch))
	tt.Frame()
	if st.Camera.PanY <= panY0 {
		t.Fatalf("shift+left drag down should increase PanY, got %v -> %v", panY0, st.Camera.PanY)
	}

	// Left-drag orbits with content following the cursor: dragging down
	// raises the camera (increased pitch) and dragging right turns the model
	// right (decreased yaw), without panning.
	panX, panY := st.Camera.PanX, st.Camera.PanY
	pitch1 := st.Camera.Pitch
	tt.PressButton(0, x, y)
	tt.Move(x, y+40)
	tt.Move(x+12, y+40)
	tt.ReleaseButton(0, x+12, y+40)
	tt.Frame()
	if st.Camera.Pitch <= pitch1 {
		t.Fatalf("left drag down should increase pitch, got %v -> %v", pitch1, st.Camera.Pitch)
	}
	if st.Camera.PanX != panX || st.Camera.PanY != panY {
		t.Fatalf("orbit drag changed pan: (%v,%v) -> (%v,%v)", panX, panY, st.Camera.PanX, st.Camera.PanY)
	}

	// Two-finger touchpad scrolling pans and leaves zoom alone.
	panY = st.Camera.PanY
	tt.Scroll(x, y, 0, 24)
	tt.Frame()
	if st.Camera.Zoom != zoom0 {
		t.Fatalf("touchpad scroll changed zoom: %v -> %v", zoom0, st.Camera.Zoom)
	}
	if st.Camera.PanY >= panY {
		t.Fatalf("touchpad scroll down should pan view down content (negative PanY), got %v -> %v", panY, st.Camera.PanY)
	}

	// A mouse wheel notch still zooms.
	tt.Wheel(x, y, 0, -120)
	tt.Frame()
	if st.Camera.Zoom <= zoom0 {
		t.Fatalf("wheel up did not zoom in: %v -> %v", zoom0, st.Camera.Zoom)
	}
}
