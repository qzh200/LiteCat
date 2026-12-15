package render

import "litecat/internal/model"

// Face mask bits stored on each Shape box.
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

// Voxel is one visible block referencing a shared shape instance and texture
// set in the Scene. AO packs four 2-bit ambient-occlusion levels per face
// (bits 2*(face*4+corner)), matching cubeFaces corner order.
type Voxel struct {
	X, Y, Z int
	TexSet  uint32
	ShapeID uint32
	AO      uint64
}

// BlockTextures holds the textures used by one block state. Parts[0] is the
// default six-face cube set; later parts are extra per-box face sets (lever
// base/handle, ladder faces). Extra holds standalone tiles for ModelQuads.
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

// Scene is a culled snapshot of visible blocks for one document revision and
// layer filter. Bounds is always the full document bounds so the camera stays
// stable when a layer filter changes.
type Scene struct {
	Bounds    model.Bounds
	Voxels    []Voxel
	TexSets   []BlockTextures
	Shapes    []Shape
	Truncated bool
}

// MaxSceneVoxels bounds memory and frame time on huge schematics.
const MaxSceneVoxels = 300_000

// maxAOBlocks caps the occupancy prepass for ambient occlusion so giant
// schematics still open quickly (AO falls back to flat face lighting).
const maxAOBlocks = 4_000_000

// LayerFilter restricts visible and pickable blocks to a world-Y range.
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

// BuildScene culls hidden faces and interns shapes/textures for the current
// layer filter. Non-full blocks (slabs, stairs, carpets, …) only cull boundary
// faces against full opaque cubes, so their extra geometry stays visible.
// Full-cube faces get classic voxel corner ambient occlusion from the opaque
// occupancy of the visible layer range.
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
		boxParts   []uint8
		quads      []ModelQuad
		shapeKey   string
		fullOpaque bool
		cross      bool
		texSet     uint32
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
			boxParts:   model.boxParts,
			quads:      model.quads,
			shapeKey:   model.shapeKey,
			fullOpaque: model.fullOpaque,
			cross:      model.cross,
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

	// Occupancy prepass for face culling and corner AO. Only blocks inside the
	// active layer filter count, so slicing a layer also removes its shadows.
	opaque := make(map[gridKey]struct{}, 4096)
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
					if !info.cross && len(info.boxes) == 0 && len(info.quads) == 0 {
						continue
					}
					world := model.Vec3{X: r.Origin.X + x, Y: wy, Z: r.Origin.Z + z}
					if info.cross {
						shapeID, ok := shapeIndex["cross"]
						if !ok {
							shapeID = uint32(len(scene.Shapes))
							shapeIndex["cross"] = shapeID
							scene.Shapes = append(scene.Shapes, Shape{Key: "cross", Cross: true})
						}
						scene.Voxels = append(scene.Voxels, Voxel{
							X: world.X, Y: world.Y, Z: world.Z,
							TexSet: info.texSet, ShapeID: shapeID, AO: ^uint64(0),
						})
						if len(scene.Voxels) >= MaxSceneVoxels {
							truncated = true
							break scan
						}
						continue
					}
					masks := make([]uint8, len(info.boxes))
					any := len(info.quads) > 0
					var aoBits uint64
					for bi, box := range info.boxes {
						var mask uint8
						boxAO := uint64(0)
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
						// Only full-size boxes use cell-aligned AO; sub-boxes keep flat light.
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
							Key:      info.shapeKey,
							Boxes:    append([]Box(nil), info.boxes...),
							Masks:    append([]uint8(nil), masks...),
							BoxParts: append([]uint8(nil), info.boxParts...),
							Quads:    append([]ModelQuad(nil), info.quads...),
						})
					}
					scene.Voxels = append(scene.Voxels, Voxel{
						X: world.X, Y: world.Y, Z: world.Z,
						TexSet:  info.texSet,
						ShapeID: shapeID,
						AO:      aoBits,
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
	return scene
}

// faceAO computes packed 2-bit corner occlusion for one boundary face of a
// full-extent box face. It returns 0xFF (no occlusion) for partial faces.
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
