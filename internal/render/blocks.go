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

var embeddedVanillaStore = sync.OnceValue(func() *modres.Store {
	return modres.LoadModelFS(assets.MCModels, "mcmodels", "minecraft")
})

func vanillaStore() *modres.Store {
	if st := modres.VanillaStore(); st != nil {
		return st
	}
	return embeddedVanillaStore()
}

func buildBlockModel(st model.BlockState) blockModel {
	ns, base := splitBlockName(st.Name)
	if base == "" {
		return fallbackModel(st)
	}
	if ns == "minecraft" {
		if m, ok := jsonModel(vanillaStore(), ns, st, base); ok {
			return m
		}
		if modres.VanillaStore() != nil {
			if m, ok := jsonModel(embeddedVanillaStore(), ns, st, base); ok {
				return m
			}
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
	case base == "chest" || base == "trapped_chest" || base == "ender_chest" ||
		base == "copper_chest" || base == "exposed_copper_chest" || base == "weathered_copper_chest" || base == "oxidized_copper_chest":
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
