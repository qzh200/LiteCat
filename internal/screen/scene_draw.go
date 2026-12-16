package screen

import (
	"github.com/egoist/mygo/ui"
	"image"
	"litecat/internal/render"
	"math"
)

func (s *State) sceneBitmap(proj render.Projection) *ui.Bitmap {
	w, h := proj.Width, proj.Height
	if w <= 0 || h <= 0 {
		return nil
	}
	if s.scenePix == nil || s.scenePix.Rect.Dx() != w || s.scenePix.Rect.Dy() != h {
		s.scenePix = image.NewRGBA(image.Rect(0, 0, w, h))
		s.sceneBm = ui.NewBitmap(s.scenePix).Pixelated()
		s.sceneDirty = true
	} else if s.sceneBm == nil {
		s.sceneBm = ui.NewBitmap(s.scenePix).Pixelated()
	}
	if s.sceneDirty {
		s.raster.RenderProjection(s.scenePix, s.scene, proj, render.DefaultRenderOptions())
		s.sceneBm.Update(s.scenePix)
		s.sceneDirty = false
	}
	return s.sceneBm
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
func (s *State) drawScene(p *ui.Painter, r ui.Rect, proj render.Projection) {
	if bm := s.sceneBitmap(proj); bm != nil {
		p.Image(bm, r, ui.FillBox)
	}
	for _, q := range render.ProjectSigns(s.scene, proj) {
		qq := q
		s.drawSignText(p, r, proj, &qq)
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
func (s *State) drawSignText(p *ui.Painter, r ui.Rect, proj render.Projection, q *render.SignQuad) {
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
