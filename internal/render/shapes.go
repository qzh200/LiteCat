package render

import (
	"litecat/internal/model"
	"strconv"
	"strings"
)

type Box struct {
	X0, Y0, Z0 float64
	X1, Y1, Z1 float64
}
type ModelQuad struct {
	Pts      [4][3]float64
	Tex      uint8
	Shade    float64
	TwoSided bool
}
type SignPlane struct {
	TL, TR, BL vec3
	Valid      bool
}
type Shape struct {
	Key       string
	Boxes     []Box
	Masks     []uint8
	Quads     []ModelQuad
	SignFront SignPlane
	SignBack  SignPlane
}

var fullBoxes = []Box{{0, 0, 0, 1, 1, 1}}

func isFullShape(boxes []Box) bool {
	return len(boxes) == 1 && boxes[0] == (Box{0, 0, 0, 1, 1, 1})
}
func propFloat(st model.BlockState, key string, fallback float64) float64 {
	if f, err := strconv.ParseFloat(st.Props[key], 64); err == nil {
		return f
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
	switch props[key] {
	case "", "false", "none", "0":
		return false
	}
	return true
}
func shapeForState(st model.BlockState) ([]Box, string) {
	name := statePath(st.Name)
	props := st.Props
	box := func(x0, y0, z0, x1, y1, z1 float64) Box { return Box{x0, y0, z0, x1, y1, z1} }
	switch {
	case strings.HasSuffix(name, "_slab"):
		switch props["type"] {
		case "double":
			return fullBoxes, "full"
		case "top":
			return []Box{{0, 0.5, 0, 1, 1, 1}}, "slab_top:" + name
		}
		return []Box{{0, 0, 0, 1, 0.5, 1}}, "slab_bottom:" + name
	case strings.HasSuffix(name, "_stairs"):
		facing := props["facing"]
		if facing == "" {
			facing = "north"
		}
		y0, y1, sy0, sy1 := 0.0, 0.5, 0.5, 1.0
		if props["half"] == "top" {
			y0, y1, sy0, sy1 = 0.5, 1.0, 0.0, 0.5
		}
		step := box(0, sy0, 0, 1, sy1, 1)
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
		return []Box{box(0, y0, 0, 1, y1, 1), step}, "stairs:" + name + ":" + facing + ":" + props["half"]
	case strings.HasSuffix(name, "_carpet") || name == "moss_carpet" || name == "pale_moss_carpet":
		return []Box{{0, 0, 0, 1, 1.0 / 16, 1}}, "carpet:" + name
	case name == "snow":
		layers := clampInt(int(propFloat(st, "layers", 1)), 1, 8)
		return []Box{{0, 0, 0, 1, float64(layers) / 8, 1}}, "snow:" + strconv.Itoa(layers)
	case name == "rail" || name == "powered_rail" || name == "detector_rail" || name == "activator_rail" ||
		name == "redstone_wire" || name == "tripwire":
		return []Box{{0, 0, 0, 1, 1.0 / 16, 1}}, "flat:" + name
	case strings.HasSuffix(name, "_pressure_plate"):
		return []Box{{0, 0, 0, 1, 1.0 / 16, 1}}, "plate:" + name
	case strings.HasSuffix(name, "_button"):
		face := props["face"]
		if face == "" {
			face = "floor"
		}
		b := box(5.0/16, 0, 5.0/16, 11.0/16, 2.0/16, 11.0/16)
		switch face {
		case "ceiling":
			b.Y0, b.Y1 = 14.0/16, 1
		case "wall":
			switch props["facing"] {
			case "west":
				b = box(14.0/16, 6.0/16, 5.0/16, 1, 10.0/16, 11.0/16)
			case "east":
				b = box(0, 6.0/16, 5.0/16, 2.0/16, 10.0/16, 11.0/16)
			case "south":
				b = box(5.0/16, 6.0/16, 0, 11.0/16, 10.0/16, 2.0/16)
			default:
				b = box(5.0/16, 6.0/16, 14.0/16, 11.0/16, 10.0/16, 1)
			}
		}
		return []Box{b}, "button:" + name + ":" + face + ":" + props["facing"]
	case strings.HasSuffix(name, "_trapdoor"):
		if props["open"] == "true" {
			b := box(0, 0, 0, 1, 1, 1)
			switch props["facing"] {
			case "south":
				b.Z1 = 3.0 / 16
			case "west":
				b.X0 = 13.0 / 16
			case "east":
				b.X1 = 3.0 / 16
			default:
				b.Z0 = 13.0 / 16
			}
			return []Box{b}, "trapdoor_open:" + name + ":" + props["facing"]
		}
		if props["half"] == "top" {
			return []Box{{0, 13.0 / 16, 0, 1, 1, 1}}, "trapdoor_top:" + name
		}
		return []Box{{0, 0, 0, 1, 3.0 / 16, 1}}, "trapdoor_bottom:" + name
	case strings.HasSuffix(name, "_door"):
		b := box(0, 0, 0, 1, 1, 1)
		facing := props["facing"]
		switch {
		case props["open"] == "true":
			switch facing {
			case "north":
				b.X1 = 3.0 / 16
			case "south":
				b.X0 = 13.0 / 16
			case "west":
				b.Z0 = 13.0 / 16
			default:
				b.Z1 = 3.0 / 16
			}
		case facing == "south":
			b.Z0 = 13.0 / 16
		case facing == "west":
			b.X1 = 3.0 / 16
		case facing == "east":
			b.X0 = 13.0 / 16
		default:
			b.Z1 = 3.0 / 16
		}
		return []Box{b}, "door:" + name + ":" + facing + ":" + props["open"]
	case strings.HasSuffix(name, "_fence_gate"):
		alongX := props["facing"] != "east" && props["facing"] != "west"
		a, b := box(0, 0, 6.0/16, 3.0/16, 1, 10.0/16), box(13.0/16, 0, 6.0/16, 1, 1, 10.0/16)
		if !alongX {
			a, b = box(6.0/16, 0, 0, 10.0/16, 1, 3.0/16), box(6.0/16, 0, 13.0/16, 10.0/16, 1, 1)
		}
		boxes := []Box{a, b}
		if props["open"] != "true" {
			if alongX {
				boxes = append(boxes, box(3.0/16, 6.0/16, 7.0/16, 13.0/16, 9.0/16, 9.0/16), box(3.0/16, 12.0/16, 7.0/16, 13.0/16, 15.0/16, 9.0/16))
			} else {
				boxes = append(boxes, box(7.0/16, 6.0/16, 3.0/16, 9.0/16, 9.0/16, 13.0/16), box(7.0/16, 12.0/16, 3.0/16, 9.0/16, 15.0/16, 13.0/16))
			}
		}
		return boxes, "fence_gate:" + name + ":" + props["facing"] + ":" + props["open"]
	case strings.HasSuffix(name, "_fence"):
		conn := func(dir string) bool { return !hasDirProps(props) || propOn(props, dir) }
		boxes := []Box{box(6.0/16, 0, 6.0/16, 10.0/16, 1, 10.0/16)}
		for _, dir := range []string{"north", "south", "west", "east"} {
			if !conn(dir) {
				continue
			}
			switch dir {
			case "north":
				boxes = append(boxes, box(7.0/16, 6.0/16, 0, 9.0/16, 9.0/16, 6.0/16), box(7.0/16, 12.0/16, 0, 9.0/16, 15.0/16, 6.0/16))
			case "south":
				boxes = append(boxes, box(7.0/16, 6.0/16, 10.0/16, 9.0/16, 9.0/16, 1), box(7.0/16, 12.0/16, 10.0/16, 9.0/16, 15.0/16, 1))
			case "west":
				boxes = append(boxes, box(0, 6.0/16, 7.0/16, 6.0/16, 9.0/16, 9.0/16), box(0, 12.0/16, 7.0/16, 6.0/16, 15.0/16, 9.0/16))
			case "east":
				boxes = append(boxes, box(10.0/16, 6.0/16, 7.0/16, 1, 9.0/16, 9.0/16), box(10.0/16, 12.0/16, 7.0/16, 1, 15.0/16, 9.0/16))
			}
		}
		return boxes, "fence:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case strings.HasSuffix(name, "_wall"):
		boxes := []Box{box(4.0/16, 0, 4.0/16, 12.0/16, 1, 12.0/16)}
		for _, dir := range []string{"north", "south", "west", "east"} {
			h := 1.0
			switch props[dir] {
			case "low":
				h = 14.0 / 16
			case "tall", "true":
			default:
				continue
			}
			switch dir {
			case "north":
				boxes = append(boxes, box(5.0/16, 0, 0, 11.0/16, h, 4.0/16))
			case "south":
				boxes = append(boxes, box(5.0/16, 0, 12.0/16, 11.0/16, h, 1))
			case "west":
				boxes = append(boxes, box(0, 0, 5.0/16, 4.0/16, h, 11.0/16))
			case "east":
				boxes = append(boxes, box(12.0/16, 0, 5.0/16, 1, h, 11.0/16))
			}
		}
		return boxes, "wall:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case strings.HasSuffix(name, "_pane") || name == "iron_bars":
		conn := func(dir string) bool { return !hasDirProps(props) || propOn(props, dir) }
		boxes := []Box{box(7.0/16, 0, 7.0/16, 9.0/16, 1, 9.0/16)}
		if conn("north") {
			boxes = append(boxes, box(7.0/16, 0, 0, 9.0/16, 1, 7.0/16))
		}
		if conn("south") {
			boxes = append(boxes, box(7.0/16, 0, 9.0/16, 9.0/16, 1, 1))
		}
		if conn("west") {
			boxes = append(boxes, box(0, 0, 7.0/16, 7.0/16, 1, 9.0/16))
		}
		if conn("east") {
			boxes = append(boxes, box(9.0/16, 0, 7.0/16, 1, 1, 9.0/16))
		}
		return boxes, "pane:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case name == "bed" || strings.HasSuffix(name, "_bed"):
		return []Box{{0, 0, 0, 1, 9.0 / 16, 1}}, "bed:" + name
	case name == "leaf_litter":
		seg := clampInt(int(propFloat(st, "segment_amount", 1)), 1, 4)
		return []Box{{0, 0, 0, 1, float64(seg) * 1.5 / 16, 1}}, "leaf_litter:" + strconv.Itoa(seg)
	case name == "lily_pad":
		return []Box{{1.0 / 16, 0, 1.0 / 16, 15.0 / 16, 1.0 / 16, 15.0 / 16}}, "lily_pad"
	case strings.HasSuffix(name, "_banner"):
		b := box(0, 0, 7.0/16, 1, 1, 9.0/16)
		if strings.HasSuffix(name, "_wall_banner") {
			switch props["facing"] {
			case "south":
				b = box(0, 0, 0, 1, 1, 2.0/16)
			case "west":
				b = box(14.0/16, 0, 0, 1, 1, 1)
			case "east":
				b = box(0, 0, 0, 2.0/16, 1, 1)
			default:
				b = box(0, 0, 14.0/16, 1, 1, 1)
			}
		}
		return []Box{b}, "banner:" + name + ":" + props["facing"] + ":" + props["rotation"]
	case strings.HasSuffix(name, "_head") || strings.HasSuffix(name, "_skull"):
		if strings.HasSuffix(name, "_wall_head") || strings.HasSuffix(name, "_wall_skull") {
			b := box(4.0/16, 4.0/16, 12.0/16, 12.0/16, 12.0/16, 1)
			switch props["facing"] {
			case "south":
				b = box(4.0/16, 4.0/16, 0, 12.0/16, 12.0/16, 4.0/16)
			case "west":
				b = box(12.0/16, 4.0/16, 4.0/16, 1, 12.0/16, 12.0/16)
			case "east":
				b = box(0, 4.0/16, 4.0/16, 4.0/16, 12.0/16, 12.0/16)
			}
			return []Box{b}, "wall_head:" + name + ":" + props["facing"]
		}
		return []Box{{4.0 / 16, 0, 4.0 / 16, 12.0 / 16, 8.0 / 16, 12.0 / 16}}, "head:" + name
	case strings.HasSuffix(name, "_candle"):
		if strings.HasSuffix(name, "_candle_cake") {
			return []Box{{1.0 / 16, 0, 1.0 / 16, 15.0 / 16, 8.0 / 16, 15.0 / 16}, {7.0 / 16, 0, 7.0 / 16, 9.0 / 16, 6.0 / 16, 9.0 / 16}}, "candle_cake:" + name
		}
		return []Box{{7.0 / 16, 0, 7.0 / 16, 9.0 / 16, 6.0 / 16, 9.0 / 16}}, "candle:" + name
	case name == "cocoa":
		b := box(6.0/16, 7.0/16, 11.0/16, 10.0/16, 12.0/16, 15.0/16)
		switch props["facing"] {
		case "north":
			b.Z0, b.Z1 = 1.0/16, 5.0/16
		case "east":
			b.X0, b.X1, b.Z0, b.Z1 = 1.0/16, 5.0/16, 6.0/16, 10.0/16
		case "west":
			b.X0, b.X1, b.Z0, b.Z1 = 11.0/16, 15.0/16, 6.0/16, 10.0/16
		}
		return []Box{b}, "cocoa:" + props["facing"]
	case name == "conduit", name == "decorated_pot":
		return []Box{{2.0 / 16, 0, 2.0 / 16, 14.0 / 16, 14.0 / 16, 14.0 / 16}}, name
	case name == "farmland" || name == "dirt_path":
		return []Box{{0, 0, 0, 1, 15.0 / 16, 1}}, "short15:" + name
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
