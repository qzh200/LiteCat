package render

import (
	"litecat/internal/model"
	"slices"
	"strconv"
	"strings"
)

type Box struct{ X0, Y0, Z0, X1, Y1, Z1 float64 }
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

var (
	fullBoxes = []Box{{0, 0, 0, 1, 1, 1}}
	flatBoxes = []Box{{0, 0, 0, 1, 1.0 / 16, 1}}
)

func isFullShape(boxes []Box) bool { return len(boxes) == 1 && boxes[0] == (Box{0, 0, 0, 1, 1, 1}) }
func propFloat(st model.BlockState, key string, fallback float64) float64 {
	if f, err := strconv.ParseFloat(st.Props[key], 64); err == nil {
		return f
	}
	return fallback
}
func hasDirProps(props map[string]string) bool {
	return slices.ContainsFunc(dirNames[:], func(d string) bool { _, ok := props[d]; return ok })
}
func propOn(props map[string]string, key string) bool {
	v := props[key]
	return v != "" && v != "false" && v != "none" && v != "0"
}
func dirConns(props map[string]string) (n, e, s, w bool) {
	if !hasDirProps(props) {
		return true, true, true, true
	}
	return propOn(props, "north"), propOn(props, "east"), propOn(props, "south"), propOn(props, "west")
}
func shapeForState(st model.BlockState) ([]Box, string) {
	name, props := statePath(st.Name), st.Props
	box := func(x0, y0, z0, x1, y1, z1 float64) Box { return Box{x0, y0, z0, x1, y1, z1} }
	one := func(b Box, key string) ([]Box, string) { return []Box{b}, key }
	facing := props["facing"]
	if facing == "" {
		facing = "north"
	}
	switch {
	case strings.HasSuffix(name, "_slab"):
		switch props["type"] {
		case "double":
			return fullBoxes, "full"
		case "top":
			return one(box(0, 0.5, 0, 1, 1, 1), "slab_top:"+name)
		}
		return one(box(0, 0, 0, 1, 0.5, 1), "slab_bottom:"+name)
	case strings.HasSuffix(name, "_stairs"):
		y0, y1, sy0, sy1 := 0.0, 0.5, 0.5, 1.0
		if props["half"] == "top" {
			y0, y1, sy0, sy1 = 0.5, 1.0, 0.0, 0.5
		}
		m, ok := stairSteps[facing]
		if !ok {
			m = [4]float64{0, 0, 1, 0.5}
		}
		step := box(m[0], sy0, m[1], m[2], sy1, m[3])
		return []Box{box(0, y0, 0, 1, y1, 1), step}, "stairs:" + name + ":" + facing + ":" + props["half"]
	case strings.HasSuffix(name, "_carpet") || name == "moss_carpet" || name == "pale_moss_carpet":
		return one(box(0, 0, 0, 1, 1.0/16, 1), "carpet:"+name)
	case name == "snow":
		layers := clampInt(int(propFloat(st, "layers", 1)), 1, 8)
		return one(box(0, 0, 0, 1, float64(layers)/8, 1), "snow:"+strconv.Itoa(layers))
	case name == "rail" || name == "powered_rail" || name == "detector_rail" || name == "activator_rail" ||
		name == "redstone_wire" || name == "tripwire":
		return flatBoxes, "flat:" + name
	case strings.HasSuffix(name, "_pressure_plate"):
		return flatBoxes, "plate:" + name
	case strings.HasSuffix(name, "_button"):
		face := props["face"]
		if face == "" {
			face = "floor"
		}
		b := box(5.0/16, 0, 5.0/16, 11.0/16, 2.0/16, 11.0/16)
		if face == "ceiling" {
			b.Y0, b.Y1 = 14.0/16, 1
		} else if face == "wall" {
			b = pick(wallButtons, facing, box(5.0/16, 6.0/16, 14.0/16, 11.0/16, 10.0/16, 1))
		}
		return one(b, "button:"+name+":"+face+":"+props["facing"])
	case strings.HasSuffix(name, "_trapdoor"):
		if props["open"] == "true" {
			return one(pick(trapdoorOpen, facing, box(0, 0, 13.0/16, 1, 1, 1)), "trapdoor_open:"+name+":"+props["facing"])
		}
		if props["half"] == "top" {
			return one(box(0, 13.0/16, 0, 1, 1, 1), "trapdoor_top:"+name)
		}
		return one(box(0, 0, 0, 1, 3.0/16, 1), "trapdoor_bottom:"+name)
	case strings.HasSuffix(name, "_door"):
		key := "closed:" + props["facing"]
		if props["open"] == "true" {
			key = "open:" + props["facing"]
		}
		return one(pick(doorBoxes, key, box(0, 0, 0, 1, 1, 3.0/16)), "door:"+name+":"+props["facing"]+":"+props["open"])
	case strings.HasSuffix(name, "_fence_gate"):
		idx, n := 1, 2
		if facing == "east" || facing == "west" {
			idx = 0
		}
		if props["open"] != "true" {
			n = 4
		}
		return append([]Box{}, gateParts[idx][:n]...), "fence_gate:" + name + ":" + props["facing"] + ":" + props["open"]
	case strings.HasSuffix(name, "_fence"):
		n, e, s, w := dirConns(props)
		boxes := []Box{box(6.0/16, 0, 6.0/16, 10.0/16, 1, 10.0/16)}
		for i, on := range [4]bool{n, s, w, e} {
			if on {
				boxes = append(boxes, fenceArms[i][0], fenceArms[i][1])
			}
		}
		return boxes, "fence:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case strings.HasSuffix(name, "_wall"):
		boxes := []Box{box(4.0/16, 0, 4.0/16, 12.0/16, 1, 12.0/16)}
		for i, dir := range dirNames {
			h := wallHeights[props[dir]]
			if h == 0 {
				continue
			}
			arm := wallArms[i]
			arm.Y1 = h
			boxes = append(boxes, arm)
		}
		return boxes, "wall:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case strings.HasSuffix(name, "_pane") || name == "iron_bars":
		n, e, s, w := dirConns(props)
		boxes := []Box{box(7.0/16, 0, 7.0/16, 9.0/16, 1, 9.0/16)}
		for i, on := range [4]bool{n, s, w, e} {
			if on {
				boxes = append(boxes, paneArms[i])
			}
		}
		return boxes, "pane:" + name + ":" + props["north"] + props["east"] + props["south"] + props["west"]
	case name == "bed" || strings.HasSuffix(name, "_bed"):
		return one(box(0, 0, 0, 1, 9.0/16, 1), "bed:"+name)
	case name == "leaf_litter":
		seg := clampInt(int(propFloat(st, "segment_amount", 1)), 1, 4)
		return one(box(0, 0, 0, 1, float64(seg)*1.5/16, 1), "leaf_litter:"+strconv.Itoa(seg))
	case name == "lily_pad":
		return one(box(1.0/16, 0, 1.0/16, 15.0/16, 1.0/16, 15.0/16), "lily_pad")
	case strings.HasSuffix(name, "_banner"):
		b := box(0, 0, 7.0/16, 1, 1, 9.0/16)
		if strings.HasSuffix(name, "_wall_banner") {
			b = pick(wallBanners, facing, box(0, 0, 14.0/16, 1, 1, 1))
		}
		return one(b, "banner:"+name+":"+props["facing"]+":"+props["rotation"])
	case strings.HasSuffix(name, "_head") || strings.HasSuffix(name, "_skull"):
		if strings.HasSuffix(name, "_wall_head") || strings.HasSuffix(name, "_wall_skull") {
			return one(pick(wallHeads, facing, box(4.0/16, 4.0/16, 12.0/16, 12.0/16, 12.0/16, 1)), "wall_head:"+name+":"+props["facing"])
		}
		return one(box(4.0/16, 0, 4.0/16, 12.0/16, 8.0/16, 12.0/16), "head:"+name)
	case strings.HasSuffix(name, "_candle"):
		candle := box(7.0/16, 0, 7.0/16, 9.0/16, 6.0/16, 9.0/16)
		if strings.HasSuffix(name, "_candle_cake") {
			return []Box{box(1.0/16, 0, 1.0/16, 15.0/16, 8.0/16, 15.0/16), candle}, "candle_cake:" + name
		}
		return one(candle, "candle:"+name)
	case name == "cocoa":
		return one(pick(cocoaBoxes, props["facing"], box(6.0/16, 7.0/16, 11.0/16, 10.0/16, 12.0/16, 15.0/16)), "cocoa:"+props["facing"])
	case name == "conduit" || name == "decorated_pot":
		return one(box(2.0/16, 0, 2.0/16, 14.0/16, 14.0/16, 14.0/16), name)
	case name == "farmland" || name == "dirt_path":
		return one(box(0, 0, 0, 1, 15.0/16, 1), "short15:"+name)
	}
	return fullBoxes, "full"
}

var dirNames = [4]string{"north", "south", "west", "east"}
var gateParts = [2][4]Box{
	{{6.0 / 16, 0, 0, 10.0 / 16, 1, 3.0 / 16}, {6.0 / 16, 0, 13.0 / 16, 10.0 / 16, 1, 1}, {7.0 / 16, 6.0 / 16, 3.0 / 16, 9.0 / 16, 9.0 / 16, 13.0 / 16}, {7.0 / 16, 12.0 / 16, 3.0 / 16, 9.0 / 16, 15.0 / 16, 13.0 / 16}},
	{{0, 0, 6.0 / 16, 3.0 / 16, 1, 10.0 / 16}, {13.0 / 16, 0, 6.0 / 16, 1, 1, 10.0 / 16}, {3.0 / 16, 6.0 / 16, 7.0 / 16, 13.0 / 16, 9.0 / 16, 9.0 / 16}, {3.0 / 16, 12.0 / 16, 7.0 / 16, 13.0 / 16, 15.0 / 16, 9.0 / 16}},
}
var fenceArms = [4][2]Box{
	{{7.0 / 16, 6.0 / 16, 0, 9.0 / 16, 9.0 / 16, 6.0 / 16}, {7.0 / 16, 12.0 / 16, 0, 9.0 / 16, 15.0 / 16, 6.0 / 16}},
	{{7.0 / 16, 6.0 / 16, 10.0 / 16, 9.0 / 16, 9.0 / 16, 1}, {7.0 / 16, 12.0 / 16, 10.0 / 16, 9.0 / 16, 15.0 / 16, 1}},
	{{0, 6.0 / 16, 7.0 / 16, 6.0 / 16, 9.0 / 16, 9.0 / 16}, {0, 12.0 / 16, 7.0 / 16, 6.0 / 16, 15.0 / 16, 9.0 / 16}},
	{{10.0 / 16, 6.0 / 16, 7.0 / 16, 1, 9.0 / 16, 9.0 / 16}, {10.0 / 16, 12.0 / 16, 7.0 / 16, 1, 15.0 / 16, 9.0 / 16}},
}
var wallArms = [4]Box{
	{5.0 / 16, 0, 0, 11.0 / 16, 1, 4.0 / 16}, {5.0 / 16, 0, 12.0 / 16, 11.0 / 16, 1, 1},
	{0, 0, 5.0 / 16, 4.0 / 16, 1, 11.0 / 16}, {12.0 / 16, 0, 5.0 / 16, 1, 1, 11.0 / 16},
}
var paneArms = [4]Box{
	{7.0 / 16, 0, 0, 9.0 / 16, 1, 7.0 / 16}, {7.0 / 16, 0, 9.0 / 16, 9.0 / 16, 1, 1},
	{0, 0, 7.0 / 16, 7.0 / 16, 1, 9.0 / 16}, {9.0 / 16, 0, 7.0 / 16, 1, 1, 9.0 / 16},
}
var wallHeights = map[string]float64{"low": 14.0 / 16, "tall": 1, "true": 1}
var stairSteps = map[string][4]float64{"south": {0, 0.5, 1, 1}, "west": {0, 0, 0.5, 1}, "east": {0.5, 0, 1, 1}}
var wallButtons = map[string]Box{
	"west": {14.0 / 16, 6.0 / 16, 5.0 / 16, 1, 10.0 / 16, 11.0 / 16}, "east": {0, 6.0 / 16, 5.0 / 16, 2.0 / 16, 10.0 / 16, 11.0 / 16},
	"south": {5.0 / 16, 6.0 / 16, 0, 11.0 / 16, 10.0 / 16, 2.0 / 16}, "north": {5.0 / 16, 6.0 / 16, 14.0 / 16, 11.0 / 16, 10.0 / 16, 1},
}
var trapdoorOpen = map[string]Box{
	"south": {0, 0, 0, 1, 1, 3.0 / 16}, "west": {13.0 / 16, 0, 0, 1, 1, 1},
	"east": {0, 0, 0, 3.0 / 16, 1, 1}, "north": {0, 0, 13.0 / 16, 1, 1, 1},
}
var doorBoxes = map[string]Box{
	"closed:north": {0, 0, 0, 1, 1, 3.0 / 16}, "closed:south": {0, 0, 13.0 / 16, 1, 1, 1},
	"closed:west": {0, 0, 0, 3.0 / 16, 1, 1}, "closed:east": {13.0 / 16, 0, 0, 1, 1, 1},
	"open:north": {0, 0, 0, 3.0 / 16, 1, 1}, "open:south": {13.0 / 16, 0, 0, 1, 1, 1},
	"open:west": {0, 0, 13.0 / 16, 1, 1, 1}, "open:east": {0, 0, 0, 1, 1, 3.0 / 16},
}
var wallBanners = map[string]Box{
	"south": {0, 0, 0, 1, 1, 2.0 / 16}, "west": {14.0 / 16, 0, 0, 1, 1, 1},
	"east": {0, 0, 0, 2.0 / 16, 1, 1}, "north": {0, 0, 14.0 / 16, 1, 1, 1},
}
var wallHeads = map[string]Box{
	"south": {4.0 / 16, 4.0 / 16, 0, 12.0 / 16, 12.0 / 16, 4.0 / 16}, "west": {12.0 / 16, 4.0 / 16, 4.0 / 16, 1, 12.0 / 16, 12.0 / 16},
	"east": {0, 4.0 / 16, 4.0 / 16, 4.0 / 16, 12.0 / 16, 12.0 / 16}, "north": {4.0 / 16, 4.0 / 16, 12.0 / 16, 12.0 / 16, 12.0 / 16, 1},
}
var cocoaBoxes = map[string]Box{
	"north": {6.0 / 16, 7.0 / 16, 1.0 / 16, 10.0 / 16, 12.0 / 16, 5.0 / 16},
	"east":  {1.0 / 16, 7.0 / 16, 6.0 / 16, 5.0 / 16, 12.0 / 16, 10.0 / 16},
	"west":  {11.0 / 16, 7.0 / 16, 6.0 / 16, 15.0 / 16, 12.0 / 16, 10.0 / 16},
}

func pick[K comparable, V any](m map[K]V, k K, def V) V {
	if v, ok := m[k]; ok {
		return v
	}
	return def
}
func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }
