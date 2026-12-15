package render

import (
	"strconv"
	"strings"

	"litecat/internal/model"
)

// Box is a sub-block cuboid in block-local coordinates [0,1].
type Box struct {
	X0, Y0, Z0 float64
	X1, Y1, Z1 float64
}

// ModelQuad is a block-local textured quad used for flat sprites (rails,
// redstone dust, tripwire). Pts follow the cubeFaces corner order: texture
// bottom-left, bottom-right, top-right, top-left. Tex indexes the block's
// Extra texture list.
type ModelQuad struct {
	Pts      [4][3]float64
	Tex      uint8
	Shade    float64
	TwoSided bool
}

// Shape is an interned shape instance: boxes plus per-box exposed face masks
// (bits match facePosX … faceNegZ). BoxParts optionally selects a per-box
// texture part (0 = default six-face set). Quads are additional textured
// planes. Cross shapes draw two diagonal planes textured with the block's +Z
// texture instead of boxes.
type Shape struct {
	Key      string
	Boxes    []Box
	Masks    []uint8
	BoxParts []uint8
	Quads    []ModelQuad
	Cross    bool
}

// fullBoxes is the unit cube used by ordinary blocks.
var fullBoxes = []Box{{0, 0, 0, 1, 1, 1}}

func isFullShape(boxes []Box) bool {
	return len(boxes) == 1 && boxes[0] == (Box{0, 0, 0, 1, 1, 1})
}

func propFloat(st model.BlockState, key string, fallback float64) float64 {
	if v := st.Props[key]; v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func hasDirProps(props map[string]string) bool {
	_, n := props["north"]
	_, e := props["east"]
	_, s := props["south"]
	_, w := props["west"]
	return n || e || s || w
}

func propOn(props map[string]string, key string) bool {
	v, ok := props[key]
	if !ok || v == "" {
		return false
	}
	switch v {
	case "false", "none", "0":
		return false
	}
	return true
}

// isCrossState reports whether a block is rendered as a diagonal cross sprite
// (flowers, grass, saplings, fire, crops, …).
func isCrossState(st model.BlockState) bool {
	name := st.Name
	if i := strings.IndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	if name == "" || strings.HasPrefix(name, "potted_") {
		return false
	}
	if crossBlocks[name] {
		return true
	}
	if strings.HasSuffix(name, "_coral_fan") || strings.HasSuffix(name, "_coral") {
		return true
	}
	return strings.HasSuffix(name, "_sapling") || strings.HasSuffix(name, "_tulip") ||
		strings.HasSuffix(name, "_bush") || strings.HasSuffix(name, "_crop") ||
		strings.HasSuffix(name, "_stem") || strings.HasSuffix(name, "_fungus") ||
		strings.HasSuffix(name, "_roots") || strings.HasSuffix(name, "_sprouts") ||
		strings.HasSuffix(name, "_flower") || strings.HasSuffix(name, "_vines")
}

var crossBlocks = map[string]bool{
	"dead_bush": true, "short_grass": true, "grass": true, "tall_grass": true,
	"fern": true, "large_fern": true, "seagrass": true, "tall_seagrass": true,
	"sugar_cane": true, "wither_rose": true, "dandelion": true, "poppy": true,
	"blue_orchid": true, "allium": true, "azure_bluet": true, "oxeye_daisy": true,
	"cornflower": true, "lily_of_the_valley": true, "sunflower": true, "lilac": true,
	"rose_bush": true, "peony": true, "brown_mushroom": true, "red_mushroom": true,
	"crimson_fungus": true, "warped_fungus": true, "crimson_roots": true,
	"warped_roots": true, "nether_sprouts": true, "fire": true, "soul_fire": true,
	"wheat": true, "carrots": true, "potatoes": true, "beetroots": true,
	"nether_wart": true, "sweet_berry_bush": true, "cave_vines": true,
	"cave_vines_plant": true, "weeping_vines": true, "weeping_vines_plant": true,
	"twisting_vines": true, "twisting_vines_plant": true, "vine": true,
	"glow_lichen": true, "hanging_roots": true,
	"pitcher_plant": true, "torchflower": true,
	"torchflower_crop": true, "pitcher_crop": true, "leaf_litter": false,
	"kelp": true, "kelp_plant": true, "sculk_vein": true,
}

// shapeForState returns the visual geometry for a block state. Most blocks
// are a full cube; slabs, stairs, carpets, snow layers, rails, doors, buttons,
// fences, walls, panes, torches and other fixtures get detailed sub-block
// boxes. Cross sprites are handled separately by isCrossState.
func shapeForState(st model.BlockState) ([]Box, string) {
	name := st.Name
	if i := strings.IndexByte(name, ':'); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return fullBoxes, "full"
	}
	props := st.Props

	switch {
	case strings.HasSuffix(name, "_slab"):
		typ := props["type"]
		switch typ {
		case "double":
			return fullBoxes, "full"
		case "top":
			return []Box{{0, 0.5, 0, 1, 1, 1}}, "slab_top:" + name
		default:
			return []Box{{0, 0, 0, 1, 0.5, 1}}, "slab_bottom:" + name
		}
	case strings.HasSuffix(name, "_stairs"):
		facing := props["facing"]
		if facing == "" {
			facing = "north"
		}
		top := props["half"] == "top"
		baseY0, baseY1 := 0.0, 0.5
		stepY0, stepY1 := 0.5, 1.0
		if top {
			baseY0, baseY1 = 0.5, 1.0
			stepY0, stepY1 = 0.0, 0.5
		}
		base := Box{0, baseY0, 0, 1, baseY1, 1}
		step := Box{0, stepY0, 0, 1, stepY1, 1}
		switch facing {
		case "north":
			step.Z0, step.Z1 = 0, 0.5
		case "south":
			step.Z0, step.Z1 = 0.5, 1
		case "west":
			step.X0, step.X1 = 0, 0.5
		case "east":
			step.X0, step.X1 = 0.5, 1
		default:
			step.Z0, step.Z1 = 0, 0.5
		}
		key := "stairs:" + name + ":" + facing + ":" + props["half"]
		return []Box{base, step}, key
	case strings.HasSuffix(name, "_carpet") || name == "moss_carpet":
		return []Box{{0, 0, 0, 1, 1.0 / 16.0, 1}}, "carpet:" + name
	case name == "snow":
		layers := int(propFloat(st, "layers", 1))
		if layers < 1 {
			layers = 1
		}
		if layers > 8 {
			layers = 8
		}
		h := float64(layers) / 8.0
		return []Box{{0, 0, 0, 1, h, 1}}, "snow:" + strconv.Itoa(layers)
	case name == "rail" || name == "powered_rail" || name == "detector_rail" || name == "activator_rail":
		return []Box{{0, 0, 0, 1, 1.0 / 16.0, 1}}, "rail:" + name
	case name == "redstone_wire" || name == "tripwire":
		return []Box{{0, 0, 0, 1, 1.0 / 16.0, 1}}, "wire:" + name
	case name == "repeater" || name == "comparator":
		return []Box{{0, 0, 0, 1, 2.0 / 16.0, 1}}, "flat2:" + name
	case strings.HasSuffix(name, "_pressure_plate"):
		return []Box{{0, 0, 0, 1, 1.0 / 16.0, 1}}, "plate:" + name
	case strings.HasSuffix(name, "_button"):
		face := props["face"]
		if face == "" {
			face = "floor"
		}
		box := Box{5.0 / 16.0, 0, 5.0 / 16.0, 11.0 / 16.0, 2.0 / 16.0, 11.0 / 16.0}
		switch face {
		case "ceiling":
			box.Y0, box.Y1 = 14.0/16.0, 1
		case "wall":
			switch props["facing"] {
			case "west":
				box.X0, box.X1 = 14.0/16.0, 1
			case "east":
				box.X0, box.X1 = 0, 2.0/16.0
			case "south":
				box.Z0, box.Z1 = 0, 2.0/16.0
			default:
				box.Z0, box.Z1 = 14.0/16.0, 1
			}
		}
		return []Box{box}, "button:" + name + ":" + face + ":" + props["facing"]
	case strings.HasSuffix(name, "_trapdoor"):
		top := props["half"] == "top"
		if props["open"] == "true" {
			facing := props["facing"]
			box := Box{0, 0, 0, 1, 1, 1}
			switch facing {
			case "north":
				box.Z1 = 3.0 / 16.0
			case "south":
				box.Z0 = 13.0 / 16.0
			case "west":
				box.X1 = 3.0 / 16.0
			case "east":
				box.X0 = 13.0 / 16.0
			default:
				box.Z1 = 3.0 / 16.0
			}
			return []Box{box}, "trapdoor_open:" + name + ":" + facing + ":" + props["half"]
		}
		if top {
			return []Box{{0, 13.0 / 16.0, 0, 1, 1, 1}}, "trapdoor_top:" + name
		}
		return []Box{{0, 0, 0, 1, 3.0 / 16.0, 1}}, "trapdoor_bottom:" + name
	case strings.HasSuffix(name, "_door"):
		facing := props["facing"]
		box := Box{0, 0, 0, 1, 1, 1}
		if props["open"] == "true" {
			// Open doors swing a quarter turn: hinge side is fixed while the
			// door plane now runs along the facing axis.
			switch facing {
			case "north":
				box.X1 = 3.0 / 16.0
			case "south":
				box.X0 = 13.0 / 16.0
			case "west":
				box.Z0 = 13.0 / 16.0
			default:
				box.Z1 = 3.0 / 16.0
			}
		} else {
			switch facing {
			case "south":
				box.Z0 = 13.0 / 16.0
			case "west":
				box.X1 = 3.0 / 16.0
			case "east":
				box.X0 = 13.0 / 16.0
			default: // north
				box.Z1 = 3.0 / 16.0
			}
		}
		return []Box{box}, "door:" + name + ":" + facing + ":" + props["open"]
	case strings.HasSuffix(name, "_fence_gate"):
		facing := props["facing"]
		alongX := facing != "east" && facing != "west"
		postA := Box{0, 0, 6.0 / 16.0, 3.0 / 16.0, 1, 10.0 / 16.0}
		postB := Box{13.0 / 16.0, 0, 6.0 / 16.0, 1, 1, 10.0 / 16.0}
		if !alongX {
			postA = Box{6.0 / 16.0, 0, 0, 10.0 / 16.0, 1, 3.0 / 16.0}
			postB = Box{6.0 / 16.0, 0, 13.0 / 16.0, 10.0 / 16.0, 1, 1}
		}
		boxes := []Box{postA, postB}
		if props["open"] != "true" {
			if alongX {
				boxes = append(boxes,
					Box{3.0 / 16.0, 6.0 / 16.0, 7.0 / 16.0, 13.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0},
					Box{3.0 / 16.0, 12.0 / 16.0, 7.0 / 16.0, 13.0 / 16.0, 15.0 / 16.0, 9.0 / 16.0},
				)
			} else {
				boxes = append(boxes,
					Box{7.0 / 16.0, 6.0 / 16.0, 3.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0, 13.0 / 16.0},
					Box{7.0 / 16.0, 12.0 / 16.0, 3.0 / 16.0, 9.0 / 16.0, 15.0 / 16.0, 13.0 / 16.0},
				)
			}
		}
		return boxes, "fence_gate:" + name + ":" + facing + ":" + props["open"]
	case strings.HasSuffix(name, "_fence"):
		post := Box{6.0 / 16.0, 0, 6.0 / 16.0, 10.0 / 16.0, 1, 10.0 / 16.0}
		boxes := []Box{post}
		conn := func(dir string) bool { return !hasDirProps(props) || propOn(props, dir) }
		if conn("north") {
			boxes = append(boxes, Box{7.0 / 16.0, 6.0 / 16.0, 0, 9.0 / 16.0, 9.0 / 16.0, 6.0 / 16.0}, Box{7.0 / 16.0, 12.0 / 16.0, 0, 9.0 / 16.0, 15.0 / 16.0, 6.0 / 16.0})
		}
		if conn("south") {
			boxes = append(boxes, Box{7.0 / 16.0, 6.0 / 16.0, 10.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0, 1}, Box{7.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0, 9.0 / 16.0, 15.0 / 16.0, 1})
		}
		if conn("west") {
			boxes = append(boxes, Box{0, 6.0 / 16.0, 7.0 / 16.0, 6.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0}, Box{0, 12.0 / 16.0, 7.0 / 16.0, 6.0 / 16.0, 15.0 / 16.0, 9.0 / 16.0})
		}
		if conn("east") {
			boxes = append(boxes, Box{10.0 / 16.0, 6.0 / 16.0, 7.0 / 16.0, 1, 9.0 / 16.0, 9.0 / 16.0}, Box{10.0 / 16.0, 12.0 / 16.0, 7.0 / 16.0, 1, 15.0 / 16.0, 9.0 / 16.0})
		}
		key := "fence:" + name + ":" + strconv.FormatBool(conn("north")) + strconv.FormatBool(conn("south")) + strconv.FormatBool(conn("west")) + strconv.FormatBool(conn("east"))
		return boxes, key
	case strings.HasSuffix(name, "_wall"):
		post := Box{4.0 / 16.0, 0, 4.0 / 16.0, 12.0 / 16.0, 1, 12.0 / 16.0}
		boxes := []Box{post}
		arm := func(dir string) {
			h := 1.0
			switch props[dir] {
			case "low":
				h = 14.0 / 16.0
			case "tall", "true":
				h = 1.0
			case "", "none", "false":
				return
			}
			switch dir {
			case "north":
				boxes = append(boxes, Box{5.0 / 16.0, 0, 0, 11.0 / 16.0, h, 4.0 / 16.0})
			case "south":
				boxes = append(boxes, Box{5.0 / 16.0, 0, 12.0 / 16.0, 11.0 / 16.0, h, 1})
			case "west":
				boxes = append(boxes, Box{0, 0, 5.0 / 16.0, 4.0 / 16.0, h, 11.0 / 16.0})
			case "east":
				boxes = append(boxes, Box{12.0 / 16.0, 0, 5.0 / 16.0, 1, h, 11.0 / 16.0})
			}
		}
		arm("north")
		arm("south")
		arm("west")
		arm("east")
		key := "wall:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
		return boxes, key
	case strings.HasSuffix(name, "_pane") || name == "iron_bars":
		boxes := []Box{{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0}}
		conn := func(dir string) bool { return !hasDirProps(props) || propOn(props, dir) }
		if conn("north") {
			boxes = append(boxes, Box{7.0 / 16.0, 0, 0, 9.0 / 16.0, 1, 7.0 / 16.0})
		}
		if conn("south") {
			boxes = append(boxes, Box{7.0 / 16.0, 0, 9.0 / 16.0, 9.0 / 16.0, 1, 1})
		}
		if conn("west") {
			boxes = append(boxes, Box{0, 0, 7.0 / 16.0, 7.0 / 16.0, 1, 9.0 / 16.0})
		}
		if conn("east") {
			boxes = append(boxes, Box{9.0 / 16.0, 0, 7.0 / 16.0, 1, 1, 9.0 / 16.0})
		}
		key := "pane:" + name + ":" + strconv.FormatBool(conn("north")) + strconv.FormatBool(conn("east")) + ":" + strconv.FormatBool(conn("south")) + ":" + strconv.FormatBool(conn("west"))
		return boxes, key
	case name == "torch" || name == "redstone_torch" || name == "soul_torch" || name == "copper_torch":
		return []Box{{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 10.0 / 16.0, 9.0 / 16.0}}, "torch:" + name
	case name == "wall_torch" || name == "redstone_wall_torch" || name == "soul_wall_torch" || name == "copper_wall_torch":
		box := Box{7.0 / 16.0, 3.0 / 16.0, 14.0 / 16.0, 9.0 / 16.0, 13.0 / 16.0, 1}
		switch props["facing"] {
		case "south":
			box.Z0, box.Z1 = 0, 2.0/16.0
		case "west":
			box.X0, box.X1, box.Z0, box.Z1 = 14.0/16.0, 1, 7.0/16.0, 9.0/16.0
		case "east":
			box.X0, box.X1, box.Z0, box.Z1 = 0, 2.0/16.0, 7.0/16.0, 9.0/16.0
		}
		return []Box{box}, "wall_torch:" + name + ":" + props["facing"]
	case name == "lantern" || name == "soul_lantern":
		if props["hanging"] == "true" {
			return []Box{{5.0 / 16.0, 3.0 / 16.0, 5.0 / 16.0, 11.0 / 16.0, 10.0 / 16.0, 11.0 / 16.0}}, "lantern_hang:" + name
		}
		return []Box{{5.0 / 16.0, 0, 5.0 / 16.0, 11.0 / 16.0, 7.0 / 16.0, 11.0 / 16.0}}, "lantern:" + name
	case name == "chain":
		box := Box{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 1, 9.0 / 16.0}
		switch props["axis"] {
		case "x":
			box = Box{0, 7.0 / 16.0, 7.0 / 16.0, 1, 9.0 / 16.0, 9.0 / 16.0}
		case "z":
			box = Box{7.0 / 16.0, 7.0 / 16.0, 0, 9.0 / 16.0, 9.0 / 16.0, 1}
		}
		return []Box{box}, "chain:" + name + ":" + props["axis"]
	case name == "lever":
		face := props["face"]
		if face == "" {
			face = "floor"
		}
		base := Box{5.0 / 16.0, 0, 5.0 / 16.0, 11.0 / 16.0, 3.0 / 16.0, 11.0 / 16.0}
		handle := Box{7.0 / 16.0, 3.0 / 16.0, 7.0 / 16.0, 9.0 / 16.0, 10.0 / 16.0, 9.0 / 16.0}
		if face == "ceiling" {
			base.Y0, base.Y1 = 13.0/16.0, 1
			handle.Y0, handle.Y1 = 6.0/16.0, 13.0/16.0
		} else if face == "wall" {
			switch props["facing"] {
			case "west":
				base = Box{13.0 / 16.0, 5.0 / 16.0, 5.0 / 16.0, 1, 11.0 / 16.0, 11.0 / 16.0}
				handle = Box{6.0 / 16.0, 7.0 / 16.0, 7.0 / 16.0, 13.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0}
			case "east":
				base = Box{0, 5.0 / 16.0, 5.0 / 16.0, 3.0 / 16.0, 11.0 / 16.0, 11.0 / 16.0}
				handle = Box{3.0 / 16.0, 7.0 / 16.0, 7.0 / 16.0, 10.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0}
			case "south":
				base = Box{5.0 / 16.0, 5.0 / 16.0, 0, 11.0 / 16.0, 11.0 / 16.0, 3.0 / 16.0}
				handle = Box{7.0 / 16.0, 7.0 / 16.0, 3.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0, 10.0 / 16.0}
			default:
				base = Box{5.0 / 16.0, 5.0 / 16.0, 13.0 / 16.0, 11.0 / 16.0, 11.0 / 16.0, 1}
				handle = Box{7.0 / 16.0, 7.0 / 16.0, 6.0 / 16.0, 9.0 / 16.0, 9.0 / 16.0, 13.0 / 16.0}
			}
		}
		return []Box{base, handle}, "lever:" + name + ":" + face + ":" + props["facing"]
	case name == "ladder":
		// facing points away from the supporting wall, so the thin plate sits
		// against the opposite block edge.
		box := Box{0, 0, 14.0 / 16.0, 1, 1, 1}
		switch props["facing"] {
		case "south":
			box = Box{0, 0, 0, 1, 1, 2.0 / 16.0}
		case "east":
			box = Box{0, 0, 0, 2.0 / 16.0, 1, 1}
		case "west":
			box = Box{14.0 / 16.0, 0, 0, 1, 1, 1}
		}
		return []Box{box}, "ladder:" + name + ":" + props["facing"]
	case strings.HasSuffix(name, "_sign"):
		if strings.HasSuffix(name, "_wall_sign") || strings.HasSuffix(name, "_wall_hanging_sign") {
			box := Box{1.0 / 16.0, 4.0 / 16.0, 14.0 / 16.0, 15.0 / 16.0, 12.0 / 16.0, 1}
			switch props["facing"] {
			case "south":
				box.Z0, box.Z1 = 0, 2.0/16.0
			case "west":
				box.X0, box.X1, box.Z0, box.Z1 = 14.0/16.0, 1, 4.0/16.0, 12.0/16.0
			case "east":
				box.X0, box.X1, box.Z0, box.Z1 = 0, 2.0/16.0, 4.0/16.0, 12.0/16.0
			}
			return []Box{box}, "wall_sign:" + name + ":" + props["facing"]
		}
		return []Box{
			{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, 6.0 / 16.0, 9.0 / 16.0},
			{1.0 / 16.0, 6.0 / 16.0, 7.0 / 16.0, 15.0 / 16.0, 14.0 / 16.0, 9.0 / 16.0},
		}, "sign:" + name
	case name == "chest" || name == "trapped_chest" || name == "ender_chest":
		return []Box{{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 14.0 / 16.0, 15.0 / 16.0}}, "chest:" + name
	case name == "cactus":
		return []Box{{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 1, 15.0 / 16.0}}, "cactus"
	case name == "cake":
		return []Box{{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 8.0 / 16.0, 15.0 / 16.0}}, "cake"
	case name == "cauldron" || name == "water_cauldron" || name == "lava_cauldron" || name == "powder_snow_cauldron":
		return []Box{
			{0, 0, 0, 1, 2.0 / 16.0, 1},
			{0, 2.0 / 16.0, 0, 2.0 / 16.0, 1, 1},
			{14.0 / 16.0, 2.0 / 16.0, 0, 1, 1, 1},
			{2.0 / 16.0, 2.0 / 16.0, 0, 14.0 / 16.0, 1, 2.0 / 16.0},
			{2.0 / 16.0, 2.0 / 16.0, 14.0 / 16.0, 14.0 / 16.0, 1, 1},
		}, "cauldron:" + name
	case name == "hopper":
		return []Box{
			{0, 10.0 / 16.0, 0, 1, 1, 1},
			{4.0 / 16.0, 4.0 / 16.0, 4.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0, 12.0 / 16.0},
			{6.0 / 16.0, 0, 6.0 / 16.0, 10.0 / 16.0, 4.0 / 16.0, 10.0 / 16.0},
		}, "hopper"
	case name == "anvil" || name == "chipped_anvil" || name == "damaged_anvil":
		return []Box{
			{2.0 / 16.0, 0, 2.0 / 16.0, 14.0 / 16.0, 4.0 / 16.0, 14.0 / 16.0},
			{4.0 / 16.0, 4.0 / 16.0, 5.0 / 16.0, 12.0 / 16.0, 10.0 / 16.0, 11.0 / 16.0},
			{0, 10.0 / 16.0, 3.0 / 16.0, 1, 1, 13.0 / 16.0},
		}, "anvil:" + name
	case name == "scaffolding":
		return []Box{
			{0, 0, 0, 1, 2.0 / 16.0, 1},
			{0, 2.0 / 16.0, 0, 2.0 / 16.0, 1, 2.0 / 16.0},
			{14.0 / 16.0, 2.0 / 16.0, 0, 1, 1, 2.0 / 16.0},
			{0, 2.0 / 16.0, 14.0 / 16.0, 2.0 / 16.0, 1, 1},
			{14.0 / 16.0, 2.0 / 16.0, 14.0 / 16.0, 1, 1, 1},
		}, "scaffolding"
	case name == "bed" || strings.HasSuffix(name, "_bed"):
		return []Box{{0, 0, 0, 1, 9.0 / 16.0, 1}}, "bed:" + name
	case name == "farmland" || name == "dirt_path" || name == "grass_path":
		return []Box{{0, 0, 0, 1, 15.0 / 16.0, 1}}, "short15:" + name
	case name == "soul_sand":
		return []Box{{0, 0, 0, 1, 14.0 / 16.0, 1}}, "short14"
	case name == "leaf_litter":
		seg := int(propFloat(st, "segment_amount", 1))
		seg = clampInt(seg, 1, 4)
		h := float64(seg) * 1.5 / 16.0
		return []Box{{0, 0, 0, 1, h, 1}}, "leaf_litter:" + strconv.Itoa(seg)
	case name == "lily_pad":
		return []Box{{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 1.0 / 16.0, 15.0 / 16.0}}, "lily_pad"
	case name == "cocoa":
		box := Box{6.0 / 16.0, 7.0 / 16.0, 11.0 / 16.0, 10.0 / 16.0, 12.0 / 16.0, 15.0 / 16.0}
		switch props["facing"] {
		case "north":
			box.Z0, box.Z1 = 1.0/16.0, 5.0/16.0
		case "east":
			box.X0, box.X1, box.Z0, box.Z1 = 1.0/16.0, 5.0/16.0, 6.0/16.0, 10.0/16.0
		case "west":
			box.X0, box.X1, box.Z0, box.Z1 = 11.0/16.0, 15.0/16.0, 6.0/16.0, 10.0/16.0
		}
		return []Box{box}, "cocoa:" + props["facing"]
	case strings.HasSuffix(name, "_candle") || name == "candle":
		h := 6.0 / 16.0
		if strings.HasSuffix(name, "_candle_cake") || name == "candle_cake" {
			h = 8.0 / 16.0
		}
		box := Box{7.0 / 16.0, 0, 7.0 / 16.0, 9.0 / 16.0, h, 9.0 / 16.0}
		if strings.HasSuffix(name, "_candle_cake") {
			return []Box{{1.0 / 16.0, 0, 1.0 / 16.0, 15.0 / 16.0, 8.0 / 16.0, 15.0 / 16.0}, box}, "candle_cake"
		}
		return []Box{box}, "candle:" + name
	}
	return fullBoxes, "full"
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
