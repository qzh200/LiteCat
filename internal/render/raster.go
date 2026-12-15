package render

import (
	"image"
	"math"
	"sort"

	"litecat/internal/model"
)

// RenderOptions controls optional scene dressing.
type RenderOptions struct {
	DrawGrid  bool
	DrawEdges bool
}

// DefaultRenderOptions keeps the canvas clean; textures and shading provide
// block detail, like the reference viewer.
func DefaultRenderOptions() RenderOptions {
	return RenderOptions{DrawGrid: false, DrawEdges: false}
}

// Frame is one rendered viewport image and its projection for overlays/picking.
type Frame struct {
	Image       *image.RGBA
	Projection  Projection
	BlocksDrawn int
	FacesDrawn  int
	Truncated   bool
}

type point struct{ x, y float64 }

// quad is one textured face ready for rasterization. pts order is bottom-left,
// bottom-right, top-right, top-left, matching cubeFaces corner order; depths
// and AO levels use the same corner order.
type quad struct {
	pts         [4]point
	depths      [4]float64
	tex         *Texture
	shade       float64
	ao          [4]uint8
	translucent bool
}

type pendingQuad struct {
	q     quad
	depth float64
}

type rasterTarget struct {
	img  *image.RGBA
	zbuf []float64
	w, h int
}

// aoFactor maps the 0..3 voxel corner occlusion level to a light multiplier.
var aoFactor = [4]float64{0.56, 0.72, 0.87, 1.0}

// Render draws scene from the camera into a transparent RGBA image with the
// requested DIP size and device pixel scale. Opaque geometry uses a depth
// buffer; translucent faces are alpha blended back-to-front after it.
func Render(scene *Scene, cam Camera, dipW, dipH int, pixelScale float64, opts RenderOptions) Frame {
	if dipW <= 0 {
		dipW = 1
	}
	if dipH <= 0 {
		dipH = 1
	}
	if pixelScale <= 0 {
		pixelScale = 1
	}
	var bounds model.Bounds
	if scene != nil {
		bounds = scene.Bounds
	}
	proj := BuildProjection(bounds, cam, dipW, dipH, pixelScale)
	img := image.NewRGBA(image.Rect(0, 0, proj.Width, proj.Height))
	frame := Frame{Image: img, Projection: proj}
	if scene == nil {
		return frame
	}
	frame.Truncated = scene.Truncated
	if opts.DrawGrid && bounds.Valid && proj.Dir[1] > 0.04 {
		drawFloorGrid(img, proj, bounds)
	}

	target := rasterTarget{
		img:  img,
		zbuf: make([]float64, proj.Width*proj.Height),
		w:    proj.Width,
		h:    proj.Height,
	}
	for i := range target.zbuf {
		target.zbuf[i] = math.Inf(-1)
	}

	var visible [6]int
	visibleCount := 0
	for fi := range cubeFaces {
		if cubeFaces[fi].dir.dot(proj.Dir) > 1e-6 {
			visible[visibleCount] = fi
			visibleCount++
		}
	}

	boxPoint := func(b Box, c vec3) vec3 {
		return vec3{
			b.X0 + (b.X1-b.X0)*c[0],
			b.Y0 + (b.Y1-b.Y0)*c[1],
			b.Z0 + (b.Z1-b.Z0)*c[2],
		}
	}
	makeQuad := func(worldX, worldY, worldZ float64, pts3 [4]vec3, tex *Texture, shade float64, ao [4]uint8) quad {
		var q quad
		q.tex = tex
		q.shade = shade
		q.ao = ao
		q.translucent = tex.Translucent
		for ci := range 4 {
			px, py, depth := proj.Project(worldX+pts3[ci][0], worldY+pts3[ci][1], worldZ+pts3[ci][2])
			q.pts[ci] = point{px, py}
			q.depths[ci] = depth
		}
		return q
	}
	quadDepth := func(q quad) float64 {
		return (q.depths[0] + q.depths[1] + q.depths[2] + q.depths[3]) * 0.25
	}

	var pending []pendingQuad
	for _, v := range scene.Voxels {
		if int(v.ShapeID) >= len(scene.Shapes) || int(v.TexSet) >= len(scene.TexSets) {
			continue
		}
		shape := &scene.Shapes[v.ShapeID]
		texSet := scene.TexSets[v.TexSet]
		frame.BlocksDrawn++
		if shape.Cross {
			tex := texSet.face(0, 4)
			if tex == nil {
				continue
			}
			var fullAO [4]uint8 = [4]uint8{3, 3, 3, 3}
			for _, plane := range crossPlanes {
				q := makeQuad(float64(v.X), float64(v.Y), float64(v.Z), plane, tex, 0.96, fullAO)
				if q.translucent {
					pending = append(pending, pendingQuad{q: q, depth: quadDepth(q)})
				} else {
					target.rasterOpaque(&q)
					frame.FacesDrawn++
				}
			}
			continue
		}
		for bi := range shape.Boxes {
			box := shape.Boxes[bi]
			mask := shape.Masks[bi]
			if mask == 0 {
				continue
			}
			partIdx := 0
			if bi < len(shape.BoxParts) {
				partIdx = int(shape.BoxParts[bi])
			}
			for vi := range visibleCount {
				fi := visible[vi]
				if mask&(1<<uint(fi)) == 0 {
					continue
				}
				tex := texSet.face(partIdx, fi)
				if tex == nil {
					continue
				}
				f := &cubeFaces[fi]
				var pts3 [4]vec3
				for ci := range 4 {
					pts3[ci] = boxPoint(box, f.corners[ci])
				}
				var ao [4]uint8
				for ci := range 4 {
					if v.AO == ^uint64(0) {
						ao[ci] = 3
					} else {
						ao[ci] = uint8((v.AO >> (uint(fi)*8 + uint(ci)*2)) & 3)
					}
				}
				q := makeQuad(float64(v.X), float64(v.Y), float64(v.Z), pts3, tex, f.shade, ao)
				if q.translucent {
					pending = append(pending, pendingQuad{q: q, depth: quadDepth(q)})
				} else {
					target.rasterOpaque(&q)
					frame.FacesDrawn++
				}
			}
		}
		for qi := range shape.Quads {
			mq := &shape.Quads[qi]
			tex := texSet.extra(int(mq.Tex))
			if tex == nil {
				continue
			}
			a := vec3{mq.Pts[1][0] - mq.Pts[0][0], mq.Pts[1][1] - mq.Pts[0][1], mq.Pts[1][2] - mq.Pts[0][2]}
			b := vec3{mq.Pts[3][0] - mq.Pts[0][0], mq.Pts[3][1] - mq.Pts[0][1], mq.Pts[3][2] - mq.Pts[0][2]}
			if !mq.TwoSided && a.cross(b).dot(proj.Dir) <= 1e-6 {
				continue
			}
			var pts3 [4]vec3
			for ci := range 4 {
				pts3[ci] = vec3{mq.Pts[ci][0], mq.Pts[ci][1], mq.Pts[ci][2]}
			}
			var fullAO [4]uint8 = [4]uint8{3, 3, 3, 3}
			q := makeQuad(float64(v.X), float64(v.Y), float64(v.Z), pts3, tex, mq.Shade, fullAO)
			if q.translucent {
				pending = append(pending, pendingQuad{q: q, depth: quadDepth(q)})
			} else {
				target.rasterOpaque(&q)
				frame.FacesDrawn++
			}
		}
	}

	// Translucent faces blend back-to-front against the opaque depth buffer.
	sort.SliceStable(pending, func(i, j int) bool {
		return pending[i].depth < pending[j].depth
	})
	for pi := range pending {
		target.rasterBlend(&pending[pi].q)
		frame.FacesDrawn++
	}
	return frame
}

// crossPlanes are the two diagonal quads of a cross sprite, ordered BL, BR,
// TR, TL for texture mapping.
var crossPlanes = [2][4]vec3{
	{{0.10, 0, 0.10}, {0.90, 0, 0.90}, {0.90, 1, 0.90}, {0.10, 1, 0.10}},
	{{0.90, 0, 0.10}, {0.10, 0, 0.90}, {0.10, 1, 0.90}, {0.90, 1, 0.10}},
}

// rasterOpaque draws cutout/opaque pixels with depth testing and writes depth
// for fully opaque pixels. Cutout holes (alpha 0) leave the buffer untouched.
func (t *rasterTarget) rasterOpaque(q *quad) {
	t.rasterQuad(q, false)
}

// rasterBlend draws translucent pixels with depth testing against opaque
// geometry, blending front-to-back sorted layers without writing depth.
func (t *rasterTarget) rasterBlend(q *quad) {
	t.rasterQuad(q, true)
}

func (t *rasterTarget) rasterQuad(q *quad, blend bool) {
	bl, tr, tl := q.pts[0], q.pts[2], q.pts[3]
	// UV space: TL=(0,0), TR=(1,0), BL=(0,1).
	eux, euy := tr.x-tl.x, tr.y-tl.y
	evx, evy := bl.x-tl.x, bl.y-tl.y
	det := eux*evy - euy*evx
	if math.Abs(det) < 1e-9 {
		return
	}
	invDet := 1 / det
	minX, maxX := q.pts[0].x, q.pts[0].x
	minY, maxY := q.pts[0].y, q.pts[0].y
	for i := 1; i < 4; i++ {
		minX, maxX = math.Min(minX, q.pts[i].x), math.Max(maxX, q.pts[i].x)
		minY, maxY = math.Min(minY, q.pts[i].y), math.Max(maxY, q.pts[i].y)
	}
	w, h := t.img.Rect.Dx(), t.img.Rect.Dy()
	if maxX < 0 || maxY < 0 || minX >= float64(w) || minY >= float64(h) {
		return
	}
	x0 := max(0, int(math.Floor(minX)))
	x1 := min(w, int(math.Ceil(maxX)))
	y0 := max(0, int(math.Floor(minY)))
	y1 := min(h, int(math.Ceil(maxY)))
	if x0 >= x1 || y0 >= y1 {
		return
	}
	uStep := evy * invDet
	vStep := -euy * invDet
	tex := q.tex

	dTL, dTR, dBL := q.depths[3], q.depths[2], q.depths[0]
	dU := dTR - dTL
	dV := dBL - dTL
	// AO levels in the same TL/TR/BL corner order.
	aTL, aTR, aBL, aBR := float64(q.ao[3]), float64(q.ao[2]), float64(q.ao[0]), float64(q.ao[1])

	for y := y0; y < y1; y++ {
		yc := float64(y) + 0.5
		dx0 := float64(x0) + 0.5 - tl.x
		dy := yc - tl.y
		u := (dx0*evy - dy*evx) * invDet
		v := (dy*eux - dx0*euy) * invDet
		zrow := t.zbuf[y*w:]
		row := t.img.Pix[y*t.img.Stride:]
		for x := x0; x < x1; x++ {
			if u >= -0.002 && u <= 1.002 && v >= -0.002 && v <= 1.002 {
				uc := min(max(u, 0), 1)
				vc := min(max(v, 0), 1)
				tx := min(max(int(uc*16), 0), 15)
				ty := min(max(int(vc*16), 0), 15)
				c := tex.Pix[ty*16+tx]
				if c.A != 0 {
					depth := dTL + uc*dU + vc*dV
					if blend {
						if depth >= zrow[x] {
							top := aTL + uc*(aTR-aTL)
							bottom := aBL + uc*(aBR-aBL)
							ai := int(math.Round(top + vc*(bottom-top)))
							if ai < 0 {
								ai = 0
							} else if ai > 3 {
								ai = 3
							}
							k := q.shade * aoFactor[ai]
							blendAt(row, x, RGBA{
								R: clampColor(float64(c.R) * k),
								G: clampColor(float64(c.G) * k),
								B: clampColor(float64(c.B) * k),
								A: c.A,
							})
						}
					} else if c.A >= 250 && depth >= zrow[x] {
						top := aTL + uc*(aTR-aTL)
						bottom := aBL + uc*(aBR-aBL)
						ai := int(math.Round(top + vc*(bottom-top)))
						if ai < 0 {
							ai = 0
						} else if ai > 3 {
							ai = 3
						}
						k := q.shade * aoFactor[ai]
						off := x * 4
						row[off] = clampColor(float64(c.R) * k)
						row[off+1] = clampColor(float64(c.G) * k)
						row[off+2] = clampColor(float64(c.B) * k)
						row[off+3] = 255
						zrow[x] = depth
					}
				}
			}
			u += uStep
			v += vStep
		}
	}
}

func blendAt(row []byte, x int, c RGBA) {
	off := x * 4
	if c.A == 255 {
		row[off] = c.R
		row[off+1] = c.G
		row[off+2] = c.B
		row[off+3] = 255
		return
	}
	if c.A == 0 {
		return
	}
	a := uint32(c.A)
	inv := 255 - a
	row[off] = uint8((uint32(c.R)*a + uint32(row[off])*inv) / 255)
	row[off+1] = uint8((uint32(c.G)*a + uint32(row[off+1])*inv) / 255)
	row[off+2] = uint8((uint32(c.B)*a + uint32(row[off+2])*inv) / 255)
	row[off+3] = uint8(a + uint32(row[off+3])*inv/255)
}

func blendPixel(img *image.RGBA, x, y int, c RGBA) {
	if x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() {
		return
	}
	blendAt(img.Pix[y*img.Stride:], x, c)
}

func strokeLine(img *image.RGBA, a, b point, c RGBA) {
	x0, y0 := int(math.Round(a.x)), int(math.Round(a.y))
	x1, y1 := int(math.Round(b.x)), int(math.Round(b.y))
	dx := absInt(x1 - x0)
	dy := -absInt(y1 - y0)
	sx, sy := -1, -1
	if x0 < x1 {
		sx = 1
	}
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		blendPixel(img, x0, y0, c)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func drawFloorGrid(img *image.RGBA, proj Projection, bounds model.Bounds) {
	size := bounds.Size()
	step := 1
	maxDim := max(size.X, size.Z)
	for maxDim/step > 24 {
		step *= 2
	}
	y := float64(bounds.Min.Y) - 0.02
	x0 := bounds.Min.X - 1
	x1 := bounds.Min.X + size.X + 1
	z0 := bounds.Min.Z - 1
	z1 := bounds.Min.Z + size.Z + 1
	gridCol := RGBA{R: 110, G: 130, B: 155, A: 62}
	sx := (x0 / step) * step
	sz := (z0 / step) * step
	for x := sx; x <= x1; x += step {
		a := projectPoint(proj, float64(x), y, float64(z0))
		b := projectPoint(proj, float64(x), y, float64(z1))
		strokeLine(img, a, b, gridCol)
	}
	for z := sz; z <= z1; z += step {
		a := projectPoint(proj, float64(x0), y, float64(z))
		b := projectPoint(proj, float64(x1), y, float64(z))
		strokeLine(img, a, b, gridCol)
	}
}

func projectPoint(proj Projection, x, y, z float64) point {
	px, py, _ := proj.Project(x, y, z)
	return point{px, py}
}
