package render

import (
	"litecat/internal/model"
	"math"
)

const (
	facePosX uint8 = 1 << iota
	faceNegX
	facePosY
	faceNegY
	facePosZ
	faceNegZ
)

var faceDirs = [6]model.Vec3{
	{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1},
}

type Voxel struct {
	X, Y, Z int
	TexSet  uint32
	ShapeID uint32
	AO      uint64
	Sign    *VoxelSign
	Water   *VoxelWater
}
type VoxelWater struct {
	TopTurns uint8
}
type SignFaceText struct {
	Lines   [4]string
	Color   uint32 // 0xRRGGBB
	Glowing bool
}

func (t *SignFaceText) hasText() bool {
	for _, line := range t.Lines {
		if line != "" {
			return true
		}
	}
	return false
}

type VoxelSign struct {
	Front SignFaceText
	Back  SignFaceText
}
type BlockTextures struct {
	Parts [][6]*Texture
	Extra []*Texture
}

func (bt *BlockTextures) face(part, face int) *Texture {
	if part < 0 || part >= len(bt.Parts) {
		return nil
	}
	f := &bt.Parts[part]
	if face < 0 || face >= 6 {
		return nil
	}
	return f[face]
}
func (bt *BlockTextures) extra(i int) *Texture {
	if i < 0 || i >= len(bt.Extra) {
		return nil
	}
	return bt.Extra[i]
}

type SceneEntity struct {
	ID     string
	Pos    [3]float64 // world position (feet)
	Region int
	Index  int
}

type Scene struct {
	Bounds            model.Bounds
	Voxels            []Voxel
	TexSets           []BlockTextures
	Shapes            []Shape
	Truncated         bool
	Entities          []SceneEntity
	EntitiesTruncated bool
}

const MaxSceneVoxels = 300_000
const MaxSceneEntities = 4_000
const maxAOBlocks = 4_000_000

type LayerFilter struct {
	Enabled    bool
	YMin, YMax int // inclusive world Y
}

func (f LayerFilter) allows(y int) bool {
	if !f.Enabled {
		return true
	}
	return y >= f.YMin && y <= f.YMax
}

type gridKey struct{ x, y, z int32 }
type waterCell struct {
	level  int
	height float64
}

func BuildScene(doc *model.Document, filter LayerFilter) *Scene {
	scene := &Scene{}
	if doc == nil {
		return scene
	}
	scene.Bounds = doc.Bounds()
	if !scene.Bounds.Valid {
		return scene
	}
	docBounds := scene.Bounds
	type blockInfo struct {
		boxes      []Box
		quads      []ModelQuad
		shapeKey   string
		fullOpaque bool
		texSet     uint32
		signFront  SignPlane
		signBack   SignPlane
	}
	texIndex := map[string]uint32{}
	infoCache := map[string]*blockInfo{}
	infoFor := func(st model.BlockState) *blockInfo {
		key := st.Key()
		if info, ok := infoCache[key]; ok {
			return info
		}
		model := buildBlockModel(st)
		info := &blockInfo{
			boxes:      model.boxes,
			quads:      model.quads,
			shapeKey:   model.shapeKey,
			fullOpaque: model.fullOpaque,
			signFront:  model.signFront,
			signBack:   model.signBack,
		}
		if ts, ok := texIndex[key]; ok {
			info.texSet = ts
		} else {
			tsID := uint32(len(scene.TexSets))
			texIndex[key] = tsID
			scene.TexSets = append(scene.TexSets, model.tex)
			info.texSet = tsID
		}
		infoCache[key] = info
		return info
	}
	opaque := make(map[gridKey]struct{}, 4096)
	water := map[gridKey]waterCell{}
	aoEnabled := true
	scanned := 0
scanOpaque:
	for _, r := range doc.Regions {
		if r.Volume() == 0 {
			continue
		}
		for y := range r.Size.Y {
			wy := r.Origin.Y + y
			if !filter.allows(wy) {
				continue
			}
			for z := range r.Size.Z {
				for x := range r.Size.X {
					st := r.StateAt(x, y, z)
					if st.IsAir() {
						continue
					}
					if ns, base := splitBlockName(st.Name); ns == "minecraft" && base == "water" {
						lvl := waterLevel(st)
						water[gridKey{int32(r.Origin.X + x), int32(wy), int32(r.Origin.Z + z)}] = waterCell{
							level:  lvl,
							height: waterHeightFromLevel(lvl),
						}
					}
					scanned++
					if scanned > maxAOBlocks {
						aoEnabled = false
						break scanOpaque
					}
					if infoFor(st).fullOpaque {
						opaque[gridKey{int32(r.Origin.X + x), int32(wy), int32(r.Origin.Z + z)}] = struct{}{}
					}
				}
			}
		}
	}
	if !aoEnabled {
		opaque = nil
		water = nil
	}
	documentBlock := func(w model.Vec3) (model.BlockState, bool) {
		for _, r := range doc.Regions {
			if !r.ContainsWorld(w) {
				continue
			}
			st, _ := r.StateAtWorld(w)
			if !st.IsAir() {
				return st, true
			}
		}
		return model.BlockState{}, false
	}
	neighborOpaque := func(w model.Vec3) bool {
		if opaque != nil {
			_, ok := opaque[gridKey{int32(w.X), int32(w.Y), int32(w.Z)}]
			return ok
		}
		if filter.allows(w.Y) && docBounds.Contains(w) {
			if nst, ok := documentBlock(w); ok {
				return infoFor(nst).fullOpaque
			}
		}
		return false
	}
	waterAt := func(w model.Vec3) (waterCell, bool) {
		if water != nil {
			wc, ok := water[gridKey{int32(w.X), int32(w.Y), int32(w.Z)}]
			return wc, ok
		}
		if !filter.allows(w.Y) || !docBounds.Contains(w) {
			return waterCell{}, false
		}
		if nst, ok := documentBlock(w); ok {
			if ns, base := splitBlockName(nst.Name); ns == "minecraft" && base == "water" {
				lvl := waterLevel(nst)
				return waterCell{level: lvl, height: waterHeightFromLevel(lvl)}, true
			}
		}
		return waterCell{}, false
	}
	shapeIndex := map[string]uint32{}
	truncated := false
scan:
	for _, r := range doc.Regions {
		if r.Volume() == 0 {
			continue
		}
		for y := range r.Size.Y {
			wy := r.Origin.Y + y
			if !filter.allows(wy) {
				continue
			}
			for z := range r.Size.Z {
				for x := range r.Size.X {
					st := r.StateAt(x, y, z)
					if st.IsAir() {
						continue
					}
					info := infoFor(st)
					if len(info.boxes) == 0 && len(info.quads) == 0 {
						continue
					}
					isWater := false
					if ns, base := splitBlockName(st.Name); ns == "minecraft" && base == "water" {
						isWater = true
					}
					world := model.Vec3{X: r.Origin.X + x, Y: wy, Z: r.Origin.Z + z}
					var signLabel *VoxelSign
					if (info.signFront.Valid || info.signBack.Valid) && len(r.BlockEntities) > 0 {
						if ent := r.BlockEntityAt(x, y, z); ent != nil && ent.Sign != nil {
							signLabel = signVoxelLabel(ent.Sign)
						}
					}
					masks := make([]uint8, len(info.boxes))
					any := len(info.quads) > 0
					var aoBits uint64
					for bi, box := range info.boxes {
						var mask uint8
						boxAO := uint64(0)
						if isWater {
							for fi, d := range faceDirs {
								onBoundary := (fi == 0 && box.X1 >= 1) || (fi == 1 && box.X0 <= 0) ||
									(fi == 2 && box.Y1 >= 1) || (fi == 3 && box.Y0 <= 0) ||
									(fi == 4 && box.Z1 >= 1) || (fi == 5 && box.Z0 <= 0)
								if onBoundary && neighborOpaque(world.Add(d)) {
									continue
								}
								hide := false
								if nw, ok := waterAt(world.Add(d)); ok {
									switch fi {
									case 2, 3:
										hide = true
									default:
										hide = nw.height >= box.Y1-1e-6
									}
								}
								if !hide {
									mask |= 1 << uint(fi)
								}
							}
							masks[bi] = mask
							aoBits = ^uint64(0)
							if mask != 0 {
								any = true
							}
							continue
						}
						for fi, d := range faceDirs {
							onBoundary := (fi == 0 && box.X1 >= 1) || (fi == 1 && box.X0 <= 0) ||
								(fi == 2 && box.Y1 >= 1) || (fi == 3 && box.Y0 <= 0) ||
								(fi == 4 && box.Z1 >= 1) || (fi == 5 && box.Z0 <= 0)
							visible := true
							if onBoundary {
								nw := world.Add(d)
								if neighborOpaque(nw) {
									visible = false
								}
							}
							if visible {
								mask |= 1 << uint(fi)
								if opaque != nil && onBoundary {
									boxAO |= uint64(faceAO(opaque, world, fi, box)) << (uint(fi) * 8)
								} else {
									boxAO |= uint64(0xFF) << (uint(fi) * 8)
								}
							}
						}
						masks[bi] = mask
						if isFullShape(info.boxes) {
							aoBits = boxAO
						} else {
							aoBits = ^uint64(0)
						}
						if mask != 0 {
							any = true
						}
					}
					if !any {
						continue
					}
					shapeKeyStr := info.shapeKey + ":" + string(masks)
					shapeID, ok := shapeIndex[shapeKeyStr]
					if !ok {
						shapeID = uint32(len(scene.Shapes))
						shapeIndex[shapeKeyStr] = shapeID
						scene.Shapes = append(scene.Shapes, Shape{
							Key:       info.shapeKey,
							Boxes:     append([]Box(nil), info.boxes...),
							Masks:     append([]uint8(nil), masks...),
							Quads:     append([]ModelQuad(nil), info.quads...),
							SignFront: info.signFront,
							SignBack:  info.signBack,
						})
					}
					var waterInfo *VoxelWater
					if isWater {
						lvl := waterLevel(st)
						if lvl >= 1 && lvl <= 7 {
							if turns := waterFlowTurns(world, lvl, waterAt); turns != 0 {
								waterInfo = &VoxelWater{TopTurns: turns}
							}
						}
					}
					scene.Voxels = append(scene.Voxels, Voxel{
						X: world.X, Y: world.Y, Z: world.Z,
						TexSet:  info.texSet,
						ShapeID: shapeID,
						AO:      aoBits,
						Sign:    signLabel,
						Water:   waterInfo,
					})
					if len(scene.Voxels) >= MaxSceneVoxels {
						truncated = true
						break scan
					}
				}
			}
		}
	}
	scene.Truncated = truncated
	for ri, r := range doc.Regions {
		for ei, e := range r.Entities {
			if e == nil {
				continue
			}
			wy := float64(r.Origin.Y) + e.Pos[1]
			if filter.Enabled {
				if by := int(math.Floor(wy)); by < filter.YMin || by > filter.YMax {
					continue
				}
			}
			if len(scene.Entities) >= MaxSceneEntities {
				scene.EntitiesTruncated = true
				break
			}
			scene.Entities = append(scene.Entities, SceneEntity{
				ID:     e.ID,
				Pos:    [3]float64{float64(r.Origin.X) + e.Pos[0], wy, float64(r.Origin.Z) + e.Pos[2]},
				Region: ri,
				Index:  ei,
			})
		}
		if scene.EntitiesTruncated {
			break
		}
	}
	return scene
}
func waterFlowTurns(world model.Vec3, level int, waterAt func(model.Vec3) (waterCell, bool)) uint8 {
	dirs := [4]model.Vec3{{Z: -1}, {X: 1}, {Z: 1}, {X: -1}}
	best := level
	bestDir := -1
	for i, d := range dirs {
		wc, ok := waterAt(world.Add(d))
		if !ok {
			continue
		}
		nl := wc.level
		if nl >= 8 {
			nl = 0
		}
		if nl < best {
			best = nl
			bestDir = i
		}
	}
	if bestDir < 0 {
		return 0
	}
	return uint8(bestDir)
}
func signVoxelLabel(sign *model.SignData) *VoxelSign {
	front := signFaceLabel(sign.Front)
	back := signFaceLabel(sign.Back)
	if !front.hasText() && !back.hasText() {
		return nil
	}
	return &VoxelSign{Front: front, Back: back}
}
func signFaceLabel(face model.SignText) SignFaceText {
	var out SignFaceText
	for i := range 4 {
		out.Lines[i] = model.SignMessageText(face.Lines[i])
	}
	out.Color = signColorRGB(face.Color)
	out.Glowing = face.Glowing
	return out
}
func faceAO(opaque map[gridKey]struct{}, world model.Vec3, fi int, box Box) uint8 {
	var t1, t2 int
	switch fi {
	case 0, 1:
		t1, t2 = 1, 2
	case 2, 3:
		t1, t2 = 0, 2
	default:
		t1, t2 = 0, 1
	}
	minmax := [3][2]float64{{box.X0, box.X1}, {box.Y0, box.Y1}, {box.Z0, box.Z1}}
	if minmax[t1][0] > 1e-6 || minmax[t1][1] < 1-1e-6 ||
		minmax[t2][0] > 1e-6 || minmax[t2][1] < 1-1e-6 {
		return 0xFF
	}
	front := [3]int{world.X + faceDirs[fi].X, world.Y + faceDirs[fi].Y, world.Z + faceDirs[fi].Z}
	has := func(p [3]int) int {
		if _, ok := opaque[gridKey{int32(p[0]), int32(p[1]), int32(p[2])}]; ok {
			return 1
		}
		return 0
	}
	corners := cubeFaces[fi].corners
	var packed uint8
	for ci := range 4 {
		c := corners[ci]
		var d1, d2 [3]int
		if c[t1] > 0.5 {
			d1[t1] = 1
		} else {
			d1[t1] = -1
		}
		if c[t2] > 0.5 {
			d2[t2] = 1
		} else {
			d2[t2] = -1
		}
		side1 := [3]int{front[0] + d1[0], front[1] + d1[1], front[2] + d1[2]}
		side2 := [3]int{front[0] + d2[0], front[1] + d2[1], front[2] + d2[2]}
		corner := [3]int{front[0] + d1[0] + d2[0], front[1] + d1[1] + d2[1], front[2] + d1[2] + d2[2]}
		o1, o2, oc := has(side1), has(side2), has(corner)
		ao := 3 - (o1 + o2 + oc)
		if o1 == 1 && o2 == 1 {
			ao = 0
		}
		packed |= uint8(ao) << (2 * ci)
	}
	return packed
}
