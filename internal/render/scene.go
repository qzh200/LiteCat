package render

import "litecat/internal/model"

// Face mask bits stored on each Scene voxel.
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

// Voxel is one visible candidate block in a scene.
type Voxel struct {
	X, Y, Z int // world block coordinates
	Color   RGBA
	Faces   uint8 // exposed faces (see facePosX…)
}

// Scene is a culled snapshot of visible blocks for one document revision and
// layer range. Bounds is always the full document bounds so the camera stays
// stable when the layer range changes.
type Scene struct {
	Bounds    model.Bounds
	Voxels    []Voxel
	Truncated bool
}

// MaxSceneVoxels bounds memory and frame time on huge schematics.
const MaxSceneVoxels = 300_000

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

// BuildScene culls fully enclosed blocks and computes exposed faces for the
// current layer filter. A block face is exposed when the neighbor is empty,
// transparent, outside the layer range, or outside every region.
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
	for _, r := range doc.Regions {
		if r.Volume() == 0 {
			continue
		}
	}

	colorCache := make(map[string]RGBA, 64)
	colorOf := func(st model.BlockState) RGBA {
		key := st.Key()
		if c, ok := colorCache[key]; ok {
			return c
		}
		c := StateColor(st)
		colorCache[key] = c
		return c
	}
	// documentBlock looks through overlapping regions for a non-air block.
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
					pidx := r.StateIndexAt(x, y, z)
					st := r.StateOf(pidx)
					if st.IsAir() {
						continue
					}
					world := model.Vec3{X: r.Origin.X + x, Y: wy, Z: r.Origin.Z + z}
					faces := uint8(0)
					for fi, d := range faceDirs {
						nw := world.Add(d)
						if !filter.allows(nw.Y) {
							faces |= 1 << uint(fi)
							continue
						}
						if !docBounds.Contains(nw) {
							faces |= 1 << uint(fi)
							continue
						}
						nst, ok := documentBlock(nw)
						if !ok {
							faces |= 1 << uint(fi)
							continue
						}
						if colorOf(nst).A < 245 {
							faces |= 1 << uint(fi)
						}
					}
					if faces == 0 {
						continue
					}
					scene.Voxels = append(scene.Voxels, Voxel{
						X: world.X, Y: world.Y, Z: world.Z,
						Color: colorOf(st),
						Faces: faces,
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
