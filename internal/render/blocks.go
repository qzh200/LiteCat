package render

import (
	"litecat/internal/model"
	"litecat/internal/modres"
	"math"
	"strconv"
	"strings"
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

func buildBlockModel(st model.BlockState) blockModel {
	ns, base := splitBlockName(st.Name)
	if base == "" {
		return fallbackModel(st)
	}
	store := modres.VanillaStore()
	if ns != "minecraft" {
		store = modres.Active()
	}
	if m, ok := jsonModel(store, ns, st, base); ok {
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
	return blockModel{quads: quads, shapeKey: "q:" + r.Key, tex: BlockTextures{Parts: [][6]*Texture{{}}, Extra: extra}}, true
}
func cubeModel(ns string, st model.BlockState, base string, r modres.BlockModel) (blockModel, bool) {
	var faces [6]*Texture
	var first *Texture
	for fi := range 6 {
		if r.Faces[fi] == "" {
			continue
		}
		tint, alpha := tintAlpha(st, base, r.FaceTint[fi])
		tex := refTexture(ns, r.Faces[fi], tint, alpha)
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
		m.boxes, m.fullOpaque = fullBoxes, opaqueFaces(base, faces)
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

var chestBases = map[string]bool{
	"chest": true, "trapped_chest": true, "ender_chest": true, "copper_chest": true,
	"exposed_copper_chest": true, "weathered_copper_chest": true, "oxidized_copper_chest": true,
}

func specialModel(st model.BlockState, base string) (blockModel, bool) {
	switch {
	case base == "water" || base == "bubble_column":
		return waterModel(st, base), true
	case base == "lava":
		return lavaModel(), true
	case chestBases[base]:
		return chestModel(st, base), true
	case base == "conduit":
		return conduitModel(), true
	case base == "decorated_pot":
		return decoratedPotModel(st), true
	case strings.HasSuffix(base, "_shulker_box"):
		return shulkerModel(st, base), true
	case base == "end_portal" || base == "end_gateway":
		return endPortalModel(), true
	case base == "barrier" || base == "light" || base == "structure_void" || base == "moving_piston":
		return blockModel{shapeKey: "hidden:" + base}, true
	case strings.HasSuffix(base, "_bed"):
		if m := bedModel(st, base); len(m.quads) > 0 {
			return m, true
		}
	case strings.HasSuffix(base, "_banner"):
		if m := bannerModel(st, base); len(m.quads) > 0 {
			return m, true
		}
	case base == "dragon_head" || base == "dragon_wall_head":
		return dragonHeadModel(st), true
	case strings.HasSuffix(base, "_head") || strings.HasSuffix(base, "_skull"):
		if m := skullModel(st, base); len(m.quads) > 0 {
			return m, true
		}
	case strings.HasSuffix(base, "_sign"):
		return signModel(st, base)
	}
	return blockModel{}, false
}
func fallbackModel(st model.BlockState) blockModel {
	_, base := splitBlockName(st.Name)
	tex := fallbackFaceTexture(st, base)
	faces := fillFaces(tex)
	boxes, key := shapeForState(st)
	m := blockModel{boxes: boxes, shapeKey: "fb:" + key, tex: BlockTextures{Parts: [][6]*Texture{faces}}}
	if isFullShape(boxes) {
		m.fullOpaque = opaqueFaces(base, faces)
	}
	return m
}
func fillFaces(tex *Texture) (faces [6]*Texture) {
	for i := range faces {
		faces[i] = tex
	}
	return
}
func waterLevel(st model.BlockState) int {
	n := 0
	for _, r := range strings.TrimSpace(st.Props["level"]) {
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
	level, h := waterLevel(st), 0.0
	alpha := uint8(180)
	if base == "bubble_column" {
		alpha = 165
	}
	still := loadOfficial("water_still", tintWater, alpha)
	if still == nil {
		return blockModel{}
	}
	h = waterHeightFromLevel(level)
	tex := still
	if level > 0 && base == "water" {
		if flow := waterFlowTexture(); flow != nil {
			tex = flow
		}
	}
	if h < 1-1e-6 {
		tex = cropResample(tex, 0, 0, 16, clampInt(int(math.Round(h*16)), 1, 16))
	}
	key := "water:" + base + ":" + strconv.Itoa(level)
	if tex != still && level == 0 {
		key = "water:" + base
	}
	faces := fillFaces(tex)
	return blockModel{boxes: []Box{{0, 0, 0, 1, h, 1}}, shapeKey: key, tex: BlockTextures{Parts: [][6]*Texture{faces}}}
}
func lavaModel() blockModel {
	faces := fillFaces(loadOfficial("lava_still", tintNone, 0))
	m := blockModel{boxes: fullBoxes, shapeKey: "lava", tex: BlockTextures{Parts: [][6]*Texture{faces}}}
	m.fullOpaque = opaqueFaces("lava", faces)
	return m
}

var faceShade = [6]float64{0.86, 0.70, 1.0, 0.55, 0.94, 0.78}

func shadeForNormal(n vec3) float64 { return faceShade[faceIndexFromNormal(n)] }
