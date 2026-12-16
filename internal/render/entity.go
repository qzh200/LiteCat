package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"litecat/internal/assets"
	"litecat/internal/model"
	"litecat/internal/modres"
	"math"
	"strconv"
	"strings"
	"sync"
)

type rawImage struct {
	w, h int
	pix  []RGBA
}

var rawImageCache sync.Map

func entityImage(path string) *rawImage {
	key := assetPrefix() + path
	if v, ok := rawImageCache.Load(key); ok {
		return v.(*rawImage)
	}
	var img image.Image
	if st := modres.VanillaStore(); st != nil {
		ref := "minecraft:" + strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".png")
		img = st.Texture(ref)
	}
	if img == nil {
		data, err := assets.MCTextures.ReadFile("mctex/" + path)
		if err != nil {
			return nil
		}
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		img = decoded
	}
	b := img.Bounds()
	raw := &rawImage{w: b.Dx(), h: b.Dy(), pix: make([]RGBA, b.Dx()*b.Dy())}
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			raw.pix[y*raw.w+x] = RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
		}
	}
	rawImageCache.Store(key, raw)
	return raw
}

func sampleEntityRect(path string, u0, v0, u1, v1 float64, name string, tint *RGBA) *Texture {
	tintKey := ""
	if tint != nil {
		tintKey = fmt.Sprintf("|t:%d:%d:%d", tint.R, tint.G, tint.B)
	}
	key := "ent|" + assetPrefix() + path + "|" + strconv.FormatFloat(u0, 'g', -1, 64) + "," + strconv.FormatFloat(v0, 'g', -1, 64) + "," +
		strconv.FormatFloat(u1, 'g', -1, 64) + "," + strconv.FormatFloat(v1, 'g', -1, 64) + "|" + name + tintKey
	return cachedTexture(key, func() *Texture {
		img := entityImage(path)
		if img == nil || img.w == 0 || img.h == 0 {
			return nil
		}
		var pix [256]RGBA
		for y := range 16 {
			t := (float64(y) + 0.5) / 16
			fy := v0 + (v1-v0)*t
			ty := int(math.Floor(fy))
			if ty < 0 {
				ty = 0
			} else if ty >= img.h {
				ty = img.h - 1
			}
			for x := range 16 {
				s := (float64(x) + 0.5) / 16
				fx := u0 + (u1-u0)*s
				tx := int(math.Floor(fx))
				if tx < 0 {
					tx = 0
				} else if tx >= img.w {
					tx = img.w - 1
				}
				c := img.pix[ty*img.w+tx]
				if tint != nil {
					c.R = uint8(uint16(c.R) * uint16(tint.R) / 255)
					c.G = uint8(uint16(c.G) * uint16(tint.G) / 255)
					c.B = uint8(uint16(c.B) * uint16(tint.B) / 255)
				}
				pix[y*16+x] = c
			}
		}
		return finished(pix, name)
	})
}

type emat [16]float64

func ematIdentity() emat {
	return emat{0: 1, 5: 1, 10: 1, 15: 1}
}
func ematTranslate(x, y, z float64) emat {
	m := ematIdentity()
	m[3], m[7], m[11] = x, y, z
	return m
}
func ematScale(x, y, z float64) emat {
	m := ematIdentity()
	m[0], m[5], m[10] = x, y, z
	return m
}
func ematRotX(deg float64) emat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return emat{0: 1, 5: c, 6: -s, 9: s, 10: c, 15: 1}
}
func ematRotY(deg float64) emat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return emat{0: c, 2: s, 5: 1, 8: -s, 10: c, 15: 1}
}
func ematRotZ(deg float64) emat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return emat{0: c, 1: -s, 4: s, 5: c, 10: 1, 15: 1}
}
func (a emat) mul(b emat) emat {
	var m emat
	for i := range 4 {
		for j := range 4 {
			var v float64
			for k := range 4 {
				v += a[i*4+k] * b[k*4+j]
			}
			m[i*4+j] = v
		}
	}
	return m
}
func (m emat) point(p [3]float64) [3]float64 {
	return [3]float64{
		m[0]*p[0] + m[1]*p[1] + m[2]*p[2] + m[3],
		m[4]*p[0] + m[5]*p[1] + m[6]*p[2] + m[7],
		m[8]*p[0] + m[9]*p[1] + m[10]*p[2] + m[11],
	}
}
func (m emat) dir(p [3]float64) vec3 {
	return vec3{
		m[0]*p[0] + m[1]*p[1] + m[2]*p[2],
		m[4]*p[0] + m[5]*p[1] + m[6]*p[2],
		m[8]*p[0] + m[9]*p[1] + m[10]*p[2],
	}
}

type entityBuilder struct {
	name  string
	tex   []*Texture
	index map[string]uint8
	quads []ModelQuad
}

func newEntityBuilder(name string) *entityBuilder {
	return &entityBuilder{name: name, index: map[string]uint8{}}
}
func (b *entityBuilder) texture(path string, u0, v0, u1, v1 float64, tint *RGBA) uint8 {
	tintKey := ""
	if tint != nil {
		tintKey = fmt.Sprintf("|t:%d:%d:%d", tint.R, tint.G, tint.B)
	}
	key := path + "|" + strconv.FormatFloat(u0, 'g', -1, 64) + "," + strconv.FormatFloat(v0, 'g', -1, 64) + "," +
		strconv.FormatFloat(u1, 'g', -1, 64) + "," + strconv.FormatFloat(v1, 'g', -1, 64) + tintKey
	if i, ok := b.index[key]; ok {
		return i
	}
	t := sampleEntityRect(path, u0, v0, u1, v1, b.name, tint)
	if t == nil {
		return 0
	}
	if len(b.tex) >= 256 {
		return 0
	}
	i := uint8(len(b.tex))
	b.tex = append(b.tex, t)
	b.index[key] = i
	return i
}

type entityCubeDef struct {
	path     string
	u, v     float64
	min, max [3]float64
	grow     float64
	faces    uint8
	matrix   emat
	mirror   bool
	tint     *RGBA
}

const entityAllFaces = facePosX | faceNegX | facePosY | faceNegY | facePosZ | faceNegZ

func (b *entityBuilder) cube(d entityCubeDef) {
	w := d.max[0] - d.min[0]
	h := d.max[1] - d.min[1]
	dep := d.max[2] - d.min[2]
	minX, minY, minZ := d.min[0]-d.grow, d.min[1]-d.grow, d.min[2]-d.grow
	maxX, maxY, maxZ := d.max[0]+d.grow, d.max[1]+d.grow, d.max[2]+d.grow
	if d.mirror {
		minX, maxX = maxX, minX
	}
	u0 := d.u
	u1 := d.u + dep
	u2 := d.u + dep + w
	u22 := d.u + dep + 2*w
	u3 := d.u + dep + w + dep
	u4 := d.u + dep + 2*w + dep
	v0 := d.v
	v1 := d.v + dep
	v2 := d.v + dep + h
	t0 := [3]float64{minX, minY, minZ}
	t1 := [3]float64{maxX, minY, minZ}
	t2 := [3]float64{maxX, maxY, minZ}
	t3 := [3]float64{minX, maxY, minZ}
	l0 := [3]float64{minX, minY, maxZ}
	l1 := [3]float64{maxX, minY, maxZ}
	l2 := [3]float64{maxX, maxY, maxZ}
	l3 := [3]float64{minX, maxY, maxZ}
	type faceDef struct {
		bit  uint8
		dir  [3]float64
		vs   [4][3]float64
		rect [4]float64
	}
	faces := [6]faceDef{
		{faceNegY, [3]float64{0, -1, 0}, [4][3]float64{l1, l0, t0, t1}, [4]float64{u1, v0, u2, v1}},
		{facePosY, [3]float64{0, 1, 0}, [4][3]float64{t2, t3, l3, l2}, [4]float64{u2, v1, u22, v0}},
		{faceNegX, [3]float64{-1, 0, 0}, [4][3]float64{t0, l0, l3, t3}, [4]float64{u0, v1, u1, v2}},
		{faceNegZ, [3]float64{0, 0, -1}, [4][3]float64{t1, t0, t3, t2}, [4]float64{u1, v1, u2, v2}},
		{facePosX, [3]float64{1, 0, 0}, [4][3]float64{l1, t1, t2, l2}, [4]float64{u2, v1, u3, v2}},
		{facePosZ, [3]float64{0, 0, 1}, [4][3]float64{l0, l1, l2, l3}, [4]float64{u3, v1, u4, v2}},
	}
	for _, f := range faces {
		if d.faces&f.bit == 0 {
			continue
		}
		order := [4]int{2, 3, 0, 1}
		var pts [4][3]float64
		for ci, oi := range order {
			p := f.vs[oi]
			pts[ci] = d.matrix.point([3]float64{p[0] / 16, p[1] / 16, p[2] / 16})
		}
		a := vec3{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
		bb := vec3{pts[3][0] - pts[0][0], pts[3][1] - pts[0][1], pts[3][2] - pts[0][2]}
		cr := a.cross(bb)
		if cr.dot(cr) < 1e-14 {
			continue
		}
		tex := b.texture(d.path, f.rect[0], f.rect[1], f.rect[2], f.rect[3], d.tint)
		if int(tex) >= len(b.tex) || opaquePixels(b.tex[tex]) == 0 {
			continue
		}
		dir := d.matrix.dir(f.dir)
		b.quads = append(b.quads, ModelQuad{
			Pts:      pts,
			Tex:      tex,
			Shade:    shadeForNormal(dir),
			TwoSided: true,
		})
	}
}

func (b *entityBuilder) model(key string) (blockModel, bool) {
	if len(b.quads) == 0 {
		return blockModel{}, false
	}
	return blockModel{
		quads:    b.quads,
		shapeKey: "ent:" + b.name + ":" + key,
		tex:      BlockTextures{Parts: [][6]*Texture{{}}, Extra: b.tex},
	}, true
}

func entityFacingAngle(facing string) float64 {
	switch facing {
	case "east":
		return 90
	case "west":
		return -90
	case "north":
		return 180
	}
	return 0
}

func chestModel(st model.BlockState, base string) blockModel {
	facing := st.Props["facing"]
	if facing == "" {
		facing = "north"
	}
	typ := st.Props["type"]
	if typ != "left" && typ != "right" {
		typ = "single"
	}
	texName := "normal"
	switch base {
	case "ender_chest":
		texName = "ender"
		typ = "single"
	case "trapped_chest":
		texName = "trapped"
	case "copper_chest":
		texName = "copper"
	case "exposed_copper_chest":
		texName = "copper_exposed"
	case "weathered_copper_chest":
		texName = "copper_weathered"
	case "oxidized_copper_chest":
		texName = "copper_oxidized"
	}
	if typ == "left" {
		texName += "_left"
	} else if typ == "right" {
		texName += "_right"
	}
	path := "entity/chest/" + texName + ".png"
	b := newEntityBuilder(base)
	root := ematTranslate(0.5, 0.5, 0.5).mul(ematRotY(entityFacingAngle(facing))).mul(ematTranslate(-0.5, -0.5, -0.5))
	lidFix := root.mul(ematTranslate(0, 9.0/16, 1.0/16))
	var main [3]float64
	var mainMax [3]float64
	var lockMin [3]float64
	var lockW float64
	switch typ {
	case "left":
		main = [3]float64{0, 0, 1}
		mainMax = [3]float64{15, 10, 15}
		lockMin = [3]float64{0, -2, 14}
		lockW = 1
	case "right":
		main = [3]float64{1, 0, 1}
		mainMax = [3]float64{16, 10, 15}
		lockMin = [3]float64{15, -2, 14}
		lockW = 1
	default:
		main = [3]float64{1, 0, 1}
		mainMax = [3]float64{15, 10, 15}
		lockMin = [3]float64{7, -2, 14}
		lockW = 2
	}
	width := mainMax[0] - main[0]
	b.cube(entityCubeDef{path: path, u: 0, v: 19, min: main, max: mainMax, faces: entityAllFaces, matrix: root})
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{main[0], 0, 0}, max: [3]float64{main[0] + width, 5, 14}, faces: entityAllFaces, matrix: lidFix})
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: lockMin, max: [3]float64{lockMin[0] + lockW, 2, 15}, faces: entityAllFaces, matrix: lidFix})
	m, _ := b.model(facing + ":" + typ)
	return m
}

func dyeColor(name string) (RGBA, bool) {
	colors := map[string]uint32{
		"white": 0xFFFFFF, "orange": 0xD87F33, "magenta": 0xB24CD8, "light_blue": 0x6699D8,
		"yellow": 0xE5E533, "lime": 0x7FCC19, "pink": 0xF27FA5, "gray": 0x4C4C4C,
		"light_gray": 0x999999, "cyan": 0x4C7F99, "purple": 0x7F3FB2, "blue": 0x334CB2,
		"brown": 0x664C33, "green": 0x667F33, "red": 0x993333, "black": 0x191919,
	}
	v, ok := colors[name]
	return RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, ok
}

func modelPartMatrix(x, y, z, zRot, yRot, xRot, scale float64) emat {
	m := ematTranslate(x/16, y/16, z/16)
	if zRot != 0 {
		m = m.mul(ematRotZ(zRot))
	}
	if yRot != 0 {
		m = m.mul(ematRotY(yRot))
	}
	if xRot != 0 {
		m = m.mul(ematRotX(xRot))
	}
	if scale != 1 {
		m = m.mul(ematScale(scale, scale, scale))
	}
	return m
}

func bedModel(st model.BlockState, base string) blockModel {
	if !strings.HasSuffix(base, "_bed") {
		return blockModel{}
	}
	color := strings.TrimSuffix(base, "_bed")
	if _, ok := dyeColor(color); !ok {
		return blockModel{}
	}
	facing := st.Props["facing"]
	if facing == "" {
		facing = "north"
	}
	head := st.Props["part"] != "foot"
	yRot := entityFacingAngle(facing)
	if facing == "south" {
		yRot = 0
	} else if facing == "west" {
		yRot = 90
	} else if facing == "north" {
		yRot = 180
	} else if facing == "east" {
		yRot = 270
	}
	root := ematTranslate(0, 0.5625, 0).mul(ematRotX(90)).mul(ematTranslate(0.5, 0.5, 0.5)).mul(ematRotZ(180 + yRot)).mul(ematTranslate(-0.5, -0.5, -0.5))
	path := "entity/bed/" + color + ".png"
	b := newEntityBuilder(base)
	if head {
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{0, 0, 0}, max: [3]float64{16, 16, 6}, faces: entityAllFaces, matrix: root})
		leftLeg := root.mul(modelPartMatrix(0, 0, 0, 90, 0, 90, 1))
		b.cube(entityCubeDef{path: path, u: 50, v: 6, min: [3]float64{0, 6, 0}, max: [3]float64{3, 9, 3}, faces: entityAllFaces, matrix: leftLeg})
		rightLeg := root.mul(modelPartMatrix(0, 0, 0, 180, 0, 90, 1))
		b.cube(entityCubeDef{path: path, u: 50, v: 18, min: [3]float64{-16, 6, 0}, max: [3]float64{-13, 9, 3}, faces: entityAllFaces, matrix: rightLeg})
	} else {
		b.cube(entityCubeDef{path: path, u: 0, v: 22, min: [3]float64{0, 0, 0}, max: [3]float64{16, 16, 6}, faces: entityAllFaces, matrix: root})
		leftLeg := root.mul(modelPartMatrix(0, 0, 0, 0, 0, 90, 1))
		b.cube(entityCubeDef{path: path, u: 50, v: 0, min: [3]float64{0, 6, -16}, max: [3]float64{3, 9, -13}, faces: entityAllFaces, matrix: leftLeg})
		rightLeg := root.mul(modelPartMatrix(0, 0, 0, 270, 0, 90, 1))
		b.cube(entityCubeDef{path: path, u: 50, v: 12, min: [3]float64{-16, 6, -16}, max: [3]float64{-13, 9, -13}, faces: entityAllFaces, matrix: rightLeg})
	}
	m, _ := b.model(facing + ":" + st.Props["part"])
	return m
}

func bannerModel(st model.BlockState, base string) blockModel {
	wall := strings.HasSuffix(base, "_wall_banner")
	stem := strings.TrimSuffix(strings.TrimSuffix(base, "_wall_banner"), "_banner")
	tint, ok := dyeColor(stem)
	if !ok {
		return blockModel{}
	}
	path := "entity/banner/banner_base.png"
	var angle float64
	if wall {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		angle = entityFacingAngle(facing)
	} else {
		r := propFloat(st, "rotation", 0)
		angle = -r * 22.5
	}
	root := ematTranslate(0.5, 0, 0.5).mul(ematRotY(angle)).mul(ematScale(2.0/3, -2.0/3, -2.0/3))
	b := newEntityBuilder(base)
	if wall {
		b.cube(entityCubeDef{path: path, u: 0, v: 42, min: [3]float64{-10, -20.5, 9.5}, max: [3]float64{10, -18.5, 11.5}, faces: entityAllFaces, matrix: root})
		flagM := root.mul(ematTranslate(0, -20.5/16, 10.5/16))
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-10, 0, -2}, max: [3]float64{10, 40, -1}, faces: entityAllFaces, matrix: flagM, tint: &tint})
	} else {
		b.cube(entityCubeDef{path: path, u: 44, v: 0, min: [3]float64{-1, -42, -1}, max: [3]float64{1, 0, 1}, faces: entityAllFaces, matrix: root})
		b.cube(entityCubeDef{path: path, u: 0, v: 42, min: [3]float64{-10, -44, -1}, max: [3]float64{10, -42, 1}, faces: entityAllFaces, matrix: root})
		flagM := root.mul(ematTranslate(0, -44.0/16, 0))
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-10, 0, -2}, max: [3]float64{10, 40, -1}, faces: entityAllFaces, matrix: flagM, tint: &tint})
	}
	m, _ := b.model(base)
	return m
}

func skullModel(st model.BlockState, base string) blockModel {
	wall := strings.Contains(base, "_wall_")
	kind := base
	kind = strings.TrimSuffix(kind, "_wall_head")
	kind = strings.TrimSuffix(kind, "_wall_skull")
	kind = strings.TrimSuffix(kind, "_head")
	kind = strings.TrimSuffix(kind, "_skull")
	path := ""
	switch kind {
	case "skeleton":
		path = "entity/skeleton/skeleton.png"
	case "wither_skeleton":
		path = "entity/skeleton/wither_skeleton.png"
	case "zombie":
		path = "entity/zombie/zombie.png"
	case "creeper":
		path = "entity/creeper/creeper.png"
	case "dragon":
		path = "entity/enderdragon/dragon.png"
	case "piglin":
		path = "entity/piglin/piglin.png"
	case "player":
		path = "entity/player/wide/steve.png"
	default:
		return blockModel{}
	}
	var root emat
	if wall {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		fx, fz := 0.0, 0.0
		switch facing {
		case "north":
			fz = -1
		case "south":
			fz = 1
		case "east":
			fx = 1
		case "west":
			fx = -1
		}
		root = ematTranslate(0.5-fx*0.25, 0.25, 0.5-fz*0.25).mul(ematScale(-1, -1, 1))
		root = root.mul(ematRotY(entityFacingAngle(facing)))
	} else {
		rot := propFloat(st, "rotation", 0) * 22.5
		root = ematTranslate(0.5, 0, 0.5).mul(ematScale(-1, -1, 1)).mul(ematRotY(rot))
	}
	b := newEntityBuilder(base)
	if kind == "piglin" {
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-5, -8, -4}, max: [3]float64{5, 0, 4}, faces: entityAllFaces, matrix: root})
		b.cube(entityCubeDef{path: path, u: 31, v: 1, min: [3]float64{-2, -4, -5}, max: [3]float64{2, 0, -4}, faces: entityAllFaces, matrix: root})
		b.cube(entityCubeDef{path: path, u: 2, v: 4, min: [3]float64{2, -2, -5}, max: [3]float64{3, 0, -4}, faces: entityAllFaces, matrix: root})
		b.cube(entityCubeDef{path: path, u: 2, v: 0, min: [3]float64{-3, -2, -5}, max: [3]float64{-2, 0, -4}, faces: entityAllFaces, matrix: root})
		leftEar := root.mul(modelPartMatrix(4.5, -6, 0, 40.1, 0, 0, 1))
		b.cube(entityCubeDef{path: path, u: 51, v: 6, min: [3]float64{0, 0, -2}, max: [3]float64{1, 5, 2}, faces: entityAllFaces, matrix: leftEar})
		rightEar := root.mul(modelPartMatrix(-4.5, -6, 0, -40.1, 0, 0, 1))
		b.cube(entityCubeDef{path: path, u: 39, v: 6, min: [3]float64{-1, 0, -2}, max: [3]float64{0, 5, 2}, faces: entityAllFaces, matrix: rightEar})
	} else {
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-4, -8, -4}, max: [3]float64{4, 0, 4}, faces: entityAllFaces, matrix: root})
		if kind == "player" {
			b.cube(entityCubeDef{path: path, u: 32, v: 0, min: [3]float64{-4, -8, -4}, max: [3]float64{4, 0, 4}, grow: 0.25, faces: entityAllFaces, matrix: root})
		}
	}
	m, _ := b.model(base)
	return m
}

func directionRotation(facing string) emat {
	switch facing {
	case "down":
		return ematRotX(180)
	case "north":
		return ematRotX(90).mul(ematRotZ(180))
	case "south":
		return ematRotX(90)
	case "west":
		return ematRotX(90).mul(ematRotZ(90))
	case "east":
		return ematRotX(90).mul(ematRotZ(-90))
	}
	return ematIdentity()
}

func shulkerModel(st model.BlockState, base string) blockModel {
	color := strings.TrimSuffix(base, "_shulker_box")
	texName := "shulker.png"
	if color != "" && color != "shulker_box" {
		texName = "shulker_" + color + ".png"
	}
	path := "entity/shulker/" + texName
	facing := st.Props["facing"]
	if facing == "" {
		facing = "up"
	}
	root := ematTranslate(0.5, 0.5, 0.5).mul(ematScale(0.9995, 0.9995, 0.9995)).mul(directionRotation(facing)).mul(ematScale(1, -1, -1)).mul(ematTranslate(0, -1, 0))
	b := newEntityBuilder(base)
	lidBase := root.mul(ematTranslate(0, 24.0/16, 0))
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-8, -16, -8}, max: [3]float64{8, -4, 8}, faces: entityAllFaces, matrix: lidBase})
	b.cube(entityCubeDef{path: path, u: 0, v: 28, min: [3]float64{-8, -8, -8}, max: [3]float64{8, 0, 8}, faces: entityAllFaces, matrix: lidBase})
	headM := root.mul(ematTranslate(0, 12.0/16, 0))
	b.cube(entityCubeDef{path: path, u: 0, v: 52, min: [3]float64{-3, 0, -3}, max: [3]float64{3, 6, 3}, faces: entityAllFaces, matrix: headM})
	m, _ := b.model(facing)
	return m
}

func dragonHeadModel(st model.BlockState) blockModel {
	path := "entity/enderdragon/dragon.png"
	wall := strings.Contains(st.Name, "_wall_")
	var root emat
	if wall {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		fx, fz := 0.0, 0.0
		switch facing {
		case "north":
			fz = -1
		case "south":
			fz = 1
		case "east":
			fx = 1
		case "west":
			fx = -1
		}
		root = ematTranslate(0.5-fx*0.25, 0.25, 0.5-fz*0.25).mul(ematScale(-1, -1, 1))
		root = root.mul(ematRotY(entityFacingAngle(facing)))
	} else {
		rot := propFloat(st, "rotation", 0) * 22.5
		root = ematTranslate(0.5, 0, 0.5).mul(ematScale(-1, -1, 1)).mul(ematRotY(rot))
	}
	head := root.mul(ematTranslate(0, -7.986666/16, 0)).mul(ematScale(0.75, 0.75, 0.75))
	b := newEntityBuilder("dragon_head")
	b.cube(entityCubeDef{path: path, u: 176, v: 44, min: [3]float64{-6, -1, -24}, max: [3]float64{6, 4, -8}, faces: entityAllFaces, matrix: head})
	b.cube(entityCubeDef{path: path, u: 112, v: 30, min: [3]float64{-8, -8, -10}, max: [3]float64{8, 8, 6}, faces: entityAllFaces, matrix: head})
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-5, -12, -4}, max: [3]float64{-3, -8, 2}, faces: entityAllFaces, matrix: head})
	b.cube(entityCubeDef{path: path, u: 112, v: 0, min: [3]float64{-5, -3, -22}, max: [3]float64{-3, -1, -18}, faces: entityAllFaces, matrix: head})
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{3, -12, -4}, max: [3]float64{5, -8, 2}, faces: entityAllFaces, matrix: head})
	b.cube(entityCubeDef{path: path, u: 112, v: 0, min: [3]float64{3, -3, -22}, max: [3]float64{5, -1, -18}, faces: entityAllFaces, matrix: head})
	jaw := head.mul(ematTranslate(0, 4.0/16, -8.0/16))
	b.cube(entityCubeDef{path: path, u: 176, v: 65, min: [3]float64{-6, 0, -16}, max: [3]float64{6, 4, 0}, faces: entityAllFaces, matrix: jaw})
	m, _ := b.model(st.Name)
	return m
}

func conduitModel() blockModel {
	path := "entity/conduit/base.png"
	root := ematTranslate(0.5, 0.5, 0.5)
	b := newEntityBuilder("conduit")
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-3, -3, -3}, max: [3]float64{3, 3, 3}, faces: entityAllFaces, matrix: root})
	m, _ := b.model("conduit")
	return m
}

func decoratedPotModel(st model.BlockState) blockModel {
	basePath := "entity/decorated_pot/decorated_pot_base.png"
	sidePath := "entity/decorated_pot/decorated_pot_side.png"
	b := newEntityBuilder("decorated_pot")
	neckRot := ematTranslate(0, 37.0/16, 16.0/16).mul(ematRotX(180))
	b.cube(entityCubeDef{path: basePath, u: 0, v: 0, min: [3]float64{4, 17, 4}, max: [3]float64{12, 20, 12}, grow: -0.1, faces: entityAllFaces, matrix: neckRot})
	b.cube(entityCubeDef{path: basePath, u: 0, v: 5, min: [3]float64{5, 20, 5}, max: [3]float64{11, 21, 11}, grow: 0.2, faces: entityAllFaces, matrix: neckRot})
	top := ematTranslate(1.0/16, 16.0/16, 1.0/16)
	b.cube(entityCubeDef{path: basePath, u: -14, v: 13, min: [3]float64{0, 0, 0}, max: [3]float64{14, 0, 14}, faces: facePosY | faceNegY, matrix: top})
	bottom := ematTranslate(1.0/16, 0, 1.0/16)
	b.cube(entityCubeDef{path: basePath, u: -14, v: 13, min: [3]float64{0, 0, 0}, max: [3]float64{14, 0, 14}, faces: facePosY | faceNegY, matrix: bottom})
	facing := st.Props["facing"]
	if facing == "" {
		facing = "north"
	}
	rot := ematTranslate(0.5, 0, 0.5).mul(ematRotY(180 + entityFacingAngle(facing))).mul(ematTranslate(-0.5, 0, -0.5))
	side := func(px, pz, xr, yr, zr float64) emat {
		m := ematTranslate(px/16, 16.0/16, pz/16)
		if zr != 0 {
			m = m.mul(ematRotZ(zr))
		}
		if yr != 0 {
			m = m.mul(ematRotY(yr))
		}
		if xr != 0 {
			m = m.mul(ematRotX(xr))
		}
		return rot.mul(m)
	}
	sideDef := entityCubeDef{path: sidePath, u: 1, v: 0, min: [3]float64{0, 0, 0}, max: [3]float64{14, 16, 0}, faces: faceNegZ}
	d := sideDef
	d.matrix = side(15, 1, 0, 0, 180)
	b.cube(d)
	d.matrix = side(1, 1, 0, -90, 180)
	b.cube(d)
	d.matrix = side(15, 15, 0, 90, 180)
	b.cube(d)
	d.matrix = side(1, 15, 180, 0, 0)
	b.cube(d)
	m, _ := b.model("decorated_pot")
	return m
}

func endPortalTexture(b *entityBuilder) uint8 {
	key := "end_portal|surface"
	if i, ok := b.index[key]; ok {
		return i
	}
	img := entityImage("entity/end_portal/end_portal.png")
	if img == nil || img.w == 0 || img.h == 0 {
		return 0
	}
	var pix [256]RGBA
	for y := range 16 {
		for x := range 16 {
			sx := (x*4 + 2) * img.w / 64
			sy := (y*4 + 2) * img.h / 64
			var r, g, bl, n int
			for dy := 0; dy < img.h/64; dy++ {
				for dx := 0; dx < img.w/64; dx++ {
					px, py := sx+dx, sy+dy
					if px >= img.w || py >= img.h {
						continue
					}
					c := img.pix[py*img.w+px]
					if c.A > 20 {
						r += int(c.R)
						g += int(c.G)
						bl += int(c.B)
						n++
					}
				}
			}
			if n > 0 {
				pix[y*16+x] = RGBA{R: clampColor(float64(r) / float64(n)), G: clampColor(float64(g) / float64(n)), B: clampColor(float64(bl) / float64(n)), A: 255}
			} else {
				pix[y*16+x] = RGBA{R: 5, G: 6, B: 14, A: 255}
			}
		}
	}
	t := finished(pix, b.name)
	i := uint8(len(b.tex))
	b.tex = append(b.tex, t)
	b.index[key] = i
	return i
}

func endPortalModel() blockModel {
	b := newEntityBuilder("end_portal")
	// A horizontal starfield plane just below the frame top, matching the vanilla portal surface.
	const y = 12.0 / 16
	var pts [4][3]float64
	pts[0] = [3]float64{0, y, 1}
	pts[1] = [3]float64{1, y, 1}
	pts[2] = [3]float64{1, y, 0}
	pts[3] = [3]float64{0, y, 0}
	tex := endPortalTexture(b)
	b.quads = append(b.quads, ModelQuad{Pts: pts, Tex: tex, Shade: 1, TwoSided: true})
	m, _ := b.model("end_portal")
	return m
}

func vec3Of(p [3]float64) vec3 { return vec3{p[0], p[1], p[2]} }

func signPlaneCorners(root emat, tl, tr, bl [3]float64) SignPlane {
	return SignPlane{
		TL:    vec3Of(root.point([3]float64{tl[0] / 16, tl[1] / 16, tl[2] / 16})),
		TR:    vec3Of(root.point([3]float64{tr[0] / 16, tr[1] / 16, tr[2] / 16})),
		BL:    vec3Of(root.point([3]float64{bl[0] / 16, bl[1] / 16, bl[2] / 16})),
		Valid: true,
	}
}

func signPlanks(base string) string {
	for _, suffix := range []string{"_wall_hanging_sign", "_hanging_sign", "_wall_sign", "_sign"} {
		if stem, ok := strings.CutSuffix(base, suffix); ok {
			if stem == "" || stem == "sign" {
				return "oak_planks"
			}
			return stem + "_planks"
		}
	}
	return "oak_planks"
}

func signModel(st model.BlockState, base string) (blockModel, bool) {
	wood := signPlanks(base)
	if strings.Contains(base, "hanging_sign") {
		return hangingSignModel(st, base, wood)
	}
	wall := strings.Contains(base, "_wall_sign")
	woodName := strings.TrimSuffix(wood, "_planks")
	path := "entity/signs/" + woodName + ".png"
	rot := propFloat(st, "rotation", 0) * 22.5
	angle := -rot
	if wall {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		angle = entityFacingAngle(facing)
	}
	root := ematTranslate(0.5, 0.5, 0.5).mul(ematRotY(angle))
	if wall {
		root = root.mul(ematTranslate(0, -0.3125, -0.4375))
	}
	root = root.mul(ematScale(2.0/3, -2.0/3, -2.0/3))
	b := newEntityBuilder(base)
	b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-12, -14, -1}, max: [3]float64{12, -2, 1}, faces: entityAllFaces, matrix: root})
	if !wall {
		b.cube(entityCubeDef{path: path, u: 0, v: 14, min: [3]float64{-1, -2, -1}, max: [3]float64{1, 12, 1}, faces: entityAllFaces, matrix: root})
	}
	m, ok := b.model(base)
	if !ok {
		return blockModel{}, false
	}
	m.signFront = signPlaneCorners(root, [3]float64{-12, -14, -1.25}, [3]float64{12, -14, -1.25}, [3]float64{-12, -2, -1.25})
	m.signBack = signPlaneCorners(root, [3]float64{12, -14, 1.25}, [3]float64{-12, -14, 1.25}, [3]float64{12, -2, 1.25})
	return m, true
}

func hangingSignModel(st model.BlockState, base, wood string) (blockModel, bool) {
	woodName := strings.TrimSuffix(wood, "_planks")
	path := "entity/signs/hanging/" + woodName + ".png"
	wall := strings.Contains(base, "_wall_hanging_sign")
	attached := st.Props["attached"] == "true"
	angle := 0.0
	if wall {
		facing := st.Props["facing"]
		if facing == "" {
			facing = "north"
		}
		angle = entityFacingAngle(facing)
	} else {
		angle = -propFloat(st, "rotation", 0) * 22.5
	}
	root := ematTranslate(0.5, 0.9375, 0.5).mul(ematRotY(angle)).mul(ematTranslate(0, -0.3125, 0)).mul(ematScale(1, -1, -1))
	b := newEntityBuilder(base)
	b.cube(entityCubeDef{path: path, u: 0, v: 12, min: [3]float64{-7, 0, -1}, max: [3]float64{7, 10, 1}, faces: entityAllFaces, matrix: root})
	if wall {
		b.cube(entityCubeDef{path: path, u: 0, v: 0, min: [3]float64{-8, -6, -2}, max: [3]float64{8, -4, 2}, faces: entityAllFaces, matrix: root})
	}
	if wall || !attached {
		chain := func(x, yRot float64, u, v float64) {
			m := root.mul(modelPartMatrix(x, -6, 0, 0, yRot, 0, 1))
			b.cube(entityCubeDef{path: path, u: u, v: v, min: [3]float64{-1.5, 0, 0}, max: [3]float64{1.5, 6, 0}, faces: entityAllFaces, matrix: m})
		}
		chain(-5, -45, 0, 6)
		chain(-5, 45, 6, 6)
		chain(5, -45, 0, 6)
		chain(5, 45, 6, 6)
	}
	if attached && !wall {
		b.cube(entityCubeDef{path: path, u: 14, v: 6, min: [3]float64{-6, -6, 0}, max: [3]float64{6, 0, 0}, faces: entityAllFaces, matrix: root})
	}
	m, ok := b.model(base)
	if !ok {
		return blockModel{}, false
	}
	m.signFront = signPlaneCorners(root, [3]float64{-7, 0, -1.25}, [3]float64{7, 0, -1.25}, [3]float64{-7, 10, -1.25})
	m.signBack = signPlaneCorners(root, [3]float64{7, 0, 1.25}, [3]float64{-7, 0, 1.25}, [3]float64{7, 10, 1.25})
	return m, true
}
