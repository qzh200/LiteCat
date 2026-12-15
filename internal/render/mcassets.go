package render

import (
	"bytes"
	"image"
	"image/color"
	_ "image/png"
	"strings"
	"sync"

	"litecat/internal/assets"
	"litecat/internal/model"
)

// The renderer loads vanilla block textures embedded from the project's
// internal/assets/mctex/block directory and falls back to its procedural tile
// generator for modded or unknown blocks.

var officialPNG sync.Map // texture name -> [256]RGBA

type tintKind int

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

var (
	tintGrassRGB      = RGBA{R: 0x91, G: 0xBD, B: 0x59, A: 255}
	tintFoliageRGB    = RGBA{R: 0x77, G: 0xAB, B: 0x2F, A: 255}
	tintDryFoliageRGB = RGBA{R: 0x9C, G: 0x7A, B: 0x4B, A: 255}
	tintWaterRGB      = RGBA{R: 0x3F, G: 0x76, B: 0xE4, A: 255}
	tintRedstoneRGB   = RGBA{R: 0xD8, G: 0x1C, B: 0x12, A: 255}
	tintSpruceRGB     = RGBA{R: 0x61, G: 0x99, B: 0x61, A: 255}
	tintBirchRGB      = RGBA{R: 0x80, G: 0xA7, B: 0x55, A: 255}
)

func splitBlockName(name string) (ns, base string) {
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "minecraft", name
}

// officialTextureForFace tries to load an embedded vanilla texture for one
// block face; returns nil for modded/unknown blocks or missing textures so the
// procedural generator covers them.
func officialTextureForFace(st model.BlockState, face int) *Texture {
	ns, base := splitBlockName(st.Name)
	if ns != "minecraft" || base == "" {
		return nil
	}
	cands, tint, alpha := officialCandidates(st, ns, base, face)
	fillHoles := strings.Contains(base, "leaves")
	for _, name := range cands {
		if tex := loadOfficialTexture(name, tint, alpha, fillHoles); tex != nil {
			return tex
		}
	}
	return nil
}

func materialCandidates(stem string) []string {
	if stem == "" {
		return nil
	}
	cands := []string{stem}
	add := func(s string) {
		for _, c := range cands {
			if c == s {
				return
			}
		}
		cands = append(cands, s)
	}
	switch {
	case strings.HasSuffix(stem, "brick"):
		add(stem + "s")
	}
	add(stem + "s")
	add(stem + "_planks")
	add(stem + "_block")
	add(stem + "_bricks")
	add(stem + "_tiles")
	add(stem + "_smooth")
	switch stem {
	case "quartz":
		add("quartz_block_side")
		add("quartz_block_top")
		add("smooth_quartz")
	case "nether_brick":
		add("nether_bricks")
	case "red_nether_brick":
		add("red_nether_bricks")
	case "smooth_stone":
		add("smooth_stone")
	case "smooth_quartz":
		add("quartz_block_top")
		add("quartz_block_side")
	case "petrified_oak":
		add("oak_planks")
	}
	return cands
}

func logEndCandidates(base string) []string {
	switch {
	case strings.HasSuffix(base, "_log"):
		return []string{strings.TrimSuffix(base, "_log") + "_log_top", base + "_top"}
	case strings.HasSuffix(base, "_wood"):
		stem := strings.TrimSuffix(base, "_wood")
		return []string{stem + "_log_top", base + "_top"}
	case strings.HasSuffix(base, "_stem"):
		return []string{base + "_top"}
	case strings.HasSuffix(base, "_hyphae"):
		stem := strings.TrimSuffix(base, "_hyphae")
		return []string{stem + "_stem_top", base + "_top"}
	}
	return []string{base + "_top", base}
}

func logSideCandidates(base string) []string {
	cands := []string{base}
	if strings.HasSuffix(base, "_hyphae") {
		stem := strings.TrimSuffix(base, "_hyphae")
		cands = append(cands, stem+"_stem", stem+"_log")
	}
	if strings.HasSuffix(base, "_wood") {
		stem := strings.TrimSuffix(base, "_wood")
		cands = append(cands, stem+"_log")
	}
	return cands
}

func woodPrefix(base string) string {
	for _, w := range woodOrder {
		if strings.HasPrefix(base, w+"_") {
			return w
		}
	}
	return ""
}

func leafTint(base string) tintKind {
	w := woodPrefix(base)
	switch w {
	case "spruce":
		return tintSpruceLeaves
	case "birch":
		return tintBirchLeaves
	}
	return tintFoliage
}

// officialCandidates maps a block state and face to ordered official texture
// names, plus the tint/alpha adjustment the game applies at render time.
func officialCandidates(st model.BlockState, ns, base string, face int) ([]string, tintKind, uint8) {
	props := st.Props
	if base == "" {
		return nil, tintNone, 0
	}
	front := frontFace(st)
	tint := tintNone
	var alpha uint8

	// Generic tint rules for grayscale (biome/game colored) vanilla tiles.
	switch {
	case base == "water":
		tint = tintWater
		alpha = 180
	case base == "leaf_litter":
		tint = tintDryFoliage
	case base == "redstone_wire":
		tint = tintRedstone
	case strings.Contains(base, "leaves") || base == "vine" || strings.Contains(base, "vines"):
		tint = leafTint(base)
	case base == "grass_block" || base == "grass" || base == "short_grass" || base == "tall_grass" ||
		base == "fern" || base == "large_fern":
		tint = tintGrass
	}

	tryExact := func(names ...string) ([]string, tintKind, uint8) {
		return names, tint, alpha
	}

	// Block families with distinct top/side/front textures.
	switch {
	case base == "grass_block":
		if face == 2 {
			return []string{"grass_block_top", "grass_top"}, tintGrass, 0
		}
		if face == 3 {
			return []string{"dirt"}, tintNone, 0
		}
		if props["snowy"] == "true" {
			return []string{"grass_block_snow", "grass_block_side_snowed", "grass_block_side"}, tintNone, 0
		}
		return []string{"grass_block_side", "grass_block_side_overlay"}, tintNone, 0
	case base == "mycelium":
		switch face {
		case 2:
			return tryExact("mycelium_top")
		case 3:
			return tryExact("dirt")
		default:
			return tryExact("mycelium_side")
		}
	case base == "podzol":
		switch face {
		case 2:
			return tryExact("podzol_top")
		case 3:
			return tryExact("dirt")
		default:
			return tryExact("podzol_side")
		}
	case base == "dirt_path" || base == "grass_path":
		switch face {
		case 2:
			return tryExact("dirt_path_top")
		case 3:
			return tryExact("dirt")
		default:
			return tryExact("dirt_path_side", "dirt")
		}
	case strings.Contains(base, "nylium"):
		switch face {
		case 2:
			return tryExact(base)
		case 3:
			return tryExact("netherrack")
		default:
			return tryExact(base+"_side", base)
		}
	case isLogLike(base):
		axis := props["axis"]
		if axis == "" {
			axis = "y"
		}
		isEnd := (axis == "x" && (face == 0 || face == 1)) ||
			(axis == "z" && (face == 4 || face == 5)) ||
			(axis != "x" && axis != "z" && (face == 2 || face == 3))
		if isEnd {
			return logEndCandidates(base), tintNone, 0
		}
		return logSideCandidates(base), tintNone, 0
	case base == "crafting_table":
		switch face {
		case 2:
			return tryExact("crafting_table_top")
		case 3:
			return tryExact("oak_planks")
		default:
			if face == front {
				return tryExact("crafting_table_front", "crafting_table_side")
			}
			return tryExact("crafting_table_side")
		}
	case base == "furnace" || base == "blast_furnace" || base == "smoker":
		on := props["lit"] == "true"
		switch face {
		case 2:
			return tryExact(base + "_top")
		case 3:
			if base == "smoker" {
				return tryExact("smoker_bottom", "furnace_top")
			}
			return tryExact(base+"_top", "furnace_top")
		default:
			if face == front {
				if on {
					return tryExact(base+"_front_on", base+"_front")
				}
				return tryExact(base + "_front")
			}
			return tryExact(base+"_side", "furnace_side")
		}
	case base == "observer":
		switch {
		case face == front:
			return tryExact("observer_front")
		case face == front^1:
			return tryExact("observer_back")
		case face == 2 || face == 3:
			return tryExact("observer_top")
		default:
			return tryExact("observer_side")
		}
	case base == "piston" || base == "sticky_piston":
		if face == front {
			if base == "sticky_piston" {
				return tryExact("piston_top_sticky", "piston_top")
			}
			return tryExact("piston_top")
		}
		if face == front^1 {
			return tryExact("piston_bottom")
		}
		return tryExact("piston_side")
	case base == "bookshelf":
		if face == 2 || face == 3 {
			return tryExact("oak_planks")
		}
		return tryExact("bookshelf")
	case base == "tnt":
		switch face {
		case 2:
			return tryExact("tnt_top")
		case 3:
			return tryExact("tnt_bottom")
		default:
			return tryExact("tnt_side")
		}
	case base == "hay_block":
		if face == 2 || face == 3 {
			if props["axis"] == "x" || props["axis"] == "z" {
				return tryExact("hay_block_side", "hay_block_top")
			}
			return tryExact("hay_block_top")
		}
		if (props["axis"] == "x" && (face == 0 || face == 1)) || (props["axis"] == "z" && (face == 4 || face == 5)) {
			return tryExact("hay_block_top")
		}
		return tryExact("hay_block_side")
	case base == "target":
		if face == 2 || face == 3 {
			return tryExact("target_top")
		}
		return tryExact("target_side")
	case base == "melon":
		if face == 2 || face == 3 {
			return tryExact("melon_top")
		}
		return tryExact("melon_side")
	case base == "pumpkin":
		if face == 2 || face == 3 {
			return tryExact("pumpkin_top")
		}
		return tryExact("pumpkin_side")
	case base == "carved_pumpkin":
		if face == 2 || face == 3 {
			return tryExact("pumpkin_top")
		}
		if face == front {
			return tryExact("carved_pumpkin")
		}
		return tryExact("pumpkin_side")
	case base == "jack_o_lantern":
		if face == 2 || face == 3 {
			return tryExact("pumpkin_top")
		}
		if face == front {
			return tryExact("jack_o_lantern")
		}
		return tryExact("pumpkin_side")
	case base == "cactus":
		switch face {
		case 2:
			return tryExact("cactus_top")
		case 3:
			return tryExact("cactus_bottom")
		default:
			return tryExact("cactus_side")
		}
	case base == "cake":
		switch face {
		case 2:
			return tryExact("cake_top")
		case 3:
			return tryExact("cake_bottom")
		default:
			return tryExact("cake_side")
		}
	case base == "bubble_column":
		return []string{"water_still"}, tintWater, 180
	case base == "cauldron" || base == "water_cauldron" || base == "lava_cauldron" || base == "powder_snow_cauldron":
		switch face {
		case 2:
			return tryExact("cauldron_top")
		case 3:
			return tryExact("cauldron_bottom")
		default:
			return tryExact("cauldron_side")
		}
	case base == "smooth_stone_slab":
		if face == 2 || face == 3 {
			return tryExact("smooth_stone")
		}
		return tryExact("smooth_stone_slab_side", "smooth_stone")
	case base == "quartz_block":
		switch face {
		case 2:
			return tryExact("quartz_block_top", "quartz_block_side")
		case 3:
			return tryExact("quartz_block_bottom", "quartz_block_side")
		default:
			return tryExact("quartz_block_side", "quartz_block")
		}
	case base == "scaffolding":
		switch face {
		case 2:
			return tryExact("scaffolding_top")
		case 3:
			return tryExact("scaffolding_bottom")
		default:
			return tryExact("scaffolding_side")
		}
	case base == "hopper":
		switch face {
		case 2:
			return tryExact("hopper_top")
		default:
			return tryExact("hopper_outside")
		}
	case base == "anvil" || base == "chipped_anvil" || base == "damaged_anvil":
		if face == 2 {
			return tryExact("anvil_top")
		}
		return tryExact("anvil")
	case base == "farmland" || base == "soul_farmland":
		if face == 2 {
			if p := propFloat(st, "moisture", 0); p > 0 {
				return tryExact("farmland_moist", "farmland")
			}
			return tryExact("farmland")
		}
		return tryExact("dirt")
	case base == "repeater" || base == "comparator":
		if face == 2 {
			if props["powered"] == "true" {
				return tryExact(base+"_on", base)
			}
			return tryExact(base)
		}
		return tryExact("smooth_stone", "stone")
	case base == "redstone_wire":
		name := "redstone_dust_dot"
		if face == 2 {
			horiz := propOn(props, "east") || propOn(props, "west")
			vert := propOn(props, "north") || propOn(props, "south")
			switch {
			case horiz && !vert:
				name = "redstone_dust_line0"
			case vert && !horiz:
				name = "redstone_dust_line1"
			case horiz && vert:
				name = "redstone_dust_dot"
			}
		}
		return []string{name}, tintRedstone, 0
	case base == "redstone_torch" || base == "redstone_wall_torch":
		if props["lit"] == "true" {
			return tryExact("redstone_torch")
		}
		return tryExact("redstone_torch_off", "redstone_torch")
	case base == "bamboo_sapling":
		return tryExact("bamboo_stage0")
	case base == "torch" || base == "wall_torch":
		return tryExact("torch")
	case base == "soul_torch" || base == "soul_wall_torch":
		return tryExact("soul_torch")
	case base == "copper_torch" || base == "copper_wall_torch":
		return tryExact("copper_torch", "torch")
	case base == "lantern" || base == "soul_lantern":
		return tryExact(base)
	case base == "lever":
		return tryExact("lever")
	case base == "ladder":
		return tryExact("ladder")
	case base == "chain":
		return tryExact("iron_chain", "chain")
	case base == "iron_bars":
		return tryExact("iron_bars")
	case base == "nether_portal":
		return []string{"nether_portal"}, tintNone, 185
	case base == "fire" || base == "soul_fire":
		name := "fire_0"
		if base == "soul_fire" {
			name = "soul_fire_0"
		}
		return tryExact(name)
	case base == "water":
		return []string{"water_still"}, tintWater, 180
	case base == "lava":
		return []string{"lava_still", "lava_flow"}, tintNone, 255
	case base == "glass" || base == "tinted_glass":
		return tryExact(base)
	case strings.HasSuffix(base, "_pane"):
		stem := strings.TrimSuffix(base, "_pane")
		return tryExact(stem, stem+"_pane_top", "glass")
	case base == "ice" || base == "packed_ice" || base == "blue_ice" || base == "frosted_ice":
		return []string{base}, tintNone, 190
	case base == "slime_block" || base == "honey_block":
		return []string{base}, tintNone, 190
	}

	// Shape families share their material's texture.
	switch {
	case strings.HasSuffix(base, "_door"):
		if props["half"] == "upper" {
			return tryExact(base+"_top", base+"_bottom", "oak_planks")
		}
		return tryExact(base+"_bottom", base+"_top", "oak_planks")
	case strings.HasSuffix(base, "_wall_sign"):
		stem := strings.TrimSuffix(base, "_wall_sign") + "_sign"
		return tryExact(stem, "oak_planks")
	case strings.HasSuffix(base, "_wall_hanging_sign"):
		stem := strings.TrimSuffix(base, "_wall_hanging_sign") + "_hanging_sign"
		return tryExact(stem, "oak_planks")
	case strings.HasSuffix(base, "_hanging_sign"):
		return tryExact(base, "oak_planks")
	case strings.HasSuffix(base, "_sign"):
		wood := woodPrefix(base)
		if wood != "" {
			return tryExact(base, wood+"_planks")
		}
		return tryExact(base, "oak_planks")
	case strings.HasSuffix(base, "_bed"):
		col := strings.TrimSuffix(base, "_bed")
		return tryExact(col+"_wool", "white_wool")
	case strings.HasSuffix(base, "_banner"):
		col := strings.TrimSuffix(base, "_banner")
		return tryExact(col+"_wool", "white_wool")
	case strings.HasSuffix(base, "_button"):
		stem := strings.TrimSuffix(base, "_button")
		return materialCandidates(stem), tintNone, 0
	case strings.HasSuffix(base, "_pressure_plate"):
		stem := strings.TrimSuffix(base, "_pressure_plate")
		return materialCandidates(stem), tintNone, 0
	case strings.HasSuffix(base, "_fence_gate"):
		stem := strings.TrimSuffix(base, "_fence_gate")
		return materialCandidates(stem), tintNone, 0
	case strings.HasSuffix(base, "_fence"):
		stem := strings.TrimSuffix(base, "_fence")
		return materialCandidates(stem), tintNone, 0
	case strings.HasSuffix(base, "_wall"):
		stem := strings.TrimSuffix(base, "_wall")
		return materialCandidates(stem), tintNone, 0
	case strings.HasSuffix(base, "_slab") || strings.HasSuffix(base, "_stairs"):
		stem := base
		if strings.HasSuffix(stem, "_slab") {
			stem = strings.TrimSuffix(stem, "_slab")
		} else {
			stem = strings.TrimSuffix(stem, "_stairs")
		}
		if stem == "smooth_stone" {
			if face == 2 || face == 3 {
				return tryExact("smooth_stone")
			}
			return tryExact("smooth_stone_slab_side", "smooth_stone")
		}
		if stem == "quartz" || stem == "smooth_quartz" {
			switch face {
			case 2:
				return tryExact("quartz_block_top", "smooth_quartz")
			case 3:
				return tryExact("quartz_block_bottom", "quartz_block_top")
			default:
				return tryExact("quartz_block_side", "smooth_quartz")
			}
		}
		return materialCandidates(stem), tintNone, 0
	case base == "tall_seagrass":
		if props["half"] == "upper" {
			return tryExact("tall_seagrass_top", base)
		}
		return tryExact("tall_seagrass_bottom", base)
	case base == "tall_grass" || base == "large_fern" || base == "sunflower" || base == "lilac" ||
		base == "rose_bush" || base == "peony" || base == "pitcher_plant":
		if base == "large_fern" || base == "sunflower" || base == "lilac" || base == "rose_bush" ||
			base == "peony" || base == "pitcher_plant" {
			if props["half"] == "upper" {
				return tryExact(base+"_top", base)
			}
			return tryExact(base+"_bottom", base)
		}
		if props["half"] == "upper" {
			return tryExact("tall_grass_top", base)
		}
		return tryExact("tall_grass_bottom", base)
	case base == "wheat" || base == "carrots" || base == "potatoes" || base == "beetroots" ||
		base == "nether_wart" || base == "sweet_berry_bush" || base == "torchflower_crop" || base == "pitcher_crop":
		age := int(propFloat(st, "age", 0))
		if age < 0 {
			age = 0
		}
		var cands []string
		for a := age; a >= 0; a-- {
			cands = append(cands, base+"_stage"+itoa(a))
		}
		cands = append(cands, base)
		return cands, tint, alpha
	}

	// Generic front-owner blocks (dispenser, dropper, crafter, loom, …).
	if face == 2 {
		return append([]string{base + "_top"}, materialCandidates(base)...), tint, alpha
	}
	if face == 3 {
		return append([]string{base + "_top", base + "_bottom"}, materialCandidates(base)...), tint, alpha
	}
	if face == front {
		return append([]string{base + "_front", base + "_side"}, materialCandidates(base)...), tint, alpha
	}
	// Most blocks use a single texture on every face; still try common
	// side/planks fallbacks for stairs/fences with unusual stems.
	return append([]string{base}, append(materialCandidates(base), base+"_side")...), tint, alpha
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func tintRGB(kind tintKind) RGBA {
	switch kind {
	case tintGrass:
		return tintGrassRGB
	case tintFoliage:
		return tintFoliageRGB
	case tintDryFoliage:
		return tintDryFoliageRGB
	case tintWater:
		return tintWaterRGB
	case tintRedstone:
		return tintRedstoneRGB
	case tintSpruceLeaves:
		return tintSpruceRGB
	case tintBirchLeaves:
		return tintBirchRGB
	}
	return RGBA{}
}

func isNearGray(raw *[256]RGBA) bool {
	n := 0
	for _, c := range raw {
		if c.A == 0 {
			continue
		}
		n++
		r, g, b := int(c.R), int(c.G), int(c.B)
		if absInt(r-g) > 10 || absInt(g-b) > 10 || absInt(r-b) > 10 {
			return false
		}
	}
	return n > 0
}

func loadOfficialTexture(name string, tint tintKind, alpha uint8, fillHoles bool) *Texture {
	if name == "" {
		return nil
	}
	var raw [256]RGBA
	if v, ok := officialPNG.Load(name); ok {
		raw = v.([256]RGBA)
	} else {
		data, err := assets.MCTextures.ReadFile("mctex/block/" + name + ".png")
		if err != nil {
			return nil
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		b := img.Bounds()
		for y := range 16 {
			for x := range 16 {
				if x >= b.Dx() || y >= b.Dy() {
					continue
				}
				c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				raw[y*16+x] = RGBA{R: c.R, G: c.G, B: c.B, A: c.A}
			}
		}
		officialPNG.Store(name, raw)
	}
	t := &Texture{Pix: raw}
	if tint != tintNone && isNearGray(&raw) {
		tc := tintRGB(tint)
		for i := range t.Pix {
			c := &t.Pix[i]
			if c.A == 0 {
				continue
			}
			c.R = clampColor(float64(c.R) * float64(tc.R) / 255)
			c.G = clampColor(float64(c.G) * float64(tc.G) / 255)
			c.B = clampColor(float64(c.B) * float64(tc.B) / 255)
		}
	}
	if fillHoles {
		fill := RGBA{R: 34, G: 74, B: 26, A: 255}
		if tint != tintNone && isNearGray(&raw) {
			tc := tintRGB(tint)
			fill = RGBA{R: clampColor(float64(tc.R) * 0.40), G: clampColor(float64(tc.G) * 0.40), B: clampColor(float64(tc.B) * 0.40), A: 255}
		} else {
			var sr, sg, sb, n int
			for _, c := range raw {
				if c.A == 0 {
					continue
				}
				sr += int(c.R)
				sg += int(c.G)
				sb += int(c.B)
				n++
			}
			if n > 0 {
				fill = RGBA{R: uint8(sr / n * 42 / 100), G: uint8(sg / n * 42 / 100), B: uint8(sb / n * 42 / 100), A: 255}
			}
		}
		for i := range t.Pix {
			if t.Pix[i].A == 0 {
				t.Pix[i] = fill
			}
		}
	}
	if alpha > 0 && alpha < 255 {
		for i := range t.Pix {
			if t.Pix[i].A != 0 {
				t.Pix[i].A = alpha
			}
		}
	}
	for _, c := range t.Pix {
		if c.A > 0 && c.A < 250 {
			t.Translucent = true
			break
		}
	}
	return t
}
