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

func state(name string, kv ...string) model.BlockState {
	if len(kv) == 0 {
		return model.BlockState{Name: name}
	}
	p := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		p[kv[i]] = kv[i+1]
	}
	return model.BlockState{Name: name, Props: p}
}

func TestStateColors(t *testing.T) {
	air := StateColor(model.AirState())
	stone := StateColor(state("minecraft:stone"))
	red := StateColor(state("minecraft:red_wool"))
	lb, blue := StateColor(state("minecraft:light_blue_concrete")), StateColor(state("minecraft:blue_concrete"))
	water, glass := StateColor(state("minecraft:water")), StateColor(state("minecraft:glass"))
	bs, br := StateColor(state("minecraft:brick_stairs")), StateColor(state("minecraft:bricks"))
	qs := StateColor(state("minecraft:quartz_stairs"))
	modA, modA2, modB := StateColor(state("mymod:reactor_core")), StateColor(state("mymod:reactor_core")), StateColor(state("mymod:other_core"))
	if air.A != 0 || stone.A != 255 || stone.R != stone.G || stone.G != stone.B || stone.R < 100 || stone.R > 200 {
		t.Fatalf("air/stone colors = %+v %+v", air, stone)
	}
	if !(red.R > red.G && red.R > red.B) || red.A != 255 || !(lb.G > blue.G && lb.B > blue.B) {
		t.Fatalf("wool/concrete colors = %+v %+v %+v", red, lb, blue)
	}
	if water.A == 255 || water.A == 0 || glass.A >= 245 {
		t.Fatalf("water/glass alpha = %d %d", water.A, glass.A)
	}
	if bs.R != br.R || bs.G != br.G || bs.B != br.B || qs.R < 200 || qs.G < 200 || qs.B < 190 {
		t.Fatalf("stair colors = %+v %+v %+v", bs, br, qs)
	}
	if modA.A != 255 || modA != modA2 || modA == modB {
		t.Fatalf("modded fallback = %+v %+v %+v", modA, modA2, modB)
	}
}

func TestBuildSceneCullsInteriorAndTransparencies(t *testing.T) {
	doc := solidDoc(model.Vec3{X: 3, Y: 3, Z: 3}, state("minecraft:stone"))
	scene := BuildScene(doc, LayerFilter{})
	mask := func(sc *Scene, v Voxel) uint8 { return sc.Shapes[v.ShapeID].Masks[0] }
	if len(scene.Voxels) != 26 {
		t.Fatalf("3x3x3 surface voxels = %d", len(scene.Voxels))
	}
	for _, v := range scene.Voxels {
		if v.X == 0 && v.Y == 0 && v.Z == 0 && mask(scene, v) != faceNegX|faceNegY|faceNegZ {
			t.Fatalf("corner faces = %06b", mask(scene, v))
		}
	}
	layer := BuildScene(doc, LayerFilter{Enabled: true, YMin: 1, YMax: 1})
	if len(layer.Voxels) != 9 {
		t.Fatalf("single layer voxels = %d", len(layer.Voxels))
	}
	found := false
	for _, v := range layer.Voxels {
		if v.X == 1 && v.Y == 1 && v.Z == 1 {
			found = true
			if mask(layer, v) != facePosY|faceNegY {
				t.Fatalf("layer center faces = %06b", mask(layer, v))
			}
		}
	}
	if !found {
		t.Fatal("layer center voxel missing")
	}
	gs := BuildScene(solidDoc(model.Vec3{X: 2, Y: 2, Z: 2}, state("minecraft:glass")), LayerFilter{})
	if len(gs.Voxels) != 8 {
		t.Fatalf("glass voxels = %d", len(gs.Voxels))
	}
	for _, v := range gs.Voxels {
		if mask(gs, v) != 0b111111 {
			t.Fatalf("glass faces = %06b", mask(gs, v))
		}
	}
}

func TestShapesAndTextures(t *testing.T) {
	stone := state("minecraft:stone")
	a, b := TextureForFace(stone, 2), TextureForFace(stone, 2)
	if a != b {
		t.Fatal("texture cache miss")
	}
	uniform := true
	for i := 1; i < len(a.Pix); i++ {
		if a.Pix[i] != a.Pix[0] {
			uniform = false
			break
		}
	}
	grass := state("minecraft:grass_block")
	if uniform {
		t.Fatal("stone texture is flat")
	}
	if TextureForFace(grass, 2) == TextureForFace(grass, 4) {
		t.Fatal("grass top and side share texture")
	}
	seeThrough := false
	for _, c := range TextureForFace(state("minecraft:glass"), 2).Pix {
		seeThrough = seeThrough || c.A < 200
	}
	if !seeThrough {
		t.Fatal("glass texture is fully opaque")
	}
	slab, _ := shapeForState(state("minecraft:smooth_stone_slab", "type", "bottom"))
	topSlab, _ := shapeForState(state("minecraft:smooth_stone_slab", "type", "top"))
	stairs, _ := shapeForState(state("minecraft:oak_stairs", "facing", "east", "half", "bottom"))
	carpet, _ := shapeForState(state("minecraft:red_carpet"))
	snow, _ := shapeForState(state("minecraft:snow", "layers", "4"))
	if len(slab) != 1 || slab[0].Y0 != 0 || slab[0].Y1 != 0.5 || len(topSlab) != 1 || topSlab[0].Y0 != 0.5 || topSlab[0].Y1 != 1 {
		t.Fatalf("slab boxes = %+v %+v", slab, topSlab)
	}
	if len(stairs) != 2 || stairs[1].X0 != 0.5 || len(carpet) != 1 || carpet[0].Y1 != 1.0/16.0 || len(snow) != 1 || snow[0].Y1 != 0.5 {
		t.Fatalf("shape boxes = %+v %+v %+v", stairs, carpet, snow)
	}
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(state("minecraft:smooth_stone_slab", "type", "top")))
	r.SetLocal(0, 1, 0, r.Intern(stone))
	doc.AddRegion(r)
	sc := BuildScene(doc, LayerFilter{})
	if len(sc.Voxels) != 2 {
		t.Fatalf("slab scene voxels = %d", len(sc.Voxels))
	}
	for _, v := range sc.Voxels {
		if v.Y == 1 && sc.Shapes[v.ShapeID].Masks[0]&faceNegY == 0 {
			t.Fatal("full block bottom face culled by top slab")
		}
	}
}

func TestAmbientOcclusionCorners(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 3, Y: 2, Z: 2})
	stone := r.Intern(state("minecraft:stone"))
	r.SetLocal(1, 0, 0, stone)
	r.SetLocal(2, 1, 0, stone)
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
	darkest, brightest := uint8(3), uint8(0)
	for ci := range 4 {
		a := uint8((floor.AO >> (2*8 + uint(ci)*2)) & 3)
		darkest = min(darkest, a)
		brightest = max(brightest, a)
	}
	if darkest >= 3 || brightest != 3 {
		t.Fatalf("AO corners = %d %d", darkest, brightest)
	}
}

func TestProjectionFitsBoundsAndUnprojects(t *testing.T) {
	doc := solidDoc(model.Vec3{X: 5, Y: 3, Z: 4}, state("minecraft:stone"))
	proj := BuildProjection(doc.Bounds(), DefaultCamera(), 400, 300, 1)
	for _, x := range []float64{0, 5} {
		for _, y := range []float64{0, 3} {
			for _, z := range []float64{0, 4} {
				if dx, dy := proj.ProjectDIP(x, y, z); dx < 20 || dx > 380 || dy < 20 || dy > 280 {
					t.Fatalf("corner outside viewport: %.1f,%.1f", dx, dy)
				}
			}
		}
	}
	want := vec3{2.25, 1.5, 1.75}
	dx, dy := proj.ProjectDIP(want[0], want[1], want[2])
	origin, dir, ok := proj.RayFromDIP(dx, dy)
	if !ok {
		t.Fatal("ray failed")
	}
	got := origin.add(dir.scale(want.sub(origin).dot(dir)))
	if math.Abs(got[0]-want[0]) > 1e-6 || math.Abs(got[1]-want[1]) > 1e-6 || math.Abs(got[2]-want[2]) > 1e-6 {
		t.Fatalf("unproject got %v want %v", got, want)
	}
}

func TestRenderDeterministicAndNonEmpty(t *testing.T) {
	scene := BuildScene(solidDoc(model.Vec3{X: 3, Y: 3, Z: 3}, state("minecraft:stone")), LayerFilter{})
	f1 := Render(scene, DefaultCamera(), 400, 300, 1, DefaultRenderOptions())
	f2 := Render(scene, DefaultCamera(), 400, 300, 1, DefaultRenderOptions())
	if f1.Image.Rect.Dx() != 400 || f1.Image.Rect.Dy() != 300 || f1.BlocksDrawn != 26 || f1.FacesDrawn != 27 {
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
		t.Fatalf("only %d opaque pixels", opaque)
	}
	if f3 := Render(scene, DefaultCamera(), 200, 150, 2, DefaultRenderOptions()); f3.Image.Rect.Dx() != 400 || f3.Image.Rect.Dy() != 300 {
		t.Fatalf("scaled image size = %v", f3.Image.Rect)
	}
	empty := Render(&Scene{}, DefaultCamera(), 100, 80, 1, DefaultRenderOptions())
	for i := range empty.Image.Pix {
		if empty.Image.Pix[i] != 0 {
			t.Fatal("empty render not transparent")
		}
	}
}

func TestPickAxisAlignedNearestFace(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(state("minecraft:stone")))
	r.SetLocal(0, 0, 1, r.Intern(state("minecraft:gold_block")))
	doc.AddRegion(r)
	proj := BuildProjection(doc.Bounds(), Camera{Yaw: 0, Pitch: 0, Zoom: 1}, 400, 300, 1)
	dx, dy := proj.ProjectDIP(0.5, 0.5, 1.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok || hit.World != (model.Vec3{Z: 1}) || hit.State.Name != "minecraft:gold_block" || hit.Face != (model.Vec3{Z: 1}) || hit.Region != 0 || hit.Local != (model.Vec3{Z: 1}) || hit.Pidx == 0 {
		t.Fatalf("hit = %+v ok=%v", hit, ok)
	}
	if _, ok := PickAtDIP(doc, proj, 2, 2, LayerFilter{}); ok {
		t.Fatal("pick outside hit")
	}
}

func TestPickHonorsLayerFilterAndTransparency(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(state("minecraft:stone")))
	r.SetLocal(0, 1, 0, r.Intern(state("minecraft:glass")))
	doc.AddRegion(r)
	proj := BuildProjection(doc.Bounds(), Camera{Yaw: 0.4, Pitch: 0.8, Zoom: 1}, 400, 300, 1)
	dx, dy := proj.ProjectDIP(0.5, 1.0, 0.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok || hit.World.Y != 1 || hit.State.Name != "minecraft:glass" || hit.Face == (model.Vec3{}) {
		t.Fatalf("glass pick = %+v ok=%v", hit, ok)
	}
	hit, ok = PickAtDIP(doc, proj, dx, dy, LayerFilter{Enabled: true, YMin: 0, YMax: 0})
	if !ok || hit.World.Y != 0 || hit.State.Name != "minecraft:stone" {
		t.Fatalf("filtered pick = %+v ok=%v", hit, ok)
	}
	if _, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{Enabled: true, YMin: 5, YMax: 5}); ok {
		t.Fatal("filter outside model hit")
	}
}

func TestPickThroughNegativeCoordinates(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("neg", model.Vec3{X: -5, Y: -2, Z: -3}, model.Vec3{X: 2, Y: 2, Z: 2})
	for i := range r.Blocks {
		r.Blocks[i] = r.Intern(state("minecraft:stone"))
	}
	doc.AddRegion(r)
	proj := BuildProjection(doc.Bounds(), DefaultCamera(), 400, 300, 1)
	dx, dy := proj.ProjectDIP(-4.5, -1.5, -2.5)
	hit, ok := PickAtDIP(doc, proj, dx, dy, LayerFilter{})
	if !ok || hit.World.X < -5 || hit.World.X > -4 || hit.World.Y < -2 || hit.World.Y > -1 || hit.World.Z < -3 || hit.World.Z > -2 || hit.Local.X < 0 || hit.Local.X > 1 {
		t.Fatalf("hit = %+v ok=%v", hit, ok)
	}
}

func TestImageStrideCopy(t *testing.T) {
	img := Render(BuildScene(solidDoc(model.Vec3{X: 1, Y: 1, Z: 1}, state("minecraft:stone")), LayerFilter{}), DefaultCamera(), 64, 64, 1, DefaultRenderOptions()).Image
	var _ image.Image = img
	if img.Stride != 64*4 {
		t.Fatalf("stride = %d", img.Stride)
	}
}

func TestLeverWallFacingPositionAndHandle(t *testing.T) {
	bounds := func(st model.BlockState) (baseMinZ, baseMaxZ, handleMinY, handleMaxY float64) {
		m := buildBlockModel(st)
		baseMinZ, baseMaxZ = 10, -10
		handleMinY, handleMaxY = 10, -10
		for _, q := range m.quads {
			tex := m.tex.extra(int(q.Tex))
			if tex == nil {
				continue
			}
			for _, p := range q.Pts {
				switch tex.Name {
				case "cobblestone":
					baseMinZ, baseMaxZ = math.Min(baseMinZ, p[2]), math.Max(baseMaxZ, p[2])
				case "lever":
					handleMinY, handleMaxY = math.Min(handleMinY, p[1]), math.Max(handleMaxY, p[1])
				}
			}
		}
		return
	}
	north := state("minecraft:lever", "face", "wall", "facing", "north", "powered", "false")
	bminZ, bmaxZ, hminY, hmaxY := bounds(north)
	if bminZ < 0.8 || bmaxZ > 1.01 {
		t.Fatalf("wall north lever base z = [%v, %v], want south wall [0.8125, 1]", bminZ, bmaxZ)
	}
	if hminY < 0.4 || hmaxY < 0.9 {
		t.Fatalf("unpowered wall lever handle y = [%v, %v], want up", hminY, hmaxY)
	}
	northOn := state("minecraft:lever", "face", "wall", "facing", "north", "powered", "true")
	_, _, hminY, hmaxY = bounds(northOn)
	if hminY > 0.1 || hmaxY > 0.6 {
		t.Fatalf("powered wall lever handle y = [%v, %v], want down", hminY, hmaxY)
	}
	south := state("minecraft:lever", "face", "wall", "facing", "south", "powered", "false")
	bminZ, bmaxZ, _, _ = bounds(south)
	if bminZ < -0.01 || bmaxZ > 0.2 {
		t.Fatalf("wall south lever base z = [%v, %v], want north wall [0, 0.1875]", bminZ, bmaxZ)
	}
}

func TestChestDoubleSeamLatchAndPalettes(t *testing.T) {
	left := state("minecraft:chest", "facing", "north", "type", "left")
	lm := buildBlockModel(left)
	if len(lm.boxes) != 1 || lm.boxes[0].X0 != 1.0/16 || lm.boxes[0].X1 != 1 {
		t.Fatalf("left chest box = %+v", lm.boxes)
	}
	if lm.tex.Parts[0][0] != nil || lm.tex.Parts[0][1] == nil {
		t.Fatalf("left chest seam faces = %v %v", lm.tex.Parts[0][0], lm.tex.Parts[0][1])
	}
	right := state("minecraft:chest", "facing", "north", "type", "right")
	rm := buildBlockModel(right)
	if len(rm.boxes) != 1 || rm.boxes[0].X0 != 0 || rm.boxes[0].X1 != 15.0/16 {
		t.Fatalf("right chest box = %+v", rm.boxes)
	}
	if rm.tex.Parts[0][1] != nil || rm.tex.Parts[0][0] == nil {
		t.Fatalf("right chest seam faces = %v %v", rm.tex.Parts[0][1], rm.tex.Parts[0][0])
	}
	metalLight := RGBA{212, 212, 204, 255}
	border := RGBA{72, 48, 22, 255}
	lf := lm.tex.Parts[0][frontFace(left)]
	if lf.Pix[4*16+0] != metalLight || lf.Pix[4*16+5] == metalLight {
		t.Fatalf("left latch pixel = %+v wood = %+v", lf.Pix[4*16+0], lf.Pix[4*16+5])
	}
	rf := rm.tex.Parts[0][frontFace(right)]
	if rf.Pix[4*16+15] != metalLight {
		t.Fatalf("right latch pixel = %+v", rf.Pix[4*16+15])
	}
	single := state("minecraft:chest", "facing", "north", "type", "single")
	sm := buildBlockModel(single)
	sf := sm.tex.Parts[0][frontFace(single)]
	if sf.Pix[4*16+7] != metalLight || sf.Pix[4*16+0] != border {
		t.Fatalf("single latch = %+v border = %+v", sf.Pix[4*16+7], sf.Pix[4*16+0])
	}
	ender := state("minecraft:ender_chest", "facing", "north", "type", "single")
	em := buildBlockModel(ender)
	ef := em.tex.Parts[0][frontFace(ender)]
	if ef.Pix[4*16+7] == metalLight || ef.Pix[4*16+7].G < 180 {
		t.Fatalf("ender latch = %+v", ef.Pix[4*16+7])
	}
}
