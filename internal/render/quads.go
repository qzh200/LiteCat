package render

import (
	"image"
	"math"
	"sort"
)

type Quad struct {
	Pts   [4][2]float64
	Tex   *Texture
	Shade float64
	AO    [4]uint8
	World [4][3]float64
	Text  *TextQuad
}
type TextQuad struct {
	Lines   [4]string
	Color   uint32 // 0xRRGGBB
	Glowing bool
}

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

const MaxProjectedQuads = 60_000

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
		maskBits := 0
		for _, m := range sh.Masks {
			maskBits += bitsCount8(m)
		}
		quadCount += maskBits + len(sh.Quads)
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
				tex := texSet.face(0, fi)
				if v.Water != nil && fi == 2 && bi == 0 {
					if rotated := waterFlowTurnsTex(int(v.Water.TopTurns)); rotated != nil {
						tex = rotated
					}
				}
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
		if v.Sign != nil && len(quads) < MaxProjectedQuads {
			emitSignText := func(plane SignPlane, label SignFaceText) []Quad {
				if !plane.Valid || !label.hasText() {
					return quads
				}
				tl := [3]float64{float64(v.X) + plane.TL[0], float64(v.Y) + plane.TL[1], float64(v.Z) + plane.TL[2]}
				tr := [3]float64{float64(v.X) + plane.TR[0], float64(v.Y) + plane.TR[1], float64(v.Z) + plane.TR[2]}
				bl := [3]float64{float64(v.X) + plane.BL[0], float64(v.Y) + plane.BL[1], float64(v.Z) + plane.BL[2]}
				right := vec3{tr[0] - tl[0], tr[1] - tl[1], tr[2] - tl[2]}
				up := vec3{tl[0] - bl[0], tl[1] - bl[1], tl[2] - bl[2]}
				normal := right.cross(up)
				center := vec3{tl[0], tl[1], tl[2]}.
					add(right.scale(0.5)).
					sub(up.scale(0.5))
				if proj.Perspective {
					toEye := vec3{proj.Eye[0], proj.Eye[1], proj.Eye[2]}.sub(center)
					if normal.dot(toEye) <= 1e-6 {
						return quads
					}
				} else if normal.dot(proj.Dir) <= 1e-6 {
					return quads
				}
				br := [3]float64{tr[0] + bl[0] - tl[0], tr[1] + bl[1] - tl[1], tr[2] + bl[2] - tl[2]}
				corners := [4][3]float64{bl, br, tr, tl}
				var q Quad
				q.Text = &TextQuad{Lines: label.Lines, Color: label.Color, Glowing: label.Glowing}
				for ci := range 4 {
					q.World[ci] = corners[ci]
					q.Pts[ci] = project(corners[ci][0], corners[ci][1], corners[ci][2])
				}
				if !quadInFront(proj, q.World) {
					return quads
				}
				if len(quads) >= MaxProjectedQuads {
					truncated = true
					return quads
				}
				return append(quads, q)
			}
			quads = emitSignText(shape.SignFront, v.Sign.Front)
			quads = emitSignText(shape.SignBack, v.Sign.Back)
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
