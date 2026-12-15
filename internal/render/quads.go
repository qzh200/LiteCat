package render

import (
	"image"
	"math"
	"sort"
)

// Quad is one projected, camera-facing textured face ready for a GPU painter.
// Pts are viewport-relative DIP coordinates in BL, BR, TR, TL order, matching
// cubeFaces; AO uses the same corner order.
type Quad struct {
	Pts   [4][2]float64
	Tex   *Texture
	Shade float64
	AO    [4]uint8
	// World holds the 3D corners (BL, BR, TR, TL) so the screen-side
	// perspective projective transform stays exact.
	World [4][3]float64
}

// quadInFront reports whether any corner of a perspective quad is in front of
// the camera. Orthographic projections have no near plane.
func quadInFront(proj Projection, world [4][3]float64) bool {
	if !proj.Perspective {
		return true
	}
	for ci := range 4 {
		_, _, zc := proj.CameraSpace(world[ci][0], world[ci][1], world[ci][2])
		if zc > 1e-4 {
			return true
		}
	}
	return false
}

// MaxProjectedQuads caps the quads produced for one frame so huge schematics
// stay interactive; the caller can show a simplified-display hint.
const MaxProjectedQuads = 60_000

// ProjectQuads builds painter-sorted, projected textured faces for a scene.
// Voxels are sorted back-to-front by center depth, boxes within a voxel by
// box depth, and cross-sprite blocks emit their two diagonal planes. The
// second result reports whether the cap cut geometry off.
func ProjectQuads(scene *Scene, proj Projection) ([]Quad, bool) {
	if scene == nil || len(scene.Voxels) == 0 {
		return nil, false
	}
	quadCount := 0
	for i := range scene.Voxels {
		v := &scene.Voxels[i]
		if int(v.ShapeID) >= len(scene.Shapes) {
			continue
		}
		sh := &scene.Shapes[v.ShapeID]
		if sh.Cross {
			quadCount += 2
		} else {
			maskBits := 0
			for _, m := range sh.Masks {
				maskBits += bitsCount8(m)
			}
			quadCount += maskBits + len(sh.Quads)
		}
	}
	quads := make([]Quad, 0, min(quadCount, MaxProjectedQuads))

	type item struct {
		idx   int
		depth float64
	}
	items := make([]item, 0, len(scene.Voxels))
	cx, cy, cz := proj.Center[0], proj.Center[1], proj.Center[2]
	for i := range scene.Voxels {
		v := &scene.Voxels[i]
		dx := float64(v.X) + 0.5 - cx
		dy := float64(v.Y) + 0.5 - cy
		dz := float64(v.Z) + 0.5 - cz
		items = append(items, item{idx: i, depth: dx*proj.Dir[0] + dy*proj.Dir[1] + dz*proj.Dir[2]})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].depth == items[j].depth {
			return items[i].idx < items[j].idx
		}
		return items[i].depth < items[j].depth
	})

	var visible [6]int
	visibleCount := 0
	for fi := range cubeFaces {
		if cubeFaces[fi].dir.dot(proj.Dir) > 1e-6 {
			visible[visibleCount] = fi
			visibleCount++
		}
	}

	project := func(x, y, z float64) [2]float64 {
		dx, dy := proj.ProjectDIP(x, y, z)
		return [2]float64{dx, dy}
	}
	boxPoint := func(b Box, c vec3) vec3 {
		return vec3{
			b.X0 + (b.X1-b.X0)*c[0],
			b.Y0 + (b.Y1-b.Y0)*c[1],
			b.Z0 + (b.Z1-b.Z0)*c[2],
		}
	}

	type localPart struct {
		isQuad bool
		idx    int
		depth  float64
	}
	parts := make([]localPart, 0, 4)
	truncated := false
	for _, it := range items {
		v := &scene.Voxels[it.idx]
		if int(v.TexSet) >= len(scene.TexSets) {
			continue
		}
		shape := &scene.Shapes[v.ShapeID]
		texSet := &scene.TexSets[v.TexSet]
		if shape.Cross {
			tex := texSet.face(0, 4)
			if tex == nil {
				continue
			}
			for _, plane := range crossPlanes {
				var q Quad
				q.Tex = tex
				q.Shade = 0.96
				q.AO = [4]uint8{3, 3, 3, 3}
				for ci := range 4 {
					x, y, z := float64(v.X)+plane[ci][0], float64(v.Y)+plane[ci][1], float64(v.Z)+plane[ci][2]
					q.World[ci] = [3]float64{x, y, z}
					q.Pts[ci] = project(x, y, z)
				}
				if !quadInFront(proj, q.World) {
					continue
				}
				quads = append(quads, q)
				if len(quads) >= MaxProjectedQuads {
					truncated = true
					return quads, truncated
				}
			}
			continue
		}

		// Sort sub-boxes and flat model quads of one voxel back-to-front.
		parts = parts[:0]
		for bi := range shape.Boxes {
			if bi < len(shape.Masks) && shape.Masks[bi] == 0 {
				continue
			}
			b := shape.Boxes[bi]
			dx := float64(v.X) + (b.X0+b.X1)/2 - cx
			dy := float64(v.Y) + (b.Y0+b.Y1)/2 - cy
			dz := float64(v.Z) + (b.Z0+b.Z1)/2 - cz
			parts = append(parts, localPart{idx: bi, depth: dx*proj.Dir[0] + dy*proj.Dir[1] + dz*proj.Dir[2]})
		}
		for qi := range shape.Quads {
			mq := &shape.Quads[qi]
			var mx, my, mz float64
			for ci := range 4 {
				mx += mq.Pts[ci][0]
				my += mq.Pts[ci][1]
				mz += mq.Pts[ci][2]
			}
			dx := float64(v.X) + mx/4 - cx
			dy := float64(v.Y) + my/4 - cy
			dz := float64(v.Z) + mz/4 - cz
			parts = append(parts, localPart{isQuad: true, idx: qi, depth: dx*proj.Dir[0] + dy*proj.Dir[1] + dz*proj.Dir[2]})
		}
		if len(parts) > 1 {
			sort.SliceStable(parts, func(i, j int) bool {
				return parts[i].depth < parts[j].depth
			})
		}
		for _, part := range parts {
			if part.isQuad {
				mq := &shape.Quads[part.idx]
				tex := texSet.extra(int(mq.Tex))
				if tex == nil {
					continue
				}
				a := vec3{mq.Pts[1][0] - mq.Pts[0][0], mq.Pts[1][1] - mq.Pts[0][1], mq.Pts[1][2] - mq.Pts[0][2]}
				b := vec3{mq.Pts[3][0] - mq.Pts[0][0], mq.Pts[3][1] - mq.Pts[0][1], mq.Pts[3][2] - mq.Pts[0][2]}
				normal := a.cross(b)
				var wx, wy, wz float64
				for ci := range 4 {
					wx += float64(v.X) + mq.Pts[ci][0]
					wy += float64(v.Y) + mq.Pts[ci][1]
					wz += float64(v.Z) + mq.Pts[ci][2]
				}
				wx, wy, wz = wx/4, wy/4, wz/4
				if !mq.TwoSided {
					visibleQuad := normal.dot(proj.Dir) > 1e-6
					if proj.Perspective {
						toEye := vec3{proj.Eye[0] - wx, proj.Eye[1] - wy, proj.Eye[2] - wz}
						visibleQuad = normal.dot(toEye) > 1e-6
					}
					if !visibleQuad {
						continue
					}
				}
				var q Quad
				q.Tex = tex
				q.Shade = mq.Shade
				q.AO = [4]uint8{3, 3, 3, 3}
				for ci := range 4 {
					x := float64(v.X) + mq.Pts[ci][0]
					y := float64(v.Y) + mq.Pts[ci][1]
					z := float64(v.Z) + mq.Pts[ci][2]
					q.World[ci] = [3]float64{x, y, z}
					q.Pts[ci] = project(x, y, z)
				}
				if !quadInFront(proj, q.World) {
					continue
				}
				quads = append(quads, q)
				if len(quads) >= MaxProjectedQuads {
					truncated = true
					return quads, truncated
				}
				continue
			}
			bi := part.idx
			if bi >= len(shape.Masks) {
				continue
			}
			box := shape.Boxes[bi]
			mask := shape.Masks[bi]
			if mask == 0 {
				continue
			}
			partIdx := 0
			if bi < len(shape.BoxParts) {
				partIdx = int(shape.BoxParts[bi])
			}
			faceCount := 6
			if !proj.Perspective {
				faceCount = visibleCount
			}
			for vi := range faceCount {
				fi := vi
				if !proj.Perspective {
					fi = visible[vi]
				}
				if mask&(1<<uint(fi)) == 0 {
					continue
				}
				tex := texSet.face(partIdx, fi)
				if tex == nil {
					continue
				}
				f := &cubeFaces[fi]
				var q Quad
				q.Tex = tex
				q.Shade = f.shade
				var center vec3
				for ci := range 4 {
					if v.AO == ^uint64(0) {
						q.AO[ci] = 3
					} else {
						q.AO[ci] = uint8((v.AO >> (uint(fi)*8 + uint(ci)*2)) & 3)
					}
					c := boxPoint(box, f.corners[ci])
					x, y, z := float64(v.X)+c[0], float64(v.Y)+c[1], float64(v.Z)+c[2]
					q.World[ci] = [3]float64{x, y, z}
					q.Pts[ci] = project(x, y, z)
					center = center.add(vec3{x, y, z})
				}
				if proj.Perspective {
					center = center.scale(0.25)
					toEye := vec3{proj.Eye[0], proj.Eye[1], proj.Eye[2]}.sub(center)
					if f.dir.dot(toEye) <= 1e-6 {
						continue
					}
					if !quadInFront(proj, q.World) {
						continue
					}
				}
				quads = append(quads, q)
				if len(quads) >= MaxProjectedQuads {
					truncated = true
					return quads, truncated
				}
			}
		}
	}
	return quads, truncated
}

func bitsCount8(v uint8) int {
	n := 0
	for v != 0 {
		v &= v - 1
		n++
	}
	return n
}

// ShadedImage bakes face directional shading and corner ambient occlusion
// into a 16x16 RGBA tile for textured-quad drawing. ao is in BL, BR, TR, TL
// corner order; alpha is left untouched so cutout and translucent tiles keep
// their shapes.
func (t *Texture) ShadedImage(shade float64, ao [4]uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	aTL, aTR, aBL, aBR := float64(ao[3]), float64(ao[2]), float64(ao[0]), float64(ao[1])
	for y := range 16 {
		vc := (float64(y) + 0.5) / 16
		for x := range 16 {
			uc := (float64(x) + 0.5) / 16
			c := t.Pix[y*16+x]
			off := img.PixOffset(x, y)
			if c.A == 0 {
				continue
			}
			top := aTL + uc*(aTR-aTL)
			bottom := aBL + uc*(aBR-aBL)
			ai := int(math.Round(top + vc*(bottom-top)))
			if ai < 0 {
				ai = 0
			} else if ai > 3 {
				ai = 3
			}
			k := shade * aoFactor[ai]
			img.Pix[off] = clampColor(float64(c.R) * k)
			img.Pix[off+1] = clampColor(float64(c.G) * k)
			img.Pix[off+2] = clampColor(float64(c.B) * k)
			img.Pix[off+3] = c.A
		}
	}
	return img
}
