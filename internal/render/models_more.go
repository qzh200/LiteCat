package render

import (
	"math"
	"strings"

	"litecat/internal/model"
)

// --- shared helpers ---------------------------------------------------------

func uniformFaceSet(t *Texture) [6]*Texture {
	return [6]*Texture{t, t, t, t, t, t}
}

// tilePatch repeats a source sub-rectangle across a 16x16 tile so small
// opaque texture patches keep their pixel scale instead of blurring.
func tilePatch(src *Texture, x0, y0, x1, y1 int) *Texture {
	if src == nil {
		return nil
	}
	x0 = clampInt(x0, 0, 16)
	x1 = clampInt(x1, 0, 16)
	y0 = clampInt(y0, 0, 16)
	y1 = clampInt(y1, 0, 16)
	if x1 <= x0 || y1 <= y0 {
		return src
	}
	w, h := x1-x0, y1-y0
	var pix [256]RGBA
	for y := range 16 {
		sy := y0 + y%h
		for x := range 16 {
			sx := x0 + x%w
			pix[y*16+x] = src.Pix[sy*16+sx]
		}
	}
	return finishTexture(pix)
}

// croppedOfficial loads an embedded texture and crops its opaque bounding box
// into a square 16x16 tile.
func croppedOfficial(name string) *Texture {
	if name == "" {
		return nil
	}
	return cachedTexture("crop|"+name, func() *Texture {
		raw := officialBaseTex(name)
		if raw == nil {
			return nil
		}
		minX, minY, maxX, maxY, ok := spriteBounds(raw, 0, 16)
		if !ok {
			return raw
		}
		return cropResample(raw, minX, minY, maxX, maxY)
	})
}

func crossTextureModel(tex *Texture, key string) blockModel {
	faces := uniformFaceSet(tex)
	return blockModel{
		cross:    true,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}

func quadsOnlyModel(quads []ModelQuad, extra []*Texture, key string) blockModel {
	return blockModel{
		quads:    quads,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: extra},
	}
}

// --- coral wall fans --------------------------------------------------------

func coralWallFanModel(st model.BlockState, base string) (blockModel, bool) {
	fanName := strings.TrimSuffix(base, "_wall_fan") + "_fan"
	raw := officialBaseTex(fanName)
	if raw == nil {
		return blockModel{}, false
	}
	facing := st.Props["facing"]
	const eps = 1.0 / 16.0
	var pts [4][3]float64
	switch facing {
	case "south":
		pts = [4][3]float64{{0, 0, eps}, {1, 0, eps}, {1, 1, eps}, {0, 1, eps}}
	case "east":
		pts = [4][3]float64{{eps, 0, 1}, {eps, 0, 0}, {eps, 1, 0}, {eps, 1, 1}}
	case "west":
		x := 1 - eps
		pts = [4][3]float64{{x, 0, 0}, {x, 0, 1}, {x, 1, 1}, {x, 1, 0}}
	default: // north
		z := 1 - eps
		pts = [4][3]float64{{1, 0, z}, {0, 0, z}, {0, 1, z}, {1, 1, z}}
	}
	return quadsOnlyModel(
		[]ModelQuad{{Pts: pts, Tex: 0, Shade: 0.94, TwoSided: true}},
		[]*Texture{raw},
		"coral_wall_fan:"+base+":"+facing,
	), true
}

// --- chains -----------------------------------------------------------------

func chainModel(st model.BlockState, base string) (blockModel, bool) {
	texName := base
	if base == "chain" {
		texName = "iron_chain"
	}
	raw := officialBaseTex(texName)
	if raw == nil {
		return blockModel{}, false
	}
	faces, ok := spriteFaceSet(raw, 0, 16)
	if !ok {
		return blockModel{}, false
	}
	axis := st.Props["axis"]
	box := Box{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0}
	switch axis {
	case "x":
		box = Box{0, 7.0 / 16.0, 7.0 / 16.0, 1, 9.0 / 16.0, 9.0 / 16.0}
	case "z":
		box = Box{7.0 / 16.0, 7.0 / 16.0, 0, 9.0 / 16.0, 9.0 / 16.0, 1}
	}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "chain:" + base + ":" + axis,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

// --- flower pots ------------------------------------------------------------

func potFaces() ([6]*Texture, bool) {
	pot := croppedOfficial("flower_pot")
	if pot == nil {
		return [6]*Texture{}, false
	}
	return uniformFaceSet(pot), true
}

func flowerPotModel(st model.BlockState, base string) (blockModel, bool) {
	faces, ok := potFaces()
	if !ok {
		return blockModel{}, false
	}
	box := Box{5.0 / 16.0, 0, 5.0 / 16.0, 11.0 / 16.0, 6.0 / 16.0, 11.0 / 16.0}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "flower_pot",
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func tintedOfficial(name string, tint tintKind) *Texture {
	return cachedTexture("tinted|"+name+"|"+itoa(int(tint)), func() *Texture {
		return loadOfficialTexture(name, tint, 0, false)
	})
}

func pottedPlantTexture(base string) *Texture {
	stem := strings.TrimPrefix(base, "potted_")
	switch stem {
	case "azalea_bush":
		return officialBaseTex("potted_azalea_bush_plant")
	case "flowering_azalea_bush":
		return officialBaseTex("potted_flowering_azalea_bush_plant")
	case "bamboo":
		return croppedOfficial("bamboo_stage0")
	case "cactus":
		return croppedOfficial("cactus_side")
	case "mangrove_propagule":
		return croppedOfficial("mangrove_propagule")
	case "fern", "grass", "short_grass":
		if t := tintedOfficial(stem, tintGrass); t != nil {
			return t
		}
	}
	if t := officialBaseTex(stem); t != nil {
		return t
	}
	return nil
}

func pottedModel(st model.BlockState, base string) (blockModel, bool) {
	faces, ok := potFaces()
	if !ok {
		return blockModel{}, false
	}
	pot := Box{5.0 / 16.0, 0, 5.0 / 16.0, 11.0 / 16.0, 6.0 / 16.0, 11.0 / 16.0}
	model := blockModel{
		boxes:    []Box{pot},
		shapeKey: "potted:" + base,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
	plant := pottedPlantTexture(base)
	if plant == nil {
		return model, true
	}
	x0, x1 := 0.12, 0.88
	y0, y1 := 0.16, 1.0
	z0, z1 := 0.12, 0.88
	quads := []ModelQuad{
		{Pts: [4][3]float64{{x0, y0, z0}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z0}}, Tex: 0, Shade: 0.96, TwoSided: true},
		{Pts: [4][3]float64{{x1, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x1, y1, z0}}, Tex: 0, Shade: 0.96, TwoSided: true},
	}
	model.quads = quads
	model.tex.Extra = []*Texture{plant}
	return model, true
}

// --- bamboo / azalea / mangrove / ground cover -------------------------------

func bambooModel(st model.BlockState, base string) (blockModel, bool) {
	raw := officialBaseTex("bamboo_stalk")
	if raw == nil {
		return blockModel{}, false
	}
	strip := cropResample(raw, 0, 0, 2, 16)
	faces := uniformFaceSet(strip)
	box := Box{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "bamboo",
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func floweringAzaleaTexture() *Texture {
	return cachedTexture("azalea|flowering", func() *Texture {
		mask := officialBaseTex("azalea_plant")
		colorTex := officialBaseTex("flowering_azalea_leaves")
		if mask == nil || colorTex == nil {
			return nil
		}
		var pix [256]RGBA
		for i, c := range mask.Pix {
			if c.A == 0 {
				continue
			}
			fc := colorTex.Pix[i]
			fc.A = c.A
			pix[i] = fc
		}
		return finishTexture(pix)
	})
}

func azaleaModel(st model.BlockState, base string) (blockModel, bool) {
	var tex *Texture
	if base == "flowering_azalea" {
		tex = floweringAzaleaTexture()
	} else {
		tex = officialBaseTex("azalea_plant")
	}
	if tex == nil {
		return blockModel{}, false
	}
	return crossTextureModel(tex, "cross:"+base), true
}

func mangrovePropaguleModel(st model.BlockState, base string) (blockModel, bool) {
	name := "mangrove_propagule"
	hanging := st.Props["hanging"] == "true"
	if hanging {
		name = "mangrove_propagule_hanging"
	}
	tex := officialBaseTex(name)
	if tex == nil {
		return blockModel{}, false
	}
	return crossTextureModel(tex, "cross:"+base+":"+itoa(btoi(hanging))), true
}

func groundCoverModel(st model.BlockState, base string) (blockModel, bool) {
	raw := officialBaseTex(base)
	if raw == nil {
		return blockModel{}, false
	}
	return quadsOnlyModel(
		[]ModelQuad{{Pts: flatTopQuad(1.0 / 16.0), Tex: 0, Shade: 1.0}},
		[]*Texture{raw},
		"groundcover:"+base,
	), true
}

var _ = math.Pi

// --- end rods / lightning rods ----------------------------------------------

func rodBox(facing string, thickness float64) Box {
	c := (1 - thickness) / 2
	switch facing {
	case "down":
		return Box{c, 0, c, c + thickness, 1, c + thickness}
	case "north", "south":
		return Box{c, c, 0, c + thickness, c + thickness, 1}
	case "east", "west":
		return Box{0, c, c, 1, c + thickness, c + thickness}
	default: // up
		return Box{c, 0, c, c + thickness, 1, c + thickness}
	}
}

func rodModel(st model.BlockState, base string) (blockModel, bool) {
	raw := officialBaseTex(base)
	if raw == nil {
		return blockModel{}, false
	}
	facing := st.Props["facing"]
	if facing == "" {
		facing = "up"
	}
	// Use an opaque crop of the sprite so the thin rod faces stay solid
	// instead of showing cut-out hollows from the sprite silhouette.
	var skin *Texture
	baseW, shaftW, baseLen := 6.0/16.0, 2.0/16.0, 4.0/16.0
	switch base {
	case "end_rod":
		skin = cropResample(raw, 0, 1, 6, 7)
		baseW = 4.0 / 16.0
		shaftW = 2.0 / 16.0
		baseLen = 4.0 / 16.0
	default:
		skin = cropResample(raw, 0, 4, 2, 14)
		baseW = 4.0 / 16.0
		shaftW = 2.0 / 16.0
		baseLen = 4.0 / 16.0
	}
	if skin == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(skin)
	// Attachment is at the opposite end of facing; the wider mount sits there.
	var baseBoxes []Box
	switch facing {
	case "down":
		baseBoxes = []Box{
			{c12(baseW), 1 - baseLen, c12(baseW), c12(baseW) + baseW, 1, c12(baseW) + baseW},
			{c12(shaftW), 0, c12(shaftW), c12(shaftW) + shaftW, 1 - baseLen, c12(shaftW) + shaftW},
		}
	case "north":
		baseBoxes = []Box{
			{c12(baseW), c12(baseW), 1 - baseLen, c12(baseW) + baseW, c12(baseW) + baseW, 1},
			{c12(shaftW), c12(shaftW), 0, c12(shaftW) + shaftW, c12(shaftW) + shaftW, 1 - baseLen},
		}
	case "south":
		baseBoxes = []Box{
			{c12(baseW), c12(baseW), 0, c12(baseW) + baseW, c12(baseW) + baseW, baseLen},
			{c12(shaftW), c12(shaftW), baseLen, c12(shaftW) + shaftW, c12(shaftW) + shaftW, 1},
		}
	case "east":
		baseBoxes = []Box{
			{0, c12(baseW), c12(baseW), baseLen, c12(baseW) + baseW, c12(baseW) + baseW},
			{baseLen, c12(shaftW), c12(shaftW), 1, c12(shaftW) + shaftW, c12(shaftW) + shaftW},
		}
	case "west":
		baseBoxes = []Box{
			{1 - baseLen, c12(baseW), c12(baseW), 1, c12(baseW) + baseW, c12(baseW) + baseW},
			{0, c12(shaftW), c12(shaftW), 1 - baseLen, c12(shaftW) + shaftW, c12(shaftW) + shaftW},
		}
	default: // up
		baseBoxes = []Box{
			{c12(baseW), 0, c12(baseW), c12(baseW) + baseW, baseLen, c12(baseW) + baseW},
			{c12(shaftW), baseLen, c12(shaftW), c12(shaftW) + shaftW, 1, c12(shaftW) + shaftW},
		}
	}
	return blockModel{
		boxes:    baseBoxes,
		shapeKey: "rod:" + base + ":" + facing,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func c12(w float64) float64 { return (1 - w) / 2 }

// --- pointed dripstone ------------------------------------------------------

func pointedDripstoneModel(st model.BlockState, base string) (blockModel, bool) {
	dir := st.Props["vertical_direction"]
	if dir != "down" {
		dir = "up"
	}
	thickness := st.Props["thickness"]
	if thickness == "" {
		thickness = "tip"
	}
	raw := officialBaseTex("pointed_dripstone_" + dir + "_" + thickness)
	if raw == nil {
		return blockModel{}, false
	}
	// Solid stacked boxes textured with an opaque crop read as a real spike
	// (mapping the cut-out silhouette on a box looks hollow).
	var skin *Texture
	if dir == "down" {
		skin = tilePatch(raw, 6, 0, 10, 4)
	} else {
		skin = tilePatch(raw, 6, 12, 10, 16)
	}
	if skin == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(skin)
	type seg struct{ y0, y1, w float64 }
	var segs []seg
	switch thickness {
	case "base":
		segs = []seg{{0, 0.4, 16}, {0.4, 0.7, 14}, {0.7, 1, 12}}
	case "frustum":
		segs = []seg{{0, 0.35, 12}, {0.35, 0.7, 10}, {0.7, 1, 8}}
	case "middle":
		segs = []seg{{0, 0.5, 12}, {0.5, 1, 11}}
	case "tip_merge":
		segs = []seg{{0, 0.5, 8}, {0.5, 1, 7}}
	default: // tip
		segs = []seg{{0, 4.0 / 16.0, 8}, {4.0 / 16.0, 8.0 / 16.0, 6}, {8.0 / 16.0, 11.0 / 16.0, 3}}
	}
	if dir == "down" {
		for i := range segs {
			segs[i].y0, segs[i].y1 = 1-segs[i].y1, 1-segs[i].y0
		}
	}
	boxes := make([]Box, 0, len(segs))
	for _, s := range segs {
		w := s.w / 16.0
		c := (1 - w) / 2
		boxes = append(boxes, Box{c, s.y0, c, c + w, s.y1, c + w})
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: "dripstone:" + dir + ":" + thickness,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

// --- amethyst buds / clusters -----------------------------------------------

func amethystModel(st model.BlockState, base string) (blockModel, bool) {
	raw := officialBaseTex(base)
	if raw == nil {
		return blockModel{}, false
	}
	facing := st.Props["facing"]
	if facing == "" {
		facing = "up"
	}
	var a, w1, w2 vec3
	switch facing {
	case "down":
		a = vec3{0, -1, 0}
		w1 = vec3{math.Sqrt2 / 2, 0, math.Sqrt2 / 2}
		w2 = vec3{math.Sqrt2 / 2, 0, -math.Sqrt2 / 2}
	case "north":
		a = vec3{0, 0, -1}
		w1 = vec3{math.Sqrt2 / 2, math.Sqrt2 / 2, 0}
		w2 = vec3{math.Sqrt2 / 2, -math.Sqrt2 / 2, 0}
	case "south":
		a = vec3{0, 0, 1}
		w1 = vec3{math.Sqrt2 / 2, math.Sqrt2 / 2, 0}
		w2 = vec3{math.Sqrt2 / 2, -math.Sqrt2 / 2, 0}
	case "east":
		a = vec3{1, 0, 0}
		w1 = vec3{0, math.Sqrt2 / 2, math.Sqrt2 / 2}
		w2 = vec3{0, math.Sqrt2 / 2, -math.Sqrt2 / 2}
	case "west":
		a = vec3{-1, 0, 0}
		w1 = vec3{0, math.Sqrt2 / 2, math.Sqrt2 / 2}
		w2 = vec3{0, math.Sqrt2 / 2, -math.Sqrt2 / 2}
	default: // up
		a = vec3{0, 1, 0}
		w1 = vec3{math.Sqrt2 / 2, 0, math.Sqrt2 / 2}
		w2 = vec3{math.Sqrt2 / 2, 0, -math.Sqrt2 / 2}
	}
	center := vec3{0.5, 0.5, 0.5}
	baseCenter := center.sub(a.scale(0.45))
	tipCenter := center.add(a.scale(0.45))
	quads := make([]ModelQuad, 0, 2)
	shade := 0.96
	if facing != "up" && facing != "down" {
		shade = 0.9
	}
	for _, w := range []vec3{w1, w2} {
		ws := w.scale(0.5)
		q := ModelQuad{Tex: 0, Shade: shade, TwoSided: true}
		q.Pts[0] = baseCenter.sub(ws).array()
		q.Pts[1] = baseCenter.add(ws).array()
		q.Pts[2] = tipCenter.add(ws).array()
		q.Pts[3] = tipCenter.sub(ws).array()
		quads = append(quads, q)
	}
	return quadsOnlyModel(quads, []*Texture{raw}, "amethyst:"+base+":"+facing), true
}

func (v vec3) array() [3]float64 { return [3]float64{v[0], v[1], v[2]} }

// --- sea pickle / turtle egg / sniffer egg ----------------------------------

func seaPickleModel(st model.BlockState, base string) (blockModel, bool) {
	raw := officialBaseTex("sea_pickle")
	if raw == nil {
		return blockModel{}, false
	}
	skin := cropResample(raw, 0, 8, 5, 13)
	faces := uniformFaceSet(skin)
	n := int(propFloat(st, "pickles", 1))
	n = clampInt(n, 1, 4)
	offsets := map[int][][2]float64{
		1: {{5.5, 5.5}},
		2: {{3.5, 5.5}, {9, 4}},
		3: {{3.5, 6}, {8.5, 4}, {8, 9.5}},
		4: {{3.5, 4}, {8.5, 4}, {5.5, 9}, {10, 9}},
	}[n]
	boxes := make([]Box, 0, n)
	for _, o := range offsets {
		x0, z0 := o[0]/16, o[1]/16
		boxes = append(boxes, Box{x0, 0, z0, x0 + 4.0/16, 5.0 / 16, z0 + 4.0/16})
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: "sea_pickle:" + itoa(n),
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func turtleEggModel(st model.BlockState, base string) (blockModel, bool) {
	hatch := int(propFloat(st, "hatch", 0))
	stage := "turtle_egg"
	switch hatch {
	case 1:
		stage = "turtle_egg_slightly_cracked"
	case 2:
		stage = "turtle_egg_very_cracked"
	}
	raw := officialBaseTex(stage)
	if raw == nil {
		return blockModel{}, false
	}
	skin := cropResample(raw, 0, 0, 4, 4)
	faces := uniformFaceSet(skin)
	n := int(propFloat(st, "eggs", 1))
	n = clampInt(n, 1, 4)
	offsets := map[int][][2]float64{
		1: {{6, 6}},
		2: {{4, 6}, {8, 5}},
		3: {{4, 6}, {8, 4}, {7, 9}},
		4: {{4, 5}, {9, 5}, {4, 10}, {9, 10}},
	}[n]
	boxes := make([]Box, 0, n)
	for _, o := range offsets {
		x0, z0 := o[0]/16, o[1]/16
		boxes = append(boxes, Box{x0, 0, z0, x0 + 4.0/16, 4.0 / 16, z0 + 4.0/16})
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: "turtle_egg:" + itoa(n) + ":" + itoa(hatch),
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func snifferEggModel(st model.BlockState, base string) (blockModel, bool) {
	hatch := clampInt(int(propFloat(st, "hatch", 0)), 0, 2)
	stage := "not_cracked"
	switch hatch {
	case 1:
		stage = "slightly_cracked"
	case 2:
		stage = "very_cracked"
	}
	faceNames := [6]string{"east", "west", "top", "bottom", "south", "north"}
	var faces [6]*Texture
	for i, fn := range faceNames {
		raw := officialBaseTex("sniffer_egg_" + stage + "_" + fn)
		if raw == nil {
			return blockModel{}, false
		}
		minX, minY, maxX, maxY, ok := spriteBounds(raw, 0, 16)
		if !ok {
			faces[i] = raw
			continue
		}
		faces[i] = cropResample(raw, minX, minY, maxX, maxY)
	}
	box := Box{1.0 / 16.0, 0, 2.0 / 16.0, 15.0 / 16.0, 1, 14.0 / 16.0}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "sniffer_egg:" + itoa(hatch),
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

// --- brewing stand / campfire / composter -----------------------------------

func brewingStandModel(st model.BlockState, base string) (blockModel, bool) {
	baseRaw := officialBaseTex("brewing_stand_base")
	rodRaw := croppedOfficial("brewing_stand")
	if baseRaw == nil || rodRaw == nil {
		return blockModel{}, false
	}
	baseFaces := uniformFaceSet(baseRaw)
	baseBox := Box{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 2.0 / 16.0, 15.0 / 16.0}
	x0, x1 := 0.1, 0.9
	y0, y1 := 2.0/16.0, 1.0
	z0, z1 := 0.1, 0.9
	quads := []ModelQuad{
		{Pts: [4][3]float64{{x0, y0, z0}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z0}}, Tex: 0, Shade: 0.96, TwoSided: true},
		{Pts: [4][3]float64{{x1, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x1, y1, z0}}, Tex: 0, Shade: 0.96, TwoSided: true},
	}
	return blockModel{
		boxes:    []Box{baseBox},
		quads:    quads,
		shapeKey: "brewing_stand",
		tex:      BlockTextures{Parts: [][6]*Texture{baseFaces}, Extra: []*Texture{rodRaw}},
	}, true
}

func campfireModel(st model.BlockState, base string) (blockModel, bool) {
	lit := st.Props["lit"] != "false"
	logName := "campfire_log"
	fireName := "campfire_fire"
	if base == "soul_campfire" {
		fireName = "soul_campfire_fire"
		if lit {
			logName = "soul_campfire_log_lit"
		}
	} else if lit {
		logName = "campfire_log_lit"
	}
	logRaw := officialBaseTex(logName)
	if logRaw == nil {
		return blockModel{}, false
	}
	logFaces := uniformFaceSet(logRaw)
	boxes := []Box{
		{0, 0, 2.0 / 16.0, 1, 4.0 / 16.0, 6.0 / 16.0},
		{0, 0, 10.0 / 16.0, 1, 4.0 / 16.0, 14.0 / 16.0},
		{2.0 / 16.0, 3.0 / 16.0, 0, 6.0 / 16.0, 7.0 / 16.0, 1},
		{10.0 / 16.0, 3.0 / 16.0, 0, 14.0 / 16.0, 7.0 / 16.0, 1},
	}
	model := blockModel{
		boxes:    boxes,
		shapeKey: "campfire:" + base + ":" + strconvBool(lit),
		tex:      BlockTextures{Parts: [][6]*Texture{logFaces}},
	}
	if lit {
		if fireRaw := officialBaseTex(fireName); fireRaw != nil {
			fx0, fx1 := 0.12, 0.88
			fz0, fz1 := 0.12, 0.88
			fy0, fy1 := 3.0/16.0, 1.0
			model.quads = []ModelQuad{
				{Pts: [4][3]float64{{fx0, fy0, fz0}, {fx1, fy0, fz1}, {fx1, fy1, fz1}, {fx0, fy1, fz0}}, Tex: 0, Shade: 1.0, TwoSided: true},
				{Pts: [4][3]float64{{fx1, fy0, fz0}, {fx0, fy0, fz1}, {fx0, fy1, fz1}, {fx1, fy1, fz0}}, Tex: 0, Shade: 1.0, TwoSided: true},
			}
			model.tex.Extra = []*Texture{fireRaw}
		}
	}
	return model, true
}

func strconvBool(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func composterModel(st model.BlockState, base string) (blockModel, bool) {
	side := officialBaseTex("composter_side")
	top := officialBaseTex("composter_top")
	bottom := officialBaseTex("composter_bottom")
	if side == nil || top == nil || bottom == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	faces[3] = bottom
	level := clampInt(int(propFloat(st, "level", 0)), 0, 8)
	var innerTex *Texture
	var innerY float64
	switch {
	case level == 0:
		innerTex = bottom
		innerY = 2.0 / 16.0
	case level >= 8:
		innerTex = officialBaseTex("composter_ready")
		innerY = 12.0 / 16.0
	default:
		innerTex = officialBaseTex("composter_compost")
		innerY = (2.0 + float64(level)*1.25) / 16.0
	}
	if innerTex == nil {
		return blockModel{}, false
	}
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, 1, 1}},
		quads:    []ModelQuad{{Pts: flatTopQuad(innerY), Tex: 0, Shade: 0.72}},
		shapeKey: "composter:" + itoa(level),
		tex:      BlockTextures{Parts: [][6]*Texture{faces}, Extra: []*Texture{innerTex}},
	}, true
}

// --- lectern / stonecutter / grindstone / bell / conduit --------------------

func lecternModel(st model.BlockState, base string) (blockModel, bool) {
	baseTex := officialBaseTex("lectern_base")
	sidesTex := officialBaseTex("lectern_sides")
	frontTex := officialBaseTex("lectern_front")
	topTex := officialBaseTex("lectern_top")
	if baseTex == nil || sidesTex == nil || frontTex == nil || topTex == nil {
		return blockModel{}, false
	}
	front := frontFace(st)
	baseFaces := uniformFaceSet(baseTex)
	postFaces := uniformFaceSet(sidesTex)
	postFaces[front] = frontTex
	topFaces := uniformFaceSet(sidesTex)
	topFaces[2] = topTex
	topFaces[3] = baseTex
	topFaces[front] = frontTex
	boxes := []Box{
		{0, 0, 0, 1, 2.0 / 16.0, 1},
		{4.0 / 16.0, 2.0 / 16.0, 4.0 / 16.0, 12.0 / 16.0, 11.0 / 16.0, 12.0 / 16.0},
		{0, 11.0 / 16.0, 1.0 / 16.0, 1, 15.0 / 16.0, 15.0 / 16.0},
	}
	return blockModel{
		boxes:    boxes,
		boxParts: []uint8{0, 1, 2},
		shapeKey: "lectern:" + st.Props["facing"],
		tex:      BlockTextures{Parts: [][6]*Texture{baseFaces, postFaces, topFaces}},
	}, true
}

func stonecutterModel(st model.BlockState, base string) (blockModel, bool) {
	top := officialBaseTex("stonecutter_top")
	bottom := officialBaseTex("stonecutter_bottom")
	side := croppedOfficial("stonecutter_side")
	if top == nil || bottom == nil || side == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	faces[3] = bottom
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, 9.0 / 16.0, 1}},
		shapeKey: "stonecutter",
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func enchantingTableModel(st model.BlockState, base string) (blockModel, bool) {
	top := officialBaseTex("enchanting_table_top")
	bottom := officialBaseTex("enchanting_table_bottom")
	side := croppedOfficial("enchanting_table_side")
	if top == nil || bottom == nil || side == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	faces[3] = bottom
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, 12.0 / 16.0, 1}},
		shapeKey: "enchanting_table",
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func grindstoneModel(st model.BlockState, base string) (blockModel, bool) {
	round := croppedOfficial("grindstone_round")
	side := croppedOfficial("grindstone_side")
	pivot := croppedOfficial("grindstone_pivot")
	if round == nil || side == nil || pivot == nil {
		return blockModel{}, false
	}
	wheelFaces := uniformFaceSet(side)
	wheelFaces[4] = round
	wheelFaces[5] = round
	legFaces := uniformFaceSet(pivot)
	wheel := Box{3.0 / 16.0, 4.0 / 16.0, 6.0 / 16.0, 13.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0}
	legL := Box{3.0 / 16.0, 0, 5.0 / 16.0, 5.0 / 16.0, 5.0 / 16.0, 11.0 / 16.0}
	legR := Box{11.0 / 16.0, 0, 5.0 / 16.0, 13.0 / 16.0, 5.0 / 16.0, 11.0 / 16.0}
	key := "grindstone:" + st.Props["face"] + ":" + st.Props["facing"]
	return blockModel{
		boxes:    []Box{wheel, legL, legR},
		boxParts: []uint8{0, 1, 1},
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{wheelFaces, legFaces}},
	}, true
}

func bellModel(st model.BlockState, base string) (blockModel, bool) {
	top := croppedOfficial("bell_top")
	side := croppedOfficial("bell_side")
	bottom := croppedOfficial("bell_bottom")
	if top == nil || side == nil || bottom == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	faces[3] = bottom
	attachment := st.Props["attachment"]
	if attachment == "" {
		attachment = "floor"
	}
	body := Box{5.0 / 16.0, 4.0 / 16.0, 5.0 / 16.0, 11.0 / 16.0, 12.0 / 16.0, 11.0 / 16.0}
	planks := officialBaseTex("oak_planks")
	if planks == nil {
		return blockModel{}, false
	}
	mountFaces := uniformFaceSet(planks)
	model := blockModel{
		boxes:    []Box{body},
		boxParts: []uint8{0},
		shapeKey: "bell:" + attachment + ":" + st.Props["facing"],
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
	switch attachment {
	case "ceiling":
		model.boxes = append(model.boxes, Box{7.0 / 16.0, 12.0 / 16.0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0})
	case "wall", "double_wall":
		model.boxes = append(model.boxes, Box{5.0 / 16.0, 11.0 / 16.0, 14.0 / 16.0, 11.0 / 16.0, 13.0 / 16.0, 1})
	default: // floor
		model.boxes = append(model.boxes, Box{3.0 / 16.0, 0, 3.0 / 16.0, 13.0 / 16.0, 2.0 / 16.0, 13.0 / 16.0})
	}
	model.boxParts = append(model.boxParts, 1)
	model.tex.Parts = append(model.tex.Parts, mountFaces)
	return model, true
}

func conduitModel(st model.BlockState, base string) (blockModel, bool) {
	tex := croppedOfficial("conduit")
	if tex == nil {
		return blockModel{}, false
	}
	box := Box{4.0 / 16.0, 4.0 / 16.0, 4.0 / 16.0, 12.0 / 16.0, 12.0 / 16.0, 12.0 / 16.0}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "conduit",
		tex:      BlockTextures{Parts: [][6]*Texture{uniformFaceSet(tex)}},
	}, true
}

// --- sensors / daylight detector / cocoa / candles --------------------------

func sculkSensorModel(st model.BlockState, base string) (blockModel, bool) {
	topName := "sculk_sensor_top"
	bottomName := "sculk_sensor_bottom"
	sideName := "sculk_sensor_side"
	if base == "calibrated_sculk_sensor" {
		topName = "calibrated_sculk_sensor_top"
	}
	top := officialBaseTex(topName)
	bottom := officialBaseTex(bottomName)
	side := croppedOfficial(sideName)
	if top == nil || bottom == nil || side == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	faces[3] = bottom
	if base == "calibrated_sculk_sensor" {
		if inSide := croppedOfficial("calibrated_sculk_sensor_input_side"); inSide != nil {
			faces[frontFace(st)] = inSide
		}
	}
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, 8.0 / 16.0, 1}},
		shapeKey: "sculk_sensor:" + base + ":" + st.Props["facing"],
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func daylightDetectorModel(st model.BlockState, base string) (blockModel, bool) {
	topName := "daylight_detector_top"
	if st.Props["inverted"] == "true" {
		topName = "daylight_detector_inverted_top"
	}
	top := officialBaseTex(topName)
	side := officialBaseTex("daylight_detector_side")
	if top == nil || side == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(side)
	faces[2] = top
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, 6.0 / 16.0, 1}},
		shapeKey: "daylight_detector:" + topName,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func cocoaModel(st model.BlockState, base string) (blockModel, bool) {
	age := clampInt(int(propFloat(st, "age", 0)), 0, 2)
	src := officialBaseTex("cocoa_stage" + itoa(age))
	if src == nil {
		return blockModel{}, false
	}
	// The cocoa sheet has opaque pod bands and transparent gaps; use an
	// opaque band as skin so the pod box stays solid.
	raw := cropResample(src, 0, 4, 16, 8)
	wpx := 4.0 + 2.0*float64(age)
	hpx := 5.0 + 2.0*float64(age)
	dpx := 4.0 + float64(age)
	w, h, d := wpx/16.0, hpx/16.0, dpx/16.0
	x0 := (1 - w) / 2
	z0 := (1 - w) / 2
	y0 := 9.5/16.0 - h/2
	if y0 < 0 {
		y0 = 0
	}
	y1 := y0 + h
	switch st.Props["facing"] {
	case "north":
		z0 = 1.0 / 16.0
		box := Box{x0, y0, z0, x0 + w, y1, z0 + d}
		return blockModel{boxes: []Box{box}, shapeKey: "cocoa:" + itoa(age) + ":north", tex: BlockTextures{Parts: [][6]*Texture{uniformFaceSet(raw)}}}, true
	case "east":
		x0 = 15.0/16.0 - d
		box := Box{x0, y0, z0, x0 + d, y1, z0 + w}
		return blockModel{boxes: []Box{box}, shapeKey: "cocoa:" + itoa(age) + ":east", tex: BlockTextures{Parts: [][6]*Texture{uniformFaceSet(raw)}}}, true
	case "west":
		x0 = 1.0 / 16.0
		box := Box{x0, y0, z0, x0 + d, y1, z0 + w}
		return blockModel{boxes: []Box{box}, shapeKey: "cocoa:" + itoa(age) + ":west", tex: BlockTextures{Parts: [][6]*Texture{uniformFaceSet(raw)}}}, true
	default: // south
		z0 = 15.0/16.0 - d
		box := Box{x0, y0, z0, x0 + w, y1, z0 + d}
		return blockModel{boxes: []Box{box}, shapeKey: "cocoa:" + itoa(age) + ":south", tex: BlockTextures{Parts: [][6]*Texture{uniformFaceSet(raw)}}}, true
	}
}

func candleModel(st model.BlockState, base string) (blockModel, bool) {
	name := base
	if name == "candle" {
		name = "candle"
	}
	if st.Props["lit"] == "true" {
		if officialBaseTex(name+"_lit") != nil {
			name += "_lit"
		}
	}
	raw := officialBaseTex(name)
	if raw == nil {
		return blockModel{}, false
	}
	faces, ok := spriteFaceSet(raw, 0, 16)
	if !ok {
		return blockModel{}, false
	}
	n := clampInt(int(propFloat(st, "candles", 1)), 1, 4)
	wpx := 2.0 + 2.0*float64(n-1)
	w := wpx / 16.0
	x0, z0 := (1-w)/2, (1-w)/2
	box := Box{x0, 0, z0, x0 + w, 6.0 / 16.0, z0 + w}
	key := "candle:" + base + ":" + itoa(n) + ":" + st.Props["lit"]
	return blockModel{
		boxes:    []Box{box},
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func candleCakeModel(st model.BlockState, base string) (blockModel, bool) {
	cakeFaces := TexturesForState(model.BlockState{Name: "minecraft:cake"})
	candleName := "candle"
	if base != "candle_cake" {
		candleName = strings.TrimSuffix(base, "_candle_cake") + "_candle"
	}
	if st.Props["lit"] == "true" {
		if officialBaseTex(candleName+"_lit") != nil {
			candleName += "_lit"
		}
	}
	raw := officialBaseTex(candleName)
	if raw == nil {
		return blockModel{}, false
	}
	candleFaces, ok := spriteFaceSet(raw, 0, 16)
	if !ok {
		return blockModel{}, false
	}
	cake := Box{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 8.0 / 16.0, 15.0 / 16.0}
	candle := Box{7.0 / 16.0, 8.0 / 16.0, 7.0 / 16.0, 9.0 / 16.0, 14.0 / 16.0, 9.0 / 16.0}
	return blockModel{
		boxes:    []Box{cake, candle},
		boxParts: []uint8{0, 1},
		shapeKey: "candle_cake:" + base + ":" + st.Props["lit"],
		tex:      BlockTextures{Parts: [][6]*Texture{cakeFaces, candleFaces}},
	}, true
}

// --- banners / heads --------------------------------------------------------

func bannerTexture(base string) *Texture {
	stem := strings.TrimSuffix(base, "_banner")
	stem = strings.TrimSuffix(stem, "_wall")
	if stem == "" {
		return nil
	}
	if t := officialBaseTex(stem + "_wool"); t != nil {
		return t
	}
	return nil
}

func bannerModel(st model.BlockState, base string) (blockModel, bool) {
	wool := bannerTexture(base)
	planks := officialBaseTex("oak_planks")
	if wool == nil || planks == nil {
		return blockModel{}, false
	}
	halfW := 0.42
	y0, y1 := 0.06, 0.94
	var u vec3
	var center vec3
	wall := strings.HasSuffix(base, "_wall_banner")
	wallPoint := Box{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0}
	if wall {
		facing := st.Props["facing"]
		switch facing {
		case "south":
			center = vec3{0.5, 0.5, 2.0 / 16.0}
			u = vec3{1, 0, 0}
		case "east":
			center = vec3{1 - 2.0/16.0, 0.5, 0.5}
			u = vec3{0, 0, -1}
		case "west":
			center = vec3{2.0 / 16.0, 0.5, 0.5}
			u = vec3{0, 0, 1}
		default: // north
			center = vec3{0.5, 0.5, 1 - 2.0/16.0}
			u = vec3{-1, 0, 0}
		}
	} else {
		rot := propFloat(st, "rotation", 0)
		theta := rot * (math.Pi / 8.0)
		u = vec3{math.Cos(theta), 0, math.Sin(theta)}
		center = vec3{0.5, 0.5, 0.5}
		n := vec3{-math.Sin(theta), 0, math.Cos(theta)}
		pc := center.sub(n.scale(0.04))
		const pw = 1.0 / 16.0
		wallPoint = Box{pc[0] - pw/2, 0, pc[2] - pw/2, pc[0] + pw/2, 1, pc[2] + pw/2}
	}
	ws := u.scale(halfW)
	q := ModelQuad{Tex: 0, Shade: 0.94, TwoSided: true}
	q.Pts[0] = vec3{center[0] - ws[0], y0, center[2] - ws[2]}.array()
	q.Pts[1] = vec3{center[0] + ws[0], y0, center[2] + ws[2]}.array()
	q.Pts[2] = vec3{center[0] + ws[0], y1, center[2] + ws[2]}.array()
	q.Pts[3] = vec3{center[0] - ws[0], y1, center[2] - ws[2]}.array()
	model := blockModel{
		quads:    []ModelQuad{q},
		shapeKey: "banner:" + base + ":" + strings.TrimSpace(st.Props["rotation"]+st.Props["facing"]),
		tex:      BlockTextures{Parts: [][6]*Texture{uniformFaceSet(planks)}, Extra: []*Texture{wool}},
	}
	if !wall {
		model.boxes = []Box{wallPoint}
	}
	return model, true
}

func headModel(st model.BlockState, base string) (blockModel, bool) {
	faces := TexturesForState(st)
	wall := strings.Contains(base, "_wall_head") || strings.Contains(base, "_wall_skull")
	var box Box
	if wall {
		facing := st.Props["facing"]
		y0, y1 := 4.0/16.0, 12.0/16.0
		switch facing {
		case "south":
			box = Box{4.0 / 16.0, y0, 0, 12.0 / 16.0, y1, 8.0 / 16.0}
		case "east":
			box = Box{0, y0, 4.0 / 16.0, 8.0 / 16.0, y1, 12.0 / 16.0}
		case "west":
			box = Box{8.0 / 16.0, y0, 4.0 / 16.0, 1, y1, 12.0 / 16.0}
		default: // north
			box = Box{4.0 / 16.0, y0, 8.0 / 16.0, 12.0 / 16.0, y1, 1}
		}
	} else {
		box = Box{4.0 / 16.0, 0, 4.0 / 16.0, 12.0 / 16.0, 8.0 / 16.0, 12.0 / 16.0}
	}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "head:" + base + ":" + st.Props["facing"],
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

// --- chorus / dripleaf ------------------------------------------------------

func chorusPlantModel(st model.BlockState, base string) (blockModel, bool) {
	tex := officialBaseTex("chorus_plant")
	if tex == nil {
		return blockModel{}, false
	}
	faces := uniformFaceSet(tex)
	boxes := []Box{{4.0 / 16.0, 4.0 / 16.0, 4.0 / 16.0, 12.0 / 16.0, 12.0 / 16.0, 12.0 / 16.0}}
	var key strings.Builder
	key.WriteString("chorus_plant")
	if propOn(st.Props, "north") {
		boxes = append(boxes, Box{6.0 / 16.0, 6.0 / 16.0, 0, 10.0 / 16.0, 10.0 / 16.0, 4.0 / 16.0})
		key.WriteString("N")
	}
	if propOn(st.Props, "south") {
		boxes = append(boxes, Box{6.0 / 16.0, 6.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0, 10.0 / 16.0, 1})
		key.WriteString("S")
	}
	if propOn(st.Props, "west") {
		boxes = append(boxes, Box{0, 6.0 / 16.0, 6.0 / 16.0, 4.0 / 16.0, 10.0 / 16.0, 10.0 / 16.0})
		key.WriteString("W")
	}
	if propOn(st.Props, "east") {
		boxes = append(boxes, Box{12.0 / 16.0, 6.0 / 16.0, 6.0 / 16.0, 1, 10.0 / 16.0, 10.0 / 16.0})
		key.WriteString("E")
	}
	if propOn(st.Props, "up") {
		boxes = append(boxes, Box{6.0 / 16.0, 12.0 / 16.0, 6.0 / 16.0, 10.0 / 16.0, 1, 10.0 / 16.0})
		key.WriteString("U")
	}
	if propOn(st.Props, "down") {
		boxes = append(boxes, Box{6.0 / 16.0, 0, 6.0 / 16.0, 10.0 / 16.0, 4.0 / 16.0, 10.0 / 16.0})
		key.WriteString("D")
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: key.String(),
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func chorusFlowerModel(st model.BlockState, base string) (blockModel, bool) {
	texName := "chorus_flower"
	if propFloat(st, "age", 0) >= 5 {
		texName = "chorus_flower_dead"
	}
	tex := officialBaseTex(texName)
	if tex == nil {
		return blockModel{}, false
	}
	box := Box{2.0 / 16.0, 2.0 / 16.0, 2.0 / 16.0, 14.0 / 16.0, 14.0 / 16.0, 14.0 / 16.0}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "chorus_flower:" + texName,
		tex:      BlockTextures{Parts: [][6]*Texture{uniformFaceSet(tex)}},
	}, true
}

func dripleafModel(st model.BlockState, base string) (blockModel, bool) {
	stemTex := croppedOfficial("big_dripleaf_stem")
	if stemTex == nil {
		return blockModel{}, false
	}
	stemFaces := uniformFaceSet(stemTex)
	stemBox := Box{6.0 / 16.0, 0, 6.0 / 16.0, 10.0 / 16.0, 1, 10.0 / 16.0}
	switch base {
	case "big_dripleaf_stem":
		return blockModel{
			boxes:    []Box{stemBox},
			shapeKey: "dripleaf_stem:" + st.Props["facing"],
			tex:      BlockTextures{Parts: [][6]*Texture{stemFaces}},
		}, true
	case "small_dripleaf":
		half := st.Props["half"]
		if half == "" {
			half = "lower"
		}
		stemName := "small_dripleaf_stem_bottom"
		if half == "upper" {
			stemName = "small_dripleaf_stem_top"
		}
		stem := croppedOfficial(stemName)
		leaf := croppedOfficial("small_dripleaf_top")
		if stem == nil || leaf == nil {
			return blockModel{}, false
		}
		sFaces := uniformFaceSet(stem)
		lFaces := uniformFaceSet(leaf)
		sBox := Box{5.5 / 16.0, 0, 5.5 / 16.0, 10.5 / 16.0, 1, 10.5 / 16.0}
		if half != "upper" {
			return blockModel{
				boxes:    []Box{sBox},
				shapeKey: "small_dripleaf:lower",
				tex:      BlockTextures{Parts: [][6]*Texture{sFaces}},
			}, true
		}
		stemBox := Box{5.5 / 16.0, 0, 5.5 / 16.0, 10.5 / 16.0, 8.0 / 16.0, 10.5 / 16.0}
		leafBox := Box{1.0 / 16.0, 8.0 / 16.0, 1.0 / 16.0, 15.0 / 16.0, 10.0 / 16.0, 15.0 / 16.0}
		return blockModel{
			boxes:    []Box{stemBox, leafBox},
			boxParts: []uint8{0, 1},
			shapeKey: "small_dripleaf:upper",
			tex:      BlockTextures{Parts: [][6]*Texture{sFaces, lFaces}},
		}, true
	default: // big_dripleaf
		half := st.Props["half"]
		if half == "" {
			half = "lower"
		}
		if half != "upper" {
			return blockModel{
				boxes:    []Box{stemBox},
				shapeKey: "big_dripleaf:lower",
				tex:      BlockTextures{Parts: [][6]*Texture{stemFaces}},
			}, true
		}
		leaf := croppedOfficial("big_dripleaf_top")
		if leaf == nil {
			return blockModel{}, false
		}
		lFaces := uniformFaceSet(stemTex)
		lFaces[2] = leaf
		lFaces[3] = leaf
		sBox := Box{6.0 / 16.0, 0, 6.0 / 16.0, 10.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0}
		leafBox := Box{0, 12.0 / 16.0, 0, 1, 14.0 / 16.0, 1}
		return blockModel{
			boxes:    []Box{sBox, leafBox},
			boxParts: []uint8{0, 1},
			shapeKey: "big_dripleaf:upper",
			tex:      BlockTextures{Parts: [][6]*Texture{stemFaces, lFaces}},
		}, true
	}
}

// --- piston head ------------------------------------------------------------

func pistonHeadModel(st model.BlockState, base string) (blockModel, bool) {
	plateTex := officialBaseTex("piston_top")
	sideTex := officialBaseTex("piston_side")
	if plateTex == nil || sideTex == nil {
		return blockModel{}, false
	}
	facing := st.Props["facing"]
	if facing == "" {
		facing = "north"
	}
	plateFaces := uniformFaceSet(sideTex)
	plateFaces[frontFace(st)] = plateTex
	rodFaces := uniformFaceSet(sideTex)
	var plate, rod Box
	const thick = 4.0 / 16.0
	cRod := (1 - thick) / 2
	switch facing {
	case "up":
		plate = Box{0, 1 - thick, 0, 1, 1, 1}
		rod = Box{cRod, 0, cRod, cRod + thick, 1 - thick, cRod + thick}
	case "down":
		plate = Box{0, 0, 0, 1, thick, 1}
		rod = Box{cRod, thick, cRod, cRod + thick, 1, cRod + thick}
	case "south":
		plate = Box{0, 0, 1 - thick, 1, 1, 1}
		rod = Box{cRod, cRod, 0, cRod + thick, cRod + thick, 1 - thick}
	case "east":
		plate = Box{1 - thick, 0, 0, 1, 1, 1}
		rod = Box{0, cRod, cRod, 1 - thick, cRod + thick, cRod + thick}
	case "west":
		plate = Box{0, 0, 0, thick, 1, 1}
		rod = Box{thick, cRod, cRod, 1, cRod + thick, cRod + thick}
	default: // north
		plate = Box{0, 0, 0, 1, 1, thick}
		rod = Box{cRod, cRod, thick, cRod + thick, cRod + thick, 1}
	}
	return blockModel{
		boxes:    []Box{plate, rod},
		boxParts: []uint8{0, 1},
		shapeKey: "piston_head:" + facing,
		tex:      BlockTextures{Parts: [][6]*Texture{plateFaces, rodFaces}},
	}, true
}

// --- cauldrons --------------------------------------------------------------

func cauldronModel(st model.BlockState, base string) (blockModel, bool) {
	boxes, key := shapeForState(st)
	faces := TexturesForState(st)
	model := blockModel{
		boxes:    boxes,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
	if base == "cauldron" {
		return model, true
	}
	liqName := "water_still"
	if base == "lava_cauldron" {
		liqName = "lava_still"
	} else if base == "powder_snow_cauldron" {
		liqName = "powder_snow"
	}
	var liq *Texture
	switch base {
	case "water_cauldron":
		liq = cachedTexture("cauldron|water", func() *Texture {
			t := tintedOfficial("water_still", tintWater)
			if t == nil {
				return nil
			}
			var pix [256]RGBA
			copy(pix[:], t.Pix[:])
			for i := range pix {
				if pix[i].A > 0 {
					pix[i].A = 185
				}
			}
			return finishTexture(pix)
		})
	case "powder_snow_cauldron":
		liq = officialBaseTex("powder_snow")
	default:
		liq = officialBaseTex(liqName)
	}
	if liq == nil {
		return model, true
	}
	y := 14.0 / 16.0
	if base == "water_cauldron" {
		level := clampInt(int(propFloat(st, "level", 1)), 1, 3)
		y = (8.0 + 2.0*float64(level)) / 16.0
	}
	x0, z0 := 2.0/16.0, 2.0/16.0
	x1, z1 := 14.0/16.0, 14.0/16.0
	model.quads = []ModelQuad{{
		Pts:   [4][3]float64{{x0, y, z1}, {x1, y, z1}, {x1, y, z0}, {x0, y, z0}},
		Tex:   0,
		Shade: 0.9,
	}}
	model.tex.Extra = []*Texture{liq}
	model.shapeKey = key + ":" + base + ":" + st.Props["level"]
	return model, true
}
