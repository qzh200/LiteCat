package screen

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/render"
)

func goldBlockDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("gold", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 1})
	r.Blocks[0] = r.Intern(model.BlockState{Name: "minecraft:gold_block"})
	doc.AddRegion(r)
	return doc
}

func TestSpectatorModeExploreEditAndExit(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, _ := newStateWithDoc(t, doc, "cube.litematic")
	orbitBefore := st.Camera

	if err := tt.Click("旁观模式"); err != nil {
		t.Fatalf("spectator button: %v", err)
	}
	tt.Frame()
	if !st.Camera.Spectator {
		t.Fatal("did not enter spectator mode")
	}
	if !st.frame.Projection.Perspective {
		t.Fatal("spectator projection is not perspective")
	}
	if !tt.HasText("退出旁观模式") {
		// Toolbar label changes; active tooltip.
		t.Fatalf("missing spectator exit label; texts=%v", tt.Texts())
	}
	if !tt.HasText("速度 8 格/秒") {
		t.Fatalf("missing spectator speed status; texts=%v", tt.Texts())
	}

	// WASD flight: W moves the eye forward continuously while held.
	ex0, ey0, ez0 := st.Camera.EyePosition()
	tt.KeyDown(ui.KeyW)
	tt.Frame()
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	tt.KeyUp(ui.KeyW)
	tt.Frame()
	ex1, ey1, ez1 := st.Camera.EyePosition()
	if ex1 == ex0 && ey1 == ey0 && ez1 == ez0 {
		t.Fatal("holding W did not move the spectator camera")
	}

	// Space rises, Shift descends.
	eyBefore := st.Camera.Eye[1]
	tt.KeyDown(ui.KeySpace)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.KeyUp(ui.KeySpace)
	tt.Frame()
	if st.Camera.Eye[1] <= eyBefore {
		t.Fatalf("Space did not rise: %v -> %v", eyBefore, st.Camera.Eye[1])
	}
	eyBefore = st.Camera.Eye[1]
	tt.HoldModifiers(ui.Shift)
	tt.KeyDown(ui.KeyW)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.KeyUp(ui.KeyW)
	tt.Frame()
	tt.HoldModifiers(0)
	tt.Frame()
	if st.Camera.Eye[1] >= eyBefore {
		t.Fatalf("Shift+W did not descend: %v -> %v", eyBefore, st.Camera.Eye[1])
	}

	// Moving the pointer turns the view without pressing any mouse button.
	ox, oy := canvasOrigin()
	cw, ch := canvasSize(testW, testH)
	cx, cy := ox+float32(cw)/2, oy+float32(ch)/2
	tt.Move(cx, cy)
	tt.Frame() // first move anchors the pointer, no rotation yet
	yaw0, pitch0 := st.Camera.Yaw, st.Camera.Pitch
	panX0, panY0 := st.Camera.PanX, st.Camera.PanY
	tt.Move(cx+60, cy+20)
	tt.Frame()
	if st.Camera.Yaw >= yaw0 {
		t.Fatalf("moving right should turn right (decrease yaw): %v -> %v", yaw0, st.Camera.Yaw)
	}
	if st.Camera.Pitch <= pitch0 {
		t.Fatalf("moving down should look down (increase pitch): %v -> %v", pitch0, st.Camera.Pitch)
	}
	if st.Camera.PanX != panX0 || st.Camera.PanY != panY0 {
		t.Fatal("spectator look changed pan")
	}
	// Pressing and dragging still turns the view (and suppresses the click).
	yaw1, pitch1 := st.Camera.Yaw, st.Camera.Pitch
	tt.PressButton(0, cx+60, cy+20)
	tt.Move(cx, cy)
	tt.ReleaseButton(0, cx, cy)
	tt.Frame()
	if st.Camera.Yaw == yaw1 || st.Camera.Pitch == pitch1 {
		t.Fatalf("drag did not keep turning view: yaw %v->%v pitch %v->%v", yaw1, st.Camera.Yaw, pitch1, st.Camera.Pitch)
	}

	// Wheel changes flight speed instead of zoom.
	zoom0 := st.Camera.Zoom
	tt.Wheel(cx, cy, 0, -120)
	tt.Frame()
	if st.Camera.Zoom != zoom0 {
		t.Fatalf("wheel changed zoom in spectator: %v -> %v", zoom0, st.Camera.Zoom)
	}
	if st.spectatorSpeedValue() <= 8 {
		t.Fatalf("wheel up did not speed up: %v", st.spectatorSpeedValue())
	}

	// Aim the camera straight at the stone block (1,1,1) and edit at the
	// viewport crosshair by clicking anywhere on the canvas.
	st.Camera = render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{1.5, 1.5, 4}}
	st.App.Tool = editor.ToolErase
	st.invalidateCamera()
	tt.Frame()
	if st.Hover == nil || st.Hover.World != (model.Vec3{X: 1, Y: 1, Z: 1}) {
		t.Fatalf("centre hover = %+v, want (1,1,1)", st.Hover)
	}
	tt.ClickAt(cx, cy)
	tt.Frame()
	if got := cellState(st, 0, 1, 1, 1); got.Name != "minecraft:air" {
		t.Fatalf("crosshair erase did not edit block: %v", got.Name)
	}
	// Right-click at the crosshair eyedroppers the block now under it.
	st.Camera.Eye = [3]float64{1.5, 1.5, 4}
	st.App.Tool = editor.ToolSelect
	tt.Frame()
	tt.RightClickAt(cx, cy)
	tt.Frame()

	// V exits and restores the previous orbit camera.
	tt.Key(0, ui.KeyV)
	tt.Frame()
	if st.Camera.Spectator {
		t.Fatal("V did not exit spectator")
	}
	if st.Camera.Yaw != orbitBefore.Yaw || st.Camera.Pitch != orbitBefore.Pitch || st.Camera.Zoom != orbitBefore.Zoom {
		t.Fatalf("orbit camera not restored: %+v, want %+v", st.Camera, orbitBefore)
	}
}

func TestProjectiveQuadMatchesProjectionCorners(t *testing.T) {
	const yaw, pitch = 0.55, 0.3
	dir := [3]float64{math.Cos(pitch) * math.Sin(yaw), math.Sin(pitch), math.Cos(pitch) * math.Cos(yaw)}
	cam := render.Camera{
		Spectator: true, Yaw: yaw, Pitch: pitch,
		Eye: [3]float64{0.5 + dir[0]*4, 0.5 + dir[1]*4, 1 + dir[2]*4},
	}
	proj := render.BuildProjection(model.Bounds{}, cam, 400, 300, 1)
	world := [4][3]float64{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}
	q := &render.Quad{World: world}
	white := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	bm := ui.NewBitmap(white)
	draw := func(p *ui.Painter, r ui.Rect, quad *render.Quad, pj render.Projection) {
		p.Fill(r, ui.RGB(0, 0, 0), 0)
		tr, size, ok := projectiveQuad(pj, quad, r)
		if !ok {
			return
		}
		p.Transform(tr, 0, 0, func() {
			p.ImageRegion(bm, ui.Rect{W: 16, H: 16}, ui.Rect{W: size, H: size}, ui.ImageOptions{})
		})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			draw(p, r, q, proj)
		})
	}, 400, 300)
	tt.Frame()
	img := tt.Image()
	sample := func(pj render.Projection, x, y, z float64) color.RGBA {
		dx, dy := pj.ProjectDIP(x, y, z)
		ix, iy := int(dx), int(dy)
		if ix < 0 || iy < 0 || ix >= 400 || iy >= 300 {
			t.Fatalf("sample (%v,%v,%v) projected outside: (%v,%v)", x, y, z, dx, dy)
		}
		return img.RGBAAt(ix, iy)
	}
	center := [3]float64{0.5, 0.5, 1}
	// Inside points near every corner and the center are painted white.
	inside := [][3]float64{
		center,
		{0.15, 0.15, 1},
		{0.85, 0.15, 1},
		{0.85, 0.85, 1},
		{0.15, 0.85, 1},
	}
	for _, p := range inside {
		if c := sample(proj, p[0], p[1], p[2]); c.R < 200 || c.G < 200 || c.B < 200 {
			t.Fatalf("inside point %v not white: %+v", p, c)
		}
	}
	// Points just beyond each projected corner stay black.
	cdx, cdy := proj.ProjectDIP(center[0], center[1], center[2])
	for _, w := range world {
		dx, dy := proj.ProjectDIP(w[0], w[1], w[2])
		vx, vy := dx-cdx, dy-cdy
		l := math.Hypot(vx, vy)
		x, y := int(dx+vx/l*10), int(dy+vy/l*10)
		if x < 0 || y < 0 || x >= 400 || y >= 300 {
			continue
		}
		if c := img.RGBAAt(x, y); c.R > 60 {
			t.Fatalf("outside corner %v unexpectedly white at (%d,%d): %+v", w, x, y, c)
		}
	}

	// A large floor quad crossing the camera plane still renders its visible
	// part (clipped at the horizon).
	floorCam := render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0, 0.5, 0}}
	floorProj := render.BuildProjection(model.Bounds{}, floorCam, 400, 300, 1)
	floor := &render.Quad{World: [4][3]float64{
		{-4, 0, -2}, {4, 0, -2}, {4, 0, 1}, {-4, 0, 1},
	}}
	tt2 := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			draw(p, r, floor, floorProj)
		})
	}, 400, 300)
	tt2.Frame()
	img = tt2.Image()
	if c := img.RGBAAt(200, 250); c.R < 200 {
		t.Fatalf("floor in front of camera not drawn: %+v", c)
	}
	// The horizon row (camera plane) and above must stay black.
	if c := img.RGBAAt(200, 149); c.R > 60 {
		t.Fatalf("geometry behind camera leaked above horizon: %+v", c)
	}
}

func TestSpectatorPerspectiveDrawsAtProjectedPosition(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, goldBlockDoc(), "gold.litematic")
	st.Camera = render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0.5, 0.5, 4}}
	st.invalidateCamera()
	tt.Frame()
	if !st.frame.Projection.Perspective {
		t.Fatal("not perspective")
	}
	ox, oy := canvasOrigin()
	img := tt.Image()
	sample := func(wx, wy, wz float64) color.RGBA {
		dx, dy := st.frame.Projection.ProjectDIP(wx, wy, wz)
		x, y := int(ox+float32(dx)), int(oy+float32(dy))
		return img.RGBAAt(x, y)
	}
	center := sample(0.35, 0.65, 1.0)
	// Gold is strongly yellow: red and green far above blue.
	if int(center.R) < int(center.B)+30 || int(center.G) < int(center.B)+20 {
		t.Fatalf("projected face point not gold: %+v", center)
	}
	// A point well outside the projected 1-block face (the eye is 3 blocks
	// back, so half a view-height is far away) must stay on the backdrop.
	outside := sample(0.5, 3.5, 1.0)
	if int(outside.R) > int(outside.B)+30 && int(outside.G) > int(outside.B)+20 {
		t.Fatalf("outside point unexpectedly gold: %+v", outside)
	}
}
