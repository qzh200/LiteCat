package render

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	_ "image/png"
	"litecat/internal/assets"
	"litecat/internal/model"
	"litecat/internal/modres"
	"math"
	"strconv"
	"strings"
	"sync"
)

type Texture struct {
	Pix         [256]RGBA
	Translucent bool
	Name        string // source texture basename, used for icon preference
}

func (t *Texture) Image() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for i, c := range t.Pix {
		off := img.PixOffset(i%16, i/16)
		img.Pix[off], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, c.A
	}
	return img
}

var (
	textureCache sync.Map
	iconCache    sync.Map
	stateCache   sync.Map
	rawCache     sync.Map // official PNG name -> [256]RGBA
)

type tintKind uint8

const (
	tintNone tintKind = iota
	tintGrass
	tintFoliage
	tintDryFoliage
	tintWater
	tintRedstone
	tintSpruceLeaves
	tintBirchLeaves
)

var tintColors = [...]RGBA{
	tintNone:         {255, 255, 255, 255},
	tintGrass:        {0x91, 0xBD, 0x59, 255},
	tintFoliage:      {0x77, 0xAB, 0x2F, 255},
	tintDryFoliage:   {0x9C, 0x7A, 0x4B, 255},
	tintWater:        {0x3F, 0x76, 0xE4, 255},
	tintRedstone:     {0xD8, 0x1C, 0x12, 255},
	tintSpruceLeaves: {0x61, 0x99, 0x61, 255},
	tintBirchLeaves:  {0x80, 0xA7, 0x55, 255},
}

func splitBlockName(name string) (ns, base string) {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "minecraft", name
}
func statePath(name string) string {
	_, base := splitBlockName(name)
	return base
}
func finished(pix [256]RGBA, name string) *Texture {
	t := &Texture{Pix: pix, Name: name}
	for _, c := range pix {
		if c.A > 0 && c.A < 250 {
			t.Translucent = true
			break
		}
	}
	return t
}
func cachedTexture(key string, build func() *Texture) *Texture {
	if v, ok := textureCache.Load(key); ok {
		return v.(*Texture)
	}
	t := build()
	if t == nil {
		return nil
	}
	actual, _ := textureCache.LoadOrStore(key, t)
	return actual.(*Texture)
}
func clampColor(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}
func assetPrefix() string {
	return strconv.FormatUint(modres.Generation(), 10) + ":" + strconv.FormatUint(modres.VanillaGeneration(), 10) + "|"
}
func tintAlpha(st model.BlockState, base string, tintIndex int) (tintKind, uint8) {
	alpha := specialAlpha(base)
	if tintIndex < 0 {
		return tintNone, alpha
	}
	switch {
	case base == "grass_block" || base == "grass" || base == "short_grass" || base == "tall_grass" ||
		base == "fern" || base == "large_fern" || base == "potted_fern":
		return tintGrass, alpha
	case strings.Contains(base, "leaves") || base == "vine" || strings.Contains(base, "vines") || base == "lily_pad":
		return leafTint(base), alpha
	case base == "redstone_wire":
		return tintRedstone, alpha
	case base == "leaf_litter" || strings.HasPrefix(base, "flowerbed"):
		return tintDryFoliage, alpha
	case strings.Contains(base, "water"):
		return tintWater, alpha
	case base == "stonecutter":
		return tintNone, alpha
	}
	return tintFoliage, alpha
}
func leafTint(base string) tintKind {
	switch base {
	case "cherry_leaves", "azalea_leaves", "flowering_azalea_leaves", "pale_oak_leaves":
		return tintNone
	}
	switch strings.TrimSuffix(base, "_leaves") {
	case "spruce":
		return tintSpruceLeaves
	case "birch":
		return tintBirchLeaves
	}
	return tintFoliage
}
func specialAlpha(base string) uint8 {
	switch {
	case strings.Contains(base, "water") || base == "bubble_column":
		return 180
	case base == "ice" || base == "packed_ice" || base == "blue_ice" || base == "frosted_ice":
		return 190
	case strings.Contains(base, "glass"):
		return 105
	case base == "slime_block" || base == "honey_block":
		return 190
	case strings.Contains(base, "portal"):
		return 185
	}
	return 0
}
func isNearGray(raw *[256]RGBA) bool {
	total, gray := 0, 0
	for _, c := range raw {
		if c.A == 0 {
			continue
		}
		total++
		r, g, b := int(c.R), int(c.G), int(c.B)
		if absInt(r-g) <= 10 && absInt(g-b) <= 10 && absInt(r-b) <= 10 {
			gray++
		}
	}
	return total > 0 && gray*10 >= total*8
}
func officialImage(name string) image.Image {
	if st := modres.VanillaStore(); st != nil {
		if img := st.Texture("minecraft:block/" + name); img != nil {
			return img
		}
	}
	data, err := assets.MCTextures.ReadFile("mctex/block/" + name + ".png")
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return img
}
func officialRaw(name string) (*[256]RGBA, bool) {
	key := assetPrefix() + name
	if v, ok := rawCache.Load(key); ok {
		raw := v.([256]RGBA)
		return &raw, true
	}
	img := officialImage(name)
	if img == nil {
		return nil, false
	}
	raw := texturePixelsFromImage(img)
	rawCache.Store(key, raw)
	return &raw, true
}
func vanillaTextureName(ref string) (string, bool) {
	ns, path := splitBlockName(ref)
	if ns != "minecraft" {
		return "", false
	}
	path, ok := strings.CutPrefix(path, "block/")
	if !ok || path == "" {
		return "", false
	}
	switch path {
	case "chain":
		path = "iron_chain"
	case "grass":
		path = "short_grass"
	}
	return path, true
}
func loadOfficial(name string, tint tintKind, alpha uint8) *Texture {
	key := "o|" + assetPrefix() + name + "|" + strconv.Itoa(int(tint)) + "|" + strconv.Itoa(int(alpha))
	return cachedTexture(key, func() *Texture {
		rawPtr, ok := officialRaw(name)
		if !ok {
			return nil
		}
		pix := *rawPtr
		if tint != tintNone && isNearGray(&pix) {
			tc := tintColors[tint]
			for i := range pix {
				c := &pix[i]
				if c.A == 0 {
					continue
				}
				c.R = clampColor(float64(c.R) * float64(tc.R) / 255)
				c.G = clampColor(float64(c.G) * float64(tc.G) / 255)
				c.B = clampColor(float64(c.B) * float64(tc.B) / 255)
			}
		}
		if alpha > 0 && alpha < 255 {
			for i := range pix {
				if pix[i].A != 0 {
					pix[i].A = alpha
				}
			}
		}
		return finished(pix, name)
	})
}
func modTexture(ref string) *Texture {
	if ref == "" {
		return nil
	}
	return cachedTexture("m|"+assetPrefix()+ref, func() *Texture {
		img := modres.Active().Texture(ref)
		if img == nil {
			return nil
		}
		raw := texturePixelsFromImage(img)
		name := ref
		if _, p := splitBlockName(ref); p != "" {
			if i := strings.LastIndexByte(p, '/'); i >= 0 {
				name = p[i+1:]
			} else {
				name = p
			}
		}
		return finished(raw, name)
	})
}
func texturePixelsFromImage(img image.Image) [256]RGBA {
	var raw [256]RGBA
	if img == nil {
		return raw
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return raw
	}
	frameH := h
	if h > w && h%w == 0 {
		frameH = w
	}
	for y := range 16 {
		sy := b.Min.Y + ((y*2+1)*frameH)/(16*2)
		if sy >= b.Min.Y+frameH {
			sy = b.Min.Y + frameH - 1
		}
		for x := range 16 {
			sx := b.Min.X + ((x*2+1)*w)/(16*2)
			if sx >= b.Min.X+w {
				sx = b.Min.X + w - 1
			}
			c := color.NRGBAModel.Convert(img.At(sx, sy)).(color.NRGBA)
			raw[y*16+x] = RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
		}
	}
	return raw
}
func refTexture(ns, ref string, tint tintKind, alpha uint8) *Texture {
	if ns == "minecraft" {
		name, ok := vanillaTextureName(ref)
		if !ok {
			return nil
		}
		return loadOfficial(name, tint, alpha)
	}
	return modTexture(ref)
}
func quadKey(ns string, q modres.Quad, tint tintKind, alpha uint8) string {
	var b strings.Builder
	b.WriteString(ns)
	b.WriteByte('|')
	b.WriteString(q.Tex)
	b.WriteByte('|')
	b.WriteString(strconv.Itoa(int(tint)))
	b.WriteByte(':')
	b.WriteString(strconv.Itoa(int(alpha)))
	if q.HasUV {
		b.WriteString("|uv:")
		for i := range 4 {
			b.WriteString(strconv.FormatFloat(q.UV[i], 'g', -1, 64))
			b.WriteByte(',')
		}
	}
	if q.UVRot != 0 {
		b.WriteString("|r:")
		b.WriteString(strconv.Itoa(q.UVRot))
	}
	return b.String()
}
func cropResample(src *Texture, x0, y0, x1, y1 int) *Texture {
	if src == nil {
		return nil
	}
	x0, x1 = clampInt(x0, 0, 16), clampInt(x1, 0, 16)
	y0, y1 = clampInt(y0, 0, 16), clampInt(y1, 0, 16)
	if x1 <= x0 || y1 <= y0 {
		return src
	}
	w, h := x1-x0, y1-y0
	var pix [256]RGBA
	for y := range 16 {
		sy := min(y0+(y*h)/16, y1-1)
		for x := range 16 {
			pix[y*16+x] = src.Pix[sy*16+min(x0+(x*w)/16, x1-1)]
		}
	}
	return finished(pix, src.Name)
}
func rotateTexCW(src *Texture, turns int) *Texture {
	if src == nil {
		return nil
	}
	turns = ((turns % 4) + 4) % 4
	if turns == 0 {
		return src
	}
	cur := src.Pix
	for range turns {
		var next [256]RGBA
		for y := range 16 {
			for x := range 16 {
				next[y*16+x] = cur[(15-x)*16+y]
			}
		}
		cur = next
	}
	return finished(cur, src.Name)
}
func quadTexture(ns string, q modres.Quad, tint tintKind, alpha uint8) *Texture {
	if ns == "minecraft" {
		if !q.HasUV && q.UVRot == 0 {
			return refTexture(ns, q.Tex, tint, alpha)
		}
		return cachedTexture("vq|"+assetPrefix()+quadKey(ns, q, tint, alpha), func() *Texture {
			base := refTexture(ns, q.Tex, tint, alpha)
			if base == nil {
				return nil
			}
			tex := base
			if q.HasUV {
				tex = cropResample(tex, int(math.Round(q.UV[0])), int(math.Round(q.UV[1])), int(math.Round(q.UV[2])), int(math.Round(q.UV[3])))
			}
			if q.UVRot != 0 {
				tex = rotateTexCW(tex, q.UVRot)
			}
			return tex
		})
	}
	if !q.HasUV && q.UVRot == 0 {
		return modTexture(q.Tex)
	}
	return cachedTexture("mq|"+assetPrefix()+quadKey(ns, q, tint, alpha), func() *Texture {
		base := modTexture(q.Tex)
		if base == nil {
			return nil
		}
		tex := base
		if q.HasUV {
			tex = cropResample(tex, int(math.Round(q.UV[0])), int(math.Round(q.UV[1])), int(math.Round(q.UV[2])), int(math.Round(q.UV[3])))
		}
		if q.UVRot != 0 {
			tex = rotateTexCW(tex, q.UVRot)
		}
		return tex
	})
}
func waterFlowTexture() *Texture {
	return cachedTexture("water|flow|"+assetPrefix(), func() *Texture {
		img := officialImage("water_flow")
		if img == nil {
			return nil
		}
		b := img.Bounds()
		frame := b.Dx()
		if frame <= 0 || b.Dy() < frame {
			return nil
		}
		step := max(frame/16, 1)
		tc := tintColors[tintWater]
		var pix [256]RGBA
		for y := range 16 {
			for x := range 16 {
				var sr, sg, sb, n int
				for dy := range step {
					for dx := range step {
						sx, sy := b.Min.X+x*step+dx, b.Min.Y+y*step+dy
						if sx >= b.Max.X || sy >= b.Max.Y {
							continue
						}
						c := color.NRGBAModel.Convert(img.At(sx, sy)).(color.NRGBA)
						if c.A == 0 {
							continue
						}
						sr, sg, sb, n = sr+int(c.R), sg+int(c.G), sb+int(c.B), n+1
					}
				}
				if n > 0 {
					pix[y*16+x] = RGBA{
						R: clampColor(float64(sr/n) * float64(tc.R) / 255),
						G: clampColor(float64(sg/n) * float64(tc.G) / 255),
						B: clampColor(float64(sb/n) * float64(tc.B) / 255),
						A: 180,
					}
				}
			}
		}
		return finished(pix, "water_flow")
	})
}
func waterFlowTurnsTex(turns int) *Texture {
	turns = ((turns % 4) + 4) % 4
	return cachedTexture("water|flow|"+assetPrefix()+strconv.Itoa(turns), func() *Texture {
		return rotateTexCW(waterFlowTexture(), turns)
	})
}
func fallbackName(st model.BlockState, base string) string {
	for strings.HasPrefix(base, "waxed_") {
		base = strings.TrimPrefix(base, "waxed_")
	}
	for _, suffix := range []string{"_wall_hanging_sign", "_hanging_sign", "_wall_sign", "_sign"} {
		if stem, ok := strings.CutSuffix(base, suffix); ok {
			if stem == "" || stem == "sign" {
				return "oak_planks"
			}
			return stem + "_planks"
		}
	}
	if strings.HasSuffix(base, "_bed") || strings.HasSuffix(base, "_banner") || strings.HasSuffix(base, "_carpet") {
		stem := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(base, "_bed"), "_banner"), "_carpet")
		if stem == "moss" || stem == "pale_moss" {
			return stem + "_block"
		}
		if _, ok := officialRaw(stem + "_wool"); ok {
			return stem + "_wool"
		}
	}
	if strings.HasSuffix(base, "_candle_cake") || strings.HasSuffix(base, "_candle") {
		stem := strings.TrimSuffix(strings.TrimSuffix(base, "_cake"), "_candle")
		if _, ok := officialRaw(stem + "_candle"); ok {
			return stem + "_candle"
		}
		if _, ok := officialRaw("candle"); ok {
			return "candle"
		}
	}
	if strings.HasSuffix(base, "_bulb") {
		name := base
		if st.Props["lit"] == "true" {
			name += "_lit"
		}
		if st.Props["powered"] == "true" {
			name += "_powered"
		}
		if _, ok := officialRaw(name); ok {
			return name
		}
		return base
	}
	for _, suffix := range []string{"_wall", "_fence_gate", "_fence", "_door", "_trapdoor", "_slab", "_stairs", "_pressure_plate", "_button", "_pane"} {
		if stem, ok := strings.CutSuffix(base, suffix); ok {
			for _, cand := range []string{stem, stem + "s", stem + "_block", stem + "_bricks", stem + "_planks", stem + "_tiles", "smooth_" + stem} {
				if _, ok := officialRaw(cand); ok {
					return cand
				}
			}
		}
	}
	if base == "bubble_column" {
		return "water_still"
	}
	return base
}
func fallbackTexture(st model.BlockState) *Texture {
	full := st.Name
	if full == "" {
		full = "minecraft:air"
	}
	return cachedTexture("fb|"+full, func() *Texture {
		h := fnv.New32a()
		_, _ = h.Write([]byte(full))
		col := hsvToRGB(float64(h.Sum32()%360)/360.0, 0.48, 0.72)
		var pix [256]RGBA
		c := RGBA{R: col[0], G: col[1], B: col[2], A: 255}
		for i := range pix {
			pix[i] = c
		}
		return finished(pix, statePath(full))
	})
}
func fallbackFaceTexture(st model.BlockState, base string) *Texture {
	if name := fallbackName(st, base); name != "" {
		if tex := loadOfficial(name, tintNone, specialAlpha(base)); tex != nil {
			return tex
		}
	}
	return fallbackTexture(st)
}
func faceIndexFromNormal(n vec3) int {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		if n[1] >= 0 {
			return 2
		}
		return 3
	case ax >= az:
		if n[0] >= 0 {
			return 0
		}
		return 1
	default:
		if n[2] >= 0 {
			return 4
		}
		return 5
	}
}
func quadNormal(pts [4][3]float64) vec3 {
	a := vec3{pts[1][0] - pts[0][0], pts[1][1] - pts[0][1], pts[1][2] - pts[0][2]}
	b := vec3{pts[3][0] - pts[0][0], pts[3][1] - pts[0][1], pts[3][2] - pts[0][2]}
	return a.cross(b)
}
func quadArea(pts [4][3]float64) float64 {
	d1 := vec3{pts[2][0] - pts[0][0], pts[2][1] - pts[0][1], pts[2][2] - pts[0][2]}
	d2 := vec3{pts[3][0] - pts[1][0], pts[3][1] - pts[1][1], pts[3][2] - pts[1][2]}
	cr := d1.cross(d2)
	return 0.5 * math.Sqrt(cr.dot(cr))
}
func opaquePixels(t *Texture) int {
	if t == nil {
		return 0
	}
	n := 0
	for _, c := range t.Pix {
		if c.A >= 32 {
			n++
		}
	}
	return n
}
func textureFullyOpaque(t *Texture) bool {
	if t == nil {
		return false
	}
	for _, c := range t.Pix {
		if c.A != 255 {
			return false
		}
	}
	return true
}
func faceTexture(st model.BlockState, face int) *Texture {
	m := buildBlockModel(st)
	if len(m.tex.Parts) > 0 {
		faces := m.tex.Parts[0]
		if face >= 0 && face < 6 && faces[face] != nil {
			return faces[face]
		}
		for _, t := range faces {
			if t != nil {
				return t
			}
		}
	}
	if len(m.quads) > 0 {
		var best, any *Texture
		bestArea, anyArea := -1.0, -1.0
		for i := range m.quads {
			q := &m.quads[i]
			tex := m.tex.extra(int(q.Tex))
			if tex == nil {
				continue
			}
			area := quadArea(q.Pts)
			if area > anyArea {
				any, anyArea = tex, area
			}
			if faceIndexFromNormal(quadNormal(q.Pts)) == face && area > bestArea {
				best, bestArea = tex, area
			}
		}
		if best != nil {
			return best
		}
		if any != nil {
			return any
		}
	}
	_, base := splitBlockName(st.Name)
	return fallbackFaceTexture(st, base)
}
func TextureForFace(st model.BlockState, face int) *Texture {
	key := assetPrefix() + st.String() + "|" + strconv.Itoa(face)
	if v, ok := textureCache.Load(key); ok {
		return v.(*Texture)
	}
	tex := faceTexture(st, face)
	textureCache.Store(key, tex)
	return tex
}
func TextureForIcon(st model.BlockState) *Texture {
	key := assetPrefix() + st.String()
	if v, ok := iconCache.Load(key); ok {
		return v.(*Texture)
	}
	tex := iconTexture(st)
	iconCache.Store(key, tex)
	return tex
}
func iconTexture(st model.BlockState) *Texture {
	m := buildBlockModel(st)
	_, base := splitBlockName(st.Name)
	if len(m.quads) > 0 {
		var best *Texture
		bestMatch, bestFace, bestArea := false, false, -1.0
		var frontDir vec3
		chestLike := base == "chest" || base == "trapped_chest" || base == "ender_chest"
		if chestLike {
			switch st.Props["facing"] {
			case "east":
				frontDir = vec3{1, 0, 0}
			case "west":
				frontDir = vec3{-1, 0, 0}
			case "south":
				frontDir = vec3{0, 0, 1}
			default:
				frontDir = vec3{0, 0, -1}
			}
		}
		for i := range m.quads {
			q := &m.quads[i]
			tex := m.tex.extra(int(q.Tex))
			if tex == nil || opaquePixels(tex) == 0 {
				continue
			}
			match := base != "" && strings.HasPrefix(tex.Name, base)
			face := !chestLike || quadNormal(q.Pts).dot(frontDir) > 0.1
			area := quadArea(q.Pts)
			if best == nil || (match && !bestMatch) || (match == bestMatch && face != bestFace && face) || (match == bestMatch && face == bestFace && area > bestArea) {
				best, bestMatch, bestFace, bestArea = tex, match, face, area
			}
		}
		if best != nil {
			return best
		}
	}
	if len(m.tex.Parts) > 0 {
		faces := m.tex.Parts[0]
		preferred := []int{4, 0, 2, 1, 5, 3}
		switch {
		case base == "repeater" || base == "comparator" || base == "observer" || base == "daylight_detector":
			preferred = []int{2, 4, 0, 1, 5, 3}
		case base == "chest" || base == "trapped_chest" || base == "ender_chest":
			f := frontFace(st)
			preferred = []int{f, 2, 4, 0, 1, 5, 3}
		default:
			if _, ok := st.Props["facing"]; ok {
				preferred = append([]int{frontFace(st)}, preferred...)
			}
		}
		for _, fi := range preferred {
			if tex := faces[fi]; tex != nil && opaquePixels(tex) > 0 {
				return tex
			}
		}
		var best *Texture
		bestCount := 0
		for _, tex := range faces {
			if n := opaquePixels(tex); n > bestCount {
				best, bestCount = tex, n
			}
		}
		if best != nil {
			return best
		}
	}
	return fallbackFaceTexture(st, base)
}
func frontFace(st model.BlockState) int {
	switch st.Props["facing"] {
	case "east":
		return 0
	case "west":
		return 1
	case "south":
		return 4
	case "up":
		return 2
	case "down":
		return 3
	}
	return 5
}
