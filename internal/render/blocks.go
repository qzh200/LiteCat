package render

import (
	"litecat/internal/assets"
	"litecat/internal/model"
	"litecat/internal/modres"
	"math"
	"strconv"
	"strings"
	"sync"
)

type blockModel struct {
	boxes      []Box
	quads      []ModelQuad
	shapeKey   string
	fullOpaque bool
	tex        BlockTextures
	signFront  SignPlane
	signBack   SignPlane
}

var vanillaStore = sync.OnceValue(func() *modres.Store {
	return modres.LoadModelFS(assets.MCModels, "mcmodels", "minecraft")
})

func buildBlockModel(st model.BlockState) blockModel {
	ns, base := splitBlockName(st.Name)
	if base == "" {
		return fallbackModel(st)
	}
	if ns == "minecraft" {
		if m, ok := jsonModel(vanillaStore(), ns, st, base); ok {
			return m
		}
	} else if m, ok := jsonModel(modres.Active(), ns, st, base); ok {
		return m
	}
	if m, ok := specialModel(st, base); ok {
		return m
	}
	return fallbackModel(st)
}
func jsonModel(store *modres.Store, ns string, st model.BlockState, base string) (blockModel, bool) {
	if store == nil {
		return blockModel{}, false
	}
	r, ok := store.ResolveBlock(ns, base, st.Props)
	if !ok {
		return blockModel{}, false
	}
	if len(r.Quads) > 0 {
		return quadsModel(ns, st, base, r)
	}
	if r.Template != "cube" {
		return blockModel{}, false
	}
	return cubeModel(ns, st, base, r)
}
func quadsModel(ns string, st model.BlockState, base string, r modres.BlockModel) (blockModel, bool) {
	extra := make([]*Texture, 0, 8)
	index := map[string]uint8{}
	quads := make([]ModelQuad, 0, len(r.Quads))
	for _, q := range r.Quads {
		tint, alpha := tintAlpha(st, base, q.TintIndex)
		key := quadKey(ns, q, tint, alpha)
		ti, ok := index[key]
		if !ok {
			tex := quadTexture(ns, q, tint, alpha)
			if tex == nil {
				continue
			}
			if len(extra) >= 256 {
				break
			}
			ti = uint8(len(extra))
			index[key] = ti
			extra = append(extra, tex)
		}
		two := q.TwoSided && !q.Closed
		shade := shadeForNormal(quadNormal(q.Pts))
		if two {
			shade = 0.96
		}
		quads = append(quads, ModelQuad{Pts: q.Pts, Tex: ti, Shade: shade, TwoSided: two})
	}
	if len(quads) == 0 {
		return blockModel{}, false
	}
	return blockModel{
		quads:    quads,
		shapeKey: "q:" + r.Key,
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: extra},
	}, true
}
func cubeModel(ns string, st model.BlockState, base string, r modres.BlockModel) (blockModel, bool) {
	var faces [6]*Texture
	var first *Texture
	for fi := range 6 {
		ref := r.Faces[fi]
		if ref == "" {
			continue
		}
		tint, alpha := tintAlpha(st, base, r.FaceTint[fi])
		tex := refTexture(ns, ref, tint, alpha)
		if tex == nil {
			continue
		}
		faces[fi] = tex
		if first == nil {
			first = tex
		}
	}
	if first == nil {
		return blockModel{}, false
	}
	for i := range faces {
		if faces[i] == nil {
			faces[i] = first
		}
	}
	m := blockModel{shapeKey: "van:" + r.Key, tex: BlockTextures{Parts: [][6]*Texture{faces}}}
	if r.Solid {
		m.boxes = fullBoxes
		m.fullOpaque = opaqueFaces(base, faces)
	} else {
		m.boxes, m.shapeKey = shapeForState(st)
		m.shapeKey = "van:" + r.Key + "|" + m.shapeKey
	}
	return m, true
}
func opaqueFaces(base string, faces [6]*Texture) bool {
	if strings.Contains(base, "leaves") || base == "azalea" || base == "flowering_azalea" ||
		strings.Contains(base, "grate") || base == "mangrove_roots" {
		return false
	}
	for _, t := range faces {
		if !textureFullyOpaque(t) {
			return false
		}
	}
	return true
}
func specialModel(st model.BlockState, base string) (blockModel, bool) {
	switch {
	case base == "water" || base == "bubble_column":
		return waterModel(st, base), true
	case base == "lava":
		return lavaModel(), true
	case base == "chest" || base == "trapped_chest" || base == "ender_chest":
		return chestModel(st, base), true
	case strings.HasSuffix(base, "_sign"):
		return signModel(st, base)
	}
	return blockModel{}, false
}
func fallbackModel(st model.BlockState) blockModel {
	_, base := splitBlockName(st.Name)
	tex := fallbackFaceTexture(st, base)
	var faces [6]*Texture
	for i := range faces {
		faces[i] = tex
	}
	boxes, key := shapeForState(st)
	m := blockModel{boxes: boxes, shapeKey: "fb:" + key, tex: BlockTextures{Parts: [][6]*Texture{faces}}}
	if isFullShape(boxes) {
		m.fullOpaque = opaqueFaces(base, faces)
	}
	return m
}
func waterLevel(st model.BlockState) int {
	raw := strings.TrimSpace(st.Props["level"])
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > 15 {
			return 15
		}
	}
	return n
}
func waterHeightFromLevel(level int) float64 {
	if level >= 8 {
		return 1
	}
	return float64(8-max(level, 0)) / 9.0
}
func waterModel(st model.BlockState, base string) blockModel {
	level := waterLevel(st)
	h := waterHeightFromLevel(level)
	alpha := uint8(180)
	if base == "bubble_column" {
		alpha = 165
	}
	still := loadOfficial("water_still", tintWater, alpha)
	if still == nil {
		return blockModel{}
	}
	tex := still
	if level > 0 && base == "water" {
		if flow := waterFlowTexture(); flow != nil {
			tex = flow
		}
	}
	if h < 1-1e-6 {
		rows := clampInt(int(math.Round(h*16)), 1, 16)
		tex = cropResample(tex, 0, 0, 16, rows)
	}
	key := "water:" + base + ":" + strconv.Itoa(level)
	if tex != still && level == 0 {
		key = "water:" + base
	}
	faces := [6]*Texture{tex, tex, tex, tex, tex, tex}
	return blockModel{
		boxes:    []Box{{0, 0, 0, 1, h, 1}},
		shapeKey: key,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}
func lavaModel() blockModel {
	tex := loadOfficial("lava_still", tintNone, 0)
	var faces [6]*Texture
	for i := range faces {
		faces[i] = tex
	}
	m := blockModel{boxes: fullBoxes, shapeKey: "lava", tex: BlockTextures{Parts: [][6]*Texture{faces}}}
	m.fullOpaque = opaqueFaces("lava", faces)
	return m
}

const (
	chestEdgeTop uint8 = 1 << iota
	chestEdgeBottom
	chestEdgeLeft
	chestEdgeRight
)

type chestPalette struct {
	wood, border, metal, metalLight, metalDark RGBA
}

func chestColors(base string) chestPalette {
	switch base {
	case "ender_chest":
		return chestPalette{
			wood: RGBA{34, 48, 45, 255}, border: RGBA{12, 20, 18, 255},
			metal: RGBA{58, 170, 140, 255}, metalLight: RGBA{110, 214, 182, 255}, metalDark: RGBA{18, 70, 56, 255},
		}
	case "trapped_chest":
		return chestPalette{
			wood: RGBA{174, 126, 63, 255}, border: RGBA{72, 48, 22, 255},
			metal: RGBA{186, 58, 46, 255}, metalLight: RGBA{226, 100, 82, 255}, metalDark: RGBA{92, 26, 20, 255},
		}
	default:
		return chestPalette{
			wood: RGBA{174, 126, 63, 255}, border: RGBA{72, 48, 22, 255},
			metal: RGBA{158, 158, 152, 255}, metalLight: RGBA{212, 212, 204, 255}, metalDark: RGBA{72, 72, 68, 255},
		}
	}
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
	box := Box{1.0 / 16, 0, 1.0 / 16, 15.0 / 16, 14.0 / 16, 15.0 / 16}
	seamAxis, seamHigh := -1, false
	if typ != "single" {
		left := typ == "left"
		switch facing {
		case "north":
			seamAxis, seamHigh = 0, left
		case "south":
			seamAxis, seamHigh = 0, !left
		case "east":
			seamAxis, seamHigh = 2, left
		case "west":
			seamAxis, seamHigh = 2, !left
		}
		switch seamAxis {
		case 0:
			if seamHigh {
				box.X1 = 1
			} else {
				box.X0 = 0
			}
		case 2:
			if seamHigh {
				box.Z1 = 1
			} else {
				box.Z0 = 0
			}
		}
	}
	pal := chestColors(base)
	front := frontFace(st)
	seamFace := -1
	if seamAxis >= 0 {
		if seamAxis == 0 {
			if seamHigh {
				seamFace = 0
			} else {
				seamFace = 1
			}
		} else {
			if seamHigh {
				seamFace = 4
			} else {
				seamFace = 5
			}
		}
	}
	var faces [6]*Texture
	for fi := range 6 {
		if fi == seamFace {
			continue
		}
		edges := uint8(0)
		if seamAxis >= 0 {
			edges = chestSeamEdges(fi, seamAxis, seamHigh)
		}
		latch := uint8(0)
		if fi == front {
			switch {
			case typ == "single":
				latch = 1
			case edges&chestEdgeLeft != 0:
				latch = 2
			case edges&chestEdgeRight != 0:
				latch = 3
			}
		}
		faces[fi] = chestFace(pal, fi, edges, latch)
	}
	return blockModel{
		boxes:    []Box{box},
		shapeKey: "chest:" + base + ":" + facing + ":" + typ,
		tex:      BlockTextures{Parts: [][6]*Texture{faces}},
	}
}
func chestSeamEdges(fi, axis int, high bool) uint8 {
	c := cubeFaces[fi].corners
	on := func(i int) bool {
		v := c[i][axis]
		if high {
			return v > 0.5
		}
		return v < 0.5
	}
	var e uint8
	if on(3) && on(0) {
		e |= chestEdgeLeft
	}
	if on(2) && on(1) {
		e |= chestEdgeRight
	}
	if on(3) && on(2) {
		e |= chestEdgeTop
	}
	if on(0) && on(1) {
		e |= chestEdgeBottom
	}
	return e
}
func chestFace(pal chestPalette, face int, edges, latch uint8) *Texture {
	key := "chest|" + strconv.Itoa(int(pal.wood.R)) + ":" + strconv.Itoa(int(pal.wood.G)) + ":" + strconv.Itoa(int(pal.wood.B)) +
		"|" + strconv.Itoa(face) + "|" + strconv.Itoa(int(edges)) + "|" + strconv.Itoa(int(latch))
	return cachedTexture(key, func() *Texture {
		var pix [256]RGBA
		seed := face*37 + int(pal.wood.R) + int(pal.wood.B)
		for y := range 16 {
			for x := range 16 {
				c := pal.wood
				scale := 1.0
				switch {
				case face == 2 || face == 3:
					if y == 10 {
						scale = 0.9
					}
				case y <= 4:
					scale = 1.05
				case y == 5:
					scale = 0.55
				case y == 10:
					scale = 0.86
				case y >= 11:
					scale = 0.94
				}
				n := ((x*13 + y*7 + x*y*3 + seed) % 7) - 3
				adj := scale * (1 + float64(n)*0.025)
				c.R = clampColor(float64(c.R) * adj)
				c.G = clampColor(float64(c.G) * adj)
				c.B = clampColor(float64(c.B) * adj)
				pix[y*16+x] = c
			}
		}
		for i := range 16 {
			if edges&chestEdgeTop == 0 {
				pix[i] = pal.border
			}
			if edges&chestEdgeBottom == 0 {
				pix[15*16+i] = pal.border
			}
			if edges&chestEdgeLeft == 0 {
				pix[i*16] = pal.border
			}
			if edges&chestEdgeRight == 0 {
				pix[i*16+15] = pal.border
			}
		}
		drawChestLatch(&pix, latch, pal)
		return finished(pix, "chest")
	})
}
func drawChestLatch(pix *[256]RGBA, mode uint8, pal chestPalette) {
	switch mode {
	case 1:
		for y := 4; y <= 7; y++ {
			pix[y*16+6] = pal.metalDark
			pix[y*16+7] = pal.metalLight
			pix[y*16+8] = pal.metal
			pix[y*16+9] = pal.metalDark
		}
		pix[3*16+7] = pal.metalDark
		pix[3*16+8] = pal.metalDark
		pix[8*16+7] = pal.metalDark
		pix[8*16+8] = pal.metalDark
	case 2, 3:
		x, edgeX := 0, 1
		if mode == 3 {
			x, edgeX = 15, 14
		}
		for y := 4; y <= 7; y++ {
			pix[y*16+x] = pal.metalLight
			pix[y*16+edgeX] = pal.metalDark
		}
		pix[3*16+x] = pal.metalDark
		pix[8*16+x] = pal.metalDark
		pix[8*16+edgeX] = pal.metalDark
	}
}
func signModel(st model.BlockState, base string) (blockModel, bool) {
	plankName := signPlanks(base)
	plank := loadOfficial(plankName, tintNone, 0)
	if plank == nil {
		return blockModel{}, false
	}
	var flat [6]*Texture
	for i := range flat {
		flat[i] = plank
	}
	if strings.HasSuffix(base, "_wall_sign") || strings.HasSuffix(base, "_wall_hanging_sign") {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		var box Box
		var center, normal vec3
		switch facing {
		case "south":
			box = Box{1.0 / 16, 4.0 / 16, 0, 15.0 / 16, 12.0 / 16, 2.0 / 16}
			center, normal = vec3{0.5, 0.5, 2.0 / 16}, vec3{0, 0, 1}
		case "west":
			box = Box{14.0 / 16, 4.0 / 16, 1.0 / 16, 1, 12.0 / 16, 15.0 / 16}
			center, normal = vec3{14.0 / 16, 0.5, 0.5}, vec3{-1, 0, 0}
		case "east":
			box = Box{0, 4.0 / 16, 1.0 / 16, 2.0 / 16, 12.0 / 16, 15.0 / 16}
			center, normal = vec3{2.0 / 16, 0.5, 0.5}, vec3{1, 0, 0}
		default:
			box = Box{1.0 / 16, 4.0 / 16, 14.0 / 16, 15.0 / 16, 12.0 / 16, 1}
			center, normal = vec3{0.5, 0.5, 14.0 / 16}, vec3{0, 0, -1}
		}
		return blockModel{
			boxes:     []Box{box},
			shapeKey:  "wall_sign:" + base + ":" + facing,
			tex:       BlockTextures{Parts: [][6]*Texture{flat}},
			signFront: makeSignPlane(center, normal, 14.0/16, 8.0/16),
			signBack:  makeSignPlane(center.sub(normal.scale(2.0/16)), normal.scale(-1), 14.0/16, 8.0/16),
		}, true
	}
	angle := propFloat(st, "rotation", 0) * math.Pi / 8
	s, c := math.Sincos(angle)
	normal := vec3{-s, 0, c}
	right := vec3{c, 0, s}
	center := vec3{0.5, 10.0 / 16, 0.5}
	const hw, hh, ht = 7.0 / 16, 4.0 / 16, 1.0 / 16
	mapPoint := func(local vec3) [3]float64 {
		p := center.
			add(right.scale((local[0] - 0.5) * 2 * hw)).
			add(vec3{0, (local[1] - 0.5) * 2 * hh, 0}).
			add(normal.scale((local[2] - 0.5) * 2 * ht))
		return [3]float64{p[0], p[1], p[2]}
	}
	quads := make([]ModelQuad, 0, 6)
	for fi := range cubeFaces {
		f := &cubeFaces[fi]
		var pts [4][3]float64
		for ci := range 4 {
			pts[ci] = mapPoint(f.corners[ci])
		}
		quads = append(quads, ModelQuad{Pts: pts, Tex: 0, Shade: shadeForNormal(quadNormal(pts))})
	}
	post := Box{7.0 / 16, 0, 7.0 / 16, 9.0 / 16, 6.0 / 16, 9.0 / 16}
	return blockModel{
		boxes:     []Box{post},
		quads:     quads,
		shapeKey:  "sign:" + base + ":" + st.Props["rotation"],
		tex:       BlockTextures{Parts: [][6]*Texture{flat}, Extra: []*Texture{plank}},
		signFront: makeSignPlane(center.add(normal.scale(ht)), normal, 2*hw, 2*hh),
		signBack:  makeSignPlane(center.sub(normal.scale(ht)), normal.scale(-1), 2*hw, 2*hh),
	}, true
}
func signPlanks(base string) string {
	for _, suffix := range []string{"_wall_hanging_sign", "_hanging_sign", "_wall_sign", "_sign"} {
		if stem, ok := strings.CutSuffix(base, suffix); ok {
			if stem == "" || stem == "sign" {
				return "oak_planks"
			}
			return stem + "_planks"
		}
	}
	return "oak_planks"
}
func makeSignPlane(center, normal vec3, width, height float64) SignPlane {
	n, ok := normal.normalize()
	if !ok {
		return SignPlane{}
	}
	right := vec3{0, 1, 0}.cross(n)
	if r, ok := right.normalize(); ok {
		right = r
	}
	up := vec3{0, 1, 0}
	c := center.add(n.scale(0.0005))
	hw, hh := width/2, height/2
	return SignPlane{
		TL:    c.sub(right.scale(hw)).add(up.scale(hh)),
		TR:    c.add(right.scale(hw)).add(up.scale(hh)),
		BL:    c.sub(right.scale(hw)).sub(up.scale(hh)),
		Valid: true,
	}
}
func shadeForNormal(n vec3) float64 {
	switch faceIndexFromNormal(n) {
	case 0:
		return 0.86
	case 1:
		return 0.70
	case 2:
		return 1.0
	case 3:
		return 0.55
	case 4:
		return 0.94
	default:
		return 0.78
	}
}
