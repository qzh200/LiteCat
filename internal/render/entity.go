package render

import (
	"fmt"
	"image"
	"image/color"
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
		img = st.Texture("minecraft:" + strings.TrimSuffix(strings.TrimPrefix(path, "/"), ".png"))
	}
	if img == nil {
		return nil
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
func tintKey(tint *RGBA) string {
	if tint == nil {
		return ""
	}
	return fmt.Sprintf("|t:%d:%d:%d", tint.R, tint.G, tint.B)
}
func entRectKey(path string, u0, v0, u1, v1 float64) string {
	f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	return path + "|" + f(u0) + "," + f(v0) + "," + f(u1) + "," + f(v1)
}
func sampleEntityRect(path string, u0, v0, u1, v1 float64, name string, tint *RGBA) *Texture {
	key := "ent|" + assetPrefix() + entRectKey(path, u0, v0, u1, v1) + "|" + name + tintKey(tint)
	return cachedTexture(key, func() *Texture {
		img := entityImage(path)
		if img == nil || img.w == 0 || img.h == 0 {
			return nil
		}
		var pix [256]RGBA
		for y := range 16 {
			ty := clampInt(int(math.Floor(v0+(v1-v0)*((float64(y)+0.5)/16))), 0, img.h-1)
			for x := range 16 {
				tx := clampInt(int(math.Floor(u0+(u1-u0)*((float64(x)+0.5)/16))), 0, img.w-1)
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

func ematIdentity() emat { return emat{0: 1, 5: 1, 10: 1, 15: 1} }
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
func rotCS(deg float64) (c, s float64) {
	a := deg * math.Pi / 180
	return math.Cos(a), math.Sin(a)
}
func ematRotX(deg float64) emat {
	c, s := rotCS(deg)
	return emat{0: 1, 5: c, 6: -s, 9: s, 10: c, 15: 1}
}
func ematRotY(deg float64) emat {
	c, s := rotCS(deg)
	return emat{0: c, 2: s, 5: 1, 8: -s, 10: c, 15: 1}
}
func ematRotZ(deg float64) emat {
	c, s := rotCS(deg)
	return emat{0: c, 1: -s, 4: s, 5: c, 10: 1, 15: 1}
}
func centerRotY(angle float64) emat {
	return ematTranslate(0.5, 0.5, 0.5).mul(ematRotY(angle)).mul(ematTranslate(-0.5, -0.5, -0.5))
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
	return vec3{m[0]*p[0] + m[1]*p[1] + m[2]*p[2], m[4]*p[0] + m[5]*p[1] + m[6]*p[2], m[8]*p[0] + m[9]*p[1] + m[10]*p[2]}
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
	key := entRectKey(path, u0, v0, u1, v1) + tintKey(tint)
	if i, ok := b.index[key]; ok {
		return i
	}
	t := sampleEntityRect(path, u0, v0, u1, v1, b.name, tint)
	if t == nil || len(b.tex) >= 256 {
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
	w, h, dep := d.max[0]-d.min[0], d.max[1]-d.min[1], d.max[2]-d.min[2]
	minX, minY, minZ := d.min[0]-d.grow, d.min[1]-d.grow, d.min[2]-d.grow
	maxX, maxY, maxZ := d.max[0]+d.grow, d.max[1]+d.grow, d.max[2]+d.grow
	if d.mirror {
		minX, maxX = maxX, minX
	}
	u0, u1, u2 := d.u, d.u+dep, d.u+dep+w
	u22, u3, u4 := d.u+dep+2*w, d.u+dep+w+dep, d.u+dep+2*w+dep
	v0, v1, v2 := d.v, d.v+dep, d.v+dep+h
	t0, t1 := [3]float64{minX, minY, minZ}, [3]float64{maxX, minY, minZ}
	t2, t3 := [3]float64{maxX, maxY, minZ}, [3]float64{minX, maxY, minZ}
	l0, l1 := [3]float64{minX, minY, maxZ}, [3]float64{maxX, minY, maxZ}
	l2, l3 := [3]float64{maxX, maxY, maxZ}, [3]float64{minX, maxY, maxZ}
	faces := [6]struct {
		bit  uint8
		dir  [3]float64
		vs   [4][3]float64
		rect [4]float64
	}{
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
		var pts [4][3]float64
		for ci, oi := range [4]int{2, 3, 0, 1} {
			p := f.vs[oi]
			pts[ci] = d.matrix.point([3]float64{p[0] / 16, p[1] / 16, p[2] / 16})
		}
		cr := quadNormal(pts)
		if cr.dot(cr) < 1e-14 {
			continue
		}
		tex := b.texture(d.path, f.rect[0], f.rect[1], f.rect[2], f.rect[3], d.tint)
		if int(tex) >= len(b.tex) || opaquePixels(b.tex[tex]) == 0 {
			continue
		}
		b.quads = append(b.quads, ModelQuad{Pts: pts, Tex: tex, Shade: shadeForNormal(d.matrix.dir(f.dir)), TwoSided: true})
	}
}
func (b *entityBuilder) model(key string) (blockModel, bool) {
	if len(b.quads) == 0 {
		return blockModel{}, false
	}
	return blockModel{quads: b.quads, shapeKey: "ent:" + b.name + ":" + key,
		tex: BlockTextures{Parts: [][6]*Texture{{}}, Extra: b.tex}}, true
}
func (b *entityBuilder) mustModel(key string) blockModel { m, _ := b.model(key); return m }

var facingAngles = map[string]float64{"east": 90, "west": -90, "north": 180}
var facingOffsets = map[string][2]float64{"north": {0, -1}, "south": {0, 1}, "east": {1, 0}, "west": {-1, 0}}

func entityFacingAngle(facing string) float64  { return facingAngles[facing] }
func facingDir(facing string) (fx, fz float64) { v := facingOffsets[facing]; return v[0], v[1] }
func propFacing(st model.BlockState) string {
	if f := st.Props["facing"]; f != "" {
		return f
	}
	return "north"
}
func addCube(b *entityBuilder, path string, u, v float64, min, max [3]float64, m emat, tint *RGBA) {
	b.cube(entityCubeDef{path: path, u: u, v: v, min: min, max: max, faces: entityAllFaces, matrix: m, tint: tint})
}

var dyeColors = map[string]uint32{
	"white": 0xFFFFFF, "orange": 0xD87F33, "magenta": 0xB24CD8, "light_blue": 0x6699D8,
	"yellow": 0xE5E533, "lime": 0x7FCC19, "pink": 0xF27FA5, "gray": 0x4C4C4C,
	"light_gray": 0x999999, "cyan": 0x4C7F99, "purple": 0x7F3FB2, "blue": 0x334CB2,
	"brown": 0x664C33, "green": 0x667F33, "red": 0x993333, "black": 0x191919,
}

func dyeColor(name string) (RGBA, bool) {
	v, ok := dyeColors[name]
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

type chestGeom struct {
	main, mainMax, lockMin [3]float64
	lockW                  float64
}

var chestGeoms = map[string]chestGeom{
	"single": chestGeom{[3]float64{1, 0, 1}, [3]float64{15, 10, 15}, [3]float64{7, -2, 14}, 2},
	"left":   chestGeom{[3]float64{0, 0, 1}, [3]float64{15, 10, 15}, [3]float64{0, -2, 14}, 1},
	"right":  chestGeom{[3]float64{1, 0, 1}, [3]float64{16, 10, 15}, [3]float64{15, -2, 14}, 1},
}
var chestTextures = map[string]string{
	"ender_chest": "ender", "trapped_chest": "trapped", "copper_chest": "copper",
	"exposed_copper_chest": "copper_exposed", "weathered_copper_chest": "copper_weathered", "oxidized_copper_chest": "copper_oxidized",
}
var chestSuffixes = map[string]string{"left": "_left", "right": "_right"}

func chestModel(st model.BlockState, base string) blockModel {
	facing, typ := propFacing(st), st.Props["type"]
	if typ != "left" && typ != "right" {
		typ = "single"
	}
	texName := pick(chestTextures, base, "normal")
	if base == "ender_chest" {
		typ = "single"
	}
	texName += chestSuffixes[typ]
	path := "entity/chest/" + texName + ".png"
	b := newEntityBuilder(base)
	root := centerRotY(entityFacingAngle(facing))
	lidFix := root.mul(ematTranslate(0, 9.0/16, 1.0/16))
	g := chestGeoms[typ]
	addCube(b, path, 0, 19, g.main, g.mainMax, root, nil)
	addCube(b, path, 0, 0, [3]float64{g.main[0], 0, 0}, [3]float64{g.mainMax[0], 5, 14}, lidFix, nil)
	addCube(b, path, 0, 0, g.lockMin, [3]float64{g.lockMin[0] + g.lockW, 2, 15}, lidFix, nil)
	return b.mustModel(facing + ":" + typ)
}
func bedModel(st model.BlockState, base string) blockModel {
	if !strings.HasSuffix(base, "_bed") {
		return blockModel{}
	}
	color := strings.TrimSuffix(base, "_bed")
	if _, ok := dyeColor(color); !ok {
		return blockModel{}
	}
	facing, part := propFacing(st), st.Props["part"]
	head := part != "foot"
	yRot := map[string]float64{"west": 90, "north": 180, "east": 270}[facing]
	root := ematTranslate(0, 0.5625, 0).mul(ematRotX(90)).mul(ematTranslate(0.5, 0.5, 0.5)).
		mul(ematRotZ(180 + yRot)).mul(ematTranslate(-0.5, -0.5, -0.5))
	path := "entity/bed/" + color + ".png"
	b := newEntityBuilder(base)
	type partDef struct {
		u, v, zr float64
		min, max [3]float64
	}
	main := partDef{0, 22, -1, [3]float64{0, 0, 0}, [3]float64{16, 16, 6}}
	legs := [2]partDef{{50, 0, 0, [3]float64{0, 6, -16}, [3]float64{3, 9, -13}}, {50, 12, 270, [3]float64{-16, 6, -16}, [3]float64{-13, 9, -13}}}
	if head {
		main = partDef{0, 0, -1, [3]float64{0, 0, 0}, [3]float64{16, 16, 6}}
		legs = [2]partDef{{50, 6, 90, [3]float64{0, 6, 0}, [3]float64{3, 9, 3}}, {50, 18, 180, [3]float64{-16, 6, 0}, [3]float64{-13, 9, 3}}}
	}
	addCube(b, path, main.u, main.v, main.min, main.max, root, nil)
	for _, l := range legs {
		addCube(b, path, l.u, l.v, l.min, l.max, root.mul(modelPartMatrix(0, 0, 0, l.zr, 0, 90, 1)), nil)
	}
	return b.mustModel(facing + ":" + part)
}
func bannerModel(st model.BlockState, base string) blockModel {
	wall := strings.HasSuffix(base, "_wall_banner")
	tint, ok := dyeColor(strings.TrimSuffix(strings.TrimSuffix(base, "_wall_banner"), "_banner"))
	if !ok {
		return blockModel{}
	}
	angle := -propFloat(st, "rotation", 0) * 22.5
	if wall {
		angle = entityFacingAngle(propFacing(st))
	}
	root := ematTranslate(0.5, 0, 0.5).mul(ematRotY(angle)).mul(ematScale(2.0/3, -2.0/3, -2.0/3))
	path := "entity/banner/banner_base.png"
	b := newEntityBuilder(base)
	if wall {
		addCube(b, path, 0, 42, [3]float64{-10, -20.5, 9.5}, [3]float64{10, -18.5, 11.5}, root, nil)
		addCube(b, path, 0, 0, [3]float64{-10, 0, -2}, [3]float64{10, 40, -1}, root.mul(ematTranslate(0, -20.5/16, 10.5/16)), &tint)
	} else {
		addCube(b, path, 44, 0, [3]float64{-1, -42, -1}, [3]float64{1, 0, 1}, root, nil)
		addCube(b, path, 0, 42, [3]float64{-10, -44, -1}, [3]float64{10, -42, 1}, root, nil)
		addCube(b, path, 0, 0, [3]float64{-10, 0, -2}, [3]float64{10, 40, -1}, root.mul(ematTranslate(0, -44.0/16, 0)), &tint)
	}
	return b.mustModel(base)
}
func headRoot(st model.BlockState, wall bool) emat {
	if wall {
		facing := propFacing(st)
		fx, fz := facingDir(facing)
		return ematTranslate(0.5-fx*0.25, 0.25, 0.5-fz*0.25).mul(ematScale(-1, -1, 1)).mul(ematRotY(entityFacingAngle(facing)))
	}
	return ematTranslate(0.5, 0, 0.5).mul(ematScale(-1, -1, 1)).mul(ematRotY(propFloat(st, "rotation", 0) * 22.5))
}
func skullModel(st model.BlockState, base string) blockModel {
	wall := strings.Contains(base, "_wall_")
	kind := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(base, "_wall_head"), "_wall_skull"), "_head"), "_skull")
	path := skullTextures[kind]
	if path == "" {
		return blockModel{}
	}
	root := headRoot(st, wall)
	b := newEntityBuilder(base)
	if kind == "piglin" {
		for _, d := range []entityCubeDef{
			{u: 0, v: 0, min: [3]float64{-5, -8, -4}, max: [3]float64{5, 0, 4}},
			{u: 31, v: 1, min: [3]float64{-2, -4, -5}, max: [3]float64{2, 0, -4}},
			{u: 2, v: 4, min: [3]float64{2, -2, -5}, max: [3]float64{3, 0, -4}},
			{u: 2, v: 0, min: [3]float64{-3, -2, -5}, max: [3]float64{-2, 0, -4}},
		} {
			addCube(b, path, d.u, d.v, d.min, d.max, root, nil)
		}
		addCube(b, path, 51, 6, [3]float64{0, 0, -2}, [3]float64{1, 5, 2}, root.mul(modelPartMatrix(4.5, -6, 0, 40.1, 0, 0, 1)), nil)
		addCube(b, path, 39, 6, [3]float64{-1, 0, -2}, [3]float64{0, 5, 2}, root.mul(modelPartMatrix(-4.5, -6, 0, -40.1, 0, 0, 1)), nil)
	} else {
		addCube(b, path, 0, 0, [3]float64{-4, -8, -4}, [3]float64{4, 0, 4}, root, nil)
		if kind == "player" {
			b.cube(entityCubeDef{path: path, u: 32, v: 0, min: [3]float64{-4, -8, -4}, max: [3]float64{4, 0, 4}, grow: 0.25, faces: entityAllFaces, matrix: root})
		}
	}
	return b.mustModel(base)
}

var skullTextures = map[string]string{
	"skeleton": "entity/skeleton/skeleton.png", "wither_skeleton": "entity/skeleton/wither_skeleton.png",
	"zombie": "entity/zombie/zombie.png", "creeper": "entity/creeper/creeper.png",
	"dragon": "entity/enderdragon/dragon.png", "piglin": "entity/piglin/piglin.png", "player": "entity/player/wide/steve.png",
}

var directionRotations = map[string]emat{
	"down": ematRotX(180), "north": ematRotX(90).mul(ematRotZ(180)), "south": ematRotX(90),
	"west": ematRotX(90).mul(ematRotZ(90)), "east": ematRotX(90).mul(ematRotZ(-90)),
}

func directionRotation(facing string) emat { return pick(directionRotations, facing, ematIdentity()) }
func shulkerModel(st model.BlockState, base string) blockModel {
	color := strings.TrimSuffix(base, "_shulker_box")
	texName := "shulker.png"
	if color != "" && color != "shulker_box" {
		texName = "shulker_" + color + ".png"
	}
	path, facing := "entity/shulker/"+texName, st.Props["facing"]
	if facing == "" {
		facing = "up"
	}
	root := ematTranslate(0.5, 0.5, 0.5).mul(ematScale(0.9995, 0.9995, 0.9995)).mul(directionRotation(facing)).mul(ematScale(1, -1, -1)).mul(ematTranslate(0, -1, 0))
	b := newEntityBuilder(base)
	lidBase := root.mul(ematTranslate(0, 24.0/16, 0))
	addCube(b, path, 0, 0, [3]float64{-8, -16, -8}, [3]float64{8, -4, 8}, lidBase, nil)
	addCube(b, path, 0, 28, [3]float64{-8, -8, -8}, [3]float64{8, 0, 8}, lidBase, nil)
	addCube(b, path, 0, 52, [3]float64{-3, 0, -3}, [3]float64{3, 6, 3}, root.mul(ematTranslate(0, 12.0/16, 0)), nil)
	return b.mustModel(facing)
}
func dragonHeadModel(st model.BlockState) blockModel {
	path, head := "entity/enderdragon/dragon.png", headRoot(st, strings.Contains(st.Name, "_wall_")).
		mul(ematTranslate(0, -7.986666/16, 0)).mul(ematScale(0.75, 0.75, 0.75))
	b := newEntityBuilder("dragon_head")
	for _, d := range [][8]float64{
		{176, 44, -6, -1, -24, 6, 4, -8}, {112, 30, -8, -8, -10, 8, 8, 6}, {0, 0, -5, -12, -4, -3, -8, 2},
		{112, 0, -5, -3, -22, -3, -1, -18}, {0, 0, 3, -12, -4, 5, -8, 2}, {112, 0, 3, -3, -22, 5, -1, -18},
	} {
		addCube(b, path, d[0], d[1], [3]float64{d[2], d[3], d[4]}, [3]float64{d[5], d[6], d[7]}, head, nil)
	}
	addCube(b, path, 176, 65, [3]float64{-6, 0, -16}, [3]float64{6, 4, 0}, head.mul(ematTranslate(0, 4.0/16, -8.0/16)), nil)
	return b.mustModel(st.Name)
}
func conduitModel() blockModel {
	b := newEntityBuilder("conduit")
	addCube(b, "entity/conduit/base.png", 0, 0, [3]float64{-3, -3, -3}, [3]float64{3, 3, 3}, ematTranslate(0.5, 0.5, 0.5), nil)
	return b.mustModel("conduit")
}
func decoratedPotModel(st model.BlockState) blockModel {
	basePath, sidePath := "entity/decorated_pot/decorated_pot_base.png", "entity/decorated_pot/decorated_pot_side.png"
	b := newEntityBuilder("decorated_pot")
	neckRot := ematTranslate(0, 37.0/16, 16.0/16).mul(ematRotX(180))
	b.cube(entityCubeDef{path: basePath, u: 0, v: 0, min: [3]float64{4, 17, 4}, max: [3]float64{12, 20, 12}, grow: -0.1, faces: entityAllFaces, matrix: neckRot})
	b.cube(entityCubeDef{path: basePath, u: 0, v: 5, min: [3]float64{5, 20, 5}, max: [3]float64{11, 21, 11}, grow: 0.2, faces: entityAllFaces, matrix: neckRot})
	for _, y := range []float64{16.0 / 16, 0} {
		b.cube(entityCubeDef{path: basePath, u: -14, v: 13, min: [3]float64{0, 0, 0}, max: [3]float64{14, 0, 14}, faces: facePosY | faceNegY, matrix: ematTranslate(1.0/16, y, 1.0/16)})
	}
	rot := ematTranslate(0.5, 0, 0.5).mul(ematRotY(180 + entityFacingAngle(propFacing(st)))).mul(ematTranslate(-0.5, 0, -0.5))
	sideDef := entityCubeDef{path: sidePath, u: 1, v: 0, min: [3]float64{0, 0, 0}, max: [3]float64{14, 16, 0}, faces: faceNegZ}
	for _, s := range [][5]float64{{15, 1, 0, 0, 180}, {1, 1, 0, -90, 180}, {15, 15, 0, 90, 180}, {1, 15, 180, 0, 0}} {
		d := sideDef
		d.matrix = rot.mul(modelPartMatrix(s[0], 16, s[1], s[4], s[3], s[2], 1))
		b.cube(d)
	}
	return b.mustModel("decorated_pot")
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
			sx, sy := (x*4+2)*img.w/64, (y*4+2)*img.h/64
			var r, g, bl, n int
			for dy := range img.h / 64 {
				for dx := range img.w / 64 {
					px, py := sx+dx, sy+dy
					if px >= img.w || py >= img.h {
						continue
					}
					if c := img.pix[py*img.w+px]; c.A > 20 {
						r, g, bl, n = r+int(c.R), g+int(c.G), bl+int(c.B), n+1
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
	i := uint8(len(b.tex))
	b.tex = append(b.tex, finished(pix, b.name))
	b.index[key] = i
	return i
}
func endPortalModel() blockModel {
	b := newEntityBuilder("end_portal")
	const y = 12.0 / 16
	pts := [4][3]float64{{0, y, 1}, {1, y, 1}, {1, y, 0}, {0, y, 0}}
	b.quads = append(b.quads, ModelQuad{Pts: pts, Tex: endPortalTexture(b), Shade: 1, TwoSided: true})
	return b.mustModel("end_portal")
}
func vec3Of(p [3]float64) vec3 { return vec3{p[0], p[1], p[2]} }
func signCorner(root emat, p [3]float64) vec3 {
	return vec3Of(root.point([3]float64{p[0] / 16, p[1] / 16, p[2] / 16}))
}
func signPlaneCorners(root emat, tl, tr, bl [3]float64) SignPlane {
	return SignPlane{TL: signCorner(root, tl), TR: signCorner(root, tr), BL: signCorner(root, bl), Valid: true}
}
func signPlanksOf(base string) (string, bool) {
	for _, s := range []string{"_wall_hanging_sign", "_hanging_sign", "_wall_sign", "_sign"} {
		if stem, ok := strings.CutSuffix(base, s); ok {
			if stem == "" || stem == "sign" {
				return "oak_planks", true
			}
			return stem + "_planks", true
		}
	}
	return "oak_planks", false
}
func signPlanks(base string) string { p, _ := signPlanksOf(base); return p }
func addSignPlanes(m *blockModel, root emat, x, y0, y1 float64) {
	m.signFront = signPlaneCorners(root, [3]float64{-x, y0, -1.25}, [3]float64{x, y0, -1.25}, [3]float64{-x, y1, -1.25})
	m.signBack = signPlaneCorners(root, [3]float64{x, y0, 1.25}, [3]float64{-x, y0, 1.25}, [3]float64{x, y1, 1.25})
}
func signModel(st model.BlockState, base string) (blockModel, bool) {
	wood := signPlanks(base)
	if strings.Contains(base, "hanging_sign") {
		return hangingSignModel(st, base, wood)
	}
	wall := strings.Contains(base, "_wall_sign")
	path := "entity/signs/" + strings.TrimSuffix(wood, "_planks") + ".png"
	angle := -propFloat(st, "rotation", 0) * 22.5
	if wall {
		angle = entityFacingAngle(propFacing(st))
	}
	root := ematTranslate(0.5, 0.5, 0.5).mul(ematRotY(angle))
	if wall {
		root = root.mul(ematTranslate(0, -0.3125, -0.4375))
	}
	root = root.mul(ematScale(2.0/3, -2.0/3, -2.0/3))
	b := newEntityBuilder(base)
	addCube(b, path, 0, 0, [3]float64{-12, -14, -1}, [3]float64{12, -2, 1}, root, nil)
	if !wall {
		addCube(b, path, 0, 14, [3]float64{-1, -2, -1}, [3]float64{1, 12, 1}, root, nil)
	}
	m, ok := b.model(base)
	if !ok {
		return blockModel{}, false
	}
	addSignPlanes(&m, root, 12, -14, -2)
	return m, true
}
func hangingSignModel(st model.BlockState, base, wood string) (blockModel, bool) {
	path, wall := "entity/signs/hanging/"+strings.TrimSuffix(wood, "_planks")+".png", strings.Contains(base, "_wall_hanging_sign")
	attached := st.Props["attached"] == "true"
	angle := -propFloat(st, "rotation", 0) * 22.5
	if wall {
		angle = entityFacingAngle(propFacing(st))
	}
	root := ematTranslate(0.5, 0.9375, 0.5).mul(ematRotY(angle)).mul(ematTranslate(0, -0.3125, 0)).mul(ematScale(1, -1, -1))
	b := newEntityBuilder(base)
	addCube(b, path, 0, 12, [3]float64{-7, 0, -1}, [3]float64{7, 10, 1}, root, nil)
	if wall {
		addCube(b, path, 0, 0, [3]float64{-8, -6, -2}, [3]float64{8, -4, 2}, root, nil)
	}
	if wall || !attached {
		for _, c := range [][4]float64{{-5, -45, 0, 6}, {-5, 45, 6, 6}, {5, -45, 0, 6}, {5, 45, 6, 6}} {
			addCube(b, path, c[2], c[3], [3]float64{-1.5, 0, 0}, [3]float64{1.5, 6, 0}, root.mul(modelPartMatrix(c[0], -6, 0, 0, c[1], 0, 1)), nil)
		}
	}
	if attached && !wall {
		addCube(b, path, 14, 6, [3]float64{-6, -6, 0}, [3]float64{6, 0, 0}, root, nil)
	}
	m, ok := b.model(base)
	if !ok {
		return blockModel{}, false
	}
	addSignPlanes(&m, root, 7, 0, 10)
	return m, true
}
