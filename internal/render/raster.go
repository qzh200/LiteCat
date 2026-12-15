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

// DefaultRenderOptions turns on the floor grid and crisp block edges.
func DefaultRenderOptions() RenderOptions {
	return RenderOptions{DrawGrid: true, DrawEdges: true}
}

// Frame is one rendered viewport image and its projection for overlays/picking.
type Frame struct {
	Image       *image.RGBA
	Projection  Projection
	BlocksDrawn int
	FacesDrawn  int
	Truncated   bool
}

// Render draws scene from the camera into a transparent RGBA image with the
// requested DIP size and device pixel scale. The caller composites the image
// over its own background, then draws selection highlights using Projection.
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

	// Sort voxels far-to-near using their centers along the view direction.
	type item struct {
		idx   int
		depth float64
	}
	items := make([]item, len(scene.Voxels))
	cx, cy, cz := proj.Center[0], proj.Center[1], proj.Center[2]
	for i, v := range scene.Voxels {
		vx := float64(v.X) + 0.5 - cx
		vy := float64(v.Y) + 0.5 - cy
		vz := float64(v.Z) + 0.5 - cz
		items[i] = item{
			idx:   i,
			depth: vx*proj.Dir[0] + vy*proj.Dir[1] + vz*proj.Dir[2],
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].depth == items[j].depth {
			return items[i].idx < items[j].idx
		}
		return items[i].depth < items[j].depth
	})

	// Precompute camera-facing face list with shading factors.
	type faceSpec struct {
		bit     uint8
		dir     vec3
		shade   float64
		corners [4]vec3 // offsets from block min corner
	}
	faces := [6]faceSpec{
		{facePosX, vec3{1, 0, 0}, 0.83, [4]vec3{{1, 0, 0}, {1, 0, 1}, {1, 1, 1}, {1, 1, 0}}},
		{faceNegX, vec3{-1, 0, 0}, 0.62, [4]vec3{{0, 0, 1}, {0, 0, 0}, {0, 1, 0}, {0, 1, 1}}},
		{facePosY, vec3{0, 1, 0}, 1.00, [4]vec3{{0, 1, 0}, {1, 1, 0}, {1, 1, 1}, {0, 1, 1}}},
		{faceNegY, vec3{0, -1, 0}, 0.45, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 0, 0}, {0, 0, 0}}},
		{facePosZ, vec3{0, 0, 1}, 0.93, [4]vec3{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}},
		{faceNegZ, vec3{0, 0, -1}, 0.72, [4]vec3{{1, 0, 0}, {0, 0, 0}, {0, 1, 0}, {1, 1, 0}}},
	}
	var visible [6]int
	visibleCount := 0
	for i := range faces {
		if faces[i].dir.dot(proj.Dir) > 1e-6 {
			visible[visibleCount] = i
			visibleCount++
		}
	}

	drawEdges := opts.DrawEdges && proj.Scale >= 3.0
	for _, it := range items {
		v := scene.Voxels[it.idx]
		base := v.Color
		if base.A == 0 {
			continue
		}
		bx, by, bz := float64(v.X), float64(v.Y), float64(v.Z)
		for vi := range visibleCount {
			fi := visible[vi]
			f := &faces[fi]
			if v.Faces&f.bit == 0 {
				continue
			}
			var pts [4]point
			for ci := range 4 {
				c := f.corners[ci]
				px, py, _ := proj.Project(bx+c[0], by+c[1], bz+c[2])
				pts[ci] = point{px, py}
			}
			col := RGBA{
				R: uint8(math.Min(255, float64(base.R)*f.shade)),
				G: uint8(math.Min(255, float64(base.G)*f.shade)),
				B: uint8(math.Min(255, float64(base.B)*f.shade)),
				A: base.A,
			}
			fillQuad(img, &pts, col)
			if drawEdges && col.A >= 245 {
				edge := RGBA{
					R: uint8(float64(col.R) * 0.86),
					G: uint8(float64(col.G) * 0.86),
					B: uint8(float64(col.B) * 0.86),
					A: 150,
				}
				for e := range 4 {
					a := pts[e]
					b := pts[(e+1)%4]
					if math.Abs(a.x-b.x)+math.Abs(a.y-b.y) > 2 {
						strokeLine(img, a, b, edge)
					}
				}
			}
			frame.FacesDrawn++
		}
		frame.BlocksDrawn++
	}
	return frame
}

type point struct{ x, y float64 }

func fillQuad(img *image.RGBA, pts *[4]point, c RGBA) {
	minY, maxY := pts[0].y, pts[0].y
	minX, maxX := pts[0].x, pts[0].x
	for i := 1; i < 4; i++ {
		minY = math.Min(minY, pts[i].y)
		maxY = math.Max(maxY, pts[i].y)
		minX = math.Min(minX, pts[i].x)
		maxX = math.Max(maxX, pts[i].x)
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if maxX < 0 || maxY < 0 || minX >= float64(w) || minY >= float64(h) {
		return
	}
	yStart := int(math.Floor(minY))
	if yStart < 0 {
		yStart = 0
	}
	yEnd := int(math.Ceil(maxY))
	if yEnd > h {
		yEnd = h
	}
	var xs [4]float64
	for y := yStart; y < yEnd; y++ {
		yc := float64(y) + 0.5
		n := 0
		for e := 0; e < 4; e++ {
			a := pts[e]
			b := pts[(e+1)%4]
			if (a.y <= yc && b.y > yc) || (b.y <= yc && a.y > yc) {
				x := a.x + (yc-a.y)*(b.x-a.x)/(b.y-a.y)
				if n < 4 {
					xs[n] = x
					n++
				}
			}
		}
		for i := 1; i < n; i++ {
			for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
				xs[j], xs[j-1] = xs[j-1], xs[j]
			}
		}
		for i := 0; i+1 < n; i += 2 {
			x0 := int(math.Ceil(xs[i] - 0.5))
			x1 := int(math.Floor(xs[i+1] - 0.5))
			if x0 < 0 {
				x0 = 0
			}
			if x1 >= w {
				x1 = w - 1
			}
			if x0 > x1 {
				continue
			}
			row := img.Pix[y*img.Stride:]
			for x := x0; x <= x1; x++ {
				blendAt(row, x, c)
			}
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
	row := img.Pix[y*img.Stride:]
	blendAt(row, x, c)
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
	// Snap grid lines to the step lattice inside the extended bounds.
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
