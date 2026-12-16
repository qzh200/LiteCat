package render

import (
	"image"
	"litecat/internal/model"
	"math"
	"slices"
)

type RenderOptions struct {
	DrawGrid bool
}

func DefaultRenderOptions() RenderOptions {
	return RenderOptions{}
}

type Frame struct {
	Image       *image.RGBA
	Projection  Projection
	BlocksDrawn int
	FacesDrawn  int
	Truncated   bool
}

const (
	rasterInitDepth = -1e300
	rasterNear      = 0.02
	rasterEdgeEps   = 1e-9
)

var aoFactor = [4]float64{0.56, 0.72, 0.87, 1.0}

var rasterUV = [4][2]float64{{0, 16}, {16, 16}, {16, 0}, {0, 0}}

type rasterVert struct {
	x, y float64
	z, w float64
	u, v float64 // weighted texture coordinates (texels)
	l    float64 // weighted light factor
}

type clipVert struct {
	xc, yc, zc float64
	u, v, l    float64
}

type pendingQuad struct {
	verts [6]rasterVert
	n     int
	tex   *Texture
	depth float64
}

type pendingOrder struct {
	depth float64
	idx   int32
}

type Renderer struct {
	zbuf    []float64
	pending []pendingQuad
	order   []pendingOrder
}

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
	var r Renderer
	return r.RenderProjection(img, scene, proj, opts)
}

func (r *Renderer) RenderProjection(dst *image.RGBA, scene *Scene, proj Projection, opts RenderOptions) Frame {
	frame := Frame{Image: dst, Projection: proj}
	if dst == nil {
		return frame
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	clear(dst.Pix)
	if w <= 0 || h <= 0 {
		return frame
	}
	n := w * h
	if cap(r.zbuf) < n {
		r.zbuf = make([]float64, n)
	} else {
		r.zbuf = r.zbuf[:n]
	}
	zbuf := r.zbuf
	for i := range zbuf {
		zbuf[i] = rasterInitDepth
	}
	if scene == nil {
		return frame
	}
	frame.Truncated = scene.Truncated
	if opts.DrawGrid && scene.Bounds.Valid && proj.Dir[1] > 0.04 {
		drawFloorGrid(dst, proj, scene.Bounds)
	}
	r.pending = r.pending[:0]
	persp := proj.Perspective
	visible := [6]bool{}
	if !persp {
		for fi := range cubeFaces {
			visible[fi] = cubeFaces[fi].dir.dot(proj.Dir) > 1e-6
		}
	}
	var pts [4][3]float64
	var lights [4]float64
	var normal vec3
	for vi := range scene.Voxels {
		v := &scene.Voxels[vi]
		if int(v.ShapeID) >= len(scene.Shapes) || int(v.TexSet) >= len(scene.TexSets) {
			continue
		}
		shape := &scene.Shapes[v.ShapeID]
		texSet := &scene.TexSets[v.TexSet]
		frame.BlocksDrawn++
		wx, wy, wz := float64(v.X), float64(v.Y), float64(v.Z)
		for bi := range shape.Boxes {
			if bi < len(shape.Masks) && shape.Masks[bi] == 0 {
				continue
			}
			box := shape.Boxes[bi]
			for fi := range 6 {
				if bi < len(shape.Masks) && shape.Masks[bi]&(1<<uint(fi)) == 0 {
					continue
				}
				f := &cubeFaces[fi]
				if persp {
					cx, cy, cz := (box.X0+box.X1)*0.5, (box.Y0+box.Y1)*0.5, (box.Z0+box.Z1)*0.5
					if f.dir[0] > 0 {
						cx = box.X1
					} else if f.dir[0] < 0 {
						cx = box.X0
					} else if f.dir[1] > 0 {
						cy = box.Y1
					} else if f.dir[1] < 0 {
						cy = box.Y0
					} else if f.dir[2] > 0 {
						cz = box.Z1
					} else if f.dir[2] < 0 {
						cz = box.Z0
					}
					toEye := vec3{proj.Eye[0] - wx - cx, proj.Eye[1] - wy - cy, proj.Eye[2] - wz - cz}
					if f.dir.dot(toEye) <= 1e-6 {
						continue
					}
				} else if !visible[fi] {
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
				frame.FacesDrawn++
				for ci := range 4 {
					c := f.corners[ci]
					pts[ci] = [3]float64{
						wx + box.X0 + (box.X1-box.X0)*c[0],
						wy + box.Y0 + (box.Y1-box.Y0)*c[1],
						wz + box.Z0 + (box.Z1-box.Z0)*c[2],
					}
					ao := uint8(3)
					if v.AO != ^uint64(0) {
						ao = uint8((v.AO >> (uint(fi)*8 + uint(ci)*2)) & 3)
					}
					lights[ci] = f.shade * aoFactor[ao]
				}
				r.drawQuad(dst, zbuf, w, h, &proj, &pts, &lights, tex, tex.Translucent)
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
			normal = a.cross(b)
			if !mq.TwoSided {
				visibleQuad := normal.dot(proj.Dir) > 1e-6
				if persp {
					var mx, my, mz float64
					for ci := range 4 {
						mx += mq.Pts[ci][0]
						my += mq.Pts[ci][1]
						mz += mq.Pts[ci][2]
					}
					toEye := vec3{proj.Eye[0] - wx - mx/4, proj.Eye[1] - wy - my/4, proj.Eye[2] - wz - mz/4}
					visibleQuad = normal.dot(toEye) > 1e-6
				}
				if !visibleQuad {
					continue
				}
			}
			frame.FacesDrawn++
			for ci := range 4 {
				pts[ci] = [3]float64{wx + mq.Pts[ci][0], wy + mq.Pts[ci][1], wz + mq.Pts[ci][2]}
				lights[ci] = mq.Shade
			}
			r.drawQuad(dst, zbuf, w, h, &proj, &pts, &lights, tex, tex.Translucent)
		}
	}
	r.order = r.order[:0]
	for i := range r.pending {
		r.order = append(r.order, pendingOrder{depth: r.pending[i].depth, idx: int32(i)})
	}
	slices.SortFunc(r.order, func(a, b pendingOrder) int {
		if a.depth < b.depth {
			return -1
		}
		if a.depth > b.depth {
			return 1
		}
		return 0
	})
	for _, oi := range r.order {
		p := &r.pending[oi.idx]
		if p.n == 4 {
			r.rasterQuad(dst, zbuf, w, h, p.tex, [4]rasterVert{p.verts[0], p.verts[1], p.verts[2], p.verts[3]}, true, persp)
			continue
		}
		for i := 1; i+1 < p.n; i++ {
			r.rasterTri(dst, zbuf, w, h, p.tex, p.verts[0], p.verts[i], p.verts[i+1], true, persp)
		}
	}
	return frame
}

func (r *Renderer) drawQuad(dst *image.RGBA, zbuf []float64, w, h int, proj *Projection, pts *[4][3]float64, lights *[4]float64, tex *Texture, blend bool) {
	if !proj.Perspective {
		var vs [4]rasterVert
		minX, maxX := math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		var depth float64
		cx, cy, cz := proj.Center[0], proj.Center[1], proj.Center[2]
		for ci := range 4 {
			vx, vy, vz := pts[ci][0]-cx, pts[ci][1]-cy, pts[ci][2]-cz
			x := proj.CenterX + (vx*proj.Right[0]+vy*proj.Right[1]+vz*proj.Right[2])*proj.Scale
			y := proj.CenterY - (vx*proj.Up[0]+vy*proj.Up[1]+vz*proj.Up[2])*proj.Scale
			z := vx*proj.Dir[0] + vy*proj.Dir[1] + vz*proj.Dir[2]
			vs[ci] = rasterVert{x: x, y: y, z: z, w: 1, u: rasterUV[ci][0], v: rasterUV[ci][1], l: lights[ci]}
			minX, maxX = math.Min(minX, x), math.Max(maxX, x)
			minY, maxY = math.Min(minY, y), math.Max(maxY, y)
			depth += z
		}
		if maxX < 0 || minX >= float64(w) || maxY < 0 || minY >= float64(h) {
			return
		}
		if blend {
			var p pendingQuad
			p.n, p.tex, p.depth = 4, tex, depth*0.25
			copy(p.verts[:4], vs[:])
			r.pending = append(r.pending, p)
			return
		}
		r.rasterQuad(dst, zbuf, w, h, tex, vs, false, false)
		return
	}
	var cv [4]clipVert
	ex, ey, ez := proj.Eye[0], proj.Eye[1], proj.Eye[2]
	allBehind := true
	for ci := range 4 {
		vx, vy, vz := pts[ci][0]-ex, pts[ci][1]-ey, pts[ci][2]-ez
		zc := -(vx*proj.Dir[0] + vy*proj.Dir[1] + vz*proj.Dir[2])
		cv[ci] = clipVert{
			xc: vx*proj.Right[0] + vy*proj.Right[1] + vz*proj.Right[2],
			yc: vx*proj.Up[0] + vy*proj.Up[1] + vz*proj.Up[2],
			zc: zc,
			u:  rasterUV[ci][0],
			v:  rasterUV[ci][1],
			l:  lights[ci],
		}
		if zc >= rasterNear {
			allBehind = false
		}
	}
	if allBehind {
		return
	}
	var clipped [6]clipVert
	cp := cv[:]
	if cv[0].zc < rasterNear || cv[1].zc < rasterNear || cv[2].zc < rasterNear || cv[3].zc < rasterNear {
		n := clipNearQuad(cv, rasterNear, &clipped)
		if n < 3 {
			return
		}
		cp = clipped[:n]
	}
	var vs [6]rasterVert
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	var depth float64
	focal := proj.Focal
	for ci := range cp {
		invZ := 1 / cp[ci].zc
		x := proj.CenterX + focal*cp[ci].xc*invZ
		y := proj.CenterY - focal*cp[ci].yc*invZ
		vs[ci] = rasterVert{
			x: x, y: y, z: invZ, w: invZ,
			u: cp[ci].u * invZ, v: cp[ci].v * invZ, l: cp[ci].l * invZ,
		}
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
		depth += invZ
	}
	if maxX < 0 || minX >= float64(w) || maxY < 0 || minY >= float64(h) {
		return
	}
	n := len(cp)
	if blend {
		var p pendingQuad
		p.n, p.tex, p.depth = n, tex, depth/float64(n)
		copy(p.verts[:n], vs[:n])
		r.pending = append(r.pending, p)
		return
	}
	if n == 4 {
		r.rasterQuad(dst, zbuf, w, h, tex, [4]rasterVert{vs[0], vs[1], vs[2], vs[3]}, false, true)
		return
	}
	for i := 1; i+1 < n; i++ {
		r.rasterTri(dst, zbuf, w, h, tex, vs[0], vs[i], vs[i+1], false, true)
	}
}

func clipNearQuad(src [4]clipVert, near float64, out *[6]clipVert) int {
	m := 0
	prev := src[3]
	prevIn := prev.zc >= near
	for i := range 4 {
		cur := src[i]
		curIn := cur.zc >= near
		if curIn != prevIn {
			t := (near - prev.zc) / (cur.zc - prev.zc)
			out[m] = clipVert{
				xc: prev.xc + (cur.xc-prev.xc)*t,
				yc: prev.yc + (cur.yc-prev.yc)*t,
				zc: near,
				u:  prev.u + (cur.u-prev.u)*t,
				v:  prev.v + (cur.v-prev.v)*t,
				l:  prev.l + (cur.l-prev.l)*t,
			}
			m++
		}
		if curIn {
			out[m] = cur
			m++
		}
		prev, prevIn = cur, curIn
	}
	return m
}

func (r *Renderer) rasterQuad(dst *image.RGBA, zbuf []float64, w, h int, tex *Texture, v [4]rasterVert, blend, persp bool) {
	area := (v[1].x-v[0].x)*(v[2].y-v[0].y) - (v[1].y-v[0].y)*(v[2].x-v[0].x) +
		(v[2].x-v[1].x)*(v[3].y-v[1].y) - (v[2].y-v[1].y)*(v[3].x-v[1].x)
	if !(math.Abs(area) > 1e-9) {
		r.rasterTri(dst, zbuf, w, h, tex, v[0], v[1], v[2], blend, persp)
		r.rasterTri(dst, zbuf, w, h, tex, v[0], v[2], v[3], blend, persp)
		return
	}
	if area < 0 {
		v[1], v[3] = v[3], v[1]
	}
	minX := math.Min(v[0].x, math.Min(v[1].x, math.Min(v[2].x, v[3].x)))
	maxX := math.Max(v[0].x, math.Max(v[1].x, math.Max(v[2].x, v[3].x)))
	minY := math.Min(v[0].y, math.Min(v[1].y, math.Min(v[2].y, v[3].y)))
	maxY := math.Max(v[0].y, math.Max(v[1].y, math.Max(v[2].y, v[3].y)))
	if maxX < 0 || minX >= float64(w) || maxY < 0 || minY >= float64(h) {
		return
	}
	x0, x1 := int(math.Floor(minX)), int(math.Ceil(maxX))
	y0, y1 := int(math.Floor(minY)), int(math.Ceil(maxY))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	i0, i1, i2 := 0, 1, 2
	if math.Abs((v[1].x-v[0].x)*(v[2].y-v[0].y)-(v[1].y-v[0].y)*(v[2].x-v[0].x)) < 1e-6 {
		i0, i1, i2 = 0, 2, 3
	}
	det := (v[i1].x-v[i0].x)*(v[i2].y-v[i0].y) - (v[i1].y-v[i0].y)*(v[i2].x-v[i0].x)
	if !(math.Abs(det) > 1e-9) {
		r.rasterTri(dst, zbuf, w, h, tex, v[0], v[1], v[2], blend, persp)
		r.rasterTri(dst, zbuf, w, h, tex, v[0], v[2], v[3], blend, persp)
		return
	}
	invDet := 1 / det
	dx1, dy1 := v[i1].x-v[i0].x, v[i1].y-v[i0].y
	dx2, dy2 := v[i2].x-v[i0].x, v[i2].y-v[i0].y
	type plane struct{ gx, gy, c float64 }
	mk := func(sel func(rasterVert) float64) plane {
		f0, f1, f2 := sel(v[i0]), sel(v[i1]), sel(v[i2])
		d1, d2 := f1-f0, f2-f0
		gx := (dy2*d1 - dy1*d2) * invDet
		gy := (-dx2*d1 + dx1*d2) * invDet
		return plane{gx, gy, f0 - gx*v[i0].x - gy*v[i0].y}
	}
	pz := mk(func(a rasterVert) float64 { return a.z })
	pu := mk(func(a rasterVert) float64 { return a.u })
	pv := mk(func(a rasterVert) float64 { return a.v })
	pl := mk(func(a rasterVert) float64 { return a.l })
	var pwc plane
	if persp {
		pwc = mk(func(a rasterVert) float64 { return a.w })
	}
	var etl [4]bool
	e := [4]plane{}
	for i := range 4 {
		a, b := &v[i], &v[(i+1)&3]
		dx, dy := b.x-a.x, b.y-a.y
		gx, gy := -dy, dx
		e[i] = plane{gx, gy, -(gx*a.x + gy*a.y)}
		etl[i] = dy < 0 || (dy == 0 && dx > 0)
	}
	pix := &tex.Pix
	stride := dst.Stride
	out := dst.Pix
	px := float64(x0) + 0.5
	py := float64(y0) + 0.5
	for y := y0; y < y1; y++ {
		pxy := py
		r0 := e[0].gx*px + e[0].gy*pxy + e[0].c
		r1 := e[1].gx*px + e[1].gy*pxy + e[1].c
		r2 := e[2].gx*px + e[2].gy*pxy + e[2].c
		r3 := e[3].gx*px + e[3].gy*pxy + e[3].c
		zCur := pz.gx*px + pz.gy*pxy + pz.c
		uCur := pu.gx*px + pu.gy*pxy + pu.c
		vCur := pv.gx*px + pv.gy*pxy + pv.c
		lCur := pl.gx*px + pl.gy*pxy + pl.c
		var wCur float64
		if persp {
			wCur = pwc.gx*px + pwc.gy*pxy + pwc.c
		}
		yBase := y * stride
		zRow := zbuf[y*w:]
		for x := x0; x < x1; x++ {
			if (r0 > rasterEdgeEps || (r0 >= -rasterEdgeEps && etl[0])) &&
				(r1 > rasterEdgeEps || (r1 >= -rasterEdgeEps && etl[1])) &&
				(r2 > rasterEdgeEps || (r2 >= -rasterEdgeEps && etl[2])) &&
				(r3 > rasterEdgeEps || (r3 >= -rasterEdgeEps && etl[3])) &&
				zCur > zRow[x] {
				uu, vv, ll := uCur, vCur, lCur
				if persp {
					if wCur > 0 {
						invW := 1 / wCur
						uu *= invW
						vv *= invW
						ll *= invW
					} else {
						uu = -1
					}
				}
				if uu >= 0 {
					tx := int(uu)
					if tx > 15 {
						tx = 15
					}
					ty := int(vv)
					if ty < 0 {
						ty = 0
					} else if ty > 15 {
						ty = 15
					}
					c := pix[ty*16+tx]
					if c.A != 0 {
						off := yBase + x*4
						if !blend {
							if c.A >= 250 {
								out[off] = shadeByte(float64(c.R) * ll)
								out[off+1] = shadeByte(float64(c.G) * ll)
								out[off+2] = shadeByte(float64(c.B) * ll)
								out[off+3] = 255
								zRow[x] = zCur
							}
						} else {
							a := uint32(c.A)
							inv := 255 - a
							out[off] = uint8((uint32(shadeByte(float64(c.R)*ll))*a + uint32(out[off])*inv + 127) / 255)
							out[off+1] = uint8((uint32(shadeByte(float64(c.G)*ll))*a + uint32(out[off+1])*inv + 127) / 255)
							out[off+2] = uint8((uint32(shadeByte(float64(c.B)*ll))*a + uint32(out[off+2])*inv + 127) / 255)
							out[off+3] = uint8(a + (uint32(out[off+3])*inv+127)/255)
						}
					}
				}
			}
			r0 += e[0].gx
			r1 += e[1].gx
			r2 += e[2].gx
			r3 += e[3].gx
			zCur += pz.gx
			uCur += pu.gx
			vCur += pv.gx
			lCur += pl.gx
			if persp {
				wCur += pwc.gx
			}
		}
		py += 1
	}
}

func (r *Renderer) rasterTri(dst *image.RGBA, zbuf []float64, w, h int, tex *Texture, a, b, c rasterVert, blend, persp bool) {
	area := (b.x-a.x)*(c.y-a.y) - (b.y-a.y)*(c.x-a.x)
	if !(math.Abs(area) > 1e-9) {
		return
	}
	if area < 0 {
		b, c = c, b
		area = -area
	}
	minX := math.Min(a.x, math.Min(b.x, c.x))
	maxX := math.Max(a.x, math.Max(b.x, c.x))
	minY := math.Min(a.y, math.Min(b.y, c.y))
	maxY := math.Max(a.y, math.Max(b.y, c.y))
	if maxX < 0 || minX >= float64(w) || maxY < 0 || minY >= float64(h) {
		return
	}
	x0, x1 := int(math.Floor(minX)), int(math.Ceil(maxX))
	y0, y1 := int(math.Floor(minY)), int(math.Ceil(maxY))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	invArea := 1 / area
	tl0 := c.y < b.y || (c.y == b.y && c.x > b.x)
	tl1 := a.y < c.y || (a.y == c.y && a.x > c.x)
	tl2 := b.y < a.y || (b.y == a.y && b.x > a.x)
	stepX0, stepY0 := -(c.y - b.y), c.x-b.x
	stepX1, stepY1 := -(a.y - c.y), a.x-c.x
	stepX2, stepY2 := -(b.y - a.y), b.x-a.x
	px := float64(x0) + 0.5
	py := float64(y0) + 0.5
	e0 := (c.x-b.x)*(py-b.y) - (c.y-b.y)*(px-b.x)
	e1 := (a.x-c.x)*(py-c.y) - (a.y-c.y)*(px-c.x)
	e2 := (b.x-a.x)*(py-a.y) - (b.y-a.y)*(px-a.x)
	att := func(av, bv, cv float64) (start, sx, sy float64) {
		return (e0*av + e1*bv + e2*cv) * invArea,
			(stepX0*av + stepX1*bv + stepX2*cv) * invArea,
			(stepY0*av + stepY1*bv + stepY2*cv) * invArea
	}
	z, zSX, zSY := att(a.z, b.z, c.z)
	u, uSX, uSY := att(a.u, b.u, c.u)
	v, vSX, vSY := att(a.v, b.v, c.v)
	l, lSX, lSY := att(a.l, b.l, c.l)
	var ww, wSX, wSY float64
	if persp {
		ww, wSX, wSY = att(a.w, b.w, c.w)
	}
	pix := &tex.Pix
	stride := dst.Stride
	out := dst.Pix
	for y := y0; y < y1; y++ {
		r0, r1, r2 := e0, e1, e2
		zCur, uCur, vCur, lCur, wCur := z, u, v, l, ww
		yBase := y * stride
		zRow := zbuf[y*w:]
		for x := x0; x < x1; x++ {
			if (r0 > rasterEdgeEps || (r0 >= -rasterEdgeEps && tl0)) &&
				(r1 > rasterEdgeEps || (r1 >= -rasterEdgeEps && tl1)) &&
				(r2 > rasterEdgeEps || (r2 >= -rasterEdgeEps && tl2)) &&
				zCur > zRow[x] {
				uu, vv, ll := uCur, vCur, lCur
				if persp {
					if wCur > 0 {
						invW := 1 / wCur
						uu *= invW
						vv *= invW
						ll *= invW
					} else {
						uu = -1
					}
				}
				if uu >= 0 {
					tx := int(uu)
					if tx > 15 {
						tx = 15
					}
					ty := int(vv)
					if ty < 0 {
						ty = 0
					} else if ty > 15 {
						ty = 15
					}
					c := pix[ty*16+tx]
					if c.A != 0 {
						off := yBase + x*4
						if !blend {
							if c.A >= 250 {
								out[off] = shadeByte(float64(c.R) * ll)
								out[off+1] = shadeByte(float64(c.G) * ll)
								out[off+2] = shadeByte(float64(c.B) * ll)
								out[off+3] = 255
								zRow[x] = zCur
							}
						} else {
							a := uint32(c.A)
							inv := 255 - a
							out[off] = uint8((uint32(shadeByte(float64(c.R)*ll))*a + uint32(out[off])*inv + 127) / 255)
							out[off+1] = uint8((uint32(shadeByte(float64(c.G)*ll))*a + uint32(out[off+1])*inv + 127) / 255)
							out[off+2] = uint8((uint32(shadeByte(float64(c.B)*ll))*a + uint32(out[off+2])*inv + 127) / 255)
							out[off+3] = uint8(a + (uint32(out[off+3])*inv+127)/255)
						}
					}
				}
			}
			r0 += stepX0
			r1 += stepX1
			r2 += stepX2
			zCur += zSX
			uCur += uSX
			vCur += vSX
			lCur += lSX
			if persp {
				wCur += wSX
			}
		}
		e0 += stepY0
		e1 += stepY1
		e2 += stepY2
		z += zSY
		u += uSY
		v += vSY
		l += lSY
		if persp {
			ww += wSY
		}
	}
}

func shadeByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

type point struct{ x, y float64 }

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
