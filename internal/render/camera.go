package render

import (
	"math"

	"litecat/internal/model"
)

// Camera is a view camera: either an orthographic orbit camera around the
// document bounds center, or a free-flying spectator camera in perspective.
type Camera struct {
	Yaw   float64 // radians around the Y axis
	Pitch float64 // radians above the horizon
	Zoom  float64 // multiplier over the auto-fit scale (1 = fit)
	PanX  float64 // DIPs
	PanY  float64 // DIPs

	// Spectator switches to noclip free-flight perspective at Eye (world
	// coordinates). Yaw/Pitch drive the look direction; Zoom/Pan are unused.
	Spectator bool
	Eye       [3]float64
}

// DefaultCamera looks from the +X/+Z octant down at the model.
func DefaultCamera() Camera {
	return Camera{Yaw: math.Pi / 4, Pitch: 0.62, Zoom: 1}
}

// SpectatorFOV is the vertical field of view of spectator mode, in radians.
const SpectatorFOV = 70 * math.Pi / 180

func cameraBasis(yaw, pitch float64) (right, up, dir vec3) {
	sinY, cosY := math.Sincos(yaw)
	sinP, cosP := math.Sincos(pitch)
	dir = vec3{cosP * sinY, sinP, cosP * cosY}
	dir, _ = dir.normalize()
	right, _ = vec3{0, 1, 0}.cross(dir).normalize()
	up = dir.cross(right)
	return right, up, dir
}

// Clamp keeps the camera in a usable range.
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
	if c.Spectator {
		c.PanX, c.PanY = 0, 0
	}
	return c
}

// EnterSpectator turns an orbit camera into a spectator camera placed outside
// the bounds along the current orbit direction, looking at the bounds center.
func (c Camera) EnterSpectator(bounds model.Bounds) Camera {
	cam := c
	cam.Spectator = true
	cam.PanX, cam.PanY = 0, 0
	size := bounds.Size()
	center := vec3{0, 16, 0}
	radius := 8.0
	if bounds.Valid {
		center = vec3{
			float64(bounds.Min.X) + float64(size.X)/2,
			float64(bounds.Min.Y) + float64(size.Y)/2,
			float64(bounds.Min.Z) + float64(size.Z)/2,
		}
		radius = 0.5 * math.Sqrt(float64(size.X*size.X+size.Y*size.Y+size.Z*size.Z))
		if radius < 2 {
			radius = 2
		}
	}
	_, _, dir := cameraBasis(cam.Yaw, cam.Pitch)
	dist := radius/math.Tan(SpectatorFOV/2)*1.08 + 1.5
	eye := center.add(dir.scale(dist))
	cam.Eye = [3]float64{eye[0], eye[1], eye[2]}
	return cam
}

// EyePosition returns the spectator camera position.
func (c Camera) EyePosition() (x, y, z float64) {
	return c.Eye[0], c.Eye[1], c.Eye[2]
}

// MoveSpectator moves the spectator camera by forward/strafe/rise world units.
// Forward follows the full look direction (including pitch); strafe and rise
// move along the camera's right vector and world +Y. There is no collision.
func (c Camera) MoveSpectator(forward, strafe, rise float64) Camera {
	if !c.Spectator {
		return c
	}
	right, _, dir := cameraBasis(c.Yaw, c.Pitch)
	fwd := dir.scale(-1)
	eye := vec3{c.Eye[0], c.Eye[1], c.Eye[2]}
	eye = eye.add(fwd.scale(forward)).add(right.scale(strafe))
	eye[1] += rise
	c.Eye = [3]float64{eye[0], eye[1], eye[2]}
	return c
}

// ClampSpectatorEye keeps the free camera within margin blocks of the bounds.
func (c Camera) ClampSpectatorEye(bounds model.Bounds, margin float64) Camera {
	if !c.Spectator || !bounds.Valid {
		return c
	}
	lo := [3]float64{float64(bounds.Min.X) - margin, float64(bounds.Min.Y) - margin, float64(bounds.Min.Z) - margin}
	hi := [3]float64{float64(bounds.Max.X) + margin, float64(bounds.Max.Y) + margin, float64(bounds.Max.Z) + margin}
	for i := range 3 {
		if c.Eye[i] < lo[i] {
			c.Eye[i] = lo[i]
		} else if c.Eye[i] > hi[i] {
			c.Eye[i] = hi[i]
		}
	}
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

	// Perspective selects the spectator pinhole projection from Eye.
	Perspective bool
	Eye         [3]float64
	Focal       float64 // device pixels per unit tangent (vertical FOV)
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

	right, up, dir := cameraBasis(cam.Yaw, cam.Pitch)
	if cam.Spectator {
		focal := (hPx / 2) / math.Tan(SpectatorFOV/2)
		if !(focal > 1e-6) {
			focal = 1
		}
		eye := vec3{cam.Eye[0], cam.Eye[1], cam.Eye[2]}
		return Projection{
			Center:      eye,
			Right:       right,
			Up:          up,
			Dir:         dir,
			Scale:       focal,
			CenterX:     wPx / 2,
			CenterY:     hPx / 2,
			PixelScale:  pixelScale,
			DIPWidth:    float64(dipW),
			DIPHeight:   float64(dipH),
			Width:       int(math.Round(wPx)),
			Height:      int(math.Round(hPx)),
			Perspective: true,
			Eye:         cam.Eye,
			Focal:       focal,
		}
	}

	size := bounds.Size()
	var center vec3
	if bounds.Valid {
		center = vec3{
			float64(bounds.Min.X) + float64(size.X)/2,
			float64(bounds.Min.Y) + float64(size.Y)/2,
			float64(bounds.Min.Z) + float64(size.Z)/2,
		}
	}
	// Use rotation-invariant extents so the model keeps a constant on-screen
	// size while orbiting: horizontal max width is the XZ diagonal and
	// vertical max height is the bounding-box diagonal over pitch.
	extentX, extentY := 1.0, 1.0
	if bounds.Valid {
		extentX = math.Sqrt(float64(size.X*size.X) + float64(size.Z*size.Z))
		extentY = math.Sqrt(float64(size.X*size.X) + float64(size.Y*size.Y) + float64(size.Z*size.Z))
	}
	margin := 42 * pixelScale
	if extentX < 1 {
		extentX = 1
	}
	if extentY < 1 {
		extentY = 1
	}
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
	if p.Perspective {
		v := vec3{x - p.Eye[0], y - p.Eye[1], z - p.Eye[2]}
		zc := -v.dot(p.Dir)
		if zc < 1e-6 {
			zc = 1e-6
		}
		px = p.CenterX + p.Focal*v.dot(p.Right)/zc
		py = p.CenterY - p.Focal*v.dot(p.Up)/zc
		depth = v.dot(p.Dir)
		return
	}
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
	if p.Perspective {
		xc := (sx - p.CenterX) / p.Focal
		yc := -(sy - p.CenterY) / p.Focal
		fwd := p.Dir.scale(-1)
		ray := fwd.add(p.Right.scale(xc)).add(p.Up.scale(yc))
		ray, ok = ray.normalize()
		if !ok {
			return vec3{}, vec3{}, false
		}
		origin = vec3{p.Eye[0], p.Eye[1], p.Eye[2]}
		return origin, ray, true
	}
	rx := (sx - p.CenterX) / p.Scale
	uy := -(sy - p.CenterY) / p.Scale
	// Start in front of the whole model (not on the center plane) so the slab
	// intersection always enters the bounds from outside and reports a face.
	origin = p.Center.add(p.Right.scale(rx)).add(p.Up.scale(uy)).add(p.Dir.scale(p.DepthRadius))
	dir, ok = p.Dir.scale(-1).normalize()
	return origin, dir, ok
}

// CameraSpace returns a point's orthonormal camera-space coordinates relative
// to the spectator eye: x along Right, y along Up, z forward distance.
func (p Projection) CameraSpace(x, y, z float64) (xc, yc, zc float64) {
	v := vec3{x - p.Eye[0], y - p.Eye[1], z - p.Eye[2]}
	return v.dot(p.Right), v.dot(p.Up), -v.dot(p.Dir)
}

// Basis returns the camera's orthonormal right, up, and toward-camera dir.
func (p Projection) Basis() (right, up, dir [3]float64) {
	return [3]float64(p.Right), [3]float64(p.Up), [3]float64(p.Dir)
}
