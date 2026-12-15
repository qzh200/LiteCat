package render

import (
	"hash/fnv"
	"image"
	"math"
	"strings"
	"sync"

	"litecat/internal/model"
)

// Texture is a 16x16 RGBA pixel-art tile. Translucent is true when any pixel
// is semi-transparent and therefore needs alpha blending in the transparent
// render pass; fully opaque and cutout (alpha 0/255) tiles draw in the depth
// pass.
type Texture struct {
	Pix         [256]RGBA
	Translucent bool
}

// Image converts the texture to an *image.RGBA for UI icons.
func (t *Texture) Image() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			c := t.Pix[y*16+x]
			off := img.PixOffset(x, y)
			img.Pix[off] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = c.A
		}
	}
	return img
}

var (
	textureCache    sync.Map // key -> *Texture
	textureSetCache sync.Map // state.String() -> [6]*Texture
)

// TexturesForState returns the six per-face textures (+X,-X,+Y,-Y,+Z,-Z) for a
// block state, cached by canonical state string.
func TexturesForState(st model.BlockState) [6]*Texture {
	key := st.String()
	if v, ok := textureSetCache.Load(key); ok {
		return v.([6]*Texture)
	}
	var set [6]*Texture
	for fi := range 6 {
		set[fi] = textureForFace(st, fi)
	}
	textureSetCache.Store(key, set)
	return set
}

// TextureForIcon returns a representative side texture for UI swatches.
func TextureForIcon(st model.BlockState) *Texture {
	return TextureForFace(st, 4) // +Z side
}

// TextureForFace returns the texture of one face (0:+X,1:-X,2:+Y,3:-Y,4:+Z,5:-Z).
func TextureForFace(st model.BlockState, face int) *Texture {
	return textureForFace(st, face)
}

func textureForFace(st model.BlockState, face int) *Texture {
	base := statePath(st.Name)
	kind := faceKind(st, base, face)
	key := st.String() + "|" + kind + "|" + itoa(face)
	if v, ok := textureCache.Load(key); ok {
		return v.(*Texture)
	}
	if tex := officialTextureForFace(st, face); tex != nil {
		textureCache.Store(key, tex)
		return tex
	}
	tex := buildTexture(st, base, kind)
	for _, c := range tex.Pix {
		if c.A > 0 && c.A < 250 {
			tex.Translucent = true
			break
		}
	}
	textureCache.Store(key, tex)
	return tex
}

func statePath(name string) string {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[i+1:]
	}
	return name
}

func faceKind(st model.BlockState, base string, face int) string {
	if isCrossState(st) {
		return "sprite"
	}
	switch base {
	case "torch", "wall_torch", "redstone_torch", "redstone_wall_torch", "soul_torch", "soul_wall_torch",
		"lantern", "soul_lantern", "ladder", "lever", "chain":
		return "sprite"
	}
	if strings.HasSuffix(base, "_pane") {
		return "pane"
	}
	// Axis-aligned log ends.
	if isLogLike(base) {
		axis := st.Props["axis"]
		if axis == "" {
			axis = "y"
		}
		isEnd := (axis == "x" && (face == 0 || face == 1)) ||
			(axis == "z" && (face == 4 || face == 5)) ||
			(axis != "x" && axis != "z" && (face == 2 || face == 3))
		if isEnd {
			return "log_end"
		}
		return "log_side"
	}
	if isGrassLike(base) {
		switch face {
		case 2:
			return "grass_top"
		case 3:
			return "dirt"
		default:
			return "grass_side"
		}
	}
	// Directional front faces.
	if frontOwner(base) {
		if frontFace(st) == face {
			return "front"
		}
		if face == 2 {
			return "top"
		}
		if face == 3 {
			return "bottom"
		}
		return "side"
	}
	if base == "observer" && face == 2 {
		return "top"
	}
	if base == "piston" || base == "sticky_piston" {
		if face == 2 || face == 3 {
			return "planks"
		}
		if frontFace(st) == face {
			return "front"
		}
		return "piston_side"
	}
	if base == "note_block" || base == "jukebox" {
		return "note_block"
	}
	if base == "crafting_table" || base == "bookshelf" || base == "target" || base == "hay_block" || base == "tnt" {
		if face == 2 {
			return "top"
		}
		if face == 3 {
			return "bottom"
		}
		return "side"
	}
	if face == 2 {
		return "top"
	}
	if face == 3 {
		return "bottom"
	}
	return "side"
}

func isLogLike(base string) bool {
	for _, suf := range []string{"_log", "_wood", "_stem", "_hyphae"} {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	return false
}

func isGrassLike(base string) bool {
	switch base {
	case "grass_block", "mycelium", "podzol", "dirt_path", "grass_path", "crimson_nylium", "warped_nylium":
		return true
	}
	return false
}

func frontOwner(base string) bool {
	switch base {
	case "furnace", "blast_furnace", "smoker", "observer", "piston", "sticky_piston",
		"dispenser", "dropper", "crafter", "loom", "cartography_table", "fletching_table",
		"smithing_table", "grindstone", "stonecutter", "lectern":
		return true
	}
	return false
}

func frontFace(st model.BlockState) int {
	switch st.Props["facing"] {
	case "north":
		return 5
	case "south":
		return 4
	case "west":
		return 1
	case "east":
		return 0
	case "up":
		return 2
	case "down":
		return 3
	}
	return 4
}

func hashNoise(s string, x, y, salt int) float64 {
	h := fnv.New32a()
	var buf [8]byte
	buf[0], buf[1], buf[2], buf[3] = byte(x), byte(y), byte(salt), byte(salt>>8)
	_, _ = h.Write([]byte(s))
	_, _ = h.Write(buf[:4])
	return float64(h.Sum32()&0xffff) / 65535.0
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

func tint(c RGBA, k float64) RGBA {
	return RGBA{R: clampColor(float64(c.R) * k), G: clampColor(float64(c.G) * k), B: clampColor(float64(c.B) * k), A: c.A}
}

func mix(c1, c2 RGBA, t float64) RGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return RGBA{
		R: clampColor(float64(c1.R)*(1-t) + float64(c2.R)*t),
		G: clampColor(float64(c1.G)*(1-t) + float64(c2.G)*t),
		B: clampColor(float64(c1.B)*(1-t) + float64(c2.B)*t),
		A: clampColor(float64(c1.A)*(1-t) + float64(c2.A)*t),
	}
}

func withAlpha(c RGBA, a uint8) RGBA { c.A = a; return c }

// buildTexture procedurally draws a 16x16 tile. It uses the existing color
// resolver for the base hue and adds patterns by block family so each block
// reads as itself rather than a flat cube.
func buildTexture(st model.BlockState, base, kind string) *Texture {
	col := StateColor(st)
	if col.A == 0 {
		col = RGBA{R: 140, G: 140, B: 140, A: 255}
	}
	t := &Texture{}
	seed := st.Name
	fill := func(c RGBA) {
		for i := range t.Pix {
			t.Pix[i] = c
		}
	}
	px := func(x, y int) *RGBA {
		x = ((x % 16) + 16) % 16
		y = ((y % 16) + 16) % 16
		return &t.Pix[y*16+x]
	}
	rect := func(x0, y0, x1, y1 int, c RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= 0 && x < 16 && y >= 0 && y < 16 {
					*px(x, y) = c
				}
			}
		}
	}
	noisy := func(c RGBA, amp float64, salt int) {
		for y := range 16 {
			for x := range 16 {
				n := hashNoise(seed, x, y, salt)
				t.Pix[y*16+x] = tint(c, 1-amp/2+amp*n)
			}
		}
	}
	stoneBase := func(c RGBA) {
		noisy(c, 0.16, 1)
		for k := range 8 {
			x := int(hashNoise(seed, 0, 0, 40+k*7) * 16)
			y := int(hashNoise(seed, 1, 0, 40+k*7) * 16)
			*px(x, y) = tint(c, 0.78)
		}
	}

	if kind == "sprite" {
		return textureSprite(t, st, base, col, seed)
	}
	if kind == "pane" {
		return textureGlass(t, base, col, seed)
	}
	if kind == "note_block" {
		textureNoteBlock(t, col, seed)
		return t
	}
	if kind == "piston_side" {
		texturePlanks(t, mix(col, RGBA{R: 168, G: 132, B: 86, A: col.A}, 0.55), seed)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				if (y == 1 || y == 14) && x >= 1 && x <= 14 {
					*px(x, y) = RGBA{R: 128, G: 128, B: 126, A: col.A}
				}
			}
		}
		return t
	}

	// Face-specific overrides.
	switch kind {
	case "grass_side":
		dirt := RGBA{R: 134, G: 96, B: 67, A: col.A}
		noisy(dirt, 0.2, 2)
		fringe := []int{3, 4, 3, 4, 5, 4, 3, 4, 5, 4, 3, 4, 4, 5, 4, 3}
		for x := range 16 {
			h := fringe[(x+int(hashNoise(seed, x, 0, 5)*3))%16]
			for y := range h {
				c := tint(col, 0.9+0.2*hashNoise(seed, x, y, 6))
				*px(x, y) = c
			}
			*px(x, h) = tint(col, 0.78)
		}
		return t
	case "grass_top":
		top := col
		if base == "mycelium" {
			top = RGBA{R: 118, G: 108, B: 122, A: col.A}
		} else if base == "podzol" {
			top = RGBA{R: 106, G: 76, B: 47, A: col.A}
		} else if base == "dirt_path" || base == "grass_path" {
			top = RGBA{R: 154, G: 135, B: 82, A: col.A}
		}
		noisy(top, 0.22, 7)
		return t
	case "log_end":
		inner := mix(tint(col, 1.12), RGBA{R: 210, G: 180, B: 130, A: col.A}, 0.35)
		for y := range 16 {
			for x := range 16 {
				dx, dy := float64(x)-7.5, float64(y)-7.5
				d := math.Sqrt(dx*dx + dy*dy)
				ring := math.Sin(d*1.7) * 0.5
				c := mix(col, inner, 0.45+ring*0.35)
				if d > 7.2 {
					c = tint(col, 0.62)
				}
				*px(x, y) = tint(c, 0.93+0.14*hashNoise(seed, x, y, 8))
			}
		}
		return t
	case "log_side":
		for y := range 16 {
			for x := range 16 {
				stripe := hashNoise(seed, x, 0, 9)
				k := 0.76 + stripe*0.4 + (hashNoise(seed, x, y, 10)-0.5)*0.1
				if stripe > 0.78 {
					k *= 0.72
				}
				*px(x, y) = tint(col, k)
			}
		}
		return t
	case "front":
		return textureFront(t, st, base, col, seed, noisy, px, rect, fill)
	}

	switch {
	case strings.HasSuffix(base, "glazed_terracotta"):
		noisy(col, 0.12, 20)
		for y := range 16 {
			for x := range 16 {
				if (x+y)%8 == 0 || (x-y+16)%8 == 0 {
					*px(x, y) = mix(col, RGBA{R: 245, G: 240, B: 230, A: col.A}, 0.35)
				}
			}
		}
	case strings.Contains(base, "wool") || strings.HasSuffix(base, "_carpet"):
		noisy(col, 0.18, 21)
		for y := range 16 {
			for x := range 16 {
				if (x+y)%4 == 0 {
					*px(x, y) = tint(*px(x, y), 0.93)
				}
			}
		}
	case strings.Contains(base, "concrete"):
		noisy(col, 0.07, 22)
	case strings.Contains(base, "terracotta"):
		noisy(col, 0.16, 23)
		for y := 0; y < 16; y += 5 {
			for x := range 16 {
				*px(x, y) = tint(*px(x, y), 0.92)
			}
		}
	case base == "glass" || base == "tinted_glass" || strings.Contains(base, "glass"):
		return textureGlass(t, base, col, seed)
	case base == "water" || strings.Contains(base, "water") && base != "water_cauldron":
		textureWater(t, col, seed)
	case base == "lava":
		textureLava(t, seed)
	case base == "magma_block":
		textureMagma(t, seed)
	case base == "obsidian":
		noisy(col, 0.3, 28)
		for k := range 10 {
			x := int(hashNoise(seed, 0, 0, 60+k*5) * 16)
			y := int(hashNoise(seed, 1, 0, 60+k*5) * 16)
			*px(x, y) = mix(*px(x, y), RGBA{R: 92, G: 68, B: 148, A: col.A}, 0.4)
		}
	case base == "netherrack":
		noisy(mix(col, RGBA{R: 120, G: 44, B: 44, A: col.A}, 0.3), 0.25, 29)
		for y := range 16 {
			for x := range 16 {
				if (x*3+y*5+int(hashNoise(seed, x/3, y/3, 30)*7))%9 == 0 {
					*px(x, y) = tint(*px(x, y), 0.7)
				}
			}
		}
	case base == "glowstone" || base == "shroomlight" || base == "sea_lantern":
		for y := range 16 {
			for x := range 16 {
				n := hashNoise(seed, x/2, y/2, 31)
				c := mix(col, RGBA{R: 255, G: 246, B: 190, A: col.A}, n*0.55)
				if hashNoise(seed, x, y, 32) > 0.8 {
					c = tint(c, 0.78)
				}
				*px(x, y) = c
			}
		}
	case strings.Contains(base, "slime") || strings.Contains(base, "honey"):
		for y := range 16 {
			for x := range 16 {
				n := hashNoise(seed, x/2, y/2, 33)
				c := tint(col, 0.85+0.3*n)
				c.A = uint8(150 + 70*n)
				if x == 0 || x == 15 || y == 0 || y == 15 {
					c.A = uint8(min(230, int(c.A)+30))
				}
				*px(x, y) = c
			}
		}
	case base == "ice" || base == "packed_ice" || base == "blue_ice" || base == "frosted_ice":
		noisy(col, 0.14, 34)
		for k := range 5 {
			x0 := int(hashNoise(seed, 0, 0, 70+k*3) * 16)
			y0 := int(hashNoise(seed, 1, 0, 70+k*3) * 16)
			for k := range 5 {
				*px(x0+k, y0+k/2) = mix(*px(x0+k, y0+k/2), RGBA{R: 235, G: 248, B: 255, A: col.A}, 0.55)
			}
		}
	case base == "cobblestone" || base == "mossy_cobblestone" || strings.Contains(base, "cobbled"):
		textureCobble(t, base, col, seed)
	case base == "gravel":
		textureGravel(t, col, seed)
	case base == "blackstone" || base == "soul_sand" || base == "basalt" || base == "polished_blackstone":
		stoneBase(col)
	case strings.Contains(base, "stone_brick") || strings.Contains(base, "brick") || base == "deepslate" || strings.Contains(base, "deepslate") || base == "mud_bricks" || strings.Contains(base, "tile"):
		textureBricks(t, base, col, seed)
	case strings.Contains(base, "planks") || base == "crafting_table" || base == "bookshelf" || base == "lectern" || base == "barrel" || base == "chest" || base == "trapped_chest" || base == "beehive" || base == "bee_nest":
		if base == "crafting_table" && kind == "top" {
			textureCraftingTop(t, col, seed)
			return t
		}
		if base == "bookshelf" && kind == "side" {
			textureBookshelf(t, col, seed)
			return t
		}
		if (base == "chest" || base == "trapped_chest") && kind != "top" {
			textureChestSide(t, col, seed)
			return t
		}
		texturePlanks(t, col, seed)
	case strings.Contains(base, "leaves") || base == "moss_block" || base == "moss_carpet":
		textureLeaves(t, col, seed)
	case base == "lily_pad":
		textureLilyPad(t, col, seed)
	case base == "leaf_litter":
		textureLeafLitter(t, seed)
	case base == "cactus":
		textureCactus(t, col, seed)
	case base == "cocoa":
		textureCocoa(t, seed)
	case base == "scaffolding":
		textureScaffolding(t, col, seed)
	case base == "smooth_stone" || base == "smooth_stone_slab":
		noisy(col, 0.07, 45)
	case base == "observer" && kind == "top":
		noisy(col, 0.12, 46)
		rect(2, 2, 14, 14, RGBA{R: 66, G: 66, B: 70, A: col.A})
		// Arrow pointing toward the front face.
		rect(7, 4, 9, 11, RGBA{R: 40, G: 40, B: 44, A: col.A})
		for i := range 5 {
			*px(6-i, 5+i) = RGBA{R: 40, G: 40, B: 44, A: col.A}
			*px(6+i+2, 5+i) = RGBA{R: 40, G: 40, B: 44, A: col.A}
		}
	case base == "farmland" || base == "soul_farmland":
		textureFarmland(t, col, seed)
	case strings.Contains(base, "ore"):
		textureOre(t, base, col, seed)
	case strings.Contains(base, "packed_mud") || base == "mud" || base == "dirt" || base == "coarse_dirt" || base == "rooted_dirt":
		textureDirt(t, col, seed, base)
	case strings.Contains(base, "sand"):
		noisy(col, 0.12, 36)
		for y := range 16 {
			for x := range 16 {
				if (y+int(hashNoise(seed, x, y, 37)*3))%6 == 0 {
					*px(x, y) = tint(*px(x, y), 0.93)
				}
			}
		}
	case strings.Contains(base, "quartz") || base == "purpur_block" || base == "purpur_pillar" || base == "sea_lantern":
		noisy(col, 0.08, 38)
		for y := range 16 {
			for x := range 16 {
				if x == 0 || y == 0 {
					*px(x, y) = tint(*px(x, y), 1.06)
				}
				if x == 15 || y == 15 {
					*px(x, y) = tint(*px(x, y), 0.9)
				}
			}
		}
	case strings.Contains(base, "copper") || strings.Contains(base, "iron_block") || strings.Contains(base, "gold_block") || strings.Contains(base, "diamond_block") || strings.Contains(base, "emerald_block") || strings.Contains(base, "lapis_block") || strings.Contains(base, "redstone_block") || strings.Contains(base, "coal_block") || strings.Contains(base, "netherite_block") || strings.Contains(base, "amethyst_block"):
		textureMetal(t, col, seed)
	case base == "hay_block":
		noisy(col, 0.16, 39)
		for x := range 16 {
			if x%4 == 0 {
				for y := range 16 {
					*px(x, y) = tint(*px(x, y), 0.78)
				}
			}
		}
		if kind == "side" {
			for x := range 16 {
				*px(x, 3) = RGBA{R: 168, G: 56, B: 46, A: col.A}
				*px(x, 12) = RGBA{R: 168, G: 56, B: 46, A: col.A}
			}
		}
	case base == "tnt":
		noisy(col, 0.12, 40)
		if kind == "top" {
			rect(4, 4, 12, 12, RGBA{R: 235, G: 232, B: 220, A: col.A})
			rect(6, 6, 10, 10, RGBA{R: 40, G: 40, B: 40, A: col.A})
		} else {
			rect(0, 5, 16, 11, RGBA{R: 238, G: 234, B: 220, A: col.A})
			for x := 2; x < 14; x += 4 {
				rect(x, 6, x+2, 10, RGBA{R: 35, G: 35, B: 35, A: col.A})
			}
		}
	case base == "target":
		noisy(RGBA{R: 235, G: 222, B: 200, A: col.A}, 0.06, 41)
		for y := range 16 {
			for x := range 16 {
				d := math.Hypot(float64(x)-7.5, float64(y)-7.5)
				if d < 6 && d >= 4 || d < 2 {
					*px(x, y) = RGBA{R: 200, G: 58, B: 48, A: col.A}
				}
			}
		}
	case base == "melon":
		noisy(col, 0.14, 42)
		for x := range 16 {
			if x%4 == 1 {
				for y := range 16 {
					*px(x, y) = tint(*px(x, y), 0.76)
				}
			}
		}
	case base == "pumpkin" || base == "carved_pumpkin" || base == "jack_o_lantern":
		noisy(col, 0.14, 43)
		for x := range 16 {
			if x%4 == 0 {
				for y := range 16 {
					*px(x, y) = tint(*px(x, y), 0.78)
				}
			}
		}
	case base == "rail" || base == "powered_rail" || base == "detector_rail" || base == "activator_rail":
		fill(RGBA{})
		railCol := RGBA{R: 150, G: 150, B: 150, A: 220}
		if base == "powered_rail" {
			railCol = RGBA{R: 205, G: 148, B: 62, A: 225}
		} else if base == "activator_rail" {
			railCol = RGBA{R: 196, G: 76, B: 66, A: 225}
		} else if base == "detector_rail" {
			railCol = RGBA{R: 120, G: 156, B: 160, A: 225}
		}
		for y := 0; y < 16; y += 4 {
			rect(1, y, 15, y+1, RGBA{R: 96, G: 70, B: 46, A: 200})
		}
		for x := range 16 {
			*px(x, 3+int(float64(x)*0.5)) = railCol
			*px(x, 12-int(float64(x)*0.5)) = railCol
		}
	case base == "redstone_wire":
		fill(RGBA{})
		red := RGBA{R: 196, G: 42, B: 34, A: 225}
		for i := range 16 {
			*px(i, 8) = red
			*px(8, i) = red
			if i >= 2 && i <= 13 && i%3 != 0 {
				*px(i, 7) = RGBA{R: 150, G: 26, B: 22, A: 200}
				*px(7, i) = RGBA{R: 150, G: 26, B: 22, A: 200}
			}
		}
	case base == "repeater" || base == "comparator":
		noisy(RGBA{R: 172, G: 172, B: 168, A: col.A}, 0.1, 44)
		rect(2, 2, 14, 14, RGBA{R: 200, G: 196, B: 190, A: col.A})
		rect(7, 4, 9, 12, RGBA{R: 186, G: 46, B: 38, A: col.A})
		*px(4, 8), *px(11, 8) = RGBA{R: 90, G: 40, B: 30, A: col.A}, RGBA{R: 90, G: 40, B: 30, A: col.A}
	case base == "piston_head" || base == "moving_piston":
		textureMetal(t, col, seed)
	default:
		stoneBase(col)
	}
	return t
}

func textureFront(t *Texture, st model.BlockState, base string, col RGBA, seed string, noisy func(RGBA, float64, int), px func(int, int) *RGBA, rect func(int, int, int, int, RGBA), fill func(RGBA)) *Texture {
	switch base {
	case "furnace", "blast_furnace", "smoker":
		noisy(col, 0.14, 50)
		frontCol := RGBA{R: 38, G: 36, B: 36, A: col.A}
		if st.Props["lit"] == "true" {
			frontCol = RGBA{R: 232, G: 138, B: 44, A: col.A}
		}
		rect(4, 5, 12, 14, frontCol)
		rect(5, 6, 11, 8, tint(frontCol, 1.25))
		rect(3, 3, 13, 4, tint(col, 1.14))
	case "observer":
		noisy(col, 0.1, 51)
		rect(2, 2, 14, 14, RGBA{R: 44, G: 44, B: 46, A: col.A})
		rect(5, 5, 11, 10, RGBA{R: 30, G: 30, B: 32, A: col.A})
		rect(7, 7, 9, 9, RGBA{R: 198, G: 42, B: 34, A: col.A})
	case "piston", "sticky_piston":
		texturePlanks(t, RGBA{R: 168, G: 132, B: 86, A: col.A}, seed)
		rect(1, 1, 15, 3, RGBA{R: 130, G: 130, B: 128, A: col.A})
		rect(1, 13, 15, 15, RGBA{R: 130, G: 130, B: 128, A: col.A})
		if base == "sticky_piston" {
			rect(4, 4, 12, 12, RGBA{R: 124, G: 178, B: 96, A: col.A})
			rect(5, 5, 11, 11, RGBA{R: 150, G: 200, B: 112, A: col.A})
		} else {
			rect(5, 5, 11, 11, RGBA{R: 196, G: 194, B: 188, A: col.A})
		}
	case "dispenser", "dropper":
		noisy(col, 0.12, 52)
		rect(3, 3, 13, 13, RGBA{R: 52, G: 52, B: 54, A: col.A})
		for y := 6; y < 10; y++ {
			for x := 6; x < 10; x++ {
				if (x-6 == y-6) || (x-6)+(y-6) == 3 {
					*px(x, y) = RGBA{R: 24, G: 24, B: 26, A: col.A}
				}
			}
		}
	default:
		noisy(col, 0.14, 53)
		rect(3, 3, 13, 13, tint(col, 0.82))
	}
	return t
}

func textureGlass(t *Texture, base string, col RGBA, seed string) *Texture {
	for y := range 16 {
		for x := range 16 {
			a := uint8(28)
			if col.A < 255 {
				a = uint8(max(24, int(col.A)*35/100))
			}
			c := RGBA{R: 205, G: 230, B: 238, A: a}
			if base == "tinted_glass" {
				c = RGBA{R: 50, G: 46, B: 54, A: 170}
			} else if strings.Contains(base, "stained_glass") {
				c = withAlpha(col, 95)
			}
			t.Pix[y*16+x] = c
		}
	}
	border := RGBA{R: 225, G: 242, B: 248, A: 200}
	if base == "tinted_glass" {
		border = RGBA{R: 88, G: 84, B: 96, A: 230}
	} else if strings.Contains(base, "stained_glass") {
		border = withAlpha(tint(col, 1.35), 175)
	}
	for i := range 16 {
		t.Pix[i] = border
		t.Pix[15*16+i] = border
		t.Pix[i*16] = border
		t.Pix[i*16+15] = border
	}
	for i := range 4 {
		t.Pix[(2+i)*16+3+i] = border
		t.Pix[(11+i)*16+10-i] = RGBA{R: 240, G: 250, B: 255, A: 140}
	}
	_ = seed
	return t
}

func textureCobble(t *Texture, base string, col RGBA, seed string) {
	// Voronoi stones with narrow dark mortar seams, like the classic
	// cobblestone tile: light rounded stones separated by cracks.
	seeds := [8][2]float64{}
	for i := range seeds {
		seeds[i] = [2]float64{
			hashNoise(seed, 0, 0, 100+i)*15 + 0.5,
			hashNoise(seed, 1, 0, 100+i)*15 + 0.5,
		}
	}
	moss := strings.Contains(base, "mossy")
	for y := range 16 {
		for x := range 16 {
			d1, d2, idx := 1e9, 1e9, 0
			for i, s := range seeds {
				dx := math.Abs(float64(x) - s[0])
				if dx > 8 {
					dx = 16 - dx
				}
				dy := math.Abs(float64(y) - s[1])
				if dy > 8 {
					dy = 16 - dy
				}
				d := math.Hypot(dx, dy)
				if d < d1 {
					d2, d1, idx = d1, d, i
				} else if d < d2 {
					d2 = d
				}
			}
			if d2-d1 < 0.74 {
				t.Pix[y*16+x] = tint(col, 0.66+0.08*hashNoise(seed, x, y, 104))
				continue
			}
			stoneK := 0.90 + hashNoise(seed, idx, 0, 101)*0.24
			// Soft highlight toward the top-left of each stone.
			s := seeds[idx]
			dx, dy := float64(x)-s[0], float64(y)-s[1]
			if math.Abs(dx) > 8 {
				dx = -math.Copysign(16-math.Abs(dx), dx)
			}
			if math.Abs(dy) > 8 {
				dy = -math.Copysign(16-math.Abs(dy), dy)
			}
			if dx+dy < -1.2 {
				stoneK += 0.10
			} else if dx+dy > 2.2 {
				stoneK -= 0.10
			}
			stoneK += (hashNoise(seed, x, y, 102) - 0.5) * 0.12
			c := tint(col, stoneK)
			if moss && hashNoise(seed, x, y, 103) > 0.72 {
				c = mix(RGBA{R: 88, G: 122, B: 68, A: col.A}, tint(col, stoneK), 0.25)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureBricks(t *Texture, base string, col RGBA, seed string) {
	mortar := tint(col, 1.22)
	if base == "deepslate" || strings.Contains(base, "deepslate") {
		mortar = tint(col, 1.28)
	}
	brickH := 8
	if strings.Contains(base, "brick") || base == "mud_bricks" {
		brickH = 4
	}
	for y := range 16 {
		row := y / brickH
		offset := 0
		if row%2 == 1 {
			offset = 8
		}
		for x := range 16 {
			bl := (x + offset) % 16
			isMortar := y%brickH == 0 || bl == 0
			c := tint(col, 0.9+0.2*hashNoise(seed, x/brickH, row, 110)+(hashNoise(seed, x, y, 111)-0.5)*0.12)
			if isMortar {
				c = tint(mortar, 0.92+0.14*hashNoise(seed, x, y, 112))
			}
			t.Pix[y*16+x] = c
		}
	}
}

func texturePlanks(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		seam := y%4 == 0
		for x := range 16 {
			c := tint(col, 0.88+0.22*hashNoise(seed, x/2, y, 120))
			if seam {
				c = tint(col, 0.68)
			} else if hashNoise(seed, x, y, 121) > 0.86 {
				c = tint(c, 0.88)
			}
			t.Pix[y*16+x] = c
		}
	}
	// Vertical board ends.
	for _, x := range []int{5, 11} {
		for y := range 16 {
			if y%4 != 0 && hashNoise(seed, x, y, 122) > 0.35 {
				t.Pix[y*16+x] = tint(t.Pix[y*16+x], 0.8)
			}
		}
	}
}

func textureLeaves(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			cluster := hashNoise(seed, x/2, y/2, 130)
			fine := hashNoise(seed, x, y, 131)
			k := 0.66 + cluster*0.52 + (fine-0.5)*0.20
			// Dark gaps between leaf clumps give the tile depth.
			if fine < 0.12 {
				k *= 0.58
			} else if fine > 0.90 {
				k *= 1.20
			}
			t.Pix[y*16+x] = tint(col, k)
		}
	}
}

func textureOre(t *Texture, base string, col RGBA, seed string) {
	// Infer host stone and ore accent from the name.
	hostCol := RGBA{R: 139, G: 139, B: 139, A: 255}
	accent := RGBA{R: 220, G: 210, B: 190, A: 255}
	switch {
	case strings.Contains(base, "deepslate"):
		hostCol = RGBA{R: 74, G: 74, B: 78, A: 255}
	case strings.Contains(base, "nether"):
		hostCol = RGBA{R: 107, G: 47, B: 47, A: 255}
	case strings.Contains(base, "coal"):
		accent = RGBA{R: 35, G: 35, B: 38, A: 255}
	case strings.Contains(base, "iron"):
		accent = RGBA{R: 216, G: 190, B: 160, A: 255}
	case strings.Contains(base, "copper"):
		accent = RGBA{R: 206, G: 120, B: 82, A: 255}
	case strings.Contains(base, "gold"):
		accent = RGBA{R: 246, G: 212, B: 64, A: 255}
	case strings.Contains(base, "diamond"):
		accent = RGBA{R: 92, G: 224, B: 220, A: 255}
	case strings.Contains(base, "emerald"):
		accent = RGBA{R: 78, G: 214, B: 106, A: 255}
	case strings.Contains(base, "lapis"):
		accent = RGBA{R: 56, G: 86, B: 194, A: 255}
	case strings.Contains(base, "redstone"):
		accent = RGBA{R: 208, G: 42, B: 34, A: 255}
	case strings.Contains(base, "quartz"):
		accent = RGBA{R: 238, G: 232, B: 218, A: 255}
	}
	if base == "nether_quartz_ore" {
		hostCol = RGBA{R: 107, G: 47, B: 47, A: 255}
	}
	for y := range 16 {
		for x := range 16 {
			t.Pix[y*16+x] = tint(hostCol, 0.86+0.22*hashNoise(base, x, y, 140))
		}
	}
	for k := range 5 {
		cx := int(hashNoise(seed, 0, 0, 141+k*5)*14) + 1
		cy := int(hashNoise(seed, 1, 0, 141+k*5)*14) + 1
		for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {-1, 1}, {1, -1}} {
			if d[0] == 0 && d[1] == 0 || hashNoise(seed, cx+d[0], cy+d[1], 142) > 0.35 {
				x, y := (cx+d[0]+16)%16, (cy+d[1]+16)%16
				t.Pix[y*16+x] = tint(accent, 0.9+0.2*hashNoise(seed, x, y, 143))
			}
		}
	}
}

func textureCraftingTop(t *Texture, col RGBA, seed string) {
	texturePlanks(t, col, seed)
	dark := tint(col, 0.55)
	for i := range 16 {
		for _, p := range [][2]int{{i, 2}, {i, 13}, {2, i}, {13, i}, {5, i}, {10, i}, {i, 5}, {i, 10}} {
			if p[0] >= 2 && p[0] <= 13 && p[1] >= 2 && p[1] <= 13 {
				t.Pix[p[1]*16+p[0]] = dark
			}
		}
	}
}

func textureBookshelf(t *Texture, col RGBA, seed string) {
	texturePlanks(t, col, seed)
	colors := []RGBA{
		{R: 154, G: 58, B: 48, A: 255}, {R: 64, G: 104, B: 148, A: 255},
		{R: 92, G: 130, B: 74, A: 255}, {R: 186, G: 150, B: 82, A: 255},
		{R: 118, G: 80, B: 142, A: 255}, {R: 80, G: 120, B: 120, A: 255},
	}
	for row := 0; row < 2; row++ {
		y0 := 2 + row*7
		for x := 1; x < 15; x++ {
			c := colors[int(hashNoise(seed, x/2, row, 150)*float64(len(colors)))%len(colors)]
			if x%3 == 0 {
				y0x := y0 + 1
				for y := y0x; y < y0+5; y++ {
					t.Pix[y*16+x] = tint(c, 0.72)
				}
			} else {
				for y := y0; y < y0+5; y++ {
					t.Pix[y*16+x] = tint(c, 0.9+0.18*hashNoise(seed, x, y, 151))
				}
			}
		}
	}
}

func textureChestSide(t *Texture, col RGBA, seed string) {
	texturePlanks(t, col, seed)
	dark := tint(col, 0.45)
	for x := range 16 {
		t.Pix[0*16+x] = dark
		t.Pix[15*16+x] = dark
		t.Pix[5*16+x] = dark
	}
	for y := range 16 {
		t.Pix[y*16] = dark
		t.Pix[y*16+15] = dark
	}
	// Latch.
	for y := 4; y < 8; y++ {
		for x := 7; x < 9; x++ {
			t.Pix[y*16+x] = RGBA{R: 210, G: 206, B: 190, A: 255}
		}
	}
}

func textureMetal(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			k := 0.95 + 0.14*hashNoise(seed, x/2, y/2, 160)
			if (x+y)%9 == 0 {
				k += 0.1
			}
			if x == 0 || y == 0 {
				k += 0.14
			}
			if x == 15 || y == 15 {
				k -= 0.18
			}
			t.Pix[y*16+x] = tint(col, k)
		}
	}
}

func textureWater(t *Texture, col RGBA, seed string) {
	a := col.A
	if a < 90 {
		a = 168
	}
	for y := range 16 {
		for x := range 16 {
			coarse := hashNoise(seed, x/4, y/4, 210)
			fine := hashNoise(seed, x, y, 211)
			wave := 0.5 + 0.5*math.Sin(float64(x)*0.45+float64(y)*0.30+coarse*2.4)
			k := 0.82 + 0.16*wave + (fine-0.5)*0.08
			c := tint(col, k)
			c.A = a
			if fine > 0.90 {
				c = mix(c, RGBA{R: 196, G: 228, B: 255, A: a}, 0.34)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureLava(t *Texture, seed string) {
	deep := RGBA{R: 156, G: 48, B: 16, A: 255}
	hot := RGBA{R: 252, G: 210, B: 72, A: 255}
	for y := range 16 {
		for x := range 16 {
			coarse := hashNoise(seed, x/2, y/2, 220)
			fine := hashNoise(seed, x, y, 221)
			n := coarse*0.65 + fine*0.25 + hashNoise(seed, x/4, y/4, 222)*0.10
			c := mix(deep, hot, n)
			if fine > 0.90 {
				c = RGBA{R: 118, G: 34, B: 14, A: 255}
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureMagma(t *Texture, seed string) {
	crust := RGBA{R: 74, G: 34, B: 22, A: 255}
	glow := RGBA{R: 240, G: 122, B: 34, A: 255}
	for y := range 16 {
		for x := range 16 {
			c := tint(crust, 0.85+0.3*hashNoise(seed, x, y, 230))
			if hashNoise(seed, x/2, y/2, 231) > 0.58 {
				t2 := hashNoise(seed, x, y, 232)
				c = mix(glow, RGBA{R: 255, G: 208, B: 92, A: 255}, t2*0.7)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureGravel(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			cell := hashNoise(seed, x/2, y/2, 240)
			fine := hashNoise(seed, x, y, 241)
			k := 0.78 + cell*0.34 + (fine-0.5)*0.12
			c := tint(col, k)
			if cell > 0.72 {
				c = mix(c, RGBA{R: 128, G: 116, B: 100, A: col.A}, 0.35)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureDirt(t *Texture, col RGBA, seed, base string) {
	// Coarse 4x4 patches, fine grain, and small buried pebbles.
	for y := range 16 {
		for x := range 16 {
			patch := hashNoise(seed, x/4, y/4, 250)
			fine := hashNoise(seed, x, y, 251)
			k := 0.86 + patch*0.20 + (fine-0.5)*0.16
			t.Pix[y*16+x] = tint(col, k)
		}
	}
	pebble := RGBA{R: 118, G: 104, B: 88, A: col.A}
	for k := range 11 {
		cx := int(hashNoise(seed, 0, 0, 252+k*5) * 16)
		cy := int(hashNoise(seed, 1, 0, 252+k*5) * 16)
		light := k%3 == 0
		c := pebble
		if light {
			c = tint(col, 1.26)
		} else {
			c = tint(col, 0.72)
		}
		for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}} {
			x, y := (cx+d[0]+16)%16, (cy+d[1]+16)%16
			t.Pix[y*16+x] = mix(t.Pix[y*16+x], c, 0.8)
		}
	}
	if base == "rooted_dirt" {
		root := RGBA{R: 140, G: 108, B: 72, A: col.A}
		for i := range 6 {
			x := (2 + i*2 + int(hashNoise(seed, i, 0, 253)*2)) % 16
			y := (4 + i*2) % 16
			t.Pix[y*16+x] = root
			t.Pix[((y+1)%16)*16+((x+1)%16)] = root
		}
	}
}

func textureLilyPad(t *Texture, col RGBA, seed string) {
	center := RGBA{}
	_ = center
	for y := range 16 {
		for x := range 16 {
			dx, dy := float64(x)-7.5, float64(y)-7.5
			d := math.Hypot(dx, dy)
			if d > 7.6 {
				continue
			}
			// Notch cut toward the top-right corner.
			ang := math.Atan2(dy, dx)
			if ang > -0.85 && ang < -0.25 {
				continue
			}
			k := 0.82 + 0.20*hashNoise(seed, x/2, y/2, 260)
			c := tint(col, k)
			if d > 6.8 {
				c = tint(c, 0.7)
			}
			// Radial veins.
			if (int(d) == 2 || int(d) == 4) && hashNoise(seed, x, y, 261) > 0.78 {
				c = tint(c, 0.72)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureLeafLitter(t *Texture, seed string) {
	palette := []RGBA{
		{R: 146, G: 112, B: 54, A: 255},
		{R: 122, G: 128, B: 58, A: 255},
		{R: 168, G: 112, B: 48, A: 255},
		{R: 102, G: 96, B: 46, A: 255},
	}
	for k := range 9 {
		cx := int(hashNoise(seed, k, 0, 270)*13) + 1
		cy := int(hashNoise(seed, k, 1, 270)*13) + 1
		c := palette[k%len(palette)]
		c = tint(c, 0.85+0.3*hashNoise(seed, k, 2, 271))
		for _, d := range [][2]int{{0, 0}, {1, 0}, {2, 0}, {1, 1}, {0, 1}} {
			x, y := (cx+d[0])%16, (cy+d[1])%16
			t.Pix[y*16+x] = c
			if hashNoise(seed, x, y, 272) > 0.55 {
				t.Pix[((y+1)%16)*16+x] = tint(c, 0.72)
			}
		}
	}
}

func textureCactus(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			k := 0.92 + 0.16*hashNoise(seed, x/2, y/2, 280)
			if x%4 == 0 {
				k *= 0.72
			} else if x%4 == 2 {
				k *= 1.08
			}
			c := tint(col, k)
			if (y*3+x*5)%17 == 0 {
				c = RGBA{R: 224, G: 232, B: 196, A: col.A}
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureCocoa(t *Texture, seed string) {
	base := RGBA{R: 132, G: 84, B: 40, A: 255}
	for y := range 16 {
		for x := range 16 {
			k := 0.82 + 0.22*hashNoise(seed, x, y, 290)
			if x%5 == 1 {
				k *= 0.76
			} else if x%5 == 3 {
				k *= 1.08
			}
			c := tint(base, k)
			if y < 2 || y > 13 {
				c = tint(c, 0.7)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureScaffolding(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			c := tint(col, 0.84+0.24*hashNoise(seed, x/2, y, 300))
			if y%5 == 0 || y%5 == 4 {
				c = tint(c, 0.72)
			}
			if x%5 == 0 {
				c = tint(c, 0.68)
			}
			t.Pix[y*16+x] = c
		}
	}
}

func textureFarmland(t *Texture, col RGBA, seed string) {
	for y := range 16 {
		for x := range 16 {
			k := 0.86 + 0.18*hashNoise(seed, x/2, y/2, 310)
			if y%4 == 1 || y%4 == 2 {
				k *= 0.82
			}
			if y%4 == 0 {
				k *= 1.08
			}
			t.Pix[y*16+x] = tint(col, k)
		}
	}
}

func textureNoteBlock(t *Texture, col RGBA, seed string) {
	texturePlanks(t, col, seed)
	dark := tint(col, 0.45)
	for i := range 16 {
		if i >= 2 && i <= 13 {
			for _, p := range [][2]int{{i, 2}, {i, 13}, {2, i}, {13, i}, {5, i}, {10, i}, {i, 5}, {i, 10}} {
				if p[0] >= 2 && p[0] <= 13 && p[1] >= 2 && p[1] <= 13 {
					t.Pix[p[1]*16+p[0]] = dark
				}
			}
		}
	}
}

func textureSprite(t *Texture, st model.BlockState, base string, col RGBA, seed string) *Texture {
	set := func(x, y int, c RGBA) {
		if x >= 0 && x < 16 && y >= 0 && y < 16 {
			t.Pix[y*16+x] = c
		}
	}
	rect := func(x0, y0, x1, y1 int, c RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				set(x, y, c)
			}
		}
	}
	line := func(x0, y0, x1, y1 int, c RGBA) {
		dx, dy := x1-x0, y1-y0
		steps := max(absInt(dx), absInt(dy))
		if steps == 0 {
			set(x0, y0, c)
			return
		}
		for i := range steps + 1 {
			x := x0 + dx*i/steps
			y := y0 + dy*i/steps
			set(x, y, c)
		}
	}
	trunk := RGBA{R: 94, G: 68, B: 42, A: 255}
	stem := tint(RGBA{R: 62, G: 122, B: 44, A: 255}, 0.9+0.2*hashNoise(seed, 0, 0, 320))
	leaf := RGBA{R: 70, G: 136, B: 48, A: 255}
	name := base

	// Fixtures attach to solid boxes: fill their whole tile instead of cutout.
	switch {
	case name == "torch" || name == "wall_torch" || name == "redstone_torch" || name == "redstone_wall_torch" || name == "soul_torch" || name == "soul_wall_torch":
		flame := RGBA{R: 252, G: 206, B: 84, A: 255}
		if name == "redstone_torch" || name == "redstone_wall_torch" {
			flame = RGBA{R: 228, G: 64, B: 52, A: 255}
		} else if name == "soul_torch" || name == "soul_wall_torch" {
			flame = RGBA{R: 124, G: 208, B: 232, A: 255}
		}
		for y := range 16 {
			for x := range 16 {
				c := mix(RGBA{R: 122, G: 86, B: 48, A: 255}, RGBA{R: 162, G: 118, B: 68, A: 255}, hashNoise(seed, x, y, 321))
				if y < 7 {
					c = mix(flame, RGBA{R: 255, G: 248, B: 210, A: 255}, 0.18+0.3*hashNoise(seed, x, y, 322))
				}
				t.Pix[y*16+x] = c
			}
		}
		return t
	case name == "lantern" || name == "soul_lantern":
		glow := RGBA{R: 250, G: 206, B: 122, A: 255}
		if name == "soul_lantern" {
			glow = RGBA{R: 124, G: 200, B: 226, A: 255}
		}
		frame := RGBA{R: 66, G: 68, B: 74, A: 255}
		for y := range 16 {
			for x := range 16 {
				edge := x == 0 || x == 15 || y == 0 || y == 15 || x == 2 || x == 13 || y == 2 || y == 13
				c := mix(glow, RGBA{R: 255, G: 244, B: 196, A: 255}, 0.25*hashNoise(seed, x, y, 323))
				if edge || y == 7 || y == 8 {
					c = tint(frame, 0.85+0.25*hashNoise(seed, x, y, 324))
				}
				t.Pix[y*16+x] = c
			}
		}
		return t
	case name == "lever":
		for y := range 16 {
			for x := range 16 {
				c := tint(RGBA{R: 134, G: 134, B: 134, A: 255}, 0.82+0.3*hashNoise(seed, x/2, y/2, 325))
				if y >= 9 {
					c = tint(RGBA{R: 112, G: 96, B: 78, A: 255}, 0.85+0.3*hashNoise(seed, x, y, 326))
				}
				t.Pix[y*16+x] = c
			}
		}
		return t
	case name == "chain":
		for y := range 16 {
			for x := range 16 {
				link := (y/3)%2 == 0
				frame := x <= 4 || x >= 11
				c := RGBA{R: 108, G: 110, B: 116, A: 255}
				if link && frame || !link && (x == 7 || x == 8 || y%3 == 0) {
					c = tint(c, 0.75+0.45*hashNoise(seed, x, y, 327))
					set(x, y, c)
				}
			}
		}
		return t
	case name == "ladder":
		wood := RGBA{R: 152, G: 112, B: 64, A: 255}
		for _, x := range []int{3, 4, 11, 12} {
			for y := range 16 {
				set(x, y, tint(wood, 0.86+0.26*hashNoise(seed, x, y, 328)))
			}
		}
		for _, y := range []int{2, 7, 12} {
			for x := 4; x <= 11; x++ {
				set(x, y, tint(wood, 0.92+0.2*hashNoise(seed, x, y, 329)))
				set(x, y+1, tint(wood, 0.7))
			}
		}
		return t
	}

	// Cutout sprites (cross plants, crops, fire, vines).
	switch {
	case name == "dead_bush":
		brown := RGBA{R: 128, G: 92, B: 54, A: 255}
		line(8, 15, 8, 8, brown)
		line(8, 11, 4, 6, brown)
		line(8, 10, 12, 5, brown)
		line(8, 8, 6, 3, brown)
		line(8, 8, 10, 3, brown)
		line(4, 6, 2, 4, tint(brown, 0.85))
		line(12, 5, 14, 3, tint(brown, 0.85))
		line(6, 3, 5, 1, tint(brown, 1.1))
		line(10, 3, 11, 1, tint(brown, 1.1))
	case name == "wither_rose":
		stemCol := RGBA{R: 54, G: 66, B: 50, A: 255}
		rect(7, 7, 9, 16, stemCol)
		for _, y := range []int{9, 12} {
			set(6, y, stemCol)
			set(9, y, stemCol)
			set(5, y-1, stemCol)
		}
		petal := RGBA{R: 52, G: 40, B: 58, A: 255}
		core := RGBA{R: 108, G: 72, B: 118, A: 255}
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				if absInt(dx)+absInt(dy) <= 4 {
					c := petal
					if absInt(dx) <= 1 && absInt(dy) <= 1 {
						c = core
					}
					set(7+dx, 5+dy, tint(c, 0.8+0.4*hashNoise(seed, dx, dy, 330)))
				}
			}
		}
	case name == "sugar_cane":
		cane := RGBA{R: 132, G: 176, B: 74, A: 255}
		for _, x := range []int{3, 4, 8, 9, 13, 14} {
			for y := 1; y < 16; y++ {
				c := tint(cane, 0.84+0.28*hashNoise(seed, x, y, 331))
				if y%5 == 0 {
					c = tint(c, 0.72)
				}
				set(x, y, c)
			}
		}
		for _, y := range []int{4, 8, 12} {
			line(4, y, 1, y-2, RGBA{R: 102, G: 148, B: 56, A: 255})
			line(9, y, 12, y-2, RGBA{R: 102, G: 148, B: 56, A: 255})
			line(14, y+1, 15, y-1, RGBA{R: 112, G: 158, B: 62, A: 255})
		}
	case name == "fire" || name == "soul_fire":
		soul := name == "soul_fire"
		for x := range 16 {
			edge := 1.0 - math.Abs(float64(x)-7.5)/8.0
			h := 4 + int(edge*8+hashNoise(seed, x, 0, 332)*4)
			for y := 15; y > 15-h; y-- {
				tv := float64(15-y) / float64(max(h, 1))
				var c RGBA
				if soul {
					c = mix(RGBA{R: 42, G: 112, B: 178, A: 235}, RGBA{R: 158, G: 232, B: 245, A: 235}, tv*0.9)
				} else {
					c = mix(RGBA{R: 226, G: 76, B: 22, A: 235}, RGBA{R: 255, G: 222, B: 96, A: 240}, tv*0.9)
				}
				if hashNoise(seed, x, y, 333) > 0.80 {
					c = tint(c, 0.8)
				}
				set(x, y, c)
			}
		}
	case name == "brown_mushroom" || name == "red_mushroom":
		cap := RGBA{R: 150, G: 112, B: 84, A: 255}
		if name == "red_mushroom" {
			cap = RGBA{R: 196, G: 58, B: 50, A: 255}
		}
		rect(7, 9, 9, 16, RGBA{R: 214, G: 200, B: 174, A: 255})
		for dy := -3; dy <= 0; dy++ {
			for dx := -5; dx <= 5; dx++ {
				if absInt(dx)+absInt(dy)*2 <= 6 {
					c := cap
					if name == "red_mushroom" && (dx+dy)%3 == 0 {
						c = RGBA{R: 240, G: 232, B: 214, A: 255}
					}
					set(7+dx, 8+dy, tint(c, 0.88+0.2*hashNoise(seed, dx, dy, 334)))
				}
			}
		}
	case strings.HasSuffix(name, "_sapling"):
		wood := "oak"
		for w := range woodOrder {
			if strings.HasPrefix(name, woodOrder[w]+"_") {
				wood = woodOrder[w]
				break
			}
		}
		lc := leafColors[wood]
		leafCol := RGBA{R: lc[0], G: lc[1], B: lc[2], A: 255}
		rect(7, 9, 9, 16, trunk)
		for dy := -5; dy <= 1; dy++ {
			for dx := -5; dx <= 5; dx++ {
				if math.Hypot(float64(dx), float64(dy)*1.2) <= 5.2 && hashNoise(seed, dx, dy, 335) > 0.18 {
					set(7+dx, 7+dy, tint(leafCol, 0.72+0.5*hashNoise(seed, dx, dy, 336)))
				}
			}
		}
	case name == "wheat" || strings.HasSuffix(name, "wheat"):
		gold := RGBA{R: 198, G: 172, B: 82, A: 255}
		for _, x := range []int{3, 6, 9, 12} {
			line(x, 15, x, 3, RGBA{R: 142, G: 160, B: 70, A: 255})
			for y := 3; y < 8; y++ {
				set(x, y, tint(gold, 0.85+0.3*hashNoise(seed, x, y, 337)))
				set(x-1, y+1, gold)
			}
		}
	case name == "carrots" || name == "potatoes" || name == "beetroots":
		for _, x := range []int{2, 5, 8, 11, 14} {
			h := 6 + int(hashNoise(seed, x, 0, 338)*6)
			for y := 15; y > 15-h; y-- {
				set(x, y, tint(leaf, 0.78+0.4*hashNoise(seed, x, y, 339)))
			}
			set(x-1, 15-h/2, tint(leaf, 0.9))
			set(x+1, 15-h/2+1, tint(leaf, 0.82))
		}
		if name == "carrots" {
			set(5, 15, RGBA{R: 222, G: 130, B: 44, A: 255})
			set(11, 15, RGBA{R: 222, G: 130, B: 44, A: 255})
		}
	case name == "sweet_berry_bush" || strings.Contains(name, "berry"):
		for dy := range 12 {
			for dx := range 12 {
				x, y := 2+dx, 4+dy
				if hashNoise(seed, dx/2, dy/2, 340) > 0.34 {
					c := tint(leaf, 0.66+0.5*hashNoise(seed, dx, dy, 341))
					if hashNoise(seed, dx, dy, 342) > 0.86 {
						c = RGBA{R: 196, G: 44, B: 52, A: 255}
					}
					set(x, y, c)
				}
			}
		}
	case strings.Contains(name, "vine") || strings.Contains(name, "lichen") || name == "hanging_roots":
		for _, x := range []int{2, 5, 9, 13} {
			top := int(hashNoise(seed, x, 0, 343) * 4)
			for y := top; y < 16; y++ {
				if hashNoise(seed, x, y/2, 344) > 0.12 {
					set(x, y, tint(leaf, 0.7+0.45*hashNoise(seed, x, y, 345)))
				}
				if y%4 == 0 && hashNoise(seed, x, y, 346) > 0.4 {
					set(x+1, y, tint(leaf, 0.8))
				}
			}
		}
	case name == "short_grass" || name == "grass" || name == "tall_grass" || name == "fern" || name == "large_fern":
		for x := range 16 {
			if hashNoise(seed, x, 0, 347) < 0.25 {
				continue
			}
			h := 4 + int(hashNoise(seed, x, 1, 348)*11)
			for y := 15; y > 15-h; y-- {
				col := tint(leaf, 0.68+0.5*hashNoise(seed, x, y, 349))
				set(x, y, col)
			}
		}
	default:
		// Generic flower: green stem, leaves, colored petals with bright core.
		rect(7, 7, 9, 16, stem)
		for _, p := range [][2]int{{6, 11}, {5, 10}, {9, 12}, {10, 11}, {6, 13}, {9, 14}} {
			set(p[0], p[1], tint(leaf, 0.85+0.3*hashNoise(seed, p[0], p[1], 350)))
		}
		petal := col
		if petal.A < 200 {
			petal.A = 255
		}
		core := RGBA{R: 246, G: 212, B: 82, A: 255}
		for dy := -3; dy <= 2; dy++ {
			for dx := -3; dx <= 2; dx++ {
				cdist := math.Hypot(float64(dx)+0.5, float64(dy)+0.5)
				if cdist > 3.2 {
					continue
				}
				c := petal
				if cdist < 1.3 {
					c = core
				}
				set(7+dx, 5+dy, tint(c, 0.82+0.36*hashNoise(seed, dx, dy, 351)))
			}
		}
	}
	return t
}
