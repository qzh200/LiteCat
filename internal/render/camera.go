package render

import (
	"math"

	"litecat/internal/model"
)

// Camera is an orthographic orbit camera around the document bounds center.
type Camera struct {
	Yaw   float64 // radians around the Y axis
	Pitch float64 // radians above the horizon
	Zoom  float64 // multiplier over the auto-fit scale (1 = fit)
	PanX  float64 // DIPs
	PanY  float64 // DIPs
}

// DefaultCamera looks from the +X/+Z octant down at the model.
func DefaultCamera() Camera {
	return Camera{Yaw: math.Pi / 4, Pitch: 0.62, Zoom: 1}
}

// Clamp keeps the orbit camera in a usable range.
func (c Camera) Clamp() Camera {
	if c.Zoom <= 0 {
		c.Zoom = 1
	}
	c.Zoom = math.Min(math.Max(c.Zoom, 0.05), 128)
	for c.Yaw > math.Pi {
		c.Yaw -= 2 * math.Pi
	}
	for c.Yaw < -math.Pi {
		c.Yaw += 2 * math.Pi
	}
	c.Pitch = math.Min(math.Max(c.Pitch, -1.45), 1.45)
	return c
}

type vec3 [3]float64

func (a vec3) dot(b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec3) add(b vec3) vec3    { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3    { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(s float64) vec3 {
	return vec3{a[0] * s, a[1] * s, a[2] * s}
}
func (a vec3) cross(b vec3) vec3 {
	return vec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}
func (a vec3) normalize() (vec3, bool) {
	l := math.Sqrt(a.dot(a))
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return vec3{}, false
	}
	return a.scale(1 / l), true
}

// Projection maps world space to device pixels for one frame.
type Projection struct {
	Center     vec3
	Right      vec3
	Up         vec3
	Dir        vec3    // from the model center toward the camera
	Scale      float64 // device pixels per block
	CenterX    float64 // device pixels
	CenterY    float64 // device pixels
	PixelScale float64 // device pixels per DIP
	DIPWidth   float64
	DIPHeight  float64
	Width      int
	Height     int
	// DepthRadius places ray origins safely in front of the model along Dir.
	DepthRadius float64
}

// BuildProjection computes an auto-fit orthographic projection for a viewport
// measured in DIPs. pixelScale converts DIPs to device pixels.
func BuildProjection(bounds model.Bounds, cam Camera, dipW, dipH int, pixelScale float64) Projection {
	if dipW <= 0 {
		dipW = 1
	}
	if dipH <= 0 {
		dipH = 1
	}
	if pixelScale <= 0 {
		pixelScale = 1
	}
	cam = cam.Clamp()
	wPx := float64(dipW) * pixelScale
	hPx := float64(dipH) * pixelScale

	sinY, cosY := math.Sincos(cam.Yaw)
	sinP, cosP := math.Sincos(cam.Pitch)
	dir := vec3{cosP * sinY, sinP, cosP * cosY}
	dir, _ = dir.normalize()
	right, _ := vec3{0, 1, 0}.cross(dir).normalize()
	up := dir.cross(right)

	size := bounds.Size()
	var center vec3
	if bounds.Valid {
		center = vec3{
			float64(bounds.Min.X) + float64(size.X)/2,
			float64(bounds.Min.Y) + float64(size.Y)/2,
			float64(bounds.Min.Z) + float64(size.Z)/2,
		}
	}
	// Project the bounding box corners onto right/up to find the fit scale.
	minR, maxR := 0.0, 0.0
	minU, maxU := 0.0, 0.0
	if bounds.Valid {
		first := true
		for _, dx := range []float64{-float64(size.X) / 2, float64(size.X) / 2} {
			for _, dy := range []float64{-float64(size.Y) / 2, float64(size.Y) / 2} {
				for _, dz := range []float64{-float64(size.Z) / 2, float64(size.Z) / 2} {
					p := vec3{dx, dy, dz}
					r := p.dot(right)
					u := p.dot(up)
					if first {
						minR, maxR, minU, maxU = r, r, u, u
						first = false
						continue
					}
					minR, maxR = math.Min(minR, r), math.Max(maxR, r)
					minU, maxU = math.Min(minU, u), math.Max(maxU, u)
				}
			}
		}
	}
	margin := 30 * pixelScale
	extentX := math.Max(maxR-minR, 1)
	extentY := math.Max(maxU-minU, 1)
	fit := math.Min((wPx-2*margin)/extentX, (hPx-2*margin)/extentY)
	if !(fit > 0.001) {
		fit = 1
	}
	scale := fit * cam.Zoom
	if !(scale > 1e-6) {
		scale = 1
	}
	depthRadius := 1.0
	if bounds.Valid {
		for _, dx := range []float64{-float64(size.X) / 2, float64(size.X) / 2} {
			for _, dy := range []float64{-float64(size.Y) / 2, float64(size.Y) / 2} {
				for _, dz := range []float64{-float64(size.Z) / 2, float64(size.Z) / 2} {
					d := vec3{dx, dy, dz}.dot(dir)
					if math.Abs(d)+1 > depthRadius {
						depthRadius = math.Abs(d) + 1
					}
				}
			}
		}
	}
	return Projection{
		Center:      center,
		Right:       right,
		Up:          up,
		Dir:         dir,
		Scale:       scale,
		CenterX:     wPx/2 + cam.PanX*pixelScale,
		CenterY:     hPx/2 + cam.PanY*pixelScale,
		PixelScale:  pixelScale,
		DIPWidth:    float64(dipW),
		DIPHeight:   float64(dipH),
		Width:       int(math.Round(wPx)),
		Height:      int(math.Round(hPx)),
		DepthRadius: depthRadius,
	}
}

// Project returns device pixel coordinates and camera depth (larger = closer).
func (p Projection) Project(x, y, z float64) (px, py, depth float64) {
	v := vec3{x - p.Center[0], y - p.Center[1], z - p.Center[2]}
	px = p.CenterX + v.dot(p.Right)*p.Scale
	py = p.CenterY - v.dot(p.Up)*p.Scale
	depth = v.dot(p.Dir)
	return
}

// ProjectDIP returns DIP coordinates relative to the viewport.
func (p Projection) ProjectDIP(x, y, z float64) (dx, dy float64) {
	px, py, _ := p.Project(x, y, z)
	return px / p.PixelScale, py / p.PixelScale
}

// RayFromDIP returns a world ray origin and normalized direction for a point
// in viewport DIPs.
func (p Projection) RayFromDIP(dipX, dipY float64) (origin, dir vec3, ok bool) {
	sx := dipX * p.PixelScale
	sy := dipY * p.PixelScale
	rx := (sx - p.CenterX) / p.Scale
	uy := -(sy - p.CenterY) / p.Scale
	// Start in front of the whole model (not on the center plane) so the slab
	// intersection always enters the bounds from outside and reports a face.
	origin = p.Center.add(p.Right.scale(rx)).add(p.Up.scale(uy)).add(p.Dir.scale(p.DepthRadius))
	dir, ok = p.Dir.scale(-1).normalize()
	return origin, dir, ok
}
