package formats

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"litecat/internal/model"
)

// Legacy MCEdit classic stores numeric block ids plus 4-bit metadata. These
// tables translate between those ids and modern block names for display and
// conversion. Exact legacy ids/metadata are kept on BlockState.Legacy so a
// .schematic export round-trips even when several ids collapse onto one modern
// state (flowing vs stationary water).

type legacyDef struct {
	base     model.BlockState
	variants map[uint8]model.BlockState
}

type legacyKey struct {
	id   uint16
	meta uint8
	add  int16
}

var legacyColors = []string{
	"white", "orange", "magenta", "light_blue",
	"yellow", "lime", "pink", "gray",
	"light_gray", "cyan", "purple", "blue",
	"brown", "green", "red", "black",
}

var legacyWoods = []string{"oak", "spruce", "birch", "jungle", "acacia", "dark_oak"}

var legacyDefs, legacyReverse = buildLegacyTables()

func legacyState(name string, kv ...string) model.BlockState {
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	var props map[string]string
	if len(kv) >= 2 {
		props = make(map[string]string, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			props[kv[i]] = kv[i+1]
		}
	}
	return model.BlockState{Name: name, Props: props}
}

func buildLegacyTables() (map[uint16]legacyDef, map[string]legacyKey) {
	defs := make(map[uint16]legacyDef)

	base := func(id uint16, st model.BlockState) {
		defs[id] = legacyDef{base: st}
	}
	variants := func(id uint16, baseState model.BlockState, vs map[uint8]model.BlockState) {
		if baseState.Name == "" {
			baseState = vs[0]
		}
		defs[id] = legacyDef{base: baseState, variants: vs}
	}
	metaNames := func(id uint16, names map[uint8]string) {
		vs := make(map[uint8]model.BlockState, len(names))
		for meta, name := range names {
			vs[meta] = legacyState(name)
		}
		variants(id, model.BlockState{}, vs)
	}

	// Simple blocks with a single modern name (metadata carries facing/axis,
	// preserved in Legacy for .schematic round-trips).
	simple := map[uint16]string{
		0: "air", 2: "grass_block", 4: "cobblestone", 7: "bedrock",
		8: "water", 9: "water", 10: "lava", 11: "lava", 13: "gravel",
		14: "gold_ore", 15: "iron_ore", 16: "coal_ore", 20: "glass",
		21: "lapis_ore", 22: "lapis_block", 23: "dispenser", 25: "note_block",
		26: "red_bed", 27: "powered_rail", 28: "detector_rail", 29: "sticky_piston",
		30: "cobweb", 32: "dead_bush", 33: "piston", 34: "piston_head",
		36: "moving_piston", 37: "dandelion", 39: "brown_mushroom", 40: "red_mushroom",
		41: "gold_block", 42: "iron_block", 45: "bricks", 46: "tnt", 47: "bookshelf",
		48: "mossy_cobblestone", 49: "obsidian", 50: "torch", 51: "fire", 52: "spawner",
		53: "oak_stairs", 54: "chest", 55: "redstone_wire", 56: "diamond_ore",
		57: "diamond_block", 58: "crafting_table", 59: "wheat", 60: "farmland",
		61: "furnace", 63: "oak_sign", 64: "oak_door", 65: "ladder", 66: "rail",
		67: "stone_stairs", 68: "oak_wall_sign", 69: "lever", 70: "stone_pressure_plate",
		71: "iron_door", 72: "oak_pressure_plate", 73: "redstone_ore", 74: "redstone_ore",
		75: "redstone_wall_torch", 76: "redstone_torch", 77: "stone_button", 78: "snow",
		79: "ice", 80: "snow_block", 81: "cactus", 82: "clay", 83: "sugar_cane",
		84: "jukebox", 85: "oak_fence", 86: "pumpkin", 87: "netherrack", 88: "soul_sand",
		89: "glowstone", 90: "nether_portal", 91: "jack_o_lantern", 92: "cake",
		93: "repeater", 94: "repeater", 96: "oak_trapdoor", 99: "brown_mushroom_block",
		100: "red_mushroom_block", 101: "iron_bars", 102: "glass_pane", 103: "melon",
		104: "pumpkin_stem", 105: "melon_stem", 106: "vine", 107: "oak_fence_gate",
		108: "brick_stairs", 109: "stone_brick_stairs", 110: "mycelium", 111: "lily_pad",
		112: "nether_bricks", 113: "nether_brick_fence", 114: "nether_brick_stairs",
		115: "nether_wart", 116: "enchanting_table", 117: "brewing_stand", 118: "cauldron",
		119: "end_portal", 120: "end_portal_frame", 121: "end_stone", 122: "dragon_egg",
		123: "redstone_lamp", 124: "redstone_lamp", 127: "cocoa", 128: "sandstone_stairs",
		129: "emerald_ore", 130: "ender_chest", 131: "tripwire_hook", 132: "tripwire",
		133: "emerald_block", 134: "spruce_stairs", 135: "birch_stairs", 136: "jungle_stairs",
		137: "command_block", 138: "beacon", 140: "flower_pot", 141: "carrots",
		142: "potatoes", 143: "oak_button", 144: "skeleton_skull", 146: "trapped_chest",
		147: "light_weighted_pressure_plate", 148: "heavy_weighted_pressure_plate",
		149: "comparator", 150: "comparator", 151: "daylight_detector", 152: "redstone_block",
		153: "nether_quartz_ore", 156: "activator_rail", 157: "dropper", 158: "dropper",
		163: "acacia_stairs", 164: "dark_oak_stairs", 165: "slime_block", 166: "barrier",
		167: "iron_trapdoor", 169: "sea_lantern", 170: "hay_block", 172: "terracotta",
		173: "coal_block", 174: "packed_ice", 178: "daylight_detector",
		180: "red_sandstone_stairs", 183: "spruce_fence_gate", 184: "birch_fence_gate",
		185: "jungle_fence_gate", 186: "dark_oak_fence_gate", 187: "acacia_fence_gate",
		188: "spruce_fence", 189: "birch_fence", 190: "jungle_fence", 191: "dark_oak_fence",
		192: "acacia_fence", 193: "spruce_door", 194: "birch_door", 195: "jungle_door",
		196: "acacia_door", 197: "dark_oak_door", 198: "end_rod", 199: "chorus_plant",
		200: "chorus_flower", 201: "purpur_block", 202: "purpur_pillar", 203: "purpur_stairs",
		204: "purpur_block", 205: "purpur_slab", 206: "end_stone_bricks", 207: "beetroots",
		208: "grass_path", 209: "end_gateway", 210: "repeating_command_block",
		211: "chain_command_block", 212: "frosted_ice", 213: "magma",
		214: "nether_wart_block", 215: "red_nether_brick", 216: "bone_block",
		217: "structure_void", 218: "observer", 255: "structure_block",
	}
	for id, name := range simple {
		base(id, legacyState(name))
	}

	// Colored families.
	colorSuffix := map[uint16]string{
		35:  "wool",
		95:  "stained_glass",
		159: "terracotta",
		160: "stained_glass_pane",
		171: "carpet",
		251: "concrete",
		252: "concrete_powder",
	}
	for id, suffix := range colorSuffix {
		vs := make(map[uint8]model.BlockState, 16)
		for meta, color := range legacyColors {
			vs[uint8(meta)] = legacyState(color + "_" + suffix)
		}
		variants(id, model.BlockState{}, vs)
	}
	// 172 is plain terracotta.
	base(172, legacyState("terracotta"))

	// Shulker boxes 219..234 and glazed terracotta 235..250 follow dye order.
	for i, color := range legacyColors {
		base(uint16(219+i), legacyState(color+"_shulker_box"))
		base(uint16(235+i), legacyState(color+"_glazed_terracotta"))
	}

	// Banners: meta is the dye color.
	for _, id := range []uint16{176, 177} {
		vs := make(map[uint8]model.BlockState, 16)
		for meta, color := range legacyColors {
			if id == 176 {
				vs[uint8(meta)] = legacyState(color + "_banner")
			} else {
				vs[uint8(meta)] = legacyState(color + "_wall_banner")
			}
		}
		variants(id, model.BlockState{}, vs)
	}

	// Stone family.
	metaNames(1, map[uint8]string{
		0: "stone", 1: "granite", 2: "polished_granite", 3: "diorite",
		4: "polished_diorite", 5: "andesite", 6: "polished_andesite",
	})
	metaNames(3, map[uint8]string{0: "dirt", 1: "coarse_dirt", 2: "podzol"})
	metaNames(12, map[uint8]string{0: "sand", 1: "red_sand"})
	metaNames(19, map[uint8]string{0: "sponge", 1: "wet_sponge"})
	metaNames(24, map[uint8]string{0: "sandstone", 1: "chiseled_sandstone", 2: "cut_sandstone"})
	metaNames(98, map[uint8]string{
		0: "stone_bricks", 1: "mossy_stone_bricks", 2: "cracked_stone_bricks", 3: "chiseled_stone_bricks",
	})
	metaNames(97, map[uint8]string{
		0: "infested_stone", 1: "infested_cobblestone", 2: "infested_stone_bricks",
		3: "infested_mossy_stone_bricks", 4: "infested_cracked_stone_bricks",
		5: "infested_chiseled_stone_bricks",
	})
	metaNames(31, map[uint8]string{0: "dead_bush", 1: "grass", 2: "fern"})
	metaNames(38, map[uint8]string{
		0: "poppy", 1: "blue_orchid", 2: "allium", 3: "azure_bluet",
		4: "red_tulip", 5: "orange_tulip", 6: "white_tulip", 7: "pink_tulip",
		8: "oxeye_daisy",
	})
	metaNames(139, map[uint8]string{
		0: "cobblestone_wall", 1: "mossy_cobblestone_wall", 2: "granite_wall",
		3: "diorite_wall", 4: "andesite_wall", 5: "sandstone_wall",
		6: "stone_brick_wall", 7: "brick_wall", 8: "nether_brick_wall",
		9: "red_sandstone_wall",
	})
	quartz := map[uint8]model.BlockState{
		0: legacyState("quartz_block"),
		1: legacyState("chiseled_quartz_block"),
		2: legacyState("quartz_pillar", "axis", "y"),
		3: legacyState("quartz_pillar", "axis", "x"),
		4: legacyState("quartz_pillar", "axis", "z"),
	}
	variants(155, legacyState("quartz_block"), quartz)
	metaNames(168, map[uint8]string{0: "prismarine", 1: "prismarine_bricks", 2: "dark_prismarine"})
	metaNames(179, map[uint8]string{0: "red_sandstone", 1: "chiseled_red_sandstone", 2: "cut_red_sandstone"})

	// Anvil damage variants (orientation bits ignored).
	anvil := map[uint8]model.BlockState{}
	for _, meta := range []uint8{0, 4, 8, 12} {
		anvil[meta] = legacyState("anvil")
		anvil[meta+1] = legacyState("chipped_anvil")
		anvil[meta+2] = legacyState("damaged_anvil")
	}
	variants(145, legacyState("anvil"), anvil)

	// Planks, saplings, leaves and logs.
	metaNames(5, map[uint8]string{
		0: "oak_planks", 1: "spruce_planks", 2: "birch_planks",
		3: "jungle_planks", 4: "acacia_planks", 5: "dark_oak_planks",
	})
	sapling := map[uint8]model.BlockState{}
	leaves := map[uint8]model.BlockState{}
	for i, wood := range legacyWoods {
		sapling[uint8(i)] = legacyState(wood + "_sapling")
	}
	for i, wood := range legacyWoods[:4] {
		leaves[uint8(i)] = legacyState(wood + "_leaves")
	}
	variants(6, legacyState("oak_sapling"), sapling)
	variants(18, legacyState("oak_leaves"), leaves)
	// Leaves2 meta bit 0 selects acacia/dark_oak; bits 2-3 are decay flags.
	leaves2 := map[uint8]model.BlockState{}
	for meta := range uint8(16) {
		wood := "acacia"
		if meta&1 == 1 {
			wood = "dark_oak"
		}
		leaves2[meta] = legacyState(wood + "_leaves")
	}
	variants(161, legacyState("acacia_leaves"), leaves2)

	buildLog := func(id uint16, woods []string) {
		vs := map[uint8]model.BlockState{}
		for meta := range uint8(16) {
			wood := woods[int(meta&3)%len(woods)]
			axis := meta >> 2
			var st model.BlockState
			switch axis {
			case 0:
				st = legacyState(wood+"_log", "axis", "y")
			case 1:
				st = legacyState(wood+"_log", "axis", "x")
			case 2:
				st = legacyState(wood+"_log", "axis", "z")
			default:
				st = legacyState(wood + "_wood")
			}
			vs[meta] = st
		}
		variants(id, legacyState(woods[0]+"_log", "axis", "y"), vs)
	}
	buildLog(17, legacyWoods[:4])
	buildLog(162, legacyWoods[4:6])

	// Slabs.
	slabNames := []string{
		"stone_slab", "sandstone_slab", "petrified_oak_slab", "cobblestone_slab",
		"brick_slab", "stone_brick_slab", "nether_brick_slab", "quartz_slab",
	}
	slabVariants := func(names []string) map[uint8]model.BlockState {
		vs := map[uint8]model.BlockState{}
		for meta := range uint8(16) {
			half := "bottom"
			if meta&8 != 0 {
				half = "top"
			}
			name := names[int(meta&7)%len(names)]
			vs[meta] = legacyState(name, "type", half)
		}
		return vs
	}
	variants(44, model.BlockState{}, slabVariants(slabNames))
	metaNames(43, map[uint8]string{
		0: "smooth_stone", 1: "sandstone", 2: "petrified_oak_slab", 3: "cobblestone",
		4: "bricks", 5: "stone_bricks", 6: "nether_bricks", 7: "quartz_block",
	})
	slab2Names := []string{
		"red_sandstone_slab", "purpur_slab", "prismarine_slab", "dark_prismarine_slab",
		"prismarine_brick_slab", "mossy_cobblestone_slab", "smooth_sandstone_slab",
		"red_nether_brick_slab",
	}
	variants(182, model.BlockState{}, slabVariants(slab2Names))
	metaNames(181, map[uint8]string{
		0: "red_sandstone", 1: "purpur_block", 2: "prismarine", 3: "dark_prismarine",
		4: "prismarine_bricks", 5: "mossy_cobblestone", 6: "smooth_sandstone",
		7: "red_nether_brick",
	})
	woodSlab := map[uint8]model.BlockState{}
	for meta := range uint8(16) {
		wood := legacyWoods[int(meta&7)%len(legacyWoods)]
		half := "bottom"
		if meta&8 != 0 {
			half = "top"
		}
		woodSlab[meta] = legacyState(wood+"_slab", "type", half)
	}
	variants(126, model.BlockState{}, woodSlab)
	doubleWood := map[uint8]model.BlockState{}
	for meta := range uint8(16) {
		wood := legacyWoods[int(meta&7)%len(legacyWoods)]
		doubleWood[meta] = legacyState(wood + "_planks")
	}
	variants(125, model.BlockState{}, doubleWood)

	// Double plants.
	doublePlantNames := []string{"sunflower", "lilac", "tall_grass", "large_fern", "rose_bush", "peony"}
	doublePlant := map[uint8]model.BlockState{}
	for meta := range uint8(16) {
		name := doublePlantNames[int(meta&7)%len(doublePlantNames)]
		half := "lower"
		if meta&8 != 0 {
			half = "upper"
		}
		doublePlant[meta] = legacyState(name, "half", half)
	}
	variants(175, model.BlockState{}, doublePlant)

	// Redstone lamp lit state.
	defs[124] = legacyDef{base: legacyState("redstone_lamp", "lit", "true")}

	// Reverse lookup: modern canonical state -> best legacy id/meta. Keys are
	// registered in ascending id order, so base ids win over lit duplicates,
	// then overridden for water/lava to prefer stationary ids.
	ids := make([]int, 0, len(defs))
	for id := range defs {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	rev := make(map[string]legacyKey, len(defs)*2)
	register := func(st model.BlockState, key legacyKey) {
		full := st.String()
		if _, exists := rev[full]; !exists {
			rev[full] = key
		}
		bare := legacyState(st.Name).String()
		if _, exists := rev[bare]; !exists {
			rev[bare] = key
		}
	}
	for _, id := range ids {
		def := defs[uint16(id)]
		register(def.base, legacyKey{id: uint16(id), meta: 0})
		metas := make([]int, 0, len(def.variants))
		for meta := range def.variants {
			metas = append(metas, int(meta))
		}
		sort.Ints(metas)
		for _, meta := range metas {
			register(def.variants[uint8(meta)], legacyKey{id: uint16(id), meta: uint8(meta)})
		}
	}
	// Prefer stationary fluids over flowing ids.
	rev[legacyState("water").String()] = legacyKey{id: 9}
	rev[legacyState("lava").String()] = legacyKey{id: 11}
	return defs, rev
}

// legacyToState converts an MCEdit numeric block into a modern state tagged
// with the original id/meta.
func legacyToState(id uint16, meta uint8) model.BlockState {
	def, ok := legacyDefs[id]
	var st model.BlockState
	if !ok {
		name := fmt.Sprintf("legacy:%d", id)
		var props map[string]string
		if meta != 0 {
			props = map[string]string{"meta": strconv.Itoa(int(meta))}
		}
		st = model.BlockState{Name: name, Props: props}
	} else if v, ok := def.variants[meta]; ok {
		st = v.Clone()
	} else {
		st = def.base.Clone()
	}
	st.Legacy = &model.Legacy{ID: id, Meta: meta}
	return st
}

// stateToLegacy maps a modern state back to an MCEdit numeric id. It prefers
// an explicit Legacy tag, then the reverse table, then a bare-name match.
func stateToLegacy(st model.BlockState) (legacyKey, bool) {
	if st.Legacy != nil {
		return legacyKey{id: st.Legacy.ID, meta: st.Legacy.Meta, add: st.Legacy.Add}, true
	}
	if strings.HasPrefix(st.Name, "legacy:") {
		idNum, err := strconv.Atoi(strings.TrimPrefix(st.Name, "legacy:"))
		if err == nil && idNum >= 0 && idNum <= 0xffff {
			meta := uint8(0)
			if m := st.Props["meta"]; m != "" {
				if n, err := strconv.Atoi(m); err == nil && n >= 0 && n <= 15 {
					meta = uint8(n)
				}
			}
			return legacyKey{id: uint16(idNum), meta: meta}, true
		}
	}
	if key, ok := legacyReverse[st.String()]; ok {
		return key, true
	}
	if key, ok := legacyReverse[legacyState(st.Name).String()]; ok {
		return key, true
	}
	return legacyKey{}, false
}
