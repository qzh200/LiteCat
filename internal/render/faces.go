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

// corners are ordered texture BL, BR, TR, TL as seen from outside with the
// texture upright, so +X/-X faces are not mirrored and top-face textures put
// north at the image top.
var cubeFaces = [6]cubeFace{
	{facePosX, vec3{1, 0, 0}, 0.86, [4]vec3{{1, 0, 1}, {1, 0, 0}, {1, 1, 0}, {1, 1, 1}}},
	{faceNegX, vec3{-1, 0, 0}, 0.70, [4]vec3{{0, 0, 0}, {0, 0, 1}, {0, 1, 1}, {0, 1, 0}}},
	{facePosY, vec3{0, 1, 0}, 1.00, [4]vec3{{0, 1, 1}, {1, 1, 1}, {1, 1, 0}, {0, 1, 0}}},
	{faceNegY, vec3{0, -1, 0}, 0.55, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 0, 0}, {0, 0, 0}}},
	{facePosZ, vec3{0, 0, 1}, 0.94, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}},
	{faceNegZ, vec3{0, 0, -1}, 0.78, [4]vec3{{1, 0, 0}, {0, 0, 0}, {0, 1, 0}, {1, 1, 0}}},
}

// WireCubeDIP returns closed outlines of the camera-facing faces of the unit
// cube at world cell (x,y,z), in viewport DIPs. Used by UI overlays.
func (p Projection) WireCubeDIP(x, y, z int) [][][2]float64 {
	var out [][][2]float64
	center := vec3{float64(x) + 0.5, float64(y) + 0.5, float64(z) + 0.5}
	var toEye vec3
	if p.Perspective {
		toEye = vec3{p.Eye[0], p.Eye[1], p.Eye[2]}.sub(center)
	}
	for i := range cubeFaces {
		f := &cubeFaces[i]
		if p.Perspective {
			if f.dir.dot(toEye) <= 1e-6 {
				continue
			}
		} else if f.dir.dot(p.Dir) <= 1e-6 {
			continue
		}
		var loop [][2]float64
		front := true
		for ci := range 4 {
			c := f.corners[ci]
			wx, wy, wz := float64(x)+c[0], float64(y)+c[1], float64(z)+c[2]
			if p.Perspective {
				if _, _, zc := p.CameraSpace(wx, wy, wz); zc <= 0.02 {
					front = false
					break
				}
			}
			dx, dy := p.ProjectDIP(wx, wy, wz)
			loop = append(loop, [2]float64{dx, dy})
		}
		if !front {
			continue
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
			wx, wy, wz := float64(x)+c[0], float64(y)+c[1], float64(z)+c[2]
			if p.Perspective {
				if _, _, zc := p.CameraSpace(wx, wy, wz); zc <= 0.02 {
					return nil, false
				}
			}
			dx, dy := p.ProjectDIP(wx, wy, wz)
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
