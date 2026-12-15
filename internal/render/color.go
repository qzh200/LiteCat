// Package render contains a dependency-free software voxel renderer: block
// colors, orbit camera projection, scene culling, a small rasterizer and a
// DDA ray picker. It has no UI dependency so it can be tested alone.
package render

import (
	"hash/fnv"
	"math"
	"strings"

	"litecat/internal/model"
)

// RGBA is straight (non-premultiplied) color with alpha.
type RGBA struct {
	R, G, B, A uint8
}

func rgb(hex uint32) [3]uint8 {
	return [3]uint8{uint8(hex >> 16), uint8(hex >> 8), uint8(hex)}
}

var dyeColors = map[string][3]uint8{
	"white":      rgb(0xF2F2F2),
	"orange":     rgb(0xE8782A),
	"magenta":    rgb(0xC64BBE),
	"light_blue": rgb(0x6DB8E8),
	"yellow":     rgb(0xF2D33C),
	"lime":       rgb(0x7CD62E),
	"pink":       rgb(0xF2A2BC),
	"gray":       rgb(0x5A5D61),
	"light_gray": rgb(0x9EA1A6),
	"cyan":       rgb(0x2E9E9E),
	"purple":     rgb(0x7A3DB8),
	"blue":       rgb(0x3B4FC4),
	"brown":      rgb(0x7B5330),
	"green":      rgb(0x4E7A2E),
	"red":        rgb(0xC1312B),
	"black":      rgb(0x24262B),
}

// Ordered longest-first so light_blue/light_gray win over blue/gray.
var dyeOrder = []string{
	"light_blue", "light_gray", "white", "orange", "magenta", "yellow", "lime",
	"pink", "gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
}

var dyeSuffixes = map[string]bool{
	"wool": true, "concrete": true, "concrete_powder": true, "terracotta": true,
	"glazed_terracotta": true, "stained_glass": true, "stained_glass_pane": true,
	"glass": true, "glass_pane": true, "carpet": true, "bed": true, "banner": true,
	"wall_banner": true, "candle": true, "shulker_box": true,
}

var woodColors = map[string][3]uint8{
	"oak":      rgb(0xA0784A),
	"spruce":   rgb(0x6B5334),
	"birch":    rgb(0xC9B672),
	"jungle":   rgb(0x9A7A4A),
	"acacia":   rgb(0xB25B36),
	"dark_oak": rgb(0x4B3522),
	"mangrove": rgb(0x6B3A3A),
	"cherry":   rgb(0xD9A6A0),
	"bamboo":   rgb(0xB7C24A),
	"crimson":  rgb(0x7A2F48),
	"warped":   rgb(0x1F6E6A),
}

var woodOrder = []string{
	"dark_oak", "mangrove", "crimson", "warped", "bamboo", "cherry",
	"spruce", "jungle", "acacia", "birch", "oak",
}

var leafColors = map[string][3]uint8{
	"oak":              rgb(0x58A038),
	"spruce":           rgb(0x3B6E4A),
	"birch":            rgb(0x7BA34A),
	"jungle":           rgb(0x3E7A24),
	"acacia":           rgb(0x6E8F32),
	"dark_oak":         rgb(0x2E5A24),
	"mangrove":         rgb(0x4C7A3A),
	"cherry":           rgb(0xE08CA8),
	"azalea":           rgb(0x4E7A3A),
	"flowering_azalea": rgb(0x5E7A4A),
}

var woodParts = map[string]bool{
	"planks": true, "log": true, "wood": true, "stairs": true, "slab": true,
	"fence": true, "fence_gate": true, "door": true, "trapdoor": true, "sign": true,
	"wall_sign": true, "hanging_sign": true, "wall_hanging_sign": true,
	"button": true, "pressure_plate": true, "mosaic": true, "stem": true, "hyphae": true,
}

var exactColors = buildExactColors()

func buildExactColors() map[string][3]uint8 {
	m := map[string][3]uint8{}
	add := func(hex uint32, names ...string) {
		c := rgb(hex)
		for _, n := range names {
			m[n] = c
		}
	}
	add(0x4A84E0, "water", "bubble_column")
	add(0xE06A1E, "lava")
	add(0x8F8F8F, "stone")
	add(0x9A6B5D, "granite")
	add(0x9E7266, "polished_granite")
	add(0xCFCFCF, "diorite")
	add(0xD5D5D5, "polished_diorite")
	add(0x8C8C8C, "andesite")
	add(0x9A9A9A, "polished_andesite")
	add(0x4A4A4E, "deepslate", "cobbled_deepslate")
	add(0x606066, "polished_deepslate", "deepslate_bricks", "deepslate_tiles")
	add(0x979797, "cobblestone", "infested_cobblestone")
	add(0x6E7F63, "mossy_cobblestone")
	add(0x7A7A7A, "stone_bricks", "infested_stone_bricks", "cobblestone_wall", "stone_brick_wall")
	add(0x6F7F64, "mossy_stone_bricks", "infested_mossy_stone_bricks", "mossy_stone_brick_wall")
	add(0x707070, "cracked_stone_bricks", "infested_cracked_stone_bricks", "cracked_deepslate_bricks")
	add(0x7C7C7C, "chiseled_stone_bricks", "infested_chiseled_stone_bricks", "chiseled_deepslate")
	add(0xA0A0A0, "smooth_stone", "stone_slab", "smooth_stone_slab")
	add(0x964B3C, "bricks", "brick_wall", "brick_slab")
	add(0x8B6B55, "mud_bricks")
	add(0x3A1E22, "nether_bricks", "nether_brick", "nether_brick_wall", "nether_brick_fence")
	add(0x4A1F22, "red_nether_brick", "red_nether_brick_wall")
	add(0xC8C989, "end_stone", "end_stone_bricks")
	add(0x5E9C8C, "prismarine")
	add(0x5A8F84, "prismarine_bricks", "prismarine_brick_slab")
	add(0x2F5F52, "dark_prismarine")
	add(0xA575A5, "purpur_block", "purpur_pillar")
	add(0xA273A3, "purpur_slab")
	add(0xECE6DE, "quartz_block", "smooth_quartz", "quartz_slab", "smooth_quartz_slab")
	add(0xE8E2D8, "chiseled_quartz_block")
	add(0xEAE4DA, "quartz_pillar")
	add(0xD9CD9C, "sandstone", "smooth_sandstone", "sandstone_slab", "cut_sandstone")
	add(0xD5C995, "chiseled_sandstone")
	add(0xB8673F, "red_sandstone", "red_sandstone_slab")
	add(0xD8CC9A, "sandstone_slab")
	add(0x65A73C, "grass_block", "grass", "tall_grass", "fern", "large_fern")
	add(0x866043, "dirt", "coarse_dirt")
	add(0x77553A, "coarse_dirt_rooted")
	add(0x6A4C2F, "podzol")
	add(0x3F3530, "mud")
	add(0x9DA4B0, "clay")
	add(0x8A8A8A, "gravel")
	add(0xD8D2A2, "sand")
	add(0xB86A3E, "red_sand")
	add(0x544033, "soul_sand")
	add(0x4E3D31, "soul_soil")
	add(0x333333, "bedrock")
	add(0x1E142D, "obsidian")
	add(0x3B1E5E, "crying_obsidian", "respawn_anchor")
	add(0x6B2F2F, "netherrack")
	add(0x2B2630, "blackstone", "polished_blackstone", "chiseled_polished_blackstone")
	add(0x4A4A50, "basalt", "smooth_basalt")
	add(0x5A5A60, "polished_basalt")
	add(0xD4B25E, "glowstone", "shroomlight")
	add(0xBBDAD5, "sea_lantern")
	add(0x8E3B1F, "magma", "magma_block")
	add(0x9CC6EC, "ice")
	add(0x96B9DE, "packed_ice")
	add(0x7BA6DD, "blue_ice")
	add(0xF0F5F5, "snow", "snow_block", "powder_snow")
	add(0xD0F0F0, "glass")
	add(0xC8E8E8, "glass_pane")
	add(0x444444, "tinted_glass")
	add(0x7CCB6A, "slime_block")
	add(0xE7B54A, "honey_block")
	add(0xD8D8D8, "iron_block", "iron_door", "iron_trapdoor", "iron_bars", "anvil", "chipped_anvil", "damaged_anvil", "lantern")
	add(0xF2D23C, "gold_block", "gold_ore", "raw_gold_block")
	add(0x62DEDB, "diamond_block", "diamond_ore")
	add(0x4ED36A, "emerald_block", "emerald_ore")
	add(0x2A4BB5, "lapis_block", "lapis_ore")
	add(0x222222, "coal_block", "coal_ore", "deepslate_coal_ore")
	add(0xB52A20, "redstone_block", "redstone_ore", "redstone_wire", "redstone_torch", "redstone_wall_torch")
	add(0xC46B4A, "copper_block", "cut_copper", "exposed_copper")
	add(0x6DA58A, "weathered_copper", "oxidized_copper")
	add(0x9C6BC4, "amethyst_block", "budding_amethyst")
	add(0x403A3E, "netherite_block", "ancient_debris")
	add(0x8B5A34, "crafting_table")
	add(0x7D7D7D, "furnace", "blast_furnace", "smoker", "dispenser", "dropper", "observer")
	add(0x9B732D, "chest", "trapped_chest", "barrel")
	add(0x8B5E3C, "bookshelf", "lectern", "composter")
	add(0xB8362C, "tnt")
	add(0xD8C098, "target")
	add(0xC9A93E, "hay_block")
	add(0x9BB23B, "melon", "melon_stem")
	add(0xD58A2A, "pumpkin", "carved_pumpkin", "pumpkin_stem")
	add(0xD98B2B, "jack_o_lantern")
	add(0x3F7A35, "cactus")
	add(0x7FA83A, "bamboo")
	add(0x7DBB63, "sugar_cane")
	add(0x3C7A2F, "vine")
	add(0x4C823B, "lily_pad")
	add(0x5A7A34, "moss_block")
	add(0x5F8036, "moss_carpet")
	add(0xC9312B, "poppy", "red_tulip", "rose_bush")
	add(0xF2D22E, "dandelion", "sunflower")
	add(0x3AA7D9, "blue_orchid")
	add(0xB46BC4, "allium")
	add(0xC9D8E8, "azure_bluet", "white_tulip", "oxeye_daisy")
	add(0xE08A2E, "orange_tulip")
	add(0xE8A0B4, "pink_tulip", "peony")
	add(0xC98FC4, "lilac")
	add(0x9A7A5A, "brown_mushroom")
	add(0xC2362C, "red_mushroom")
	add(0x7A5A3F, "brown_mushroom_block")
	add(0xB33A2E, "red_mushroom_block")
	add(0xF2C24A, "torch", "wall_torch", "candle", "campfire", "fire")
	add(0x6B4A2F, "farmland", "soul_farmland")
	add(0x4E3624, "wet_farmland")
	add(0x9A8752, "dirt_path", "grass_path")
	add(0x736B70, "mycelium")
	add(0x9A5C43, "terracotta", "hardened_clay")
	add(0x8B8B8B, "rail", "detector_rail", "activator_rail")
	add(0xC28A3A, "powered_rail")
	add(0x9A8A6A, "piston", "sticky_piston", "piston_head", "moving_piston")
	add(0x9A9A98, "repeater", "comparator", "tripwire", "tripwire_hook")
	add(0x8A8A8A, "lever")
	add(0x8B6A43, "dead_bush", "leaf_litter")
	add(0x4A3450, "wither_rose")
	add(0xF2A83A, "fire")
	add(0x4A8AD8, "soul_fire")
	add(0x9A6B48, "cocoa")
	add(0xC2A65A, "scaffolding")
	add(0x5A5A5A, "observer")
	add(0xC49A76, "player_head", "player_wall_head")
	add(0xD8D4C8, "skeleton_skull", "skeleton_wall_skull")
	add(0x3A3A3A, "wither_skeleton_skull", "wither_skeleton_wall_skull")
	add(0x5F8A4E, "zombie_head", "zombie_wall_head")
	add(0x6FAE52, "creeper_head", "creeper_wall_head")
	add(0x2A2630, "dragon_head", "dragon_wall_head")
	add(0xC58A8E, "piglin_head", "piglin_wall_head")
	add(0x6B4A3A, "note_block", "jukebox")
	add(0x2F2F5A, "enchanting_table", "crying_obsidian")
	add(0xA0A0A0, "smooth_stone_slab")
	add(0xDCDCD7, "calcite")
	add(0x6E6E62, "tuff")
	add(0x69695E, "tuff_bricks")
	add(0x727268, "polished_tuff", "chiseled_tuff")
	add(0x8B5A45, "dripstone_block", "pointed_dripstone")
	add(0x0D1F2A, "sculk", "sculk_vein", "sculk_catalyst", "sculk_shrieker")
	add(0xE8E8E8, "white_wool")
	add(0x8B5A2B, "oak_planks")
	add(0x3F3F3F, "hopper", "minecart")
	add(0x5A5A5E, "hopper")
	add(0x5A5A5A, "observer")
	return m
}

// StateColor resolves a block state to a display color. Unknown/modded
// blocks get a deterministic hue from their name so they stay distinguishable.
func StateColor(state model.BlockState) RGBA {
	if state.IsAir() {
		return RGBA{}
	}
	full := state.Name
	if full == "" {
		full = "minecraft:air"
	}
	name := full
	if i := strings.IndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	base := name
	// Strip waterlogging/lit modifiers? Color only depends on block type here.

	col, ok := stateColor(base, full)
	if !ok {
		h := fnv.New32a()
		_, _ = h.Write([]byte(full))
		sum := h.Sum32()
		hue := float64(sum%360) / 360.0
		col = hsvToRGB(hue, 0.48, 0.72)
	}
	out := RGBA{R: col[0], G: col[1], B: col[2], A: 255}
	if alpha, ok := specialAlpha(base); ok {
		out.A = alpha
	}
	if state.Props["lit"] == "true" {
		// Brighten lit variants slightly for readability.
		out.R = uint8(min(255, int(out.R)+18))
		out.G = uint8(min(255, int(out.G)+14))
		out.B = uint8(min(255, int(out.B)+6))
	}
	return out
}

func stateColor(base, full string) ([3]uint8, bool) {
	// Dye families: <color>_<suffix>.
	for _, color := range dyeOrder {
		prefix := color + "_"
		if strings.HasPrefix(base, prefix) {
			rest := strings.TrimPrefix(base, prefix)
			if dyeSuffixes[rest] {
				return dyeColors[color], true
			}
		}
	}
	// Leaves before wood so oak_leaves uses foliage colors.
	for _, wood := range woodOrder {
		if strings.HasPrefix(base, wood+"_leaves") {
			if c, ok := leafColors[wood]; ok {
				return c, true
			}
		}
	}
	if base == "azalea_leaves" || base == "flowering_azalea_leaves" {
		return leafColors["azalea"], true
	}
	// Wood families.
	for _, wood := range woodOrder {
		prefix := wood + "_"
		if strings.HasPrefix(base, prefix) {
			rest := strings.TrimPrefix(base, prefix)
			if rest == "leaves" {
				if c, ok := leafColors[wood]; ok {
					return c, true
				}
			}
			if woodParts[rest] {
				c := woodColors[wood]
				if rest == "log" || rest == "wood" || rest == "stem" || rest == "hyphae" {
					return scaleColor(c, 0.86), true
				}
				return c, true
			}
		}
	}
	if c, ok := exactColors[base]; ok {
		return c, true
	}
	// waxed_copper etc.
	if strings.HasPrefix(base, "waxed_") {
		if c, ok := exactColors[strings.TrimPrefix(base, "waxed_")]; ok {
			return c, true
		}
	}
	if strings.HasPrefix(base, "stripped_") {
		if c, ok := stateColor(strings.TrimPrefix(base, "stripped_"), full); ok {
			return c, true
		}
	}
	// Shape variants inherit their material's color: brick_stairs -> bricks,
	// quartz_slab -> quartz_block, stone_brick_wall -> stone_bricks.
	for _, suffix := range materialSuffixes {
		if !strings.HasSuffix(base, suffix) {
			continue
		}
		stem := strings.TrimSuffix(base, suffix)
		if stem == "" {
			continue
		}
		candidates := []string{stem, stem + "s", stem + "es", stem + "_block", stem + "_bricks", stem + "_planks", stem + "_tiles"}
		for _, cand := range candidates {
			if c, ok := exactColors[cand]; ok {
				return c, true
			}
		}
		for _, cand := range candidates {
			if len(cand) >= len(base) {
				continue
			}
			if c, ok := stateColor(cand, full); ok {
				return c, true
			}
		}
	}
	return [3]uint8{}, false
}

var materialSuffixes = []string{
	"_stairs", "_slab", "_wall", "_fence_gate", "_fence", "_trapdoor", "_door",
	"_pressure_plate", "_button", "_wall_sign", "_sign", "_chest",
}

func specialAlpha(base string) (uint8, bool) {
	switch {
	case strings.Contains(base, "water") || base == "bubble_column":
		return 165, true
	case base == "lava":
		return 255, true
	case base == "ice" || base == "packed_ice" || base == "blue_ice" || base == "frosted_ice":
		return 175, true
	case strings.Contains(base, "glass"):
		return 105, true
	case base == "slime_block":
		return 185, true
	case base == "honey_block":
		return 195, true
	case strings.Contains(base, "portal"):
		return 175, true
	}
	return 0, false
}

func scaleColor(c [3]uint8, k float64) [3]uint8 {
	return [3]uint8{
		uint8(math.Round(float64(c[0]) * k)),
		uint8(math.Round(float64(c[1]) * k)),
		uint8(math.Round(float64(c[2]) * k)),
	}
}

func hsvToRGB(h, s, v float64) [3]uint8 {
	h = math.Mod(h, 1)
	if h < 0 {
		h += 1
	}
	i := int(h * 6)
	f := h*6 - float64(i)
	p := v * (1 - s)
	q := v * (1 - f*s)
	t := v * (1 - (1-f)*s)
	var r, g, b float64
	switch i % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return [3]uint8{uint8(math.Round(r * 255)), uint8(math.Round(g * 255)), uint8(math.Round(b * 255))}
}
