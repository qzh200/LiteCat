package render

import (
	"math"
	"testing"

	"litecat/internal/model"
)

func blockDoc(size model.Vec3, name string) *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, size)
	st := r.Intern(model.BlockState{Name: name})
	for i := range r.Blocks {
		r.Blocks[i] = st
	}
	doc.AddRegion(r)
	return doc
}

func TestSpectatorEnterMoveAndClamp(t *testing.T) {
	bounds := blockDoc(model.Vec3{X: 8, Y: 4, Z: 6}, "minecraft:stone").Bounds()
	cam := DefaultCamera().EnterSpectator(bounds)
	if !cam.Spectator {
		t.Fatal("EnterSpectator did not enable spectator")
	}
	ex, ey, ez := cam.EyePosition()
	if ex >= float64(bounds.Min.X) && ex <= float64(bounds.Max.X) && ez >= float64(bounds.Min.Z) && ez <= float64(bounds.Max.Z) &&
		ey >= float64(bounds.Min.Y) && ey <= float64(bounds.Max.Y) {
		t.Fatalf("eye %v inside bounds", cam.Eye)
	}
	before := cam
	moved := cam.MoveSpectator(3, 0, 0)
	dist := func(x, y, z float64) float64 {
		return math.Sqrt((x-3.5)*(x-3.5) + (y-1.5)*(y-1.5) + (z-2.5)*(z-2.5))
	}
	if dist(moved.Eye[0], moved.Eye[1], moved.Eye[2]) >= dist(ex, ey, ez)-1 {
		t.Fatalf("forward did not approach center: %v -> %v", before.Eye, moved.Eye)
	}
	rise := before.MoveSpectator(0, 0, 2)
	if rise.Eye[1] != before.Eye[1]+2 || rise.Eye[0] != before.Eye[0] || rise.Eye[2] != before.Eye[2] {
		t.Fatalf("rise moved %v -> %v", before.Eye, rise.Eye)
	}
	far := before
	far.Eye = [3]float64{1000, -1000, 1000}
	want := [3]float64{float64(bounds.Max.X) + 10, float64(bounds.Min.Y) - 10, float64(bounds.Max.Z) + 10}
	if clamped := far.ClampSpectatorEye(bounds, 10); clamped.Eye != want {
		t.Fatalf("clamped eye = %v, want %v", clamped.Eye, want)
	}
}

func TestSpectatorProjectionCenterAndRay(t *testing.T) {
	bounds := blockDoc(model.Vec3{X: 4, Y: 4, Z: 4}, "minecraft:stone").Bounds()
	cam := DefaultCamera().EnterSpectator(bounds)
	proj := BuildProjection(bounds, cam, 800, 600, 1)
	if !proj.Perspective || proj.Focal <= 0 {
		t.Fatalf("not perspective: %+v", proj)
	}
	cx, cy := proj.ProjectDIP(2, 2, 2)
	rx, _ := proj.ProjectDIP(3, 2, 2)
	_, uy := proj.ProjectDIP(2, 3, 2)
	if math.Abs(cx-400) > 1e-6 || math.Abs(cy-300) > 1e-6 || rx <= cx || uy >= cy {
		t.Fatalf("projection axes wrong: center=(%v,%v) rx=%v uy=%v", cx, cy, rx, uy)
	}
	farCam := cam
	farCam.Eye = [3]float64{cam.Eye[0] * 2, cam.Eye[1] * 2, cam.Eye[2] * 2}
	farX, _ := BuildProjection(bounds, farCam, 800, 600, 1).ProjectDIP(3, 2, 2)
	if math.Abs(farX-400) >= math.Abs(rx-400) {
		t.Fatalf("farther eye did not shrink geometry: near=%v far=%v", rx-400, farX-400)
	}
	origin, dir, ok := proj.RayFromDIP(400, 300)
	oc, _ := vec3{2 - origin[0], 2 - origin[1], 2 - origin[2]}.normalize()
	if !ok || origin != (vec3{cam.Eye[0], cam.Eye[1], cam.Eye[2]}) || dir.dot(oc) < 0.999999 {
		t.Fatalf("center ray = %v %v ok=%v", origin, dir, ok)
	}
	if hit, ok := PickAtDIP(blockDoc(model.Vec3{X: 4, Y: 4, Z: 4}, "minecraft:stone"), proj, 400, 300, LayerFilter{}); !ok || hit.Face == (model.Vec3{}) {
		t.Fatalf("center pick = %+v ok=%v", hit, ok)
	}
}

func TestSpectatorRenderCullsByEye(t *testing.T) {
	doc := blockDoc(model.Vec3{X: 1, Y: 1, Z: 1}, "minecraft:stone")
	scene := BuildScene(doc, LayerFilter{})
	front := Render(scene, Camera{Spectator: true, Eye: [3]float64{0.5, 0.5, 4}}, 100, 100, 1, DefaultRenderOptions())
	if front.FacesDrawn != 1 {
		t.Fatalf("from +Z only the +Z face should show, got %d", front.FacesDrawn)
	}
	inside := Render(scene, Camera{Spectator: true, Eye: [3]float64{0.5, 0.5, 0.5}}, 100, 100, 1, DefaultRenderOptions())
	if inside.FacesDrawn != 0 {
		t.Fatalf("faces with eye inside cube should be skipped, got %d", inside.FacesDrawn)
	}
	for i := 3; i < len(inside.Image.Pix); i += 4 {
		if inside.Image.Pix[i] != 0 {
			t.Fatal("inside view drew pixels")
		}
	}
}
