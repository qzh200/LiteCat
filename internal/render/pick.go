package render

import (
	"math"

	"litecat/internal/model"
)

// Hit is a picked block from a ray cast.
type Hit struct {
	Region int
	Local  model.Vec3
	World  model.Vec3
	Face   model.Vec3 // outward normal of the face the ray entered, zero if inside
	Dist   float64
	State  model.BlockState
	Pidx   uint32
}

const (
	entryNudge   = 1e-4
	axisEpsilon  = 1e-9
	maxPickSteps = 1_000_000
)

// PickAtDIP casts a ray through a viewport DIP coordinate and picks the first
// non-air block. It follows LitematicaViewer's Amanatides & Woo traversal:
// exact grid stepping rather than fixed-step sampling, with entry nudging so
// axis-aligned rays at cell boundaries pick the cell inside the box.
func PickAtDIP(doc *model.Document, proj Projection, dipX, dipY float64, filter LayerFilter) (Hit, bool) {
	if doc == nil {
		return Hit{}, false
	}
	origin, dir, ok := proj.RayFromDIP(dipX, dipY)
	if !ok {
		return Hit{}, false
	}
	return Pick(doc, origin, dir, 1e9, filter)
}

// Pick casts a ray in world space.
func Pick(doc *model.Document, origin, dir vec3, maxDist float64, filter LayerFilter) (Hit, bool) {
	if doc == nil || maxDist <= 0 {
		return Hit{}, false
	}
	dir, ok := dir.normalize()
	if !ok {
		return Hit{}, false
	}
	bounds := doc.Bounds()
	if !bounds.Valid {
		return Hit{}, false
	}
	minY, maxY := bounds.Min.Y, bounds.Max.Y
	if filter.Enabled {
		if filter.YMin > minY {
			minY = filter.YMin
		}
		if filter.YMax < maxY {
			maxY = filter.YMax
		}
		if minY > maxY {
			return Hit{}, false
		}
	}
	lo := vec3{float64(bounds.Min.X), float64(minY), float64(bounds.Min.Z)}
	hi := vec3{float64(bounds.Max.X + 1), float64(maxY + 1), float64(bounds.Max.Z + 1)}

	// Slab intersection with the (layer-clipped) document box.
	entry := 0.0
	entryAxis := -1
	exit := math.Inf(1)
	for axis := range 3 {
		o := origin[axis]
		d := dir[axis]
		if math.Abs(d) < axisEpsilon {
			if o < lo[axis] || o >= hi[axis] {
				return Hit{}, false
			}
			continue
		}
		near := (lo[axis] - o) / d
		far := (hi[axis] - o) / d
		if near > far {
			near, far = far, near
		}
		if near > entry {
			entry = near
			entryAxis = axis
		}
		if far < exit {
			exit = far
		}
		if entry > exit {
			return Hit{}, false
		}
	}
	if exit < 0 || entry > maxDist {
		return Hit{}, false
	}
	if entry < 0 {
		entry = 0
	}

	point := origin.add(dir.scale(entry))
	if entry > 0 {
		point = point.add(dir.scale(entryNudge))
	}
	cx := int(math.Floor(point[0]))
	cy := int(math.Floor(point[1]))
	cz := int(math.Floor(point[2]))
	cell := [3]int{cx, cy, cz}

	var step [3]int
	var tDelta, tMax [3]float64
	for axis := range 3 {
		d := dir[axis]
		switch {
		case d > 0:
			step[axis] = 1
			tDelta[axis] = 1 / d
			tMax[axis] = (float64(cell[axis]+1) - point[axis]) * tDelta[axis]
		case d < 0:
			step[axis] = -1
			tDelta[axis] = -1 / d
			tMax[axis] = (point[axis] - float64(cell[axis])) * tDelta[axis]
		default:
			step[axis] = 0
			tDelta[axis] = math.Inf(1)
			tMax[axis] = math.Inf(1)
		}
	}

	var face [3]int
	if entryAxis >= 0 {
		if dir[entryAxis] > 0 {
			face[entryAxis] = -1
		} else {
			face[entryAxis] = 1
		}
	}
	faceVec := vec3{float64(face[0]), float64(face[1]), float64(face[2])}
	t := entry
	minCell := [3]int{bounds.Min.X, minY, bounds.Min.Z}
	maxCell := [3]int{bounds.Max.X, maxY, bounds.Max.Z}

	inBox := func() bool {
		return cell[0] >= minCell[0] && cell[0] <= maxCell[0] &&
			cell[1] >= minCell[1] && cell[1] <= maxCell[1] &&
			cell[2] >= minCell[2] && cell[2] <= maxCell[2]
	}
	if !inBox() {
		return Hit{}, false
	}
	world := model.Vec3{X: cell[0], Y: cell[1], Z: cell[2]}
	for steps := 0; steps < maxPickSteps; steps++ {
		if filter.allows(world.Y) {
			for ri, r := range doc.Regions {
				if !r.ContainsWorld(world) {
					continue
				}
				local, _ := r.LocalOfWorld(world)
				st := r.StateAt(local.X, local.Y, local.Z)
				if st.IsAir() {
					continue
				}
				return Hit{
					Region: ri,
					Local:  local,
					World:  world,
					Face:   model.Vec3{X: int(faceVec[0]), Y: int(faceVec[1]), Z: int(faceVec[2])},
					Dist:   t,
					State:  st,
					Pidx:   r.StateIndexAt(local.X, local.Y, local.Z),
				}, true
			}
		}
		// Step to the nearest cell boundary (ties resolve X, then Y, then Z).
		axis := 0
		if tMax[1] <= tMax[0] && tMax[1] <= tMax[2] {
			axis = 1
		} else if tMax[2] < tMax[0] && tMax[2] < tMax[1] {
			axis = 2
		}
		next := tMax[axis]
		tMax[axis] += tDelta[axis]
		cell[axis] += step[axis]
		world = model.Vec3{X: cell[0], Y: cell[1], Z: cell[2]}
		faceVec = vec3{}
		faceVec[axis] = float64(-step[axis])
		t = entry + next
		if t > maxDist || !inBox() {
			return Hit{}, false
		}
	}
	return Hit{}, false
}

// WorldRayFromHit returns the ray origin/direction helper used by tests: it
// wraps Projection.RayFromDIP in a public form.
func WorldRayFromDIP(proj Projection, dipX, dipY float64) (origin, dir [3]float64, ok bool) {
	o, d, ok := proj.RayFromDIP(dipX, dipY)
	if !ok {
		return origin, dir, false
	}
	return [3]float64(o), [3]float64(d), true
}
