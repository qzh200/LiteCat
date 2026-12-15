package screen

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"

	"litecat/internal/render"
)

// Block faces are drawn through MyGo's transformed ImageRegion: every
// projected face is an affine-textured GPU quad. Shaded texture variants are
// built once per (texture, face shade, AO pattern) and kept as Pixelated
// bitmaps, so the renderer stays GPU-resident and never rasterizes a full
// viewport bitmap on the CPU.

type faceBitmapKey struct {
	tex   *render.Texture
	shade int
	ao    uint8
}

var (
	faceBitmapMu    sync.Mutex
	faceBitmapCache = map[faceBitmapKey]*ui.Bitmap{}
)

func faceBitmap(q *render.Quad) *ui.Bitmap {
	ao := q.AO[0] | q.AO[1]<<2 | q.AO[2]<<4 | q.AO[3]<<6
	key := faceBitmapKey{tex: q.Tex, shade: int(math.Round(q.Shade * 1000)), ao: ao}
	faceBitmapMu.Lock()
	if bm, ok := faceBitmapCache[key]; ok {
		faceBitmapMu.Unlock()
		return bm
	}
	faceBitmapMu.Unlock()
	bm := ui.NewBitmap(q.Tex.ShadedImage(q.Shade, q.AO)).Pixelated()
	faceBitmapMu.Lock()
	if existing, ok := faceBitmapCache[key]; ok {
		faceBitmapMu.Unlock()
		return existing
	}
	faceBitmapCache[key] = bm
	faceBitmapMu.Unlock()
	return bm
}

// linearTransform builds a 2D transform from the affine matrix mapping local
// (x,y) to (a*x+b*y, c*x+d*y), via its closed-form SVD into
// Rotation·Scale·Rotation.
func linearTransform(a, b, c, d float64) (ui.Transform, bool) {
	e := (a + d) * 0.5
	f := (a - d) * 0.5
	g := (c + b) * 0.5
	h := (c - b) * 0.5
	q := math.Hypot(e, h)
	rr := math.Hypot(f, g)
	sx := q + rr
	sy := q - rr
	if math.Abs(sx) < 1e-9 || math.Abs(sy) < 1e-9 {
		return ui.Transform{}, false
	}
	a1 := math.Atan2(g, f)
	a2 := math.Atan2(h, e)
	theta := (a2 - a1) * 0.5 * 180 / math.Pi
	phi := (a2 + a1) * 0.5 * 180 / math.Pi
	return ui.Rotation(float32(theta)).
		Then(ui.Scaling(float32(sx), float32(sy))).
		Then(ui.Rotation(float32(phi))), true
}

// quadAffine maps the local square (0,0)-(size,size) onto the projected
// parallelogram whose corners are Pts[0]=BL, Pts[1]=BR, Pts[2]=TR, Pts[3]=TL.
func quadAffine(pts [4][2]float64, r ui.Rect) (ui.Transform, float32, bool) {
	tl, tr, bl := pts[3], pts[2], pts[0]
	ux, uy := tr[0]-tl[0], tr[1]-tl[1]
	vx, vy := bl[0]-tl[0], bl[1]-tl[1]
	edgeU := math.Hypot(ux, uy)
	edgeV := math.Hypot(vx, vy)
	if edgeU < 0.05 && edgeV < 0.05 {
		return ui.Transform{}, 0, false
	}
	size := float32((edgeU + edgeV) * 0.5)
	if size < 1 {
		size = 1
	}
	lin, ok := linearTransform(ux/float64(size), vx/float64(size), uy/float64(size), vy/float64(size))
	if !ok {
		return ui.Transform{}, 0, false
	}
	t := lin.Then(ui.Translation(float32(r.X)+float32(tl[0]), float32(r.Y)+float32(tl[1])))
	return t, size, true
}

func dot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func sub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func scale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

// eulerXYZ decomposes R = Rz(az)·Ry(ay)·Rx(ax) using the same rotation
// matrices as ui.RotationX/Y/Z.
func eulerXYZ(R [3][3]float64) (ax, ay, az float64) {
	sb := math.Max(-1, math.Min(1, -R[2][0]))
	cb := math.Sqrt(R[0][0]*R[0][0] + R[1][0]*R[1][0])
	ay = math.Atan2(sb, cb)
	if cb > 1e-7 {
		ax = math.Atan2(R[2][1], R[2][2])
		az = math.Atan2(R[1][0], R[0][0])
		return ax, ay, az
	}
	if sb > 0 {
		ax = math.Atan2(R[0][1], R[0][2])
	} else {
		ax = math.Atan2(-R[0][1], -R[0][2])
	}
	return ax, ay, 0
}

// projectiveQuad builds the exact projective transform from the local texture
// square (0,0)-(size,size) onto a perspective-projected face. The plane is
// embedded in camera space and viewed through ui.Perspective(1), which clips
// faces crossing the camera plane per pixel.
func projectiveQuad(proj render.Projection, q *render.Quad, r ui.Rect) (ui.Transform, float32, bool) {
	right, up, dir := proj.Basis()
	camVec := func(v [3]float64) (xc, yc, zc float64) {
		return dot3(v, right), dot3(v, up), -dot3(v, dir)
	}
	tl, tr, bl := q.World[3], q.World[2], q.World[0]
	baseX, baseY, baseZ := proj.CameraSpace(tl[0], tl[1], tl[2])
	ux, uy, uz := camVec(sub3(tr, tl))
	vx, vy, vz := camVec(sub3(bl, tl))
	f := proj.Focal / proj.PixelScale
	if !(f > 1e-6) {
		return ui.Transform{}, 0, false
	}
	zcCenter := baseZ + 0.5*(uz+vz)
	if zcCenter < 0.05 {
		zcCenter = 0.05
	}
	edgeU := math.Sqrt(dot3(sub3(tr, tl), sub3(tr, tl)))
	edgeV := math.Sqrt(dot3(sub3(bl, tl), sub3(bl, tl)))
	sizeF := f * (edgeU + edgeV) * 0.5 / zcCenter
	if !(sizeF >= 1) {
		sizeF = 1
	} else if sizeF > 4096 {
		sizeF = 4096
	}
	size := float32(sizeF)

	colU := [3]float64{f * ux, -f * uy, -uz}
	colV := [3]float64{f * vx, -f * vy, -vz}
	n := cross3(colU, colV)
	nlen := math.Sqrt(dot3(n, n))
	if nlen < 1e-12 {
		return ui.Transform{}, 0, false
	}
	q3 := scale3(n, 1/nlen)
	l1 := math.Sqrt(dot3(colU, colU))
	if l1 < 1e-12 {
		return ui.Transform{}, 0, false
	}
	q1 := scale3(colU, 1/l1)
	q2 := cross3(q3, q1)
	k := dot3(colV, q1)
	s2 := dot3(colV, q2)
	if math.Abs(s2) < 1e-12 {
		return ui.Transform{}, 0, false
	}
	invSize := 1 / float64(size)
	lin, ok := linearTransform(l1*invSize, k*invSize, 0, s2*invSize)
	if !ok {
		return ui.Transform{}, 0, false
	}
	R := [3][3]float64{
		{q1[0], q2[0], q3[0]},
		{q1[1], q2[1], q3[1]},
		{q1[2], q2[2], q3[2]},
	}
	ax, ay, az := eulerXYZ(R)
	toDeg := 180 / math.Pi
	rot := ui.RotationX(float32(ax * toDeg)).
		Then(ui.RotationY(float32(ay * toDeg))).
		Then(ui.Rotation(float32(az * toDeg)))
	cx := r.X + float32(proj.CenterX/proj.PixelScale)
	cy := r.Y + float32(proj.CenterY/proj.PixelScale)
	t := lin.Then(rot).
		Then(ui.Translation3D(float32(f*baseX), float32(-f*baseY), float32(1-baseZ))).
		Then(ui.Perspective(1)).
		Then(ui.Translation(cx, cy))
	return t, size, true
}

func (s *State) drawScene(p *ui.Painter, r ui.Rect, proj render.Projection) {
	quads, truncated := render.ProjectQuads(s.scene, proj)
	s.drawTruncated = truncated
	for qi := range quads {
		q := &quads[qi]
		bm := faceBitmap(q)
		if bm == nil {
			continue
		}
		var tr ui.Transform
		var size float32
		var ok bool
		if proj.Perspective {
			tr, size, ok = projectiveQuad(proj, q, r)
		} else {
			tr, size, ok = quadAffine(q.Pts, r)
		}
		if !ok {
			continue
		}
		p.Transform(tr, 0, 0, func() {
			p.ImageRegion(bm, ui.Rect{W: 16, H: 16}, ui.Rect{W: size, H: size}, ui.ImageOptions{})
		})
	}
}
