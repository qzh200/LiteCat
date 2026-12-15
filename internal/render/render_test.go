package render

import (
	"image"
	"math"
	"testing"

	"litecat/internal/model"
)

func solidDoc(size model.Vec3, state model.BlockState) *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, size)
	pidx := r.Intern(state)
	for i := range r.Blocks {
		r.Blocks[i] = pidx
	}
	doc.AddRegion(r)
	return doc
}

func TestStateColors(t *testing.T) {
	if c := StateColor(model.AirState()); c.A != 0 {
		t.Fatalf("air color = %+v", c)
	}
	stone := StateColor(model.BlockState{Name: "minecraft:stone"})
	if stone.A != 255 || stone.R != stone.G || stone.G != stone.B || stone.R < 100 || stone.R > 200 {
		t.Fatalf("stone color = %+v", stone)
	}
	red := StateColor(model.BlockState{Name: "minecraft:red_wool"})
	if !(red.R > red.G && red.R > red.B) || red.A != 255 {
		t.Fatalf("red_wool = %+v", red)
	}
	lightBlue := StateColor(model.BlockState{Name: "minecraft:light_blue_concrete"})
	blue := StateColor(model.BlockState{Name: "minecraft:blue_concrete"})
	if !(lightBlue.G > blue.G && lightBlue.B > blue.B) {
		t.Fatalf("dye prefix ordering wrong: lightBlue=%+v blue=%+v", lightBlue, blue)
	}
	water := StateColor(model.BlockState{Name: "minecraft:water"})
	if water.A == 255 || water.A == 0 {
		t.Fatalf("water alpha = %d", water.A)
	}
	glass := StateColor(model.BlockState{Name: "minecraft:glass"})
	if glass.A >= 245 {
		t.Fatalf("glass alpha = %d", glass.A)
	}
	brickStairs := StateColor(model.BlockState{Name: "minecraft:brick_stairs"})
	bricks := StateColor(model.BlockState{Name: "minecraft:bricks"})
	if brickStairs.R != bricks.R || brickStairs.G != bricks.G || brickStairs.B != bricks.B {
		t.Fatalf("brick_stairs color = %+v, want bricks color %+v", brickStairs, bricks)
	}
	quartzStairs := StateColor(model.BlockState{Name: "minecraft:quartz_stairs"})
	if quartzStairs.R < 200 || quartzStairs.G < 200 || quartzStairs.B < 190 {
		t.Fatalf("quartz_stairs color = %+v, want pale quartz", quartzStairs)
	}
	modA := StateColor(model.BlockState{Name: "mymod:reactor_core"})
	modA2 := StateColor(model.BlockState{Name: "mymod:reactor_core"})
	modB := StateColor(model.BlockState{Name: "mymod:other_core"})
	if modA.A != 255 || modA != modA2 || modA == modB {
		t.Fatalf("modded fallback not deterministic/distinct: %+v %+v %+v", modA, modA2, modB)
	}
}

func TestBuildSceneCullsInteriorAndTransparencies(t *testing.T) {
	doc := solidDoc(model.Vec3{X: 3, Y: 3, Z: 3}, model.BlockState{Name: "minecraft:stone"})
	scene := BuildScene(doc, LayerFilter{})
	if len(scene.Voxels) != 26 {
		t.Fatalf("3x3x3 surface voxels = %d, want 26", len(scene.Voxels))
	}
	facesOf := func(sc *Scene, v Voxel) uint8 { return sc.Shapes[v.ShapeID].Masks[0] }
	for _, v := range scene.Voxels {
		if v.X == 0 && v.Y == 0 && v.Z == 0 {
			want := faceNegX | faceNegY | faceNegZ
			if got := facesOf(scene, v); got != want {
				t.Fatalf("corner faces = %06b, want %06b", got, want)
			}
		}
	}
	// Single layer: 9 voxels, middle at (1,1,1) only shows top and bottom.
	layer := BuildScene(doc, LayerFilter{Enabled: true, YMin: 1, YMax: 1})
	if len(layer.Voxels) != 9 {
		t.Fatalf("single layer voxels = %d", len(layer.Voxels))
	}
	foundCenter := false
	for _, v := range layer.Voxels {
		if v.X == 1 && v.Y == 1 && v.Z == 1 {
			foundCenter = true
			if got := facesOf(layer, v); got != facePosY|faceNegY {
				t.Fatalf("layer center faces = %06b", got)
			}
		}
	}
	if !foundCenter {
		t.Fatal("layer center voxel missing")
	}
	// Transparent neighbors do not occlude faces.
	glassDoc := solidDoc(model.Vec3{X: 2, Y: 2, Z: 2}, model.BlockState{Name: "minecraft:glass"})
	glassScene := BuildScene(glassDoc, LayerFilter{})
	if len(glassScene.Voxels) != 8 {
		t.Fatalf("glass voxels = %d", len(glassScene.Voxels))
	}
	for _, v := range glassScene.Voxels {
		if got := facesOf(glassScene, v); got != 0b111111 {
			t.Fatalf("glass faces = %06b, want all six", got)
		}
	}
}

func TestShapesAndTextures(t *testing.T) {
	// Textures are deterministic, cached, varied and face-aware.
	stone := model.BlockState{Name: "minecraft:stone"}
	a := TextureForFace(stone, 2)
	b := TextureForFace(stone, 2)
	if a != b {
		t.Fatal("texture cache did not return the same pointer")
	}
	uniform := true
	for i := 1; i < len(a.Pix); i++ {
		if a.Pix[i] != a.Pix[0] {
			uniform = false
			break
		}
	}
	if uniform {
		t.Fatal("stone texture is flat")
	}
	grass := model.BlockState{Name: "minecraft:grass_block"}
	if TextureForFace(grass, 2) == TextureForFace(grass, 4) {
		t.Fatal("grass top and side share a texture")
	}
	glass := TextureForFace(model.BlockState{Name: "minecraft:glass"}, 2)
	seeThrough := false
	for _, c := range glass.Pix {
		if c.A < 200 {
			seeThrough = true
			break
		}
	}
	if !seeThrough {
		t.Fatal("glass texture is fully opaque")
	}

	// Shape boxes for common non-full blocks.
	slab, _ := shapeForState(model.BlockState{Name: "minecraft:smooth_stone_slab", Props: map[string]string{"type": "bottom"}})
	if len(slab) != 1 || slab[0].Y0 != 0 || slab[0].Y1 != 0.5 {
		t.Fatalf("bottom slab boxes = %+v", slab)
	}
	topSlab, _ := shapeForState(model.BlockState{Name: "minecraft:smooth_stone_slab", Props: map[string]string{"type": "top"}})
	if len(topSlab) != 1 || topSlab[0].Y0 != 0.5 || topSlab[0].Y1 != 1 {
		t.Fatalf("top slab boxes = %+v", topSlab)
	}
	stairs, _ := shapeForState(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "east", "half": "bottom"}})
	if len(stairs) != 2 || stairs[1].X0 != 0.5 {
		t.Fatalf("stairs boxes = %+v", stairs)
	}
	carpet, _ := shapeForState(model.BlockState{Name: "minecraft:red_carpet"})
	if len(carpet) != 1 || carpet[0].Y1 != 1.0/16.0 {
		t.Fatalf("carpet boxes = %+v", carpet)
	}
	snow, _ := shapeForState(model.BlockState{Name: "minecraft:snow", Props: map[string]string{"layers": "4"}})
	if len(snow) != 1 || snow[0].Y1 != 0.5 {
		t.Fatalf("snow boxes = %+v", snow)
	}

	// A full block next to a slab must not cull its face (slab is not full).
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:smooth_stone_slab", Props: map[string]string{"type": "top"}}))
	r.SetLocal(0, 1, 0, r.Intern(stone))
	doc.AddRegion(r)
	sc := BuildScene(doc, LayerFilter{})
	facesOf := func(sc *Scene, v Voxel) uint8 { return sc.Shapes[v.ShapeID].Masks[0] }
	if len(sc.Voxels) != 2 {
		t.Fatalf("slab scene voxels = %d", len(sc.Voxels))
	}
	for _, v := range sc.Voxels {
		if v.Y == 1 {
			if got := facesOf(sc, v) & faceNegY; got == 0 {
				t.Fatalf("full block bottom face culled by top slab: %06b", facesOf(sc, v))
			}
		}
	}
}

func TestAmbientOcclusionCorners(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 3, Y: 2, Z: 2})
	stone := r.Intern(model.BlockState{Name: "minecraft:stone"})
	r.SetLocal(1, 0, 0, stone)
	r.SetLocal(2, 1, 0, stone) // diagonal occluder above the right edge
	doc.AddRegion(r)
	sc := BuildScene(doc, LayerFilter{})
	var floor *Voxel
	for i := range sc.Voxels {
		if sc.Voxels[i].X == 1 && sc.Voxels[i].Y == 0 && sc.Voxels[i].Z == 0 {
			floor = &sc.Voxels[i]
		}
	}
	if floor == nil {
		t.Fatal("floor voxel missing")
	}
	// Top face (+Y) corner touching the occluder should be darker than the
	// opposite corner.
	cornerAO := func(fi, ci int) uint8 {
		return uint8((floor.AO >> (uint(fi)*8 + uint(ci)*2)) & 3)
	}
	darkest, brightest := uint8(3), uint8(0)
	for ci := range 4 {
		a := cornerAO(2, ci)
		darkest = min(darkest, a)
		if a > brightest {
			brightest = a
		}
	}
	if darkest >= 3 || brightest != 3 {
		t.Fatalf("AO corners not varied: darkest=%d brightest=%d", darkest, brightest)
	}
}

func TestProjectionFitsBoundsAndUnprojects(t *testing.T) {
	doc := solidDoc(model.Vec3{X: 5, Y: 3, Z: 4}, model.BlockState{Name: "minecraft:stone"})
	bounds := doc.Bounds()
	proj := BuildProjection(bounds, DefaultCamera(), 400, 300, 1)
	for _, x := range []float64{0, 5} {
		for _, y := range []float64{0, 3} {
			for _, z := range []float64{0, 4} {
				dx, dy := proj.ProjectDIP(x, y, z)
				if dx < 20 || dx > 380 || dy < 20 || dy > 280 {
					t.Fatalf("corner (%v,%v,%v) projected outside viewport: %.1f,%.1f", x, y, z, dx, dy)
				}
			}
		}
	}
	// A ray through a projected point must pass through that 3D point.
	want := vec3{2.25, 1.5, 1.75}
	dx, dy := proj.ProjectDIP(want[0], want[1], want[2])
	origin, dir, ok := proj.RayFromDIP(dx, dy)
	if !ok {
		t.Fatal("ray failed")
	}
	// The ray must pass through the point at its distance along the ray.
	tParam := want.sub(origin).dot(dir)
	got := origin.add(dir.scale(tParam))
	if math.Abs(got[0]-want[0]) > 1e-6 || math.Abs(got[1]-want[1]) > 1e-6 || math.Abs(got[2]-want[2]) > 1e-6 {
		t.Fatalf("unproject mismatch got %v want %v", got, want)
	}
}

func TestRenderDeterministicAndNonEmpty(t *testing.T) {
	doc := solidDoc(model.Vec3{X: 3, Y: 3, Z: 3}, model.BlockState{Name: "minecraft:stone"})
	scene := BuildScene(doc, LayerFilter{})
	f1 := Render(scene, DefaultCamera(), 400, 300, 1, DefaultRenderOptions())
	f2 := Render(scene, DefaultCamera(), 400, 300, 1, DefaultRenderOptions())
	if f1.Image.Rect.Dx() != 400 || f1.Image.Rect.Dy() != 300 {
		t.Fatalf("image size = %v", f1.Image.Rect)
	}
	if f1.BlocksDrawn != 26 || f1.FacesDrawn != 27 {
		t.Fatalf("drawn blocks=%d faces=%d", f1.BlocksDrawn, f1.FacesDrawn)
	}
	if string(f1.Image.Pix) != string(f2.Image.Pix) {
		t.Fatal("render is not deterministic")
	}
	opaque := 0
	for i := 3; i < len(f1.Image.Pix); i += 4 {
		if f1.Image.Pix[i] == 255 {
			opaque++
		}
	}
	if opaque < 1000 {
		t.Fatalf("only %d opaque pixels rendered", opaque)
	}
	// Scaled rendering uses device pixels.
	f3 := Render(scene, DefaultCamera(), 200, 150, 2, DefaultRenderOptions())
	if f3.Image.Rect.Dx() != 400 || f3.Image.Rect.Dy() != 300 {
		t.Fatalf("scaled image size = %v", f3.Image.Rect)
	}
	// Empty document renders fully transparent.
	empty := Render(&Scene{}, DefaultCamera(), 100, 80, 1, DefaultRenderOptions())
	for i := range empty.Image.Pix {
		if empty.Image.Pix[i] != 0 {
			t.Fatalf("empty render not transparent at byte %d", i)
		}
	}
}

func TestPickAxisAlignedNearestFace(t *testing.T) {
	// 1x1x2 column: stone at z=0, gold at z=1. Camera at +Z looking along -Z.
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(0, 0, 1, r.Intern(model.BlockState{Name: "minecraft:gold_block"}))
	doc.AddRegion(r)

	cam := Camera{Yaw: 0, Pitch: 0, Zoom: 1}
	proj := BuildProjection(doc.Bounds(), cam, 400, 300, 1)
	// Project the center of the near (+Z) block.
	dx, dy := proj.ProjectDIP(0.5, 0.5, 1.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok {
		t.Fatal("pick missed")
	}
	if hit.World != (model.Vec3{Z: 1}) || hit.State.Name != "minecraft:gold_block" {
		t.Fatalf("hit = %+v", hit)
	}
	if hit.Face != (model.Vec3{Z: 1}) {
		t.Fatalf("face normal = %v, want +Z", hit.Face)
	}
	if hit.Region != 0 || hit.Local != (model.Vec3{Z: 1}) || hit.Pidx == 0 {
		t.Fatalf("hit metadata = %+v", hit)
	}
	// A point outside the model misses.
	if _, ok := PickAtDIP(doc, proj, 2, 2, LayerFilter{}); ok {
		t.Fatal("pick outside hit something")
	}
}

func TestPickHonorsLayerFilterAndTransparency(t *testing.T) {
	// Column of stone at y=0 and glass at y=1.
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(0, 1, 0, r.Intern(model.BlockState{Name: "minecraft:glass"}))
	doc.AddRegion(r)
	cam := Camera{Yaw: 0.4, Pitch: 0.8, Zoom: 1}
	proj := BuildProjection(doc.Bounds(), cam, 400, 300, 1)
	// Project the center of the column to aim at it.
	dx, dy := proj.ProjectDIP(0.5, 1.0, 0.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok {
		t.Fatal("glass pick missed")
	}
	if hit.World.Y != 1 || hit.State.Name != "minecraft:glass" {
		t.Fatalf("full pick = %+v, want glass top", hit)
	}
	if hit.Face == (model.Vec3{}) {
		t.Fatal("expected a face normal")
	}
	// Filter to y=0: the ray passes where glass was filtered out and hits stone.
	hit, ok = PickAtDIP(doc, proj, dx, dy, LayerFilter{Enabled: true, YMin: 0, YMax: 0})
	if !ok || hit.World.Y != 0 || hit.State.Name != "minecraft:stone" {
		t.Fatalf("filtered pick = %+v ok=%v", hit, ok)
	}
	// Filter to y=5 (outside) misses entirely.
	if _, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{Enabled: true, YMin: 5, YMax: 5}); ok {
		t.Fatal("filter outside model hit")
	}
}

func TestPickThroughNegativeCoordinates(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("neg", model.Vec3{X: -5, Y: -2, Z: -3}, model.Vec3{X: 2, Y: 2, Z: 2})
	for i := range r.Blocks {
		r.Blocks[i] = r.Intern(model.BlockState{Name: "minecraft:stone"})
	}
	doc.AddRegion(r)
	proj := BuildProjection(doc.Bounds(), DefaultCamera(), 400, 300, 1)
	dx, dy := proj.ProjectDIP(-4.5, -1.5, -2.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok {
		t.Fatal("negative-coordinate pick missed")
	}
	if hit.World.X < -5 || hit.World.X > -4 || hit.World.Y < -2 || hit.World.Y > -1 || hit.World.Z < -3 || hit.World.Z > -2 {
		t.Fatalf("hit world = %v outside region", hit.World)
	}
	if hit.Local.X < 0 || hit.Local.X > 1 {
		t.Fatalf("hit local = %v", hit.Local)
	}
}

func TestImageStrideCopy(t *testing.T) {
	// Ensure rendering writes into a fresh image with the standard 4-byte stride.
	doc := solidDoc(model.Vec3{X: 1, Y: 1, Z: 1}, model.BlockState{Name: "minecraft:stone"})
	frame := Render(BuildScene(doc, LayerFilter{}), DefaultCamera(), 64, 64, 1, DefaultRenderOptions())
	img := frame.Image
	if img.Stride != 64*4 {
		t.Fatalf("stride = %d", img.Stride)
	}
	var _ image.Image = img
}
