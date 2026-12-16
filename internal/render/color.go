package render

import (
	"hash/fnv"
	"litecat/internal/model"
	"math"
	"strings"
)

type RGBA struct {
	R, G, B, A uint8
}

func StateColor(state model.BlockState) RGBA {
	if state.IsAir() {
		return RGBA{}
	}
	key := assetPrefix() + state.String()
	if v, ok := stateCache.Load(key); ok {
		return v.(RGBA)
	}
	out := stateColorValue(state)
	stateCache.Store(key, out)
	return out
}
func stateColorValue(state model.BlockState) RGBA {
	tex := TextureForIcon(state)
	if tex != nil {
		var sr, sg, sb, sa, n int
		for _, c := range tex.Pix {
			if c.A == 0 {
				continue
			}
			sr, sg, sb, sa, n = sr+int(c.R), sg+int(c.G), sb+int(c.B), sa+int(c.A), n+1
		}
		if n > 0 {
			return RGBA{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: uint8(sa / n)}
		}
	}
	full := state.Name
	h := fnv.New32a()
	_, _ = h.Write([]byte(full))
	col := hsvToRGB(float64(h.Sum32()%360)/360.0, 0.48, 0.72)
	return RGBA{R: col[0], G: col[1], B: col[2], A: 255}
}
func hsvToRGB(h, s, v float64) [3]uint8 {
	h = math.Mod(h, 1)
	if h < 0 {
		h += 1
	}
	i := int(h * 6)
	f := h*6 - float64(i)
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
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

var signColors = map[string]uint32{
	"black": 0x000000, "dark_blue": 0x0000AA, "dark_green": 0x00AA00, "dark_aqua": 0x00AAAA,
	"dark_red": 0xAA0000, "dark_purple": 0xAA00AA, "gold": 0xFFAA00, "gray": 0xAAAAAA,
	"dark_gray": 0x555555, "blue": 0x5555FF, "green": 0x55FF55, "aqua": 0x55FFFF,
	"red": 0xFF5555, "light_purple": 0xFF55FF, "yellow": 0xFFFF55, "white": 0xFFFFFF,
}

func signColorRGB(name string) uint32 {
	if rgb, ok := signColors[strings.ToLower(strings.TrimSpace(name))]; ok {
		return rgb
	}
	return 0x000000
}
