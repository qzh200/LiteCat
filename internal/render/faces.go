package render

import "litecat/internal/model"

// cubeFace describes one face of a unit cube: its exposed-face mask bit,
// outward normal, shading factor and its four corners relative to the block's
// min corner (cyclic order).
type cubeFace struct {
	bit     uint8
	dir     vec3
	shade   float64
	corners [4]vec3
}

var cubeFaces = [6]cubeFace{
	{facePosX, vec3{1, 0, 0}, 0.83, [4]vec3{{1, 0, 0}, {1, 0, 1}, {1, 1, 1}, {1, 1, 0}}},
	{faceNegX, vec3{-1, 0, 0}, 0.62, [4]vec3{{0, 0, 1}, {0, 0, 0}, {0, 1, 0}, {0, 1, 1}}},
	{facePosY, vec3{0, 1, 0}, 1.00, [4]vec3{{0, 1, 0}, {1, 1, 0}, {1, 1, 1}, {0, 1, 1}}},
	{faceNegY, vec3{0, -1, 0}, 0.45, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 0, 0}, {0, 0, 0}}},
	{facePosZ, vec3{0, 0, 1}, 0.93, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}},
	{faceNegZ, vec3{0, 0, -1}, 0.72, [4]vec3{{1, 0, 0}, {0, 0, 0}, {0, 1, 0}, {1, 1, 0}}},
}

// WireCubeDIP returns closed outlines of the camera-facing faces of the unit
// cube at world cell (x,y,z), in viewport DIPs. Used by UI overlays.
func (p Projection) WireCubeDIP(x, y, z int) [][][2]float64 {
	var out [][][2]float64
	for i := range cubeFaces {
		f := &cubeFaces[i]
		if f.dir.dot(p.Dir) <= 1e-6 {
			continue
		}
		var loop [][2]float64
		for ci := range 4 {
			c := f.corners[ci]
			dx, dy := p.ProjectDIP(float64(x)+c[0], float64(y)+c[1], float64(z)+c[2])
			loop = append(loop, [2]float64{dx, dy})
		}
		loop = append(loop, loop[0])
		out = append(out, loop)
	}
	return out
}

// FaceQuadDIP returns the projected outline of a single block face with the
// given outward normal, in viewport DIPs. It returns false for a zero/invalid
// normal.
func (p Projection) FaceQuadDIP(x, y, z int, face model.Vec3) ([][2]float64, bool) {
	for i := range cubeFaces {
		f := &cubeFaces[i]
		if int(f.dir[0]) != face.X || int(f.dir[1]) != face.Y || int(f.dir[2]) != face.Z {
			continue
		}
		var loop [][2]float64
		for ci := range 4 {
			c := f.corners[ci]
			dx, dy := p.ProjectDIP(float64(x)+c[0], float64(y)+c[1], float64(z)+c[2])
			loop = append(loop, [2]float64{dx, dy})
		}
		return loop, true
	}
	return nil, false
}

// AxisDIP returns the on-screen DIP direction of a world axis unit vector.
func (p Projection) AxisDIP(axis int) (dx, dy float64) {
	switch axis {
	case 0:
		return p.Right[0], -p.Up[0]
	case 1:
		return p.Right[1], -p.Up[1]
	default:
		return p.Right[2], -p.Up[2]
	}
}
