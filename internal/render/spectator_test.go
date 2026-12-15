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
	doc := blockDoc(model.Vec3{X: 8, Y: 4, Z: 6}, "minecraft:stone")
	bounds := doc.Bounds()
	cam := DefaultCamera().EnterSpectator(bounds)
	if !cam.Spectator {
		t.Fatal("EnterSpectator did not enable spectator")
	}
	ex, ey, ez := cam.EyePosition()
	if ex >= float64(bounds.Min.X) && ex <= float64(bounds.Max.X) &&
		ez >= float64(bounds.Min.Z) && ez <= float64(bounds.Max.Z) &&
		ey >= float64(bounds.Min.Y) && ey <= float64(bounds.Max.Y) {
		t.Fatalf("eye %v inside bounds", cam.Eye)
	}
	// Forward follows the look direction: W moves the eye toward the bounds.
	before := cam
	cam = cam.MoveSpectator(3, 0, 0)
	ex2, ey2, ez2 := cam.EyePosition()
	dx, dy, dz := ex2-ex, ey2-ey, ez2-ez
	// Moving forward must shrink the distance to the bounds center.
	center := [3]float64{3.5, 1.5, 2.5}
	dist := func(x, y, z float64) float64 {
		return math.Sqrt((x-center[0])*(x-center[0]) + (y-center[1])*(y-center[1]) + (z-center[2])*(z-center[2]))
	}
	if dist(ex2, ey2, ez2) >= dist(ex, ey, ez)-1 {
		t.Fatalf("forward did not approach center: dx=%v dy=%v dz=%v", dx, dy, dz)
	}
	// Rise moves along world +Y only.
	rise := before.MoveSpectator(0, 0, 2)
	if rise.Eye[1] != before.Eye[1]+2 || rise.Eye[0] != before.Eye[0] || rise.Eye[2] != before.Eye[2] {
		t.Fatalf("rise moved %v -> %v", before.Eye, rise.Eye)
	}
	// Clamp keeps the eye within margin of the bounds.
	far := before
	far.Eye = [3]float64{1000, -1000, 1000}
	clamped := far.ClampSpectatorEye(bounds, 10)
	want := [3]float64{float64(bounds.Max.X) + 10, float64(bounds.Min.Y) - 10, float64(bounds.Max.Z) + 10}
	if clamped.Eye != want {
		t.Fatalf("clamped eye = %v, want %v", clamped.Eye, want)
	}
}

func TestSpectatorProjectionCenterAndRay(t *testing.T) {
	doc := blockDoc(model.Vec3{X: 4, Y: 4, Z: 4}, "minecraft:stone")
	bounds := doc.Bounds()
	cam := DefaultCamera().EnterSpectator(bounds)
	proj := BuildProjection(bounds, cam, 800, 600, 1)
	if !proj.Perspective || proj.Focal <= 0 {
		t.Fatalf("not perspective: %+v", proj)
	}
	// Bounds center lands at the viewport center.
	cx, cy := proj.ProjectDIP(2, 2, 2)
	if math.Abs(cx-400) > 1e-6 || math.Abs(cy-300) > 1e-6 {
		t.Fatalf("center projected to (%v,%v), want (400,300)", cx, cy)
	}
	// World +X is screen right, world +Y is screen up.
	rx, _ := proj.ProjectDIP(3, 2, 2)
	_, uy := proj.ProjectDIP(2, 3, 2)
	if rx <= cx {
		t.Fatalf("+X projected left: %v <= %v", rx, cx)
	}
	if uy >= cy {
		t.Fatalf("+Y projected down: %v >= %v", uy, cy)
	}
	// Perspective shrinks distant geometry: the same world offset projects
	// to a smaller displacement from center when the eye is farther away.
	farCam := cam
	farCam.Eye = [3]float64{cam.Eye[0] * 2, cam.Eye[1] * 2, cam.Eye[2] * 2}
	farProj := BuildProjection(bounds, farCam, 800, 600, 1)
	farX, _ := farProj.ProjectDIP(3, 2, 2)
	if math.Abs(farX-400) >= math.Abs(rx-400) {
		t.Fatalf("farther eye did not shrink geometry: near dx=%v far dx=%v", rx-400, farX-400)
	}

	// Center ray points from the eye through the bounds center.
	origin, dir, ok := proj.RayFromDIP(400, 300)
	if !ok {
		t.Fatal("center ray failed")
	}
	if origin != (vec3{cam.Eye[0], cam.Eye[1], cam.Eye[2]}) {
		t.Fatalf("ray origin = %v, want eye %v", origin, cam.Eye)
	}
	oc := vec3{2 - origin[0], 2 - origin[1], 2 - origin[2]}
	oc, _ = oc.normalize()
	if dir.dot(oc) < 0.999999 {
		t.Fatalf("center ray dir = %v, want %v", dir, oc)
	}
	// Pick through the viewport center hits the box and reports a face.
	hit, ok := PickAtDIP(doc, proj, 400, 300, LayerFilter{})
	if !ok {
		t.Fatal("center pick missed")
	}
	if hit.Face == (model.Vec3{}) {
		t.Fatalf("center pick had no face: %+v", hit)
	}
}

func TestSpectatorProjectQuadsCullsByEye(t *testing.T) {
	doc := blockDoc(model.Vec3{X: 1, Y: 1, Z: 1}, "minecraft:stone")
	scene := BuildScene(doc, LayerFilter{})
	cam := Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0.5, 0.5, 4}}
	proj := BuildProjection(doc.Bounds(), cam, 400, 300, 1)
	quads, _ := ProjectQuads(scene, proj)
	if len(quads) != 1 {
		t.Fatalf("from +Z only the +Z face should show, got %d quads", len(quads))
	}
	for _, q := range quads {
		for ci := range 4 {
			if q.World[ci][2] != 1 {
				t.Fatalf("unexpected face z=%v", q.World[ci][2])
			}
			if math.IsNaN(q.Pts[ci][0]) || math.IsNaN(q.Pts[ci][1]) {
				t.Fatalf("non-finite projected point %v", q.Pts[ci])
			}
		}
	}
	// From inside the block, only faces facing outward from the eye count;
	// behind-camera quads are skipped when every corner is behind.
	inside := Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0.5, 0.5, 0.5}}
	insideProj := BuildProjection(doc.Bounds(), inside, 400, 300, 1)
	if got, _ := ProjectQuads(scene, insideProj); len(got) != 0 {
		t.Fatalf("faces with eye inside cube should be backfacing/skipped, got %d", len(got))
	}
}
