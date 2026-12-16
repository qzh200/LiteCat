package modres

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
)

type Quad struct {
	Pts       [4][3]float64
	Tex       string
	TwoSided  bool
	HasUV     bool
	UV        [4]float64
	UVRot     int
	Face      int // 0:+X,1:-X,2:+Y,3:-Y,4:+Z,5:-Z
	TintIndex int // -1 when absent
	Closed    bool
}
type BlockModel struct {
	Template string
	Faces    [6]string
	FaceTint [6]int
	Quads    []Quad
	Solid    bool
	Key      string
}

func (s *Store) ResolveBlock(ns, block string, props map[string]string) (BlockModel, bool) {
	if s == nil || ns == "" || block == "" {
		return BlockModel{}, false
	}
	key := blockStateKey(ns, block, props)
	if v, ok := s.resolved.Load(key); ok {
		rb := v.(resolvedBlock)
		return rb.model, rb.ok
	}
	m, ok := s.resolveBlock(ns, block, props)
	s.resolved.Store(key, resolvedBlock{model: m, ok: ok})
	return m, ok
}
func blockStateKey(ns, block string, props map[string]string) string {
	if len(props) == 0 {
		return ns + ":" + block
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(ns + ":" + block)
	for _, k := range keys {
		b.WriteString("|" + k + "=" + props[k])
	}
	return b.String()
}

type variantDef struct {
	Model  string `json:"model"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	UVLock bool   `json:"uvlock"`
}
type variantResult struct {
	defs     []variantDef
	found    bool
	hasState bool
}

func selectVariant(data []byte, props map[string]string) variantResult {
	var bs struct {
		Variants  map[string]json.RawMessage `json:"variants"`
		Multipart []struct {
			When  json.RawMessage `json:"when"`
			Apply json.RawMessage `json:"apply"`
		} `json:"multipart"`
	}
	if err := json.Unmarshal(data, &bs); err != nil {
		return variantResult{}
	}
	if len(bs.Variants) > 0 {
		keys := make([]string, 0, len(bs.Variants))
		for k := range bs.Variants {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var best variantDef
		bestIdx, bestMismatch, bestMatch, bestConds := -1, 0, 0, 0
		for _, key := range keys {
			conds := parseVariantKey(key)
			mismatch, match := 0, 0
			for k, want := range conds {
				got, ok := props[k]
				if !ok {
					continue
				}
				if got == want {
					match++
				} else {
					mismatch++
				}
			}
			def, found := parseApply(bs.Variants[key])
			if !found {
				continue
			}
			if bestIdx == -1 || mismatch < bestMismatch ||
				(mismatch == bestMismatch && match > bestMatch) ||
				(mismatch == bestMismatch && match == bestMatch && len(conds) < bestConds) {
				bestIdx, bestMismatch, bestMatch, bestConds = 0, mismatch, match, len(conds)
				best = def
			}
		}
		if bestIdx >= 0 {
			return variantResult{defs: []variantDef{best}, found: true, hasState: true}
		}
		return variantResult{hasState: true}
	}
	if len(bs.Multipart) > 0 {
		var matched []variantDef
		for i := range bs.Multipart {
			part := &bs.Multipart[i]
			def, found := parseApply(part.Apply)
			if found && (len(part.When) == 0 || matchWhen(part.When, props)) {
				matched = append(matched, def)
			}
		}
		if len(matched) > 0 {
			return variantResult{defs: matched, found: true, hasState: true}
		}
		return variantResult{hasState: true}
	}
	return variantResult{}
}
func parseApply(raw json.RawMessage) (variantDef, bool) {
	if len(raw) == 0 {
		return variantDef{}, false
	}
	var one variantDef
	if err := json.Unmarshal(raw, &one); err == nil && one.Model != "" {
		return one, true
	}
	var list []variantDef
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, v := range list {
			if v.Model != "" {
				return v, true
			}
		}
	}
	return variantDef{}, false
}
func parseVariantKey(key string) map[string]string {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(key, ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(part), "="); ok {
			out[k] = v
		}
	}
	return out
}
func matchWhen(raw json.RawMessage, props map[string]string) bool {
	var cond string
	if err := json.Unmarshal(raw, &cond); err == nil {
		return matchCond(cond, props)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	for _, group := range []string{"OR", "AND"} {
		if g, ok := obj[group]; ok {
			var list []json.RawMessage
			if err := json.Unmarshal(g, &list); err != nil {
				return false
			}
			for _, item := range list {
				if matchWhen(item, props) == (group == "OR") {
					return group == "OR"
				}
			}
			return group == "AND"
		}
	}
	for k, rawVal := range obj {
		got, exists := props[k]
		if !exists {
			return false
		}
		var want string
		if err := json.Unmarshal(rawVal, &want); err == nil {
			ok := false
			for _, w := range strings.Split(want, "|") {
				ok = ok || got == strings.TrimSpace(w)
			}
			if !ok {
				return false
			}
			continue
		}
		var list []string
		if err := json.Unmarshal(rawVal, &list); err == nil {
			ok := false
			for _, w := range list {
				ok = ok || got == w
			}
			if !ok {
				return false
			}
			continue
		}
		return false
	}
	return len(obj) > 0
}
func matchCond(cond string, props map[string]string) bool {
	for _, part := range strings.Split(cond, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		k, vraw, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		got, exists := props[k]
		if !exists {
			return false
		}
		ok = false
		for _, want := range strings.Split(vraw, "|") {
			ok = ok || got == strings.TrimSpace(want)
		}
		if !ok {
			return false
		}
	}
	return true
}

type rawModel struct {
	Parent   string            `json:"parent"`
	Textures map[string]string `json:"textures"`
	Elements []rawElement      `json:"elements"`
}
type rawElement struct {
	From     [3]float64          `json:"from"`
	To       [3]float64          `json:"to"`
	Rotation *rawElementRotation `json:"rotation"`
	Faces    map[string]rawFace  `json:"faces"`
}
type rawElementRotation struct {
	Origin  [3]float64 `json:"origin"`
	Axis    string     `json:"axis"`
	Angle   float64    `json:"angle"`
	Rescale bool       `json:"rescale"`
}
type rawFace struct {
	Texture   string    `json:"texture"`
	UV        []float64 `json:"uv"`
	Rotation  float64   `json:"rotation"`
	TintIndex *int      `json:"tintindex"`
}
type chainInfo struct {
	rootNS      string
	modelRef    string
	chain       []string
	textures    map[string]string
	elements    []rawElement
	hasElements bool
	hasModel    bool
	template    string
}

func (s *Store) buildChain(ref, defaultNS string, depth int, seen map[string]bool) chainInfo {
	ref = normalizeModelRef(ref, defaultNS)
	ns, _ := splitRef(ref)
	info := chainInfo{rootNS: defaultNS, modelRef: ref, chain: []string{ref}, textures: map[string]string{}}
	if info.rootNS == "" {
		info.rootNS = ns
	}
	if seen[ref] || depth > 12 {
		return info
	}
	seen[ref] = true
	data, ok := s.models[ref]
	if !ok {
		if tpl, ok := builtinTemplate(ref); ok {
			info.template = tpl
		}
		return info
	}
	var def rawModel
	if err := json.Unmarshal(data, &def); err != nil {
		return info
	}
	if def.Parent != "" {
		parent := s.buildChain(normalizeModelRef(def.Parent, ns), ns, depth+1, seen)
		info = parent
	}
	if info.textures == nil {
		info.textures = map[string]string{}
	}
	info.hasModel = true
	for k, v := range def.Textures {
		info.textures[k] = normalizeTextureValue(v, ns)
	}
	if len(def.Elements) > 0 {
		info.elements, info.hasElements = def.Elements, true
	}
	info.rootNS, info.modelRef = ns, ref
	info.chain = append(info.chain, ref)
	return info
}
func normalizeModelRef(ref, ns string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.ContainsRune(ref, ':') {
		return ref
	}
	if ns == "" {
		ns = "minecraft"
	}
	return ns + ":" + ref
}
func normalizeTextureValue(v, ns string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.HasPrefix(v, "#") || strings.ContainsRune(v, ':') {
		return v
	}
	if ns == "" {
		ns = "minecraft"
	}
	return ns + ":" + v
}
func builtinTemplate(ref string) (string, bool) {
	ns, path := splitRef(ref)
	if ns != "minecraft" {
		return "", false
	}
	path = strings.TrimPrefix(path, "block/")
	switch path {
	case "cube_all", "cube_mirrored_all", "leaves":
		return "cube_all", true
	case "cube":
		return "cube", true
	case "cube_column":
		return "cube_column", true
	case "cube_column_horizontal":
		return "cube_column_horizontal", true
	case "cube_bottom_top":
		return "cube_bottom_top", true
	case "orientable", "orientable_with_bottom", "orientable_with_tall_bottom", "cube_north_directional", "cube_directional":
		return "orientable", true
	case "cross", "cross_emissive", "tinted_cross", "crop":
		return "cross", true
	case "slab", "stairs", "inner_stairs", "outer_stairs", "trapdoor_open", "trapdoor_bottom", "trapdoor_top",
		"door_bottom_left", "door_bottom_right", "door_top_left", "door_top_right",
		"door_bottom_left_open", "door_bottom_right_open", "door_top_left_open", "door_top_right_open",
		"door_bottom", "door_top":
		return "shape_bottom_top", true
	case "fence_side", "fence_post", "fence_inventory", "fence_gate", "fence_gate_open", "fence_gate_wall",
		"fence_gate_wall_open", "wall_side", "wall_post", "wall_side_tall", "wall_post_tall", "wall_inventory",
		"button", "button_pressed", "pressure_plate_up", "pressure_plate_down", "rail", "rail_flat",
		"rail_raised_ne", "rail_raised_sw", "rail_curved", "rail_detector", "rail_detector_raised_ne",
		"rail_detector_raised_sw", "rail_golden", "rail_golden_raised_ne", "rail_golden_raised_sw",
		"rail_activator", "rail_activator_raised_ne", "rail_activator_raised_sw":
		return "shape_all", true
	}
	return "", false
}

type resolvedFaces struct {
	faces                     [6]string
	endRef, sideRef, frontRef string
	template                  string
	solid                     bool
}

func (s *Store) canonicalFaces(info chainInfo) (resolvedFaces, bool) {
	texKey := func(keys ...string) string {
		for _, k := range keys {
			if raw := info.textures[k]; raw != "" {
				if v := resolveTextureValue(raw, info.textures, info.rootNS); v != "" {
					return v
				}
			}
		}
		return ""
	}
	uniform := func(v string) [6]string { return [6]string{v, v, v, v, v, v} }
	uniformKeys := func(keys ...string) [6]string { return uniform(texKey(keys...)) }
	out := resolvedFaces{}
	switch info.template {
	case "cube_all":
		out.faces, out.template, out.solid = uniformKeys("all", "particle", "texture", "side", "top"), "cube", true
	case "cube":
		side := texKey("side", "all", "particle", "texture")
		east := texKey("east", "side", "all", "particle", "texture")
		west := texKey("west", "side", "all", "particle", "texture")
		up := texKey("up", "top", "side", "all", "particle", "texture")
		down := texKey("down", "bottom", "side", "all", "particle", "texture")
		south := texKey("south", "side", "all", "particle", "texture")
		north := texKey("north", "front", "side", "all", "particle", "texture")
		out.faces = [6]string{east, west, up, down, south, north}
		out.sideRef, out.template, out.solid = side, "cube", true
	case "cube_column", "cube_column_horizontal":
		side := texKey("side", "all", "particle", "texture")
		end := texKey("end", "up", "down", "top", "all")
		if end == "" {
			end = side
		}
		if side == "" {
			side = end
		}
		if info.template == "cube_column_horizontal" {
			out.faces = [6]string{end, end, side, side, side, side}
		} else {
			out.faces = [6]string{side, side, end, end, side, side}
		}
		out.endRef, out.sideRef, out.template, out.solid = end, side, "cube", true
	case "cube_bottom_top", "shape_bottom_top":
		side := texKey("side", "all", "particle", "texture", "top", "bottom")
		top := texKey("top", "up", "side", "all", "particle", "texture")
		bottom := texKey("bottom", "down", "side", "all", "particle", "texture")
		out.faces, out.sideRef, out.template, out.solid = [6]string{side, side, top, bottom, side, side}, side, "cube", info.template == "cube_bottom_top"
	case "orientable":
		side := texKey("side", "all", "particle", "texture")
		front := texKey("front", "north", "side", "all", "particle", "texture")
		top := texKey("top", "up", "side", "all", "particle", "texture")
		bottom := texKey("bottom", "down", "top", "side", "all", "particle", "texture")
		out.faces = [6]string{side, side, top, bottom, side, front}
		out.frontRef, out.sideRef, out.template, out.solid = front, side, "cube", true
	case "cross":
		out.faces, out.template = uniformKeys("particle", "all", "cross", "texture", "side", "top", "bottom"), "cross"
	case "shape_all":
		out.faces, out.template = uniformKeys("side", "texture", "all", "planks", "particle", "top", "bottom"), "cube"
	default:
		switch {
		case info.textures["all"] != "":
			out.faces, out.template, out.solid = uniformKeys("all", "particle", "texture", "side"), "cube", true
		case info.textures["front"] != "":
			front := texKey("front", "north", "side", "all")
			out = resolvedFaces{
				faces: [6]string{
					texKey("east", "side", "all"), texKey("west", "side", "all"),
					texKey("up", "top", "side", "all"), texKey("down", "bottom", "top", "side", "all"),
					texKey("south", "side", "all"), texKey("front", "side", "all"),
				},
				frontRef: front, sideRef: texKey("side", "all"), template: "cube", solid: true,
			}
		case info.textures["top"] != "":
			side := texKey("side", "all")
			out.faces, out.template, out.solid = [6]string{side, side, texKey("top", "up", "all"), texKey("bottom", "down", "side", "all"), side, side}, "cube", true
		case info.textures["side"] != "":
			out.faces, out.template, out.solid = uniformKeys("side", "all", "particle", "texture"), "cube", true
		default:
			keys := make([]string, 0, len(info.textures))
			for k := range info.textures {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				if k != "particle" {
					out.faces, out.template, out.solid = uniformKeys(k), "cube", true
					break
				}
			}
			if out.faces[0] == "" {
				out.faces, out.template, out.solid = uniformKeys("particle"), "cube", true
			}
		}
	}
	if out.template == "" {
		return out, false
	}
	return out, true
}
func resolveTextureValue(raw string, textures map[string]string, defaultNS string) string {
	v := strings.TrimSpace(raw)
	for range 8 {
		if v == "" {
			return ""
		}
		if strings.HasPrefix(v, "#") {
			v = strings.TrimSpace(textures[strings.TrimPrefix(v, "#")])
			continue
		}
		if !strings.ContainsRune(v, ':') {
			if defaultNS == "" {
				defaultNS = "minecraft"
			}
			v = defaultNS + ":" + v
		}
		return v
	}
	return ""
}

var faceDirs = [6][3]float64{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

func dirFaceIndex(d [3]float64) int {
	best, bestVal := 0, 0.0
	for i := range 6 {
		if v := d[0]*faceDirs[i][0] + d[1]*faceDirs[i][1] + d[2]*faceDirs[i][2]; i == 0 || v > bestVal {
			best, bestVal = i, v
		}
	}
	return best
}
func rotateXVec(v [3]float64, deg float64) [3]float64 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0], v[1]*c - v[2]*s, v[1]*s + v[2]*c}
}
func rotateXBlock(v [3]float64, deg float64) [3]float64 {
	return rotateXVec(v, -deg)
}
func rotateYMC(v [3]float64, deg float64) [3]float64 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[2]*s, v[1], v[0]*s + v[2]*c}
}
func rotateZX(v [3]float64, deg float64) [3]float64 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return [3]float64{v[0]*c - v[1]*s, v[0]*s + v[1]*c, v[2]}
}
func rotateFaceRefs(faces [6]string, xDeg, yDeg int) [6]string {
	if normDeg(xDeg) == 0 && normDeg(yDeg) == 0 {
		return faces
	}
	out := [6]string{}
	for i := range 6 {
		if faces[i] == "" {
			continue
		}
		d := faceDirs[i]
		if xDeg != 0 {
			d = rotateXBlock(d, float64(xDeg))
		}
		if yDeg != 0 {
			d = rotateYMC(d, float64(yDeg))
		}
		out[dirFaceIndex(d)] = faces[i]
	}
	return out
}
func rotateBlockPoint(p [3]float64, xDeg, yDeg int) [3]float64 {
	if normDeg(xDeg) == 0 && normDeg(yDeg) == 0 {
		return p
	}
	v := [3]float64{p[0] - 0.5, p[1] - 0.5, p[2] - 0.5}
	if xDeg != 0 {
		v = rotateXBlock(v, float64(xDeg))
	}
	if yDeg != 0 {
		v = rotateYMC(v, float64(yDeg))
	}
	return [3]float64{v[0] + 0.5, v[1] + 0.5, v[2] + 0.5}
}
func normDeg(d int) int {
	d %= 360
	if d < 0 {
		d += 360
	}
	return d
}
func elementFaceCorners(from, to [3]float64, face string) [4][3]float64 {
	x0, y0, z0, x1, y1, z1 := from[0], from[1], from[2], to[0], to[1], to[2]
	switch face {
	case "east":
		return [4][3]float64{{x1, y0, z1}, {x1, y0, z0}, {x1, y1, z0}, {x1, y1, z1}}
	case "west":
		return [4][3]float64{{x0, y0, z0}, {x0, y0, z1}, {x0, y1, z1}, {x0, y1, z0}}
	case "up":
		return [4][3]float64{{x0, y1, z1}, {x1, y1, z1}, {x1, y1, z0}, {x0, y1, z0}}
	case "down":
		return [4][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}}
	case "south":
		return [4][3]float64{{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}
	default:
		return [4][3]float64{{x1, y0, z0}, {x0, y0, z0}, {x0, y1, z0}, {x1, y1, z0}}
	}
}
func rotateElementPoint(p, origin [3]float64, axis string, deg float64) [3]float64 {
	v := [3]float64{p[0] - origin[0], p[1] - origin[1], p[2] - origin[2]}
	switch strings.ToLower(axis) {
	case "x":
		v = rotateXVec(v, deg)
	case "y":
		v = rotateYMC(v, deg)
	case "z":
		v = rotateZX(v, deg)
	}
	return [3]float64{v[0] + origin[0], v[1] + origin[1], v[2] + origin[2]}
}
func (s *Store) buildElementQuads(info chainInfo, xDeg, yDeg int) []Quad {
	var quads []Quad
	for _, el := range info.elements {
		from, to := el.From, el.To
		for i := range 3 {
			if from[i] > to[i] {
				from[i], to[i] = to[i], from[i]
			}
		}
		if len(el.Faces) == 0 {
			continue
		}
		closed := len(el.Faces) == 6
		names := make([]string, 0, len(el.Faces))
		for name := range el.Faces {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, faceName := range names {
			rf := el.Faces[faceName]
			tex := resolveTextureValue(rf.Texture, info.textures, info.rootNS)
			if tex == "" {
				continue
			}
			pts := elementFaceCorners(from, to, faceName)
			var uv [4]float64
			hasUV := false
			if len(rf.UV) == 4 {
				uv, hasUV = [4]float64{rf.UV[0], rf.UV[1], rf.UV[2], rf.UV[3]}, true
			} else if s.vanilla {
				uv, hasUV = defaultFaceUV(from, to, faceName), true
			}
			for i := range 4 {
				p := pts[i]
				if el.Rotation != nil && el.Rotation.Angle != 0 {
					if el.Rotation.Rescale {
						p = rescaleElementPoint(p, el.Rotation.Origin, el.Rotation.Axis, el.Rotation.Angle)
					}
					p = rotateElementPoint(p, el.Rotation.Origin, el.Rotation.Axis, el.Rotation.Angle)
				}
				p = [3]float64{p[0] / 16, p[1] / 16, p[2] / 16}
				pts[i] = rotateBlockPoint(p, xDeg, yDeg)
			}
			_, hasOpposite := el.Faces[oppositeFace[faceName]]
			q := Quad{Pts: pts, Tex: tex, TwoSided: !hasOpposite, Face: faceNameIndex(faceName), TintIndex: -1, Closed: closed}
			if rf.TintIndex != nil {
				q.TintIndex = *rf.TintIndex
			}
			if hasUV {
				u0, v0, u1, v1 := uv[0], uv[1], uv[2], uv[3]
				if u1 < u0 {
					u0, u1 = u1, u0
				}
				if v1 < v0 {
					v0, v1 = v1, v0
				}
				q.HasUV, q.UV = true, [4]float64{u0, v0, u1, v1}
				if rf.Rotation != 0 {
					q.UVRot = ((int(math.Round(rf.Rotation/90)) % 4) + 4) % 4
				}
			}
			quads = append(quads, q)
		}
	}
	return quads
}
func defaultFaceUV(from, to [3]float64, face string) [4]float64 {
	x0, y0, z0, x1, y1, z1 := from[0], from[1], from[2], to[0], to[1], to[2]
	switch face {
	case "down":
		return [4]float64{x0, 16 - z1, x1, 16 - z0}
	case "up":
		return [4]float64{x0, z0, x1, z1}
	case "north":
		return [4]float64{16 - x1, 16 - y1, 16 - x0, 16 - y0}
	case "south":
		return [4]float64{x0, 16 - y1, x1, 16 - y0}
	case "west":
		return [4]float64{z0, 16 - y1, z1, 16 - y0}
	default:
		return [4]float64{16 - z1, 16 - y1, 16 - z0, 16 - y0}
	}
}

var oppositeFace = map[string]string{
	"east": "west", "west": "east",
	"up": "down", "down": "up",
	"north": "south", "south": "north",
}

func faceNameIndex(name string) int {
	switch name {
	case "east":
		return 0
	case "west":
		return 1
	case "up":
		return 2
	case "down":
		return 3
	case "south":
		return 4
	case "north":
		return 5
	}
	return -1
}
func rescaleElementPoint(p, origin [3]float64, axis string, deg float64) [3]float64 {
	c := math.Abs(math.Cos(deg * math.Pi / 180))
	if c < 1e-6 || math.Abs(c-1) < 1e-9 {
		return p
	}
	k := 1 / c
	v := [3]float64{p[0] - origin[0], p[1] - origin[1], p[2] - origin[2]}
	switch strings.ToLower(axis) {
	case "x":
		v[1] *= k
		v[2] *= k
	case "y":
		v[0] *= k
		v[2] *= k
	case "z":
		v[0] *= k
		v[1] *= k
	}
	return [3]float64{v[0] + origin[0], v[1] + origin[1], v[2] + origin[2]}
}
func crossQuads(tex string) []Quad {
	if tex == "" {
		return nil
	}
	return []Quad{
		{Pts: [4][3]float64{{0, 0, 0}, {1, 0, 1}, {1, 1, 1}, {0, 1, 0}}, Tex: tex, TwoSided: true, Face: -1, TintIndex: -1},
		{Pts: [4][3]float64{{1, 0, 0}, {0, 0, 1}, {0, 1, 1}, {1, 1, 0}}, Tex: tex, TwoSided: true, Face: -1, TintIndex: -1},
	}
}
func noFaceTints() [6]int { return [6]int{-1, -1, -1, -1, -1, -1} }
func (s *Store) resolveBlock(ns, block string, props map[string]string) (BlockModel, bool) {
	var defs []variantDef
	if data, ok := s.states[ns+":"+block]; ok {
		if vr := selectVariant(data, props); vr.found {
			defs = vr.defs
		}
	}
	if len(defs) == 0 {
		defs = []variantDef{{Model: ns + ":block/" + block}}
	}
	if len(defs) == 1 {
		return s.resolveDef(ns, block, props, defs[0])
	}
	var parts []BlockModel
	anyQuads := false
	for _, def := range defs {
		m, ok := s.resolveDef(ns, block, props, def)
		if !ok {
			continue
		}
		anyQuads = anyQuads || m.Template == "quads" || m.Template == "cross" || len(m.Quads) > 0
		parts = append(parts, m)
	}
	if len(parts) == 0 {
		return BlockModel{}, false
	}
	if !anyQuads {
		return parts[0], true
	}
	return mergeBlockModels(parts), true
}
func mergeBlockModels(parts []BlockModel) BlockModel {
	var quads []Quad
	keys := make([]string, 0, len(parts))
	for _, part := range parts {
		keys = append(keys, part.Key)
		if len(part.Quads) > 0 {
			quads = append(quads, part.Quads...)
			continue
		}
		if part.Template == "cube" {
			for fi := range 6 {
				if part.Faces[fi] == "" {
					continue
				}
				pts := elementFaceCorners([3]float64{}, [3]float64{16, 16, 16}, faceIndexName(fi))
				for i := range 4 {
					pts[i] = [3]float64{pts[i][0] / 16, pts[i][1] / 16, pts[i][2] / 16}
				}
				quads = append(quads, Quad{Pts: pts, Tex: part.Faces[fi], Face: fi, TintIndex: part.FaceTint[fi]})
			}
		}
	}
	return BlockModel{Template: "quads", Quads: quads, Key: strings.Join(keys, "+")}
}
func faceIndexName(fi int) string {
	return [...]string{"east", "west", "up", "down", "south", "north"}[fi]
}
func (s *Store) fullCubeModel(info chainInfo, xDeg, yDeg int) (BlockModel, bool) {
	if len(info.elements) != 1 {
		return BlockModel{}, false
	}
	el := info.elements[0]
	if el.Rotation != nil && (el.Rotation.Angle != 0 || el.Rotation.Rescale) {
		return BlockModel{}, false
	}
	for i := range 3 {
		if el.From[i] > el.To[i] {
			el.From[i], el.To[i] = el.To[i], el.From[i]
		}
		if el.From[i] != 0 || el.To[i] != 16 {
			return BlockModel{}, false
		}
	}
	if len(el.Faces) != 6 {
		return BlockModel{}, false
	}
	faces, tints := [6]string{}, noFaceTints()
	for name, rf := range el.Faces {
		if len(rf.UV) == 4 && (rf.UV[0] != 0 || rf.UV[1] != 0 || rf.UV[2] != 16 || rf.UV[3] != 16) {
			return BlockModel{}, false
		}
		if rf.Rotation != 0 {
			return BlockModel{}, false
		}
		fi := faceNameIndex(name)
		if fi < 0 {
			return BlockModel{}, false
		}
		tex := resolveTextureValue(rf.Texture, info.textures, info.rootNS)
		if tex == "" {
			return BlockModel{}, false
		}
		faces[fi] = tex
		if rf.TintIndex != nil {
			tints[fi] = *rf.TintIndex
		}
	}
	return BlockModel{
		Template: "cube", Faces: rotateFaceRefs(faces, xDeg, yDeg), FaceTint: rotateFaceTints(tints, xDeg, yDeg),
		Solid: true, Key: chainKey(info, "cube", xDeg, yDeg),
	}, true
}
func rotateFaceTints(tints [6]int, xDeg, yDeg int) [6]int {
	if normDeg(xDeg) == 0 && normDeg(yDeg) == 0 {
		return tints
	}
	out := noFaceTints()
	for i := range 6 {
		if tints[i] < 0 {
			continue
		}
		d := faceDirs[i]
		if xDeg != 0 {
			d = rotateXBlock(d, float64(xDeg))
		}
		if yDeg != 0 {
			d = rotateYMC(d, float64(yDeg))
		}
		out[dirFaceIndex(d)] = tints[i]
	}
	return out
}
func (s *Store) resolveDef(ns, block string, props map[string]string, variant variantDef) (BlockModel, bool) {
	modelRef := variant.Model
	if modelRef == "" {
		modelRef = ns + ":block/" + block
	}
	xDeg, yDeg := variant.X, variant.Y
	info := s.buildChain(modelRef, ns, 0, map[string]bool{})
	if info.hasElements {
		if m, ok := s.fullCubeModel(info, xDeg, yDeg); ok {
			return m, true
		}
		if quads := s.buildElementQuads(info, xDeg, yDeg); len(quads) > 0 {
			return BlockModel{Template: "quads", Quads: quads, Key: chainKey(info, "quads", xDeg, yDeg)}, true
		}
	}
	if ns == "minecraft" && !info.hasElements && info.template == "" && info.hasModel {
		return BlockModel{}, false
	}
	faces, ok := s.canonicalFaces(info)
	if !ok || (faces.template == "cross" && faces.faces[0] == "") {
		if guess := s.guessTexture(ns, block); guess != "" {
			faces = resolvedFaces{faces: [6]string{guess, guess, guess, guess, guess, guess}, template: "cube", solid: true}
			ok = true
		} else if !ok {
			return BlockModel{}, false
		}
	}
	if faces.template == "cross" {
		tex := faces.faces[0]
		if tex == "" {
			tex = s.guessTexture(ns, block)
		}
		if tex == "" {
			return BlockModel{}, false
		}
		return BlockModel{Template: "cross", Quads: crossQuads(tex), Key: chainKey(info, "cross", xDeg, yDeg)}, true
	}
	rotated := rotateFaceRefs(faces.faces, xDeg, yDeg)
	if end := faces.endRef; end != "" {
		if axis, ok := props["axis"]; ok {
			side := faces.sideRef
			if side == "" {
				side = end
			}
			for i := range 6 {
				rotated[i] = side
			}
			switch axis {
			case "x":
				rotated[0], rotated[1] = end, end
			case "z":
				rotated[4], rotated[5] = end, end
			default:
				rotated[2], rotated[3] = end, end
			}
		}
	}
	if front := faces.frontRef; front != "" {
		if facing, ok := props["facing"]; ok {
			if fi, valid := facingFace(facing); valid {
				side := faces.sideRef
				if side == "" {
					side = front
				}
				for _, hi := range []int{0, 1, 4, 5} {
					rotated[hi] = side
				}
				rotated[fi] = front
			}
		}
	}
	first := ""
	for _, f := range rotated {
		if f != "" {
			first = f
			break
		}
	}
	if first == "" {
		guess := s.guessTexture(ns, block)
		if guess == "" {
			return BlockModel{}, false
		}
		first = guess
		faces.solid = true
	}
	for i := range 6 {
		if rotated[i] == "" {
			rotated[i] = first
		}
	}
	return BlockModel{Template: "cube", Faces: rotated, FaceTint: noFaceTints(), Solid: faces.solid, Key: chainKey(info, "cube", xDeg, yDeg)}, true
}
func facingFace(facing string) (int, bool) {
	switch facing {
	case "north":
		return 5, true
	case "south":
		return 4, true
	case "east":
		return 0, true
	case "west":
		return 1, true
	case "up":
		return 2, true
	case "down":
		return 3, true
	}
	return 0, false
}
func chainKey(info chainInfo, template string, xDeg, yDeg int) string {
	base := info.modelRef
	if len(info.chain) > 1 {
		base = strings.Join(info.chain, ">")
	}
	return base + "|" + template + "|" + itoaSmall(normDeg(xDeg)) + "," + itoaSmall(normDeg(yDeg))
}
func itoaSmall(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
func (s *Store) guessTexture(ns, block string) string {
	if s == nil {
		return ""
	}
	for _, p := range []string{"block/" + block, block, "block/" + block + "_side", "blocks/" + block, "item/" + block} {
		ref := ns + ":" + p
		if _, ok := s.textures[ref]; ok {
			return ref
		}
	}
	prefix := ns + ":"
	var fuzzy []string
	for ref := range s.textures {
		if !strings.HasPrefix(ref, prefix) {
			continue
		}
		_, path := splitRef(ref)
		base := path
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		if base == block+"_side" || strings.HasPrefix(base, block+"_") {
			fuzzy = append(fuzzy, ref)
		}
	}
	sort.Slice(fuzzy, func(i, j int) bool {
		if len(fuzzy[i]) != len(fuzzy[j]) {
			return len(fuzzy[i]) < len(fuzzy[j])
		}
		return fuzzy[i] < fuzzy[j]
	})
	if len(fuzzy) == 0 {
		return ""
	}
	return fuzzy[0]
}
