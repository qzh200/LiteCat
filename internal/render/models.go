package render

import (
	"math"
	"strings"

	"litecat/internal/model"
)

// blockModel is the resolved visual description of one block state.
type blockModel struct {
	boxes      []Box
	boxParts   []uint8
	quads      []ModelQuad
	shapeKey   string
	fullOpaque bool
	cross      bool
	tex        BlockTextures
}

func genericBlockModel(st model.BlockState) blockModel {
	return blockModel{
		shapeKey: "full",
		tex:      BlockTextures{Parts: [][6]*Texture{TexturesForState(st)}},
	}
}

// buildBlockModel resolves special vanilla models (torches, chests, rails,
// redstone dust, levers, ladders, tripwire, repeaters) and falls back to the
// generic box shapes + per-face texture pipeline for everything else.
func buildBlockModel(st model.BlockState) blockModel {
	ns, base := splitBlockName(st.Name)
	if ns == "minecraft" && base != "" {
		if m, ok := specialBlockModel(st, base); ok {
			return m
		}
	}
	if isCrossState(st) {
		return blockModel{
			cross:    true,
			shapeKey: "cross",
			tex:      BlockTextures{Parts: [][6]*Texture{TexturesForState(st)}},
		}
	}
	boxes, key := shapeForState(st)
	return blockModel{
		boxes:      boxes,
		shapeKey:   key,
		fullOpaque: isFullShape(boxes) && StateColor(st).A >= 245,
		tex:        BlockTextures{Parts: [][6]*Texture{TexturesForState(st)}},
	}
}

func specialBlockModel(st model.BlockState, base string) (blockModel, bool) {
	switch base {
	case "torch", "wall_torch", "redstone_torch", "redstone_wall_torch",
		"soul_torch", "soul_wall_torch", "copper_torch", "copper_wall_torch":
		return torchModel(st, base), true
	case "lantern", "soul_lantern", "copper_lantern", "exposed_copper_lantern",
		"weathered_copper_lantern", "oxidized_copper_lantern":
		if m, ok := lanternModel(st, base); ok {
			return m, true
		}
	case "lever":
		if m, ok := leverModel(st, base); ok {
			return m, true
		}
	case "chest", "trapped_chest", "ender_chest":
		return chestModel(st, base), true
	case "rail", "powered_rail", "detector_rail", "activator_rail":
		return railModel(st, base), true
	case "redstone_wire":
		if m, ok := redstoneWireModel(st, base); ok {
			return m, true
		}
	case "tripwire":
		if m, ok := tripwireModel(st, base); ok {
			return m, true
		}
	case "tripwire_hook":
		if m, ok := tripwireHookModel(st, base); ok {
			return m, true
		}
	case "ladder":
		if m, ok := ladderModel(st, base); ok {
			return m, true
		}
	case "repeater", "comparator":
		return repeaterModel(st, base), true
	case "observer":
		return observerModel(st, base), true
	case "chain", "copper_chain", "exposed_copper_chain", "weathered_copper_chain", "oxidized_copper_chain":
		if m, ok := chainModel(st, base); ok {
			return m, true
		}
	case "flower_pot":
		if m, ok := flowerPotModel(st, base); ok {
			return m, true
		}
	case "bamboo":
		if m, ok := bambooModel(st, base); ok {
			return m, true
		}
	case "azalea", "flowering_azalea":
		if m, ok := azaleaModel(st, base); ok {
			return m, true
		}
	case "mangrove_propagule":
		if m, ok := mangrovePropaguleModel(st, base); ok {
			return m, true
		}
	case "pink_petals", "wildflowers":
		if m, ok := groundCoverModel(st, base); ok {
			return m, true
		}
	case "enchanting_table":
		if m, ok := enchantingTableModel(st, base); ok {
			return m, true
		}
	case "stonecutter":
		if m, ok := stonecutterModel(st, base); ok {
			return m, true
		}
	case "grindstone":
		if m, ok := grindstoneModel(st, base); ok {
			return m, true
		}
	case "bell":
		if m, ok := bellModel(st, base); ok {
			return m, true
		}
	case "conduit":
		if m, ok := conduitModel(st, base); ok {
			return m, true
		}
	case "brewing_stand":
		if m, ok := brewingStandModel(st, base); ok {
			return m, true
		}
	case "campfire", "soul_campfire":
		if m, ok := campfireModel(st, base); ok {
			return m, true
		}
	case "composter":
		if m, ok := composterModel(st, base); ok {
			return m, true
		}
	case "lectern":
		if m, ok := lecternModel(st, base); ok {
			return m, true
		}
	case "turtle_egg":
		if m, ok := turtleEggModel(st, base); ok {
			return m, true
		}
	case "sniffer_egg":
		if m, ok := snifferEggModel(st, base); ok {
			return m, true
		}
	case "pointed_dripstone":
		if m, ok := pointedDripstoneModel(st, base); ok {
			return m, true
		}
	case "small_amethyst_bud", "medium_amethyst_bud", "large_amethyst_bud", "amethyst_cluster":
		if m, ok := amethystModel(st, base); ok {
			return m, true
		}
	case "sea_pickle":
		if m, ok := seaPickleModel(st, base); ok {
			return m, true
		}
	case "end_rod", "lightning_rod", "exposed_lightning_rod", "weathered_lightning_rod", "oxidized_lightning_rod":
		if m, ok := rodModel(st, base); ok {
			return m, true
		}
	case "sculk_sensor", "calibrated_sculk_sensor":
		if m, ok := sculkSensorModel(st, base); ok {
			return m, true
		}
	case "daylight_detector":
		if m, ok := daylightDetectorModel(st, base); ok {
			return m, true
		}
	case "cocoa":
		if m, ok := cocoaModel(st, base); ok {
			return m, true
		}
	case "frogspawn":
		if m, ok := groundCoverModel(st, base); ok {
			return m, true
		}
	case "chorus_plant":
		if m, ok := chorusPlantModel(st, base); ok {
			return m, true
		}
	case "chorus_flower":
		if m, ok := chorusFlowerModel(st, base); ok {
			return m, true
		}
	case "small_dripleaf", "big_dripleaf", "big_dripleaf_stem":
		if m, ok := dripleafModel(st, base); ok {
			return m, true
		}
	case "piston_head":
		if m, ok := pistonHeadModel(st, base); ok {
			return m, true
		}
	case "cauldron", "water_cauldron", "lava_cauldron", "powder_snow_cauldron":
		if m, ok := cauldronModel(st, base); ok {
			return m, true
		}
	}
	if strings.HasPrefix(base, "potted_") {
		if m, ok := pottedModel(st, base); ok {
			return m, true
		}
	}
	if strings.HasSuffix(base, "_coral_wall_fan") {
		if m, ok := coralWallFanModel(st, base); ok {
			return m, true
		}
	}
	if strings.HasSuffix(base, "_candle_cake") || base == "candle_cake" {
		if m, ok := candleCakeModel(st, base); ok {
			return m, true
		}
	}
	if base == "candle" || strings.HasSuffix(base, "_candle") {
		if m, ok := candleModel(st, base); ok {
			return m, true
		}
	}
	if strings.HasSuffix(base, "_banner") {
		if m, ok := bannerModel(st, base); ok {
			return m, true
		}
	}
	if strings.HasSuffix(base, "_head") || strings.HasSuffix(base, "_skull") {
		if m, ok := headModel(st, base); ok {
			return m, true
		}
	}
	return blockModel{}, false
}

// --- texture helpers -------------------------------------------------------

func finishTexture(pix [256]RGBA) *Texture {
	t := &Texture{Pix: pix}
	for _, c := range pix {
		if c.A > 0 && c.A < 250 {
			t.Translucent = true
			break
		}
	}
	return t
}

func cachedTexture(key string, build func() *Texture) *Texture {
	if v, ok := textureCache.Load(key); ok {
		return v.(*Texture)
	}
	t := build()
	if t == nil {
		return nil
	}
	if existing, loaded := textureCache.LoadOrStore(key, t); loaded {
		return existing.(*Texture)
	}
	return t
}

func officialBaseTex(name string) *Texture {
	if name == "" {
		return nil
	}
	return cachedTexture("official|"+name, func() *Texture {
		return loadOfficialTexture(name, tintNone, 0, false)
	})
}

// cropResample maps a source sub-rectangle onto the full 16x16 tile using
// nearest sampling so cutout alpha and pixel edges stay crisp.
func cropResample(src *Texture, x0, y0, x1, y1 int) *Texture {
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
		sy := y0 + (y*h)/16
		if sy >= y1 {
			sy = y1 - 1
		}
		for x := range 16 {
			sx := x0 + (x*w)/16
			if sx >= x1 {
				sx = x1 - 1
			}
			pix[y*16+x] = src.Pix[sy*16+sx]
		}
	}
	return finishTexture(pix)
}

func rotateTexCW(src *Texture, turns int) *Texture {
	if src == nil {
		return nil
	}
	turns = ((turns % 4) + 4) % 4
	if turns == 0 {
		return src
	}
	cur := src.Pix
	for range turns {
		var next [256]RGBA
		for y := range 16 {
			for x := range 16 {
				next[y*16+x] = cur[(15-x)*16+y]
			}
		}
		cur = next
	}
	return finishTexture(cur)
}

func tintMultiply(src *Texture, col RGBA) *Texture {
	if src == nil {
		return nil
	}
	var pix [256]RGBA
	for i, c := range src.Pix {
		pix[i] = RGBA{
			R: clampColor(float64(c.R) * float64(col.R) / 255),
			G: clampColor(float64(c.G) * float64(col.G) / 255),
			B: clampColor(float64(c.B) * float64(col.B) / 255),
			A: c.A,
		}
	}
	return finishTexture(pix)
}

// spriteBounds returns the non-transparent bounding box clipped to [x0,x1).
func spriteBounds(t *Texture, x0, x1 int) (minX, minY, maxX, maxY int, ok bool) {
	if t == nil {
		return 0, 0, 0, 0, false
	}
	x0 = clampInt(x0, 0, 16)
	x1 = clampInt(x1, 0, 16)
	minX, minY, maxX, maxY = 16, 16, -1, -1
	for y := range 16 {
		for x := x0; x < x1; x++ {
			if t.Pix[y*16+x].A == 0 {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < minX || maxY < minY {
		return 0, 0, 0, 0, false
	}
	return minX, minY, maxX + 1, maxY + 1, true
}

// spriteFaceSet crops the non-transparent sprite region for side faces and the
// top/bottom edge strips for the cap faces of a small cuboid fixture.
func spriteFaceSet(tex *Texture, x0, x1 int) ([6]*Texture, bool) {
	minX, minY, maxX, maxY, ok := spriteBounds(tex, x0, x1)
	if !ok {
		return [6]*Texture{}, false
	}
	side := cropResample(tex, minX, minY, maxX, maxY)
	capH := min(2, maxY-minY)
	top := cropResample(tex, minX, minY, maxX, minY+capH)
	bottom := cropResample(tex, minX, maxY-capH, maxX, maxY)
	return [6]*Texture{side, side, top, bottom, side, side}, true
}

// --- torches / lanterns / levers / ladders ---------------------------------

func torchModel(st model.BlockState, base string) blockModel {
	boxes, key := shapeForState(st)
	texName := "torch"
	switch base {
	case "redstone_torch", "redstone_wall_torch":
		if st.Props["lit"] == "true" {
			texName = "redstone_torch"
		} else {
			texName = "redstone_torch_off"
		}
	case "soul_torch", "soul_wall_torch":
		texName = "soul_torch"
	case "copper_torch", "copper_wall_torch":
		texName = "copper_torch"
	}
	off := officialBaseTex(texName)
	if off == nil {
		return genericBlockModel(st)
	}
	faces, ok := spriteFaceSet(off, 0, 16)
	if !ok {
		return genericBlockModel(st)
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}

func lanternModel(st model.BlockState, base string) (blockModel, bool) {
	boxes, key := shapeForState(st)
	off := officialBaseTex(base)
	if off == nil {
		return blockModel{}, false
	}
	faces, ok := spriteFaceSet(off, 0, 8)
	if !ok {
		return blockModel{}, false
	}
	model := blockModel{
		boxes:    boxes,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
	if st.Props["hanging"] == "true" {
		if chain := officialBaseTex("iron_chain"); chain != nil {
			if chainFaces, ok := spriteFaceSet(chain, 0, 16); ok {
				model.boxes = append(model.boxes, Box{7.0 / 16.0, 10.0 / 16.0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0})
				model.boxParts = []uint8{0, 1}
				model.tex.Parts = append(model.tex.Parts, chainFaces)
			}
		}
	}
	return model, true
}

func leverModel(st model.BlockState, base string) (blockModel, bool) {
	boxes, key := shapeForState(st)
	if len(boxes) != 2 {
		return blockModel{}, false
	}
	cobble := officialBaseTex("cobblestone")
	lever := officialBaseTex("lever")
	if cobble == nil || lever == nil {
		return blockModel{}, false
	}
	handle, ok := spriteFaceSet(lever, 0, 16)
	if !ok {
		return blockModel{}, false
	}
	baseFaces := [6]*Texture{cobble, cobble, cobble, cobble, cobble, cobble}
	return blockModel{
		boxes:    boxes,
		boxParts: []uint8{0, 1},
		shapeKey: key,
		tex: BlockTextures{Parts: [][6]*Texture{
			baseFaces,
			handle,
		}},
	}, true
}

func ladderModel(st model.BlockState, base string) (blockModel, bool) {
	boxes, key := shapeForState(st)
	if len(boxes) != 1 {
		return blockModel{}, false
	}
	tex := officialBaseTex("ladder")
	if tex == nil {
		return blockModel{}, false
	}
	edge := cropResample(tex, 1, 0, 3, 16)
	faces := [6]*Texture{edge, edge, edge, edge, tex, tex}
	switch st.Props["facing"] {
	case "east", "west":
		// Broad faces are ±X; the thin edges use the rail strip crop.
		faces = [6]*Texture{tex, tex, edge, edge, edge, edge}
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

// --- chests -----------------------------------------------------------------

type chestPiece struct {
	piece    string // single / left / right
	latch    string // none / single / left / right
	omitEdge string // "", "l", "r", "t", "b" for double chest top/bottom
}

func chestModel(st model.BlockState, base string) blockModel {
	facing := st.Props["facing"]
	if facing == "" {
		facing = "north"
	}
	typ := st.Props["type"]
	if typ != "left" && typ != "right" {
		typ = "single"
	}
	box := Box{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 14.0 / 16.0, 15.0 / 16.0}
	omit := ""
	if typ != "single" {
		// Direction from this half toward its partner half.
		dx, dz := 0, 0
		leftSign := 1
		if typ == "right" {
			leftSign = -1
		}
		switch facing {
		case "north":
			dx = leftSign
		case "south":
			dx = -leftSign
		case "east":
			dz = leftSign
		case "west":
			dz = -leftSign
		}
		switch {
		case dx > 0:
			box.X1 = 1
			omit = "r"
		case dx < 0:
			box.X0 = 0
			omit = "l"
		case dz > 0:
			box.Z1 = 1
			omit = "b"
		case dz < 0:
			box.Z0 = 0
			omit = "t"
		}
	}
	col := StateColor(st)
	if base == "ender_chest" {
		col = RGBA{R: 40, G: 44, B: 42, A: 255}
	}
	seed := "chest:" + base
	piece := typ
	frontKind := "front_" + piece
	front := chestFaceTexture(base, col, seed, frontKind, frontKind)
	back := chestFaceTexture(base, col, seed, "back", "")
	side := chestFaceTexture(base, col, seed, "side", "")
	topOmit := ""
	if typ != "single" {
		topOmit = omit
	}
	top := chestFaceTexture(base, col, seed, "top", topOmit)
	bottom := chestFaceTexture(base, col, seed, "bottom", topOmit)
	var faces [6]*Texture
	for i := range faces {
		faces[i] = side
	}
	faces[2] = top
	faces[3] = bottom
	frontIdx := frontFace(st)
	faces[frontIdx] = front
	faces[frontIdx^1] = back
	key := "chest:" + base + ":" + facing + ":" + typ
	return blockModel{
		boxes:    []Box{box},
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}

func chestFaceTexture(base string, col RGBA, seed, kind, variant string) *Texture {
	key := "chestface|" + base + "|" + kind + "|" + variant
	return cachedTexture(key, func() *Texture {
		t := &Texture{}
		texturePlanks(t, col, seed)
		dark := tint(col, 0.42)
		light := tint(col, 1.16)
		omit := ""
		if strings.HasPrefix(kind, "top") || strings.HasPrefix(kind, "bottom") {
			omit = variant
		} else if kind == "front_left" {
			omit = "l"
		} else if kind == "front_right" {
			omit = "r"
		}
		isVertical := !strings.HasPrefix(kind, "top") && !strings.HasPrefix(kind, "bottom")
		// Outer metal/wood trim.
		if omit != "t" {
			for x := range 16 {
				t.Pix[x] = dark
				t.Pix[15*16+x] = mix(t.Pix[15*16+x], light, 0.35)
			}
		}
		if omit != "b" {
			for x := range 16 {
				t.Pix[15*16+x] = dark
			}
		}
		if omit != "l" {
			for y := range 16 {
				t.Pix[y*16] = dark
			}
		}
		if omit != "r" {
			for y := range 16 {
				t.Pix[y*16+15] = dark
			}
		}
		if omit != "t" {
			for x := range 16 {
				if x > 0 && x < 15 {
					t.Pix[x] = mix(t.Pix[x], light, 0.25)
				}
			}
		}
		if isVertical && kind != "front_left" && kind != "front_right" {
			// Lid/base split line (thicker than a plank seam).
			for x := range 16 {
				t.Pix[5*16+x] = dark
				t.Pix[6*16+x] = tint(col, 0.7)
			}
		} else if isVertical {
			// The two half fronts also carry the lid seam up to the latch.
			seamFrom, seamTo := 0, 16
			if kind == "front_left" {
				seamTo = 2
			} else if kind == "front_right" {
				seamFrom = 14
			}
			for x := seamFrom; x < seamTo; x++ {
				t.Pix[5*16+x] = dark
				t.Pix[6*16+x] = tint(col, 0.7)
			}
		}
		latchMetal := RGBA{R: 214, G: 214, B: 200, A: 255}
		if base == "trapped_chest" {
			latchMetal = RGBA{R: 210, G: 70, B: 60, A: 255}
		} else if base == "ender_chest" {
			latchMetal = RGBA{R: 90, G: 214, B: 196, A: 255}
		}
		drawLatch := func(x0, x1 int, seamSide int) {
			for y := 3; y < 9; y++ {
				for x := x0; x < x1; x++ {
					if x < 0 || x >= 16 {
						continue
					}
					edge := y == 3 || y == 8
					if seamSide < 0 {
						edge = edge || x == x0
					} else if seamSide > 0 {
						edge = edge || x == x1-1
					}
					if edge {
						t.Pix[y*16+x] = dark
					} else {
						t.Pix[y*16+x] = latchMetal
					}
				}
			}
		}
		switch kind {
		case "front_single":
			drawLatch(6, 10, 0)
		case "front_left":
			// Half latch meeting its right-half counterpart at the left seam.
			drawLatch(0, 3, 1)
		case "front_right":
			// Half latch meeting its left-half counterpart at the right seam.
			drawLatch(13, 16, -1)
		}
		for i, c := range t.Pix {
			if c.A == 0 {
				t.Pix[i] = RGBA{R: uint8(col.R), G: uint8(col.G), B: uint8(col.B), A: 255}
			}
		}
		return finishTexture(t.Pix)
	})
}

// --- rails ------------------------------------------------------------------

func flatTopQuad(y float64) [4][3]float64 {
	return [4][3]float64{{0, y, 1}, {1, y, 1}, {1, y, 0}, {0, y, 0}}
}

func railModel(st model.BlockState, base string) blockModel {
	shape := st.Props["shape"]
	if shape == "" {
		shape = "north_south"
	}
	powered := st.Props["powered"] == "true"
	texName := base
	if powered {
		if officialBaseTex(base+"_on") != nil {
			texName = base + "_on"
		}
	}
	raw := officialBaseTex(texName)
	yLow := 1.0 / 16.0
	var pts [4][3]float64
	shade := 1.0
	turns := 0
	switch shape {
	case "east_west":
		turns = 1
		pts = flatTopQuad(yLow)
	case "south_east", "south_west", "north_west", "north_east":
		// rail_corner is drawn for south_east; rotating clockwise in image
		// space turns it south_west -> north_west -> north_east.
		turns = map[string]int{"south_east": 0, "south_west": 1, "north_west": 2, "north_east": 3}[shape]
		if base == "rail" {
			raw = officialBaseTex("rail_corner")
		}
		pts = flatTopQuad(yLow)
	case "ascending_north":
		pts = [4][3]float64{{0, yLow, 1}, {1, yLow, 1}, {1, 1, 0}, {0, 1, 0}}
		shade = 0.95
	case "ascending_south":
		pts = [4][3]float64{{0, 1, 1}, {1, 1, 1}, {1, yLow, 0}, {0, yLow, 0}}
		shade = 0.95
	case "ascending_east":
		turns = 1
		pts = [4][3]float64{{0, yLow, 1}, {1, 1, 1}, {1, 1, 0}, {0, yLow, 0}}
		shade = 0.95
	case "ascending_west":
		turns = 1
		pts = [4][3]float64{{0, 1, 1}, {1, yLow, 1}, {1, yLow, 0}, {0, 1, 0}}
		shade = 0.95
	default: // north_south
		pts = flatTopQuad(yLow)
	}
	tex := rotateTexCW(raw, turns)
	if tex == nil {
		// Fall back to the straight rail texture if a variant is missing.
		tex = rotateTexCW(officialBaseTex(base), turns)
	}
	if tex == nil {
		return genericBlockModel(st)
	}
	key := "rail:" + base + ":" + shape + ":" + strings.TrimSpace(itoa(btoi(powered)))
	return blockModel{
		quads:    []ModelQuad{{Pts: pts, Tex: 0, Shade: shade, TwoSided: true}},
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: []*Texture{tex}},
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- redstone dust ----------------------------------------------------------

func redstonePowerColor(power int) RGBA {
	power = clampInt(power, 0, 15)
	f := float64(power) / 15.0
	r := f*0.6 + 0.3
	if power > 0 {
		r = f*0.6 + 0.4
	}
	g := math.Max(0, math.Min(1, f*f*0.7-0.5))
	b := math.Max(0, math.Min(1, f*f*0.6-0.7))
	return RGBA{
		R: clampColor(r * 255),
		G: clampColor(g * 255),
		B: clampColor(b * 255),
		A: 255,
	}
}

func redstoneWireTexture(conn, power int) *Texture {
	key := "redstonewire|" + itoa(conn) + "|" + itoa(power)
	return cachedTexture(key, func() *Texture {
		base := composeRedstoneDust(conn)
		if base == nil {
			return nil
		}
		return tintMultiply(base, redstonePowerColor(power))
	})
}

func redstoneLineTexture(power int) *Texture {
	key := "redstoneline|" + itoa(power)
	return cachedTexture(key, func() *Texture {
		line := officialBaseTex("redstone_dust_line0")
		if line == nil {
			line = buildTexture(model.BlockState{Name: "minecraft:redstone_wire"}, "redstone_wire", "top")
		}
		return tintMultiply(line, redstonePowerColor(power))
	})
}

const (
	wireNorth = 1 << 0
	wireEast  = 1 << 1
	wireSouth = 1 << 2
	wireWest  = 1 << 3
)

func composeRedstoneDust(conn int) *Texture {
	line := officialBaseTex("redstone_dust_line0")
	dot := officialBaseTex("redstone_dust_dot")
	if line == nil || dot == nil {
		return nil
	}
	var pix [256]RGBA
	put := func(x, y int, c RGBA) {
		if x < 0 || x >= 16 || y < 0 || y >= 16 || c.A == 0 {
			return
		}
		i := y*16 + x
		if pix[i].A == 0 || c.A >= pix[i].A {
			pix[i] = c
		}
	}
	if conn == 0 {
		for y := range 16 {
			for x := range 16 {
				put(x, y, dot.Pix[y*16+x])
			}
		}
		return finishTexture(pix)
	}
	horiz := rotateTexCW(line, 1)
	for y := range 16 {
		for x := range 16 {
			if conn&wireNorth != 0 && y < 8 {
				put(x, y, line.Pix[y*16+x])
			}
			if conn&wireSouth != 0 && y >= 8 {
				put(x, y, line.Pix[y*16+x])
			}
			if conn&wireEast != 0 && x >= 8 {
				put(x, y, horiz.Pix[y*16+x])
			}
			if conn&wireWest != 0 && x < 8 {
				put(x, y, horiz.Pix[y*16+x])
			}
		}
	}
	return finishTexture(pix)
}

func redstoneWireModel(st model.BlockState, base string) (blockModel, bool) {
	conn, up := 0, 0
	dirs := []struct {
		bit  int
		name string
	}{
		{wireNorth, "north"},
		{wireEast, "east"},
		{wireSouth, "south"},
		{wireWest, "west"},
	}
	for _, d := range dirs {
		switch st.Props[d.name] {
		case "side", "up", "true":
			conn |= d.bit
			if st.Props[d.name] == "up" {
				up |= d.bit
			}
		}
	}
	power := int(propFloat(st, "power", 0))
	tex := redstoneWireTexture(conn, power)
	if tex == nil {
		return blockModel{}, false
	}
	extra := []*Texture{tex}
	quads := []ModelQuad{{Pts: flatTopQuad(1.0 / 16.0), Tex: 0, Shade: 1.0}}
	if up != 0 {
		line := redstoneLineTexture(power)
		extra = append(extra, line)
		idx := uint8(len(extra) - 1)
		yLow := 1.0 / 16.0
		if up&wireNorth != 0 {
			quads = append(quads, ModelQuad{Pts: [4][3]float64{{1, yLow, 0}, {0, yLow, 0}, {0, 1, 0}, {1, 1, 0}}, Tex: idx, Shade: 0.9})
		}
		if up&wireSouth != 0 {
			quads = append(quads, ModelQuad{Pts: [4][3]float64{{0, yLow, 1}, {1, yLow, 1}, {1, 1, 1}, {0, 1, 1}}, Tex: idx, Shade: 0.9})
		}
		if up&wireEast != 0 {
			quads = append(quads, ModelQuad{Pts: [4][3]float64{{1, yLow, 1}, {1, yLow, 0}, {1, 1, 0}, {1, 1, 1}}, Tex: idx, Shade: 0.86})
		}
		if up&wireWest != 0 {
			quads = append(quads, ModelQuad{Pts: [4][3]float64{{0, yLow, 0}, {0, yLow, 1}, {0, 1, 1}, {0, 1, 0}}, Tex: idx, Shade: 0.78})
		}
	}
	key := "wire:" + itoa(conn) + ":" + itoa(up) + ":" + itoa(power)
	return blockModel{
		quads:    quads,
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: extra},
	}, true
}

// --- tripwire / hook / repeater / comparator --------------------------------

func tripwireModel(st model.BlockState, base string) (blockModel, bool) {
	if officialBaseTex("tripwire") == nil {
		return blockModel{}, false
	}
	conn := 0
	for bit, name := range []string{"north", "east", "south", "west"} {
		if st.Props[name] == "true" {
			conn |= 1 << uint(bit)
		}
	}
	tex := tripwireTexture(conn)
	if tex == nil {
		return blockModel{}, false
	}
	return blockModel{
		quads:    []ModelQuad{{Pts: flatTopQuad(1.0 / 16.0), Tex: 0, Shade: 0.96}},
		shapeKey: "tripwire:" + itoa(conn),
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: []*Texture{tex}},
	}, true
}

func tripwireTexture(conn int) *Texture {
	if conn == 0 {
		// Unconnected tripwire still draws a short default stretch.
		conn = wireNorth | wireSouth
	}
	key := "tripwire|" + itoa(conn)
	return cachedTexture(key, func() *Texture {
		src := officialBaseTex("tripwire")
		if src == nil {
			return nil
		}
		var sr, sg, sb, n int
		for _, c := range src.Pix {
			if c.A > 0 {
				sr += int(c.R)
				sg += int(c.G)
				sb += int(c.B)
				n++
			}
		}
		col := RGBA{R: 185, G: 185, B: 185, A: 150}
		if n > 0 {
			col = RGBA{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: 165}
		}
		var pix [256]RGBA
		put := func(x, y int, c RGBA) {
			if x >= 0 && x < 16 && y >= 0 && y < 16 {
				pix[y*16+x] = c
			}
		}
		for i := range 16 {
			if conn&wireNorth != 0 && i <= 8 {
				put(8, i, col)
			}
			if conn&wireSouth != 0 && i >= 8 {
				put(8, i, col)
			}
			if conn&wireWest != 0 && i <= 8 {
				put(i, 8, col)
			}
			if conn&wireEast != 0 && i >= 8 {
				put(i, 8, col)
			}
		}
		// Slight kink/knot in the string at the center.
		knot := col
		knot.A = 210
		put(8, 8, knot)
		put(7, 8, knot)
		return finishTexture(pix)
	})
}

func tripwireHookModel(st model.BlockState, base string) (blockModel, bool) {
	src := officialBaseTex("tripwire_hook")
	if src == nil {
		return blockModel{}, false
	}
	faces, ok := spriteFaceSet(src, 0, 16)
	if !ok {
		return blockModel{}, false
	}
	box := Box{5.0 / 16.0, 3.0 / 16.0, 14.0 / 16.0, 11.0 / 16.0, 14.0 / 16.0, 1}
	facing := st.Props["facing"]
	switch facing {
	case "south":
		box = Box{5.0 / 16.0, 3.0 / 16.0, 0, 11.0 / 16.0, 14.0 / 16.0, 2.0 / 16.0}
	case "east":
		box = Box{0, 3.0 / 16.0, 5.0 / 16.0, 2.0 / 16.0, 14.0 / 16.0, 11.0 / 16.0}
	case "west":
		box = Box{14.0 / 16.0, 3.0 / 16.0, 5.0 / 16.0, 1, 14.0 / 16.0, 11.0 / 16.0}
	case "north":
		box = Box{5.0 / 16.0, 3.0 / 16.0, 14.0 / 16.0, 11.0 / 16.0, 14.0 / 16.0, 1}
	}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "tripwire_hook:" + facing,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}, true
}

func repeaterModel(st model.BlockState, base string) blockModel {
	boxes, key := shapeForState(st)
	faces := TexturesForState(st)
	if top := faces[2]; top != nil {
		// Vanilla repeater/comparator models are authored facing south:
		// south 0°, west 90°, north 180°, east 270°.
		turns := 0
		switch st.Props["facing"] {
		case "west":
			turns = 1
		case "north":
			turns = 2
		case "east":
			turns = 3
		}
		if turns != 0 {
			faces[2] = rotateTexCW(top, turns)
		}
	}
	return blockModel{
		boxes:    boxes,
		shapeKey: key + ":" + st.Props["facing"],
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}

func observerModel(st model.BlockState, base string) blockModel {
	boxes, key := shapeForState(st)
	faces := TexturesForState(st)
	// The observer model is authored facing north; its top arrow and red
	// powered back face rotate with the block.
	turns := 0
	switch st.Props["facing"] {
	case "east":
		turns = 1
	case "south":
		turns = 2
	case "west":
		turns = 3
	}
	if turns != 0 && faces[2] != nil {
		faces[2] = rotateTexCW(faces[2], turns)
	}
	if st.Props["powered"] == "true" {
		if backOn := officialBaseTex("observer_back_on"); backOn != nil {
			back := frontFace(st) ^ 1
			faces[back] = backOn
		}
	}
	return blockModel{
		boxes:      boxes,
		shapeKey:   key + ":observer:" + st.Props["facing"] + ":" + st.Props["powered"],
		fullOpaque: isFullShape(boxes) && StateColor(st).A >= 245,
		tex:        BlockTextures{Parts: [][6]*Texture{faces}},
	}
}
