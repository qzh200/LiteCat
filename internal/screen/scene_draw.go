package screen

import (
	"github.com/egoist/mygo/ui"
	"litecat/internal/render"
	"math"
	"sync"
)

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
	key := faceBitmapKey{tex: q.Tex, shade: int(math.Round(q.Shade * 1000)), ao: q.AO[0] | q.AO[1]<<2 | q.AO[2]<<4 | q.AO[3]<<6}
	faceBitmapMu.Lock()
	defer faceBitmapMu.Unlock()
	if bm, ok := faceBitmapCache[key]; ok {
		return bm
	}
	bm := ui.NewBitmap(q.Tex.ShadedImage(q.Shade, q.AO)).Pixelated()
	faceBitmapCache[key] = bm
	return bm
}
func linearTransform(a, b, c, d float64) (ui.Transform, bool) {
	e, f := (a+d)*0.5, (a-d)*0.5
	g, h := (c+b)*0.5, (c-b)*0.5
	q, rr := math.Hypot(e, h), math.Hypot(f, g)
	sx, sy := q+rr, q-rr
	if math.Abs(sx) < 1e-9 || math.Abs(sy) < 1e-9 {
		return ui.Transform{}, false
	}
	a1, a2 := math.Atan2(g, f), math.Atan2(h, e)
	theta := (a2 - a1) * 0.5 * 180 / math.Pi
	phi := (a2 + a1) * 0.5 * 180 / math.Pi
	return ui.Rotation(float32(theta)).Then(ui.Scaling(float32(sx), float32(sy))).Then(ui.Rotation(float32(phi))), true
}
func quadAffine(pts [4][2]float64, r ui.Rect) (ui.Transform, float32, bool) {
	tl, tr, bl := pts[3], pts[2], pts[0]
	ux, uy, vx, vy := tr[0]-tl[0], tr[1]-tl[1], bl[0]-tl[0], bl[1]-tl[1]
	edgeU, edgeV := math.Hypot(ux, uy), math.Hypot(vx, vy)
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
	return lin.Then(ui.Translation(float32(r.X)+float32(tl[0]), float32(r.Y)+float32(tl[1]))), size, true
}
func dot3(a, b [3]float64) float64    { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func eulerXYZ(R [3][3]float64) (ax, ay, az float64) {
	sb := math.Max(-1, math.Min(1, -R[2][0]))
	cb := math.Sqrt(R[0][0]*R[0][0] + R[1][0]*R[1][0])
	ay = math.Atan2(sb, cb)
	deg := cb <= 1e-7
	ax = choose(deg, math.Atan2(choose(sb > 0, R[0][1], -R[0][1]), choose(sb > 0, R[0][2], -R[0][2])), math.Atan2(R[2][1], R[2][2]))
	az = choose(deg, 0, math.Atan2(R[1][0], R[0][0]))
	return
}
func camVec(proj render.Projection, v [3]float64) (xc, yc, zc float64) {
	right, up, dir := proj.Basis()
	return dot3(v, right), dot3(v, up), -dot3(v, dir)
}
func projectiveFace(proj render.Projection, tl, tr, bl [3]float64, localW, localH float64, r ui.Rect) (ui.Transform, bool) {
	f := proj.Focal / proj.PixelScale
	if localW <= 1e-9 || localH <= 1e-9 || !(f > 1e-6) {
		return ui.Transform{}, false
	}
	baseX, baseY, baseZ := proj.CameraSpace(tl[0], tl[1], tl[2])
	ux, uy, uz := camVec(proj, sub3(tr, tl))
	vx, vy, vz := camVec(proj, sub3(bl, tl))
	colU, colV := [3]float64{f * ux, -f * uy, -uz}, [3]float64{f * vx, -f * vy, -vz}
	n := cross3(colU, colV)
	nlen := math.Sqrt(dot3(n, n))
	q3, l1 := scale3(n, 1/nlen), math.Sqrt(dot3(colU, colU))
	q1 := scale3(colU, 1/l1)
	q2 := cross3(q3, q1)
	k, s2 := dot3(colV, q1), dot3(colV, q2)
	lin, ok := linearTransform(l1/localW, k/localH, 0, s2/localH)
	if nlen < 1e-12 || l1 < 1e-12 || math.Abs(s2) < 1e-12 || !ok {
		return ui.Transform{}, false
	}
	ax, ay, az := eulerXYZ([3][3]float64{{q1[0], q2[0], q3[0]}, {q1[1], q2[1], q3[1]}, {q1[2], q2[2], q3[2]}})
	toDeg := 180 / math.Pi
	rot := ui.RotationX(float32(ax * toDeg)).Then(ui.RotationY(float32(ay * toDeg))).Then(ui.Rotation(float32(az * toDeg)))
	cx, cy := r.X+float32(proj.CenterX/proj.PixelScale), r.Y+float32(proj.CenterY/proj.PixelScale)
	t := lin.Then(rot).Then(ui.Translation3D(float32(f*baseX), float32(-f*baseY), float32(1-baseZ))).Then(ui.Perspective(1)).Then(ui.Translation(cx, cy))
	return t, true
}
func projectiveQuad(proj render.Projection, q *render.Quad, r ui.Rect) (ui.Transform, float32, bool) {
	tl, tr, bl := q.World[3], q.World[2], q.World[0]
	_, _, baseZ := proj.CameraSpace(tl[0], tl[1], tl[2])
	_, _, uz := camVec(proj, sub3(tr, tl))
	_, _, vz := camVec(proj, sub3(bl, tl))
	f := proj.Focal / proj.PixelScale
	zcCenter := math.Max(0.05, baseZ+0.5*(uz+vz))
	edgeU := math.Sqrt(dot3(sub3(tr, tl), sub3(tr, tl)))
	edgeV := math.Sqrt(dot3(sub3(bl, tl), sub3(bl, tl)))
	sizeF := f * (edgeU + edgeV) * 0.5 / zcCenter
	sizeF = choose(!(sizeF >= 1), 1.0, choose(sizeF > 4096, 4096.0, sizeF))
	size := float32(sizeF)
	t, ok := projectiveFace(proj, tl, tr, bl, float64(size), float64(size), r)
	return t, size, ok
}
func (s *State) drawScene(p *ui.Painter, r ui.Rect, proj render.Projection) {
	quads, truncated := render.ProjectQuads(s.scene, proj)
	s.drawTruncated = truncated
	for qi := range quads {
		q := &quads[qi]
		if q.Text != nil {
			s.drawSignText(p, r, proj, q)
			continue
		}
		bm := faceBitmap(q)
		if bm == nil {
			continue
		}
		tr, size, ok := quadAffine(q.Pts, r)
		if proj.Perspective {
			tr, size, ok = projectiveQuad(proj, q, r)
		}
		if !ok {
			continue
		}
		p.Transform(tr, 0, 0, func() {
			p.ImageRegion(bm, ui.Rect{W: 16, H: 16}, ui.Rect{W: size, H: size}, ui.ImageOptions{})
		})
	}
}

type signLayoutKey struct {
	text string
	size int32
}

func (s *State) signLayout(text string, size float32) *ui.TextLayout {
	if size < 0.25 {
		return nil
	}
	key := signLayoutKey{text: text, size: int32(math.Round(float64(size) * 4))}
	if l, ok := s.signLayouts[key]; ok {
		return l
	}
	if s.signLayouts == nil || len(s.signLayouts) > 4096 {
		s.signLayouts = map[signLayoutKey]*ui.TextLayout{}
	}
	l := ui.ShapeText(text, ui.Font{Size: float32(key.size) / 4}, 0)
	s.signLayouts[key] = l
	return l
}
func (s *State) drawSignText(p *ui.Painter, r ui.Rect, proj render.Projection, q *render.Quad) {
	tl, tr, bl := q.Pts[3], q.Pts[2], q.Pts[0]
	ux, uy, vx, vy := tr[0]-tl[0], tr[1]-tl[1], bl[0]-tl[0], bl[1]-tl[1]
	w, h := math.Hypot(ux, uy), math.Hypot(vx, vy)
	if w < 4 || h < 2 {
		return
	}
	var trn ui.Transform
	var ok bool
	if proj.Perspective {
		trn, ok = projectiveFace(proj, q.World[3], q.World[2], q.World[0], w, h, r)
	} else {
		var lin ui.Transform
		if lin, ok = linearTransform(ux/w, vx/h, uy/w, vy/h); ok {
			trn = lin.Then(ui.Translation(float32(r.X)+float32(tl[0]), float32(r.Y)+float32(tl[1])))
		}
	}
	if !ok {
		return
	}
	mul, add := choose(q.Text.Glowing, 0.7, 1.0), choose(q.Text.Glowing, 76.5, 0.0)
	col := ui.RGBA(uint8(float64((q.Text.Color>>16)&0xff)*mul+add), uint8(float64((q.Text.Color>>8)&0xff)*mul+add), uint8(float64(q.Text.Color&0xff)*mul+add), 1)
	padX := w * 0.06
	usableW := w - 2*padX
	slotH := h * 0.23
	top := h * 0.04
	p.Transform(trn, 0, 0, func() {
		for i, line := range q.Text.Lines {
			base := s.signLayout(line, 10)
			if line == "" || base == nil {
				continue
			}
			bw, bh := base.Size()
			if bw <= 0 || bh <= 0 {
				continue
			}
			fs := 10 * math.Min(float64(usableW)/float64(bw), float64(slotH)/float64(bh))
			layout := s.signLayout(line, float32(math.Round(fs*4)/4))
			if fs < 0.5 || layout == nil {
				continue
			}
			lw, lh := layout.Size()
			p.TextLayout(layout, (float32(w)-lw)/2, float32(top+float64(i)*slotH)+(float32(slotH)-lh)/2, col)
		}
	})
}
