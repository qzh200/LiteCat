package modres

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"strconv"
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
	var b strings.Builder
	b.WriteString(ns + ":" + block)
	for _, k := range sortedKeys(props) {
		b.WriteString("|" + k + "=" + props[k])
	}
	return b.String()
}

type variantDef struct {
	Model string `json:"model"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}
type blockState struct {
	Variants  map[string]json.RawMessage `json:"variants"`
	Multipart []multipartPart            `json:"multipart"`
}
type multipartPart struct {
	When  json.RawMessage `json:"when"`
	Apply json.RawMessage `json:"apply"`
}

func selectVariant(data []byte, props map[string]string) []variantDef {
	var bs blockState
	if json.Unmarshal(data, &bs) != nil {
		return nil
	}
	if len(bs.Variants) > 0 {
		var best variantDef
		bestIdx, bestMismatch, bestMatch, bestConds := -1, 0, 0, 0
		for _, key := range sortedKeys(bs.Variants) {
			conds := parseVariantKey(key)
			mismatch, match := 0, 0
			for k, want := range conds {
				if got, ok := props[k]; ok && got == want {
					match++
				} else if ok {
					mismatch++
				}
			}
			def, found := parseApply(bs.Variants[key])
			if !found {
				continue
			}
			if bestIdx == -1 || mismatch < bestMismatch ||
				mismatch == bestMismatch && (match > bestMatch || match == bestMatch && len(conds) < bestConds) {
				bestIdx, bestMismatch, bestMatch, bestConds = 0, mismatch, match, len(conds)
				best = def
			}
		}
		if bestIdx >= 0 {
			return []variantDef{best}
		}
		return nil
	}
	var matched []variantDef
	for i := range bs.Multipart {
		part := &bs.Multipart[i]
		if def, found := parseApply(part.Apply); found && (len(part.When) == 0 || matchWhen(part.When, props)) {
			matched = append(matched, def)
		}
	}
	return matched
}
func parseApply(raw json.RawMessage) (variantDef, bool) {
	if len(raw) == 0 {
		return variantDef{}, false
	}
	var one variantDef
	if json.Unmarshal(raw, &one) == nil && one.Model != "" {
		return one, true
	}
	var list []variantDef
	if json.Unmarshal(raw, &list) == nil {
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
	for part := range strings.SplitSeq(key, ",") {
		if k, v, ok := strings.Cut(strings.TrimSpace(part), "="); ok {
			out[k] = v
		}
	}
	return out
}
func matchWhen(raw json.RawMessage, props map[string]string) bool {
	var cond string
	if json.Unmarshal(raw, &cond) == nil {
		return matchCond(cond, props)
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return false
	}
	for _, group := range []string{"OR", "AND"} {
		if g, ok := obj[group]; ok {
			var list []json.RawMessage
			if json.Unmarshal(g, &list) != nil {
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
		got, ok := props[k]
		if !ok {
			return false
		}
		var want string
		if json.Unmarshal(rawVal, &want) == nil {
			if !matchAny(got, want) {
				return false
			}
			continue
		}
		var list []string
		if json.Unmarshal(rawVal, &list) != nil || !slices.Contains(list, got) {
			return false
		}
	}
	return len(obj) > 0
}
func matchAny(got, spec string) bool {
	for w := range strings.SplitSeq(spec, "|") {
		if got == strings.TrimSpace(w) {
			return true
		}
	}
	return false
}
func matchCond(cond string, props map[string]string) bool {
	for part := range strings.SplitSeq(cond, ",") {
		k, vraw, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if got, exists := props[k]; !exists || !matchAny(got, vraw) {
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
	if defaultNS == "" {
		defaultNS = ns
	}
	info := chainInfo{rootNS: defaultNS, modelRef: ref, chain: []string{ref}, textures: map[string]string{}}
	if seen[ref] || depth > 12 {
		return info
	}
	seen[ref] = true
	data, ok := s.models[ref]
	if !ok {
		info.template, _ = builtinTemplate(ref)
		return info
	}
	var def rawModel
	if json.Unmarshal(data, &def) != nil {
		return info
	}
	if def.Parent != "" {
		info = s.buildChain(normalizeModelRef(def.Parent, ns), ns, depth+1, seen)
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
	return cmp.Or(ns, "minecraft") + ":" + ref
}
func normalizeTextureValue(v, ns string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.HasPrefix(v, "#") || strings.ContainsRune(v, ':') {
		return v
	}
	return cmp.Or(ns, "minecraft") + ":" + v
}

var builtinTemplates = func() map[string]string {
	m := map[string]string{}
	add := func(tpl, names string) {
		for _, n := range strings.Fields(names) {
			m[n] = tpl
		}
	}
	add("cube_all", "cube_all cube_mirrored_all leaves")
	add("cube", "cube")
	add("cube_column", "cube_column")
	add("cube_column_horizontal", "cube_column_horizontal")
	add("cube_bottom_top", "cube_bottom_top")
	add("orientable", "orientable orientable_with_bottom orientable_with_tall_bottom cube_north_directional cube_directional")
	add("cross", "cross cross_emissive tinted_cross crop")
	add("shape_bottom_top", "slab stairs inner_stairs outer_stairs trapdoor_open trapdoor_bottom trapdoor_top "+
		"door_bottom_left door_bottom_right door_top_left door_top_right "+
		"door_bottom_left_open door_bottom_right_open door_top_left_open door_top_right_open door_bottom door_top")
	add("shape_all", "fence_side fence_post fence_inventory fence_gate fence_gate_open fence_gate_wall "+
		"fence_gate_wall_open wall_side wall_post wall_side_tall wall_post_tall wall_inventory button "+
		"button_pressed pressure_plate_up pressure_plate_down rail rail_flat rail_raised_ne rail_raised_sw "+
		"rail_curved rail_detector rail_detector_raised_ne rail_detector_raised_sw rail_golden "+
		"rail_golden_raised_ne rail_golden_raised_sw rail_activator rail_activator_raised_ne rail_activator_raised_sw")
	return m
}()

func builtinTemplate(ref string) (string, bool) {
	ns, path := splitRef(ref)
	if ns != "minecraft" {
		return "", false
	}
	tpl, ok := builtinTemplates[strings.TrimPrefix(path, "block/")]
	return tpl, ok
}

type resolvedFaces struct {
	faces                     [6]string
	endRef, sideRef, frontRef string
	template                  string
	solid                     bool
}

func uniformFaces(v string) [6]string { return [6]string{v, v, v, v, v, v} }

func (s *Store) canonicalFaces(info chainInfo) (resolvedFaces, bool) {
	texKey := func(keys ...string) string {
		for _, k := range keys {
			if v := resolveTextureValue(info.textures[k], info.textures, info.rootNS); v != "" {
				return v
			}
		}
		return ""
	}
	uniformKeys := func(keys ...string) [6]string { return uniformFaces(texKey(keys...)) }
	out := resolvedFaces{}
	switch info.template {
	case "cube_all":
		out.faces, out.template, out.solid = uniformKeys("all", "particle", "texture", "side", "top"), "cube", true
	case "cube":
		side := texKey("side", "all", "particle", "texture")
		sd := func(k string) string { return texKey(k, "side", "all", "particle", "texture") }
		out.faces = [6]string{sd("east"), sd("west"), texKey("up", "top", "side", "all", "particle", "texture"),
			texKey("down", "bottom", "side", "all", "particle", "texture"), sd("south"), texKey("north", "front", "side", "all", "particle", "texture")}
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
		out.faces, out.frontRef, out.sideRef, out.template, out.solid = [6]string{side, side, top, bottom, side, front}, front, side, "cube", true
	case "cross":
		out.faces, out.template = uniformKeys("particle", "all", "cross", "texture", "side", "top", "bottom"), "cross"
	case "shape_all":
		out.faces, out.template = uniformKeys("side", "texture", "all", "planks", "particle", "top", "bottom"), "cube"
	default:
		switch {
		case info.textures["all"] != "":
			out.faces, out.template, out.solid = uniformKeys("all", "particle", "texture", "side"), "cube", true
		case info.textures["front"] != "":
			sd := func(k string) string { return texKey(k, "side", "all") }
			out = resolvedFaces{
				faces: [6]string{sd("east"), sd("west"), texKey("up", "top", "side", "all"),
					texKey("down", "bottom", "top", "side", "all"), sd("south"), texKey("front", "side", "all")},
				frontRef: texKey("front", "north", "side", "all"), sideRef: texKey("side", "all"), template: "cube", solid: true,
			}
		case info.textures["top"] != "":
			side := texKey("side", "all")
			out.faces = [6]string{side, side, texKey("top", "up", "all"), texKey("bottom", "down", "side", "all"), side, side}
			out.template, out.solid = "cube", true
		case info.textures["side"] != "":
			out.faces, out.template, out.solid = uniformKeys("side", "all", "particle", "texture"), "cube", true
		default:
			for _, k := range sortedKeys(info.textures) {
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
	return out, out.template != ""
}
func resolveTextureValue(raw string, textures map[string]string, defaultNS string) string {
	v := strings.TrimSpace(raw)
	for range 8 {
		if v == "" {
			return ""
		}
		if strings.HasPrefix(v, "#") {
			v = strings.TrimSpace(textures[v[1:]])
			continue
		}
		if !strings.ContainsRune(v, ':') {
			v = cmp.Or(defaultNS, "minecraft") + ":" + v
		}
		return v
	}
	return ""
}

var faceDirs = [6][3]float64{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}
var faceIndexNames = [...]string{"east", "west", "up", "down", "south", "north"}
var axisDims = map[string][2]int{"x": {1, 2}, "y": {0, 2}, "z": {0, 1}}
var axisFaces = map[string][2]int{"x": {0, 1}, "y": {2, 3}, "z": {4, 5}}

func dirFaceIndex(d [3]float64) int {
	best, bestVal := 0, 0.0
	for i := range 6 {
		if v := d[0]*faceDirs[i][0] + d[1]*faceDirs[i][1] + d[2]*faceDirs[i][2]; i == 0 || v > bestVal {
			best, bestVal = i, v
		}
	}
	return best
}
func rotateVec(v [3]float64, deg float64, dims [2]int) [3]float64 {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	x, y := v[dims[0]], v[dims[1]]
	v[dims[0]], v[dims[1]] = x*c-y*s, x*s+y*c
	return v
}
func rotateBy(v [3]float64, xDeg, yDeg int) [3]float64 {
	if xDeg != 0 {
		v = rotateVec(v, -float64(xDeg), axisDims["x"])
	}
	if yDeg != 0 {
		v = rotateVec(v, float64(yDeg), axisDims["y"])
	}
	return v
}
func faceRotateIndex(i, xDeg, yDeg int) int {
	return dirFaceIndex(rotateBy(faceDirs[i], xDeg, yDeg))
}
func rotateFaceRefs(faces [6]string, xDeg, yDeg int) [6]string {
	if normDeg(xDeg) == 0 && normDeg(yDeg) == 0 {
		return faces
	}
	out := [6]string{}
	for i := range 6 {
		if faces[i] != "" {
			out[faceRotateIndex(i, xDeg, yDeg)] = faces[i]
		}
	}
	return out
}
func rotateBlockPoint(p [3]float64, xDeg, yDeg int) [3]float64 {
	if normDeg(xDeg) == 0 && normDeg(yDeg) == 0 {
		return p
	}
	v := rotateBy([3]float64{p[0] - 0.5, p[1] - 0.5, p[2] - 0.5}, xDeg, yDeg)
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
	if dims, ok := axisDims[strings.ToLower(axis)]; ok {
		v = rotateVec(v, deg, dims)
	}
	return [3]float64{v[0] + origin[0], v[1] + origin[1], v[2] + origin[2]}
}
func (s *Store) buildElementQuads(info chainInfo, xDeg, yDeg int) []Quad {
	var quads []Quad
	for _, el := range info.elements {
		from, to := el.From, el.To
		for i := range 3 {
			from[i], to[i] = min(from[i], to[i]), max(from[i], to[i])
		}
		closed := len(el.Faces) == 6
		for _, faceName := range sortedKeys(el.Faces) {
			rf := el.Faces[faceName]
			tex := resolveTextureValue(rf.Texture, info.textures, info.rootNS)
			if tex == "" {
				continue
			}
			pts := elementFaceCorners(from, to, faceName)
			uv, hasUV := defaultFaceUV(from, to, faceName), s.vanilla
			if len(rf.UV) == 4 {
				copy(uv[:], rf.UV)
				hasUV = true
			}
			for i := range 4 {
				p := pts[i]
				if r := el.Rotation; r != nil && r.Angle != 0 {
					if r.Rescale {
						p = rescaleElementPoint(p, r.Origin, r.Axis, r.Angle)
					}
					p = rotateElementPoint(p, r.Origin, r.Axis, r.Angle)
				}
				pts[i] = rotateBlockPoint([3]float64{p[0] / 16, p[1] / 16, p[2] / 16}, xDeg, yDeg)
			}
			_, hasOpposite := el.Faces[oppositeFace[faceName]]
			q := Quad{Pts: pts, Tex: tex, TwoSided: !hasOpposite, Face: faceNameIndex(faceName), TintIndex: -1, Closed: closed}
			if rf.TintIndex != nil {
				q.TintIndex = *rf.TintIndex
			}
			if hasUV {
				q.HasUV = true
				q.UV = [4]float64{min(uv[0], uv[2]), min(uv[1], uv[3]), max(uv[0], uv[2]), max(uv[1], uv[3])}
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

func faceNameIndex(name string) int { return slices.Index(faceIndexNames[:], name) }
func rescaleElementPoint(p, origin [3]float64, axis string, deg float64) [3]float64 {
	c := math.Abs(math.Cos(deg * math.Pi / 180))
	if c < 1e-6 || math.Abs(c-1) < 1e-9 {
		return p
	}
	k := 1 / c
	v := [3]float64{p[0] - origin[0], p[1] - origin[1], p[2] - origin[2]}
	if dims, ok := axisDims[strings.ToLower(axis)]; ok {
		v[dims[0]] *= k
		v[dims[1]] *= k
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
	defs := selectVariant(s.states[ns+":"+block], props)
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
	keys := make([]string, len(parts))
	for i, part := range parts {
		keys[i] = part.Key
		if len(part.Quads) > 0 {
			quads = append(quads, part.Quads...)
			continue
		}
		if part.Template == "cube" {
			for fi := range 6 {
				if part.Faces[fi] == "" {
					continue
				}
				pts := elementFaceCorners([3]float64{}, [3]float64{1, 1, 1}, faceIndexNames[fi])
				quads = append(quads, Quad{Pts: pts, Tex: part.Faces[fi], Face: fi, TintIndex: part.FaceTint[fi]})
			}
		}
	}
	return BlockModel{Template: "quads", Quads: quads, Key: strings.Join(keys, "+")}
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
		if !(el.From[i] == 0 && el.To[i] == 16 || el.From[i] == 16 && el.To[i] == 0) {
			return BlockModel{}, false
		}
	}
	if len(el.Faces) != 6 {
		return BlockModel{}, false
	}
	faces, tints := [6]string{}, noFaceTints()
	for name, rf := range el.Faces {
		if (len(rf.UV) == 4 && (rf.UV[0] != 0 || rf.UV[1] != 0 || rf.UV[2] != 16 || rf.UV[3] != 16)) || rf.Rotation != 0 {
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
		if tints[i] >= 0 {
			out[faceRotateIndex(i, xDeg, yDeg)] = tints[i]
		}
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
	if !ok || faces.template == "cross" && faces.faces[0] == "" {
		guess := s.guessTexture(ns, block)
		if guess == "" {
			return BlockModel{}, false
		}
		faces = resolvedFaces{faces: uniformFaces(guess), template: "cube", solid: true}
	}
	if faces.template == "cross" {
		return BlockModel{Template: "cross", Quads: crossQuads(faces.faces[0]), Key: chainKey(info, "cross", xDeg, yDeg)}, true
	}
	rotated := rotateFaceRefs(faces.faces, xDeg, yDeg)
	if end := faces.endRef; end != "" {
		if axis, ok := props["axis"]; ok {
			rotated = uniformFaces(cmp.Or(faces.sideRef, end))
			pair, ok := axisFaces[axis]
			if !ok {
				pair = axisFaces["y"]
			}
			rotated[pair[0]], rotated[pair[1]] = end, end
		}
	}
	if front := faces.frontRef; front != "" {
		if fi := faceNameIndex(props["facing"]); fi >= 0 {
			side := cmp.Or(faces.sideRef, front)
			rotated[0], rotated[1], rotated[4], rotated[5] = side, side, side, side
			rotated[fi] = front
		}
	}
	first := cmp.Or(rotated[:]...)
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
func chainKey(info chainInfo, template string, xDeg, yDeg int) string {
	base := info.modelRef
	if len(info.chain) > 1 {
		base = strings.Join(info.chain, ">")
	}
	return base + "|" + template + "|" + strconv.Itoa(normDeg(xDeg)) + "," + strconv.Itoa(normDeg(yDeg))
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
	var fuzzy []string
	for ref := range s.textures {
		if !strings.HasPrefix(ref, ns+":") {
			continue
		}
		_, path := splitRef(ref)
		base := path[strings.LastIndexByte(path, '/')+1:]
		if base == block+"_side" || strings.HasPrefix(base, block+"_") {
			fuzzy = append(fuzzy, ref)
		}
	}
	slices.SortFunc(fuzzy, func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
	if len(fuzzy) == 0 {
		return ""
	}
	return fuzzy[0]
}
