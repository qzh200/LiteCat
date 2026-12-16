package formats

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"litecat/internal/model"
	"litecat/internal/nbt"
	"maps"
	"math"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

func decodeSignEntities(list nbt.Value, region *model.Region) {
	items, _ := list.AsList()
	for _, item := range items {
		id, sign := decodeSignEntity(item)
		pos, ok := entityPos(item)
		if region == nil || sign == nil || !ok || !region.InBounds(pos.X, pos.Y, pos.Z) {
			continue
		}
		region.SetBlockEntity(pos.X, pos.Y, pos.Z, &model.BlockEntity{ID: id, Sign: sign})
	}
}
func entityPos(node nbt.Value) (model.Vec3, bool) {
	p, ok := rvc(node)
	q, ok2 := readVec3List(node.Get("Pos"))
	return pick(ok, p, q), ok || ok2
}
func decodeSignEntity(node nbt.Value) (string, *model.SignData) {
	id := stringOr(node.Get("id"), "")
	id = pick(id == "", stringOr(node.Get("Id"), ""), id)
	inner := node
	if nb, ok := node.Lookup("NBT"); ok && nb.Type == nbt.TagCompound {
		inner = nb
		id = pick(id == "", stringOr(nb.Get("id"), ""), id)
	}
	sign := decodeSignData(inner)
	return pick(sign == nil, "", pick(id == "" || strings.EqualFold(id, "sign"), "minecraft:sign", id)), sign
}
func decodeSignData(node nbt.Value) *model.SignData {
	front, hasFront := decodeSignFace(node, "front_text", true)
	back, hasBack := decodeSignFace(node, "back_text", false)
	black := model.SignText{Color: "black"}
	return pick(hasFront || hasBack, &model.SignData{Front: pick(hasFront, front, black), Back: pick(hasBack, back, black), Waxed: int32Or(node.Get("is_waxed"), 0) != 0}, (*model.SignData)(nil))
}
func colorOr(v nbt.Value, key string) string { return colorOrStr(stringOr(v.Get(key), "black")) }
func colorOrStr(c string) string             { return pick(c != "", c, "black") }
func glowByte(b bool) int8                   { return pick(b, int8(1), int8(0)) }
func decodeSignFace(node nbt.Value, key string, allowLegacy bool) (model.SignText, bool) {
	if face, ok := node.Lookup(key); ok && face.Type == nbt.TagCompound {
		out := model.SignText{Color: colorOr(face, "color")}
		if list, ok := face.Get("messages").AsList(); ok {
			for i := range min(4, len(list)) {
				out.Lines[i] = stringOr(list[i], "")
			}
		}
		out.Glowing = int32Or(face.Get("has_glowing_text"), 0) != 0
		return out, true
	}
	if !allowLegacy || !(node.Has("Text1") || node.Has("Text2") || node.Has("Text3") || node.Has("Text4")) {
		return model.SignText{}, false
	}
	return model.SignText{Color: colorOr(node, "Color"), Lines: [4]string{stringOr(node.Get("Text1"), ""), stringOr(node.Get("Text2"), ""), stringOr(node.Get("Text3"), ""), stringOr(node.Get("Text4"), "")}, Glowing: int32Or(node.Get("GlowingText"), 0) != 0}, true
}
func encodeSignFace(face model.SignText) nbt.Value {
	return nbt.NewCompound(ent("messages", nbt.NewList(nbt.TagString, []nbt.Value{nbt.NewString(face.Lines[0]), nbt.NewString(face.Lines[1]), nbt.NewString(face.Lines[2]), nbt.NewString(face.Lines[3])})), eStr("color", colorOrStr(face.Color)), eByte("has_glowing_text", glowByte(face.Glowing)))
}
func encodeSignCompound(id string, sign *model.SignData) nbt.Value {
	id = pick(id == "", "minecraft:sign", id)
	return nbt.NewCompound(eStr("id", id), eByte("is_waxed", glowByte(sign.Waxed)), ent("front_text", encodeSignFace(sign.Front)), ent("back_text", encodeSignFace(sign.Back)))
}
func legacyLine(s string) string { return pick(strings.TrimSpace(s) != "", s, `{"text":""}`) }
func encodeLegacySignCompound(sign *model.SignData) nbt.Value {
	f := sign.Front
	return nbt.NewCompound(eStr("id", "Sign"), eStr("Text1", legacyLine(f.Lines[0])), eStr("Text2", legacyLine(f.Lines[1])), eStr("Text3", legacyLine(f.Lines[2])), eStr("Text4", legacyLine(f.Lines[3])), eStr("Color", colorOrStr(f.Color)), eByte("GlowingText", glowByte(f.Glowing)))
}
func addIssue(dst *[]string, ok bool, f string, a ...any) {
	if ok {
		*dst = append(*dst, fmt.Sprintf(f, a...))
	}
}

type signEntityEntry struct {
	Pos    model.Vec3
	Entity *model.BlockEntity
}

func sortedSignEntities(region *model.Region) []signEntityEntry {
	if region == nil || len(region.BlockEntities) == 0 {
		return nil
	}
	out := make([]signEntityEntry, 0, len(region.BlockEntities))
	for pos, e := range region.BlockEntities {
		if e == nil || e.Sign == nil || !region.InBounds(pos.X, pos.Y, pos.Z) || !isSignState(region.StateAt(pos.X, pos.Y, pos.Z)) {
			continue
		}
		out = append(out, signEntityEntry{Pos: pos, Entity: e})
	}
	slices.SortFunc(out, func(a, b signEntityEntry) int {
		return cmp.Or(cmp.Compare(a.Pos.Y, b.Pos.Y), cmp.Compare(a.Pos.Z, b.Pos.Z), cmp.Compare(a.Pos.X, b.Pos.X))
	})
	return out
}
func isSignState(st model.BlockState) bool { return strings.Contains(strings.ToLower(st.Name), "sign") }
func decodeSignHolders(region *model.Region, holders []nbt.Value, keys ...string) {
	for _, h := range holders {
		for _, k := range keys {
			if v, ok := h.Lookup(k); ok {
				decodeSignEntities(v, region)
			}
		}
	}
}

func firstListIn(holders []nbt.Value, keys ...string) (nbt.Value, bool) {
	for _, h := range holders {
		if v, ok := firstOf(h, keys...); ok && v.Type == nbt.TagList {
			return v, true
		}
	}
	return nbt.Value{}, false
}
func decodeDirectEntities(listVal nbt.Value, region *model.Region) []string {
	items, ok := listVal.AsList()
	if !ok || len(items) == 0 {
		return nil
	}
	skipped := 0
	for _, item := range items {
		if item.Type != nbt.TagCompound {
			skipped++
			continue
		}
		pos, hasPos := readVec3Doubles(item.Get("Pos"))
		if !hasPos {
			pos, hasPos = readVec3Doubles(item.Get("pos"))
		}
		if !hasPos {
			if bp, ok := readVec3List(item.Get("blockPos")); ok {
				pos, hasPos = [3]float64{float64(bp.X), float64(bp.Y), float64(bp.Z)}, true
			}
		}
		e := newEntity(stringOr(item.Get("id"), stringOr(item.Get("Id"), "")), pos, item)
		if !hasPos || e == nil {
			skipped++
			continue
		}
		appendEntity(region, e)
	}
	return entityIssues(skipped)
}
func decodeSchemEntities(holders []nbt.Value, region *model.Region) []string {
	listVal, ok := firstListIn(holders, "Entities", "entities")
	if !ok {
		return nil
	}
	items, _ := listVal.AsList()
	skipped := 0
	for _, item := range items {
		if item.Type != nbt.TagCompound {
			skipped++
			continue
		}
		id := stringOr(item.Get("Id"), stringOr(item.Get("id"), ""))
		pos, hasPos := readVec3Doubles(item.Get("Pos"))
		if !hasPos {
			pos, hasPos = readVec3Doubles(item.Get("pos"))
		}
		var payload nbt.Value
		if d, ok := item.Lookup("Data"); ok {
			switch d.Type {
			case nbt.TagCompound:
				payload = d
			case nbt.TagByteArray:
				payload, _ = decodeEntityPayload(d.Bytes)
			}
		}
		if payload.Type != nbt.TagCompound {
			if nb, ok := item.Lookup("NBT"); ok && nb.Type == nbt.TagCompound {
				payload = nb
			}
		}
		if !hasPos && payload.Type == nbt.TagCompound {
			pos, hasPos = readVec3Doubles(payload.Get("Pos"))
		}
		e := newEntity(id, pos, payload)
		if !hasPos || e == nil {
			skipped++
			continue
		}
		appendEntity(region, e)
	}
	return entityIssues(skipped)
}
func decodeStructureEntities(container nbt.Value, region *model.Region) []string {
	items, ok := container.Get("entities").AsList()
	if !ok || len(items) == 0 {
		return nil
	}
	skipped := 0
	for _, item := range items {
		if item.Type != nbt.TagCompound {
			skipped++
			continue
		}
		var payload nbt.Value
		if nb, ok := item.Lookup("nbt"); ok && nb.Type == nbt.TagCompound {
			payload = nb
		}
		pos, hasPos := readVec3Doubles(item.Get("pos"))
		if !hasPos {
			if bp, ok := readVec3List(item.Get("blockPos")); ok {
				pos, hasPos = [3]float64{float64(bp.X), float64(bp.Y), float64(bp.Z)}, true
			}
		}
		if !hasPos && payload.Type == nbt.TagCompound {
			pos, hasPos = readVec3Doubles(payload.Get("Pos"))
		}
		id := stringOr(payload.Get("id"), stringOr(item.Get("id"), stringOr(item.Get("Id"), "")))
		e := newEntity(id, pos, payload)
		if !hasPos || e == nil {
			skipped++
			continue
		}
		appendEntity(region, e)
	}
	return entityIssues(skipped)
}
func encodeRegionEntities(region *model.Region) []nbt.Value {
	if region == nil {
		return nil
	}
	out := make([]nbt.Value, 0, len(region.Entities))
	for _, e := range region.Entities {
		if e != nil {
			out = append(out, entityPayload(e))
		}
	}
	return out
}

func readVec3Doubles(v nbt.Value) ([3]float64, bool) {
	var out [3]float64
	list, ok := v.AsList()
	if !ok || len(list) < 3 {
		return out, false
	}
	for i := range 3 {
		if f, ok := list[i].AsFloat64(); ok {
			out[i] = f
		} else if n, ok := list[i].AsInt64(); ok {
			out[i] = float64(n)
		} else {
			return out, false
		}
	}
	return out, true
}
func writeVec3Doubles(p [3]float64) nbt.Value {
	return nbt.NewList(nbt.TagDouble, []nbt.Value{nbt.NewDouble(p[0]), nbt.NewDouble(p[1]), nbt.NewDouble(p[2])})
}
func floorVec3(p [3]float64) model.Vec3 {
	return model.Vec3{X: int(math.Floor(p[0])), Y: int(math.Floor(p[1])), Z: int(math.Floor(p[2]))}
}
func decodeEntityPayload(data []byte) (nbt.Value, bool) {
	if len(data) == 0 {
		return nbt.Value{}, false
	}
	v, _, _, err := nbt.DecodeAny(data)
	if err != nil || v.Type != nbt.TagCompound {
		return nbt.Value{}, false
	}
	return v, true
}
func newEntity(id string, pos [3]float64, payload nbt.Value) *model.Entity {
	payload = payload.Clone()
	if payload.Type != nbt.TagCompound {
		payload = nbt.NewCompound()
	}
	if id = model.CanonicalEntityID(id); id == "" {
		id = model.CanonicalEntityID(stringOr(payload.Get("id"), stringOr(payload.Get("Id"), "")))
	}
	if id == "" {
		return nil
	}
	payload.Set("id", nbt.NewString(id))
	payload.Set("Pos", writeVec3Doubles(pos))
	data, err := nbt.Encode("", payload)
	if err != nil {
		return nil
	}
	e := &model.Entity{ID: id, Pos: pos, Data: data}
	if list, ok := payload.Get("Rotation").AsList(); ok && len(list) >= 2 {
		yaw, okYaw := list[0].AsFloat64()
		pitch, okPitch := list[1].AsFloat64()
		if okYaw && okPitch {
			e.Rotation, e.RotationSet = [2]float32{float32(yaw), float32(pitch)}, true
		}
	}
	return e
}
func entityPayload(e *model.Entity) nbt.Value {
	payload, ok := decodeEntityPayload(e.Data)
	if !ok {
		payload = nbt.NewCompound()
	}
	id := model.CanonicalEntityID(e.ID)
	if id == "" {
		id = model.CanonicalEntityID(stringOr(payload.Get("id"), ""))
	}
	if id != "" {
		payload.Set("id", nbt.NewString(id))
	}
	payload.Set("Pos", writeVec3Doubles(e.Pos))
	if e.RotationSet {
		payload.Set("Rotation", nbt.NewList(nbt.TagFloat, []nbt.Value{nbt.NewFloat(e.Rotation[0]), nbt.NewFloat(e.Rotation[1])}))
	}
	return payload
}
func appendEntity(region *model.Region, e *model.Entity) {
	if region != nil && e != nil {
		region.Entities = append(region.Entities, e)
	}
}
func entityIssues(skipped int) []string {
	return pick(skipped == 0, []string(nil), []string{fmt.Sprintf("跳过 %d 个缺少位置或 ID 的实体", skipped)})
}

type EncodeResult struct {
	Data     []byte
	Warnings []string
}

func ent(n string, v nbt.Value) nbt.Entry { return nbt.Entry{Name: n, Value: v} }
func eInt(n string, v int32) nbt.Entry    { return ent(n, nbt.NewInt(v)) }
func eStr(n, v string) nbt.Entry          { return ent(n, nbt.NewString(v)) }
func eLong(n string, v int64) nbt.Entry   { return ent(n, nbt.NewLong(v)) }
func eByte(n string, v int8) nbt.Entry    { return ent(n, nbt.NewByte(v)) }
func eShort(n string, v int16) nbt.Entry  { return ent(n, nbt.NewShort(v)) }
func pick[T any](ok bool, a, b T) T {
	if ok {
		return a
	}
	return b
}
func isStruct(n nbt.Value) bool { return n.Has("size") && n.Has("palette") && n.Has("blocks") }

var propFormat = [...]func(nbt.Value) string{func(nbt.Value) string { return "" }, func(v nbt.Value) string { return fmt.Sprintf("%d", v.Int) }, func(v nbt.Value) string { return fmt.Sprintf("%d", v.Int) }, func(v nbt.Value) string { return fmt.Sprintf("%d", v.Int) }, func(v nbt.Value) string { return fmt.Sprintf("%d", v.Int) }, func(v nbt.Value) string { return fmt.Sprintf("%g", v.Float) }, func(v nbt.Value) string { return fmt.Sprintf("%g", v.Float) }, func(nbt.Value) string { return "" }, func(v nbt.Value) string { return v.Str }, func(nbt.Value) string { return "" }, func(nbt.Value) string { return "" }, func(nbt.Value) string { return "" }, func(nbt.Value) string { return "" }}

func clampInvalid(indices []uint32, n int) int {
	bad := 0
	for i, idx := range indices {
		if int(idx) >= n {
			indices[i] = 0
			bad++
		}
	}
	return bad
}

var blockFormats = map[nbt.Type]model.Format{nbt.TagCompound: model.FormatSchem, nbt.TagByteArray: model.FormatSchematic}
var decoders = map[model.Format]func(nbt.Value) (*model.Document, error){model.FormatLitematic: decodeLitematic, model.FormatSchem: decodeSchem, model.FormatSchematic: decodeSchematic, model.FormatNBT: decodeStructure}
var encoders = map[model.Format]func(*model.Document) (EncodeResult, error){model.FormatLitematic: encodeLitematic, model.FormatSchem: encodeSchem, model.FormatSchematic: encodeSchematic, model.FormatNBT: encodeStructure}

func Decode(data []byte, format model.Format) (*model.Document, error) {
	root, _, _, err := nbt.DecodeAny(data)
	if err != nil {
		return nil, fmt.Errorf("读取 NBT 失败: %w", err)
	}
	if root.Type != nbt.TagCompound {
		return nil, fmt.Errorf("NBT 根节点不是 Compound")
	}
	if format == "" {
		if format = detectFormat(root); format == "" {
			return nil, fmt.Errorf("无法识别的投影文件格式")
		}
	}
	dec := decoders[format]
	if dec == nil {
		return nil, fmt.Errorf("不支持的格式: %s", format)
	}
	doc, err := dec(root)
	if err != nil {
		return nil, err
	}
	doc.Format = format
	return doc, nil
}
func Encode(doc *model.Document, format model.Format) (EncodeResult, error) {
	if doc == nil {
		return EncodeResult{}, fmt.Errorf("文档为空")
	}
	enc := encoders[format]
	if enc == nil {
		return EncodeResult{}, fmt.Errorf("不支持的格式: %s", format)
	}
	return enc(doc)
}
func isComp(v nbt.Value) bool { return v.Type == nbt.TagCompound }
func detectFormat(root nbt.Value) model.Format {
	if _, ok := root.Get("Regions").AsCompound(); ok {
		return model.FormatLitematic
	}
	sub, _ := root.Lookup("Schematic")
	container := pick(isComp(sub) && !root.Has("Width"), sub, root)
	if blocks, ok := container.Lookup("Blocks"); ok && blockFormats[blocks.Type] != "" {
		return blockFormats[blocks.Type]
	}
	if container.Has("BlockData") || isComp(container.Get("Palette")) {
		return model.FormatSchem
	}
	if isStruct(container) || isStruct(root) {
		return model.FormatNBT
	}
	return ""
}
func read3(a, b, c nbt.Value) (model.Vec3, bool) {
	x, okx := a.AsInt()
	y, oky := b.AsInt()
	z, okz := c.AsInt()
	return model.Vec3{X: x, Y: y, Z: z}, okx && oky && okz
}
func rvc(v nbt.Value) (model.Vec3, bool) { return read3(v.Get("x"), v.Get("y"), v.Get("z")) }
func writeVec3Compound(v model.Vec3) nbt.Value {
	return nbt.NewCompound(eInt("x", int32(v.X)), eInt("y", int32(v.Y)), eInt("z", int32(v.Z)))
}
func readVec3List(v nbt.Value) (model.Vec3, bool) {
	if v.Type == nbt.TagIntArray {
		if len(v.Ints) != 3 {
			return model.Vec3{}, false
		}
		return model.Vec3{X: int(v.Ints[0]), Y: int(v.Ints[1]), Z: int(v.Ints[2])}, true
	}
	items, ok := v.AsList()
	if !ok || len(items) != 3 {
		return model.Vec3{}, false
	}
	return read3(items[0], items[1], items[2])
}
func writeVec3List(v model.Vec3) nbt.Value {
	return nbt.NewList(nbt.TagInt, []nbt.Value{nbt.NewInt(int32(v.X)), nbt.NewInt(int32(v.Y)), nbt.NewInt(int32(v.Z))})
}
func readProps(v nbt.Value) map[string]string {
	entries, ok := v.AsCompound()
	if !ok || len(entries) == 0 {
		return nil
	}
	props := make(map[string]string, len(entries))
	for _, e := range entries {
		props[e.Name] = propFormat[e.Value.Type](e.Value)
	}
	return props
}
func propsToNBT(props map[string]string) nbt.Value {
	keys := model.SortedKeys(props)
	entries := make([]nbt.Entry, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, eStr(k, props[k]))
	}
	return nbt.NewCompound(entries...)
}
func legacyExportWarnings(regions []*model.Region) []string {
	var names []string
	for _, r := range regions {
		for _, st := range r.Palette {
			if strings.HasPrefix(st.Name, "legacy:") && !slices.Contains(names, st.Name) {
				names = append(names, st.Name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > 5 {
		names = append(names[:5], fmt.Sprintf("… 共 %d 种", len(names)))
	}
	return []string{"旧版方块缺少现代映射，已按原样名称导出: " + strings.Join(names, ", ")}
}
func finish(root nbt.Value, name string, warnings []string) (EncodeResult, error) {
	data, err := nbt.EncodeAny(name, root, nbt.GZip)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Data: data, Warnings: warnings}, nil
}
func setPos(v *nbt.Value, p model.Vec3) {
	v.Set("x", nbt.NewInt(int32(p.X)))
	v.Set("y", nbt.NewInt(int32(p.Y)))
	v.Set("z", nbt.NewInt(int32(p.Z)))
}
func paletteList(palette []model.BlockState, airFallback bool) nbt.Value {
	items := make([]nbt.Value, 0, len(palette))
	for _, st := range palette {
		e := nbt.NewCompound(eStr("Name", pick(airFallback && st.Name == "", "minecraft:air", st.Name)))
		if len(st.Props) > 0 {
			e.Set("Properties", propsToNBT(st.Props))
		}
		items = append(items, e)
	}
	return nbt.NewList(nbt.TagCompound, items)
}
func paletteFromList(list []nbt.Value) ([]model.BlockState, int) {
	palette := make([]model.BlockState, 0, len(list))
	bad := 0
	for _, item := range list {
		if item.Type != nbt.TagCompound {
			bad++
		}
		name := stringOr(item.Get("Name"), "minecraft:air")
		palette = append(palette, model.BlockState{Name: pick(name != "", name, "minecraft:air"), Props: readProps(item.Get("Properties"))})
	}
	return palette, bad
}

type legacyDef struct {
	base     model.BlockState
	variants map[uint8]model.BlockState
}
type legacyKey struct {
	id   uint16
	meta uint8
	add  int16
}

func putIfAbsent[K comparable, V any](m map[K]V, k K, v V) {
	if _, ok := m[k]; !ok {
		m[k] = v
	}
}
func metaMap(n int, f func(int) model.BlockState) map[uint8]model.BlockState {
	m := make(map[uint8]model.BlockState, n)
	for i := range n {
		m[uint8(i)] = f(i)
	}
	return m
}

var legacyColors = strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black")
var legacyWoods = strings.Fields("oak spruce birch jungle acacia dark_oak")
var legacyDefs, legacyReverse = buildLegacyTables()

func legacyState(name string, kv ...string) model.BlockState {
	name = pick(strings.Contains(name, ":"), name, "minecraft:"+name)
	if len(kv) < 2 {
		return model.BlockState{Name: name}
	}
	props := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		props[kv[i]] = kv[i+1]
	}
	return model.BlockState{Name: name, Props: props}
}
func buildLegacyTables() (map[uint16]legacyDef, map[string]legacyKey) {
	defs := make(map[uint16]legacyDef)
	base := func(id uint16, st model.BlockState) { defs[id] = legacyDef{base: st} }
	vs := func(id uint16, m map[uint8]model.BlockState) { defs[id] = legacyDef{base: m[0], variants: m} }
	metaNames := func(id uint16, names ...string) {
		vs(id, metaMap(len(names), func(i int) model.BlockState { return legacyState(names[i]) }))
	}
	colors := func(id uint16, suffix string) {
		vs(id, metaMap(len(legacyColors), func(i int) model.BlockState { return legacyState(legacyColors[i] + "_" + suffix) }))
	}
	simple := map[uint16]string{
		0: "air", 2: "grass_block", 4: "cobblestone", 7: "bedrock", 8: "water", 9: "water", 10: "lava", 11: "lava", 13: "gravel", 14: "gold_ore", 15: "iron_ore", 16: "coal_ore", 20: "glass", 21: "lapis_ore", 22: "lapis_block", 23: "dispenser", 25: "note_block", 26: "red_bed", 27: "powered_rail", 28: "detector_rail", 29: "sticky_piston", 30: "cobweb", 32: "dead_bush", 33: "piston", 34: "piston_head", 36: "moving_piston", 37: "dandelion", 39: "brown_mushroom", 40: "red_mushroom",
		41: "gold_block", 42: "iron_block", 45: "bricks", 46: "tnt", 47: "bookshelf", 48: "mossy_cobblestone", 49: "obsidian", 50: "torch", 51: "fire", 52: "spawner", 53: "oak_stairs", 54: "chest", 55: "redstone_wire", 56: "diamond_ore", 57: "diamond_block", 58: "crafting_table", 59: "wheat", 60: "farmland", 61: "furnace", 63: "oak_sign", 64: "oak_door", 65: "ladder", 66: "rail", 67: "stone_stairs", 68: "oak_wall_sign", 69: "lever", 70: "stone_pressure_plate", 71: "iron_door", 72: "oak_pressure_plate", 73: "redstone_ore", 74: "redstone_ore", 75: "redstone_wall_torch", 76: "redstone_torch",
		77: "stone_button", 78: "snow", 79: "ice", 80: "snow_block", 81: "cactus", 82: "clay", 83: "sugar_cane", 84: "jukebox", 85: "oak_fence", 86: "pumpkin", 87: "netherrack", 88: "soul_sand", 89: "glowstone", 90: "nether_portal", 91: "jack_o_lantern", 92: "cake", 93: "repeater", 94: "repeater", 96: "oak_trapdoor", 99: "brown_mushroom_block", 100: "red_mushroom_block", 101: "iron_bars", 102: "glass_pane", 103: "melon", 104: "pumpkin_stem", 105: "melon_stem", 106: "vine", 107: "oak_fence_gate", 108: "brick_stairs", 109: "stone_brick_stairs", 110: "mycelium", 111: "lily_pad", 112: "nether_bricks", 113: "nether_brick_fence",
		114: "nether_brick_stairs", 115: "nether_wart", 116: "enchanting_table", 117: "brewing_stand", 118: "cauldron", 119: "end_portal", 120: "end_portal_frame", 121: "end_stone", 122: "dragon_egg", 123: "redstone_lamp", 124: "redstone_lamp", 127: "cocoa", 128: "sandstone_stairs", 129: "emerald_ore", 130: "ender_chest", 131: "tripwire_hook", 132: "tripwire", 133: "emerald_block", 134: "spruce_stairs", 135: "birch_stairs", 136: "jungle_stairs", 137: "command_block", 138: "beacon", 140: "flower_pot", 141: "carrots", 142: "potatoes", 143: "oak_button", 144: "skeleton_skull", 146: "trapped_chest", 147: "light_weighted_pressure_plate",
		148: "heavy_weighted_pressure_plate", 149: "comparator", 150: "comparator", 151: "daylight_detector", 152: "redstone_block", 153: "nether_quartz_ore", 156: "activator_rail", 157: "dropper", 158: "dropper", 163: "acacia_stairs", 164: "dark_oak_stairs", 165: "slime_block", 166: "barrier", 167: "iron_trapdoor", 169: "sea_lantern", 170: "hay_block", 172: "terracotta", 173: "coal_block", 174: "packed_ice", 178: "daylight_detector", 180: "red_sandstone_stairs", 183: "spruce_fence_gate", 184: "birch_fence_gate", 185: "jungle_fence_gate", 186: "dark_oak_fence_gate", 187: "acacia_fence_gate", 188: "spruce_fence", 189: "birch_fence", 190: "jungle_fence", 191: "dark_oak_fence",
		192: "acacia_fence", 193: "spruce_door", 194: "birch_door", 195: "jungle_door", 196: "acacia_door", 197: "dark_oak_door", 198: "end_rod", 199: "chorus_plant", 200: "chorus_flower", 201: "purpur_block", 202: "purpur_pillar", 203: "purpur_stairs", 204: "purpur_block", 205: "purpur_slab", 206: "end_stone_bricks", 207: "beetroots", 208: "dirt_path", 209: "end_gateway", 210: "repeating_command_block", 211: "chain_command_block", 212: "frosted_ice", 213: "magma", 214: "nether_wart_block", 215: "red_nether_brick", 216: "bone_block", 217: "structure_void", 218: "observer", 255: "structure_block",
	}
	for id, name := range simple {
		base(id, legacyState(name))
	}
	for id, suffix := range map[uint16]string{35: "wool", 95: "stained_glass", 159: "terracotta", 160: "stained_glass_pane", 171: "carpet", 251: "concrete", 252: "concrete_powder"} {
		colors(id, suffix)
	}
	for i, color := range legacyColors {
		base(uint16(219+i), legacyState(color+"_shulker_box"))
		base(uint16(235+i), legacyState(color+"_glazed_terracotta"))
	}
	colors(176, "banner")
	colors(177, "wall_banner")
	metaNames(1, "stone", "granite", "polished_granite", "diorite", "polished_diorite", "andesite", "polished_andesite")
	metaNames(3, "dirt", "coarse_dirt", "podzol")
	metaNames(12, "sand", "red_sand")
	metaNames(19, "sponge", "wet_sponge")
	metaNames(24, "sandstone", "chiseled_sandstone", "cut_sandstone")
	metaNames(98, "stone_bricks", "mossy_stone_bricks", "cracked_stone_bricks", "chiseled_stone_bricks")
	metaNames(97, "infested_stone", "infested_cobblestone", "infested_stone_bricks", "infested_mossy_stone_bricks", "infested_cracked_stone_bricks", "infested_chiseled_stone_bricks")
	metaNames(31, "dead_bush", "grass", "fern")
	metaNames(38, "poppy", "blue_orchid", "allium", "azure_bluet", "red_tulip", "orange_tulip", "white_tulip", "pink_tulip", "oxeye_daisy")
	metaNames(139, "cobblestone_wall", "mossy_cobblestone_wall", "granite_wall", "diorite_wall", "andesite_wall", "sandstone_wall", "stone_brick_wall", "brick_wall", "nether_brick_wall", "red_sandstone_wall")
	vs(155, map[uint8]model.BlockState{0: legacyState("quartz_block"), 1: legacyState("chiseled_quartz_block"), 2: legacyState("quartz_pillar", "axis", "y"), 3: legacyState("quartz_pillar", "axis", "x"), 4: legacyState("quartz_pillar", "axis", "z")})
	metaNames(168, "prismarine", "prismarine_bricks", "dark_prismarine")
	metaNames(179, "red_sandstone", "chiseled_red_sandstone", "cut_red_sandstone")
	vs(145, map[uint8]model.BlockState{0: legacyState("anvil"), 1: legacyState("chipped_anvil"), 2: legacyState("damaged_anvil"), 4: legacyState("anvil"), 5: legacyState("chipped_anvil"), 6: legacyState("damaged_anvil"), 8: legacyState("anvil"), 9: legacyState("chipped_anvil"), 10: legacyState("damaged_anvil"), 12: legacyState("anvil"), 13: legacyState("chipped_anvil"), 14: legacyState("damaged_anvil")})
	metaNames(5, "oak_planks", "spruce_planks", "birch_planks", "jungle_planks", "acacia_planks", "dark_oak_planks")
	vs(6, metaMap(len(legacyWoods), func(i int) model.BlockState { return legacyState(legacyWoods[i] + "_sapling") }))
	vs(18, metaMap(4, func(i int) model.BlockState { return legacyState(legacyWoods[i] + "_leaves") }))
	vs(161, metaMap(16, func(meta int) model.BlockState {
		return legacyState(pick(meta&1 == 1, "dark_oak", "acacia") + "_leaves")
	}))
	buildLog := func(id uint16, woods []string) {
		vs(id, metaMap(16, func(meta int) model.BlockState {
			wood, axis := woods[int(meta&3)%len(woods)], meta>>2
			return pick(axis < 3, legacyState(wood+"_log", "axis", string("yxz"[min(axis, 2)])), legacyState(wood+"_wood"))
		}))
	}
	buildLog(17, legacyWoods[:4])
	buildLog(162, legacyWoods[4:6])
	slab := func(id uint16, names []string) {
		vs(id, metaMap(16, func(meta int) model.BlockState {
			return legacyState(names[int(meta&7)%len(names)], "type", pick(meta&8 != 0, "top", "bottom"))
		}))
	}
	slab(44, []string{"stone_slab", "sandstone_slab", "petrified_oak_slab", "cobblestone_slab", "brick_slab", "stone_brick_slab", "nether_brick_slab", "quartz_slab"})
	metaNames(43, "smooth_stone", "sandstone", "petrified_oak_slab", "cobblestone", "bricks", "stone_bricks", "nether_bricks", "quartz_block")
	slab(182, []string{"red_sandstone_slab", "purpur_slab", "prismarine_slab", "dark_prismarine_slab", "prismarine_brick_slab", "mossy_cobblestone_slab", "smooth_sandstone_slab", "red_nether_brick_slab"})
	metaNames(181, "red_sandstone", "purpur_block", "prismarine", "dark_prismarine", "prismarine_bricks", "mossy_cobblestone", "smooth_sandstone", "red_nether_brick")
	woodMeta := func(meta int) string { return legacyWoods[int(meta&7)%len(legacyWoods)] }
	vs(126, metaMap(16, func(meta int) model.BlockState {
		return legacyState(woodMeta(meta)+"_slab", "type", pick(meta&8 != 0, "top", "bottom"))
	}))
	vs(125, metaMap(16, func(meta int) model.BlockState { return legacyState(woodMeta(meta) + "_planks") }))
	names := []string{"sunflower", "lilac", "tall_grass", "large_fern", "rose_bush", "peony"}
	vs(175, metaMap(16, func(meta int) model.BlockState {
		return legacyState(names[int(meta&7)%len(names)], "half", pick(meta&8 != 0, "upper", "lower"))
	}))
	defs[124] = legacyDef{base: legacyState("redstone_lamp", "lit", "true")}
	rev := make(map[string]legacyKey, len(defs)*2)
	register := func(st model.BlockState, key legacyKey) {
		putIfAbsent(rev, st.String(), key)
		putIfAbsent(rev, legacyState(st.Name).String(), key)
	}
	for _, id := range slices.Sorted(maps.Keys(defs)) {
		def := defs[id]
		register(def.base, legacyKey{id: id})
		for _, meta := range slices.Sorted(maps.Keys(def.variants)) {
			register(def.variants[meta], legacyKey{id: id, meta: meta})
		}
	}
	rev[legacyState("water").String()] = legacyKey{id: 9}
	rev[legacyState("lava").String()] = legacyKey{id: 11}
	return defs, rev
}
func legacyToState(id uint16, meta uint8) model.BlockState {
	st := model.BlockState{}
	def, ok := legacyDefs[id]
	if !ok {
		st = model.BlockState{Name: fmt.Sprintf("legacy:%d", id), Props: pick(meta != 0, map[string]string{"meta": strconv.Itoa(int(meta))}, nil)}
	} else if v, ok := def.variants[meta]; ok {
		st = v.Clone()
	} else {
		st = def.base.Clone()
	}
	st.Legacy = &model.Legacy{ID: id, Meta: meta}
	return st
}
func stateToLegacy(st model.BlockState) (legacyKey, bool) {
	if st.Legacy != nil {
		return legacyKey{id: st.Legacy.ID, meta: st.Legacy.Meta, add: st.Legacy.Add}, true
	}
	if strings.HasPrefix(st.Name, "legacy:") {
		if idNum, err := strconv.Atoi(strings.TrimPrefix(st.Name, "legacy:")); err == nil && idNum >= 0 && idNum <= 0xffff {
			n, _ := strconv.Atoi(st.Props["meta"])
			return legacyKey{id: uint16(idNum), meta: uint8(pick(n >= 0 && n <= 15 && st.Props["meta"] != "", n, 0))}, true
		}
	}
	key, ok := legacyReverse[st.String()]
	if !ok {
		key, ok = legacyReverse[legacyState(st.Name).String()]
	}
	return key, ok
}

const litematicSchemaVersion, litematicSchemaSubVersion, defDV = 6, 0, model.DefaultDataVersion

func decodeLitematic(root nbt.Value) (*model.Document, error) {
	regionsVal, ok := root.Lookup("Regions")
	if !ok || regionsVal.Type != nbt.TagCompound {
		return nil, fmt.Errorf("缺少 Regions 复合标签，不是有效的 .litematic 文件")
	}
	doc := model.NewDocument(model.FormatLitematic)
	doc.Software, doc.DataVersion = "LiteCat", model.DefaultDataVersion
	doc.LitematicVersion, doc.SubVersion = int32Or(root.Get("Version"), 0), int32Or(root.Get("SubVersion"), 0)
	doc.FormatVersion = doc.LitematicVersion
	dv := int32Or(root.Get("MinecraftDataVersion"), 0)
	doc.DataVersion = pick(dv > 0, dv, doc.DataVersion)
	declaredRegions := 0
	if meta, ok := root.Lookup("Metadata"); ok && meta.Type == nbt.TagCompound {
		doc.Name, doc.Author, doc.Description = stringOr(meta.Get("Name"), ""), stringOr(meta.Get("Author"), ""), stringOr(meta.Get("Description"), "")
		doc.Software = stringOr(meta.Get("Software"), "")
		declaredRegions = int(int32Or(meta.Get("RegionCount"), 0))
	}
	for _, pair := range regionsVal.Entries {
		if pair.Value.Type != nbt.TagCompound {
			doc.Issues = append(doc.Issues, fmt.Sprintf("区域 %q 不是 Compound，已跳过", pair.Name))
			continue
		}
		region, issues := decodeLitematicRegion(pair.Name, pair.Value)
		doc.Issues = append(doc.Issues, issues...)
		if region != nil {
			doc.AddRegion(region)
		}
	}
	addIssue(&doc.Issues, declaredRegions > 0 && declaredRegions != len(doc.Regions), "Metadata.RegionCount=%d，实际读取到 %d 个区域", declaredRegions, len(doc.Regions))
	addIssue(&doc.Issues, len(doc.Regions) == 0, "文件中没有可用的区域")
	return doc, nil
}
func decodeLitematicRegion(name string, node nbt.Value) (*model.Region, []string) {
	var issues []string
	pos, okPos := rvc(node.Get("Position"))
	size, okSize := rvc(node.Get("Size"))
	if !okPos || !okSize {
		return nil, []string{fmt.Sprintf("区域 %q 缺少 Position/Size，已跳过", name)}
	}
	if size.X == 0 || size.Y == 0 || size.Z == 0 {
		return nil, []string{fmt.Sprintf("区域 %q 尺寸为零，已跳过", name)}
	}
	minCorner, absSize := pos.Min(pos.Add(size)), size.Abs()
	vol := int64(absSize.X) * int64(absSize.Y) * int64(absSize.Z)
	if vol > model.MaxVolume {
		return nil, []string{fmt.Sprintf("区域 %q 体积 %d 超过上限 %d，已跳过", name, vol, model.MaxVolume)}
	}
	palette, palIssues := decodeLitematicPalette(node)
	issues = append(issues, palIssues...)
	packed := readLongArray(node.Get("BlockStates"))
	bits, required := BitsPerBlock(len(palette)), PackedLongCount(int(vol), len(palette))
	addIssue(&issues, len(packed) < required, "区域 %q 的 BlockStates 只有 %d 个 long，需要 %d 个（%d 位/方块）；缺失部分按 palette[0] 处理", name, len(packed), required, bits)
	indices, _ := UnpackBlockStates(packed, int(vol), len(palette))
	outOfPalette := clampInvalid(indices, len(palette))
	addIssue(&issues, outOfPalette > 0, "区域 %q 有 %d 个方块指向调色板之外，已按 palette[0] 处理", name, outOfPalette)
	region, err := model.NewRegion(name, minCorner, absSize, palette, indices)
	if err != nil {
		return nil, append(issues, err.Error())
	}
	decodeSignHolders(region, []nbt.Value{node}, "TileEntities", "BlockEntities")
	issues = append(issues, decodeDirectEntities(node.Get("Entities"), region)...)
	return region, issues
}
func decodeLitematicPalette(node nbt.Value) ([]model.BlockState, []string) {
	list, ok := node.Get("BlockStatePalette").AsList()
	if !ok || len(list) == 0 {
		return []model.BlockState{model.AirState()}, []string{"区域缺少 BlockStatePalette，按单一空气处理"}
	}
	palette, bad := paletteFromList(list)
	return palette, pick(bad == 0, []string(nil), []string{fmt.Sprintf("BlockStatePalette 中有 %d 个非法条目，已用空气占位", bad)})
}
func readLongArray(v nbt.Value) []int64 {
	if v.Type == nbt.TagLongArray {
		return v.Longs
	}
	if v.Type != nbt.TagList {
		return nil
	}
	out := make([]int64, 0, len(v.List))
	for _, item := range v.List {
		n, ok := item.AsInt64()
		if !ok {
			return nil
		}
		out = append(out, n)
	}
	return out
}
func int32Or(v nbt.Value, f int32) int32    { n, ok := v.AsInt64(); return pick(ok, int32(n), f) }
func stringOr(v nbt.Value, f string) string { s, ok := v.AsString(); return pick(ok, s, f) }
func encodeLitematic(doc *model.Document) (EncodeResult, error) {
	if len(doc.Regions) == 0 {
		return EncodeResult{}, fmt.Errorf("没有可导出的区域")
	}
	bounds := doc.Bounds()
	metadata := nbt.NewCompound(eStr("Name", doc.Name), eStr("Author", doc.Author), eStr("Description", doc.Description), eStr("Software", "LiteCat"), eInt("RegionCount", int32(len(doc.Regions))), eLong("TotalBlocks", doc.NonAirCount()), eLong("TotalVolume", bounds.Volume()), ent("EnclosingSize", writeVec3Compound(bounds.Size())), eLong("TimeCreated", 0), eLong("TimeModified", 0))
	usedNames := map[string]int{}
	var regionEntries []nbt.Entry
	for i, r := range doc.Regions {
		if r.Volume() <= 0 {
			continue
		}
		name := pick(r.Name == "", fmt.Sprintf("Region_%d", i), r.Name)
		base := name
		for usedNames[name] > 0 {
			usedNames[base]++
			name = fmt.Sprintf("%s_%d", base, usedNames[base])
		}
		usedNames[name]++
		palette := r.Palette
		if len(palette) == 0 {
			palette = []model.BlockState{model.AirState()}
		}
		clean := make([]uint32, len(r.Blocks))
		for j, idx := range r.Blocks {
			if int(idx) >= len(palette) {
				idx = 0
			}
			clean[j] = idx
		}
		region := nbt.NewCompound(ent("Position", writeVec3Compound(r.Origin)), ent("Size", writeVec3Compound(r.Size)), ent("BlockStatePalette", paletteList(palette, false)))
		if BitsPerBlock(len(palette)) > 0 {
			region.Set("BlockStates", nbt.NewLongArray(PackBlockStates(clean, len(palette))))
		}
		if entities := sortedSignEntities(r); len(entities) > 0 {
			list := make([]nbt.Value, 0, len(entities))
			for _, se := range entities {
				comp := encodeSignCompound(se.Entity.ID, se.Entity.Sign)
				setPos(&comp, se.Pos)
				list = append(list, comp)
			}
			region.Set("TileEntities", nbt.NewList(nbt.TagCompound, list))
		}
		if list := encodeRegionEntities(r); len(list) > 0 {
			region.Set("Entities", nbt.NewList(nbt.TagCompound, list))
		}
		regionEntries = append(regionEntries, ent(name, region))
	}
	if len(regionEntries) == 0 {
		return EncodeResult{}, fmt.Errorf("没有可导出的区域")
	}
	root := nbt.NewCompound(eInt("Version", litematicSchemaVersion), eInt("SubVersion", litematicSchemaSubVersion), eInt("MinecraftDataVersion", dvOr(doc)), ent("Metadata", metadata), ent("Regions", nbt.NewCompound(regionEntries...)))
	return finish(root, "", legacyExportWarnings(doc.Regions))
}
func dvOr(doc *model.Document) int32 { return pick(doc.DataVersion > 0, doc.DataVersion, defDV) }
func decodeSchem(root nbt.Value) (*model.Document, error) {
	sub, _ := root.Lookup("Schematic")
	container := pick(isComp(sub) && !root.Has("Width"), sub, root)
	width, height, length := readUnsignedShort(container.Get("Width")), readUnsignedShort(container.Get("Height")), readUnsignedShort(container.Get("Length"))
	if width <= 0 || height <= 0 || length <= 0 {
		return nil, fmt.Errorf("Sponge 投影缺少有效的 Width/Height/Length")
	}
	volume := int64(width) * int64(height) * int64(length)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("Sponge 投影体积 %d 超过上限 %d", volume, model.MaxVolume)
	}
	blocksNode := nbt.Value{}
	if b, ok := container.Lookup("Blocks"); ok && b.Type == nbt.TagCompound {
		blocksNode = b
	}
	holders := pick(blocksNode.Type == nbt.TagCompound, []nbt.Value{blocksNode, container}, []nbt.Value{container})
	paletteVal, ok := firstIn(holders, "Palette", "BlockPalette")
	if !ok {
		return nil, fmt.Errorf("Sponge 投影缺少 Palette")
	}
	doc := model.NewDocument(model.FormatSchem)
	version := int32Or(container.Get("Version"), 1)
	doc.FormatVersion = pick(version == 0, 1, version)
	dv := int32Or(container.Get("DataVersion"), 0)
	doc.DataVersion = pick(dv > 0, dv, doc.DataVersion)
	meta, ok := container.Lookup("Metadata")
	if !ok || meta.Type != nbt.TagCompound {
		meta, ok = root.Lookup("Metadata")
	}
	if ok && meta.Type == nbt.TagCompound {
		doc.Name, doc.Author = stringOr(meta.Get("Name"), ""), stringOr(meta.Get("Author"), "")
	}
	palette, issues := decodeSchemPalette(paletteVal)
	doc.Issues = append(doc.Issues, issues...)
	dataVal, found := firstOf(blocksNode, "Data", "BlockData")
	if !found {
		dataVal, _ = firstIn([]nbt.Value{container, root}, "BlockData", "Data")
	}
	indices := make([]uint32, int(volume))
	missing := 0
	if dataVal.Type == nbt.TagByteArray {
		var err error
		if indices, missing, err = decodeVarintIndices(dataVal.Bytes, int(volume)); err != nil {
			return nil, fmt.Errorf("Sponge BlockData: %w", err)
		}
	} else if dataVal.Type == nbt.TagIntArray {
		for i := range indices {
			if i < len(dataVal.Ints) && dataVal.Ints[i] >= 0 {
				indices[i] = uint32(dataVal.Ints[i])
			} else if i >= len(dataVal.Ints) {
				missing++
			}
		}
	} else {
		return nil, fmt.Errorf("Sponge 投影缺少 BlockData/Data")
	}
	addIssue(&doc.Issues, missing > 0, "BlockData 提前结束，缺失的 %d 个方块按 palette[0] 填充", missing)
	invalid := clampInvalid(indices, len(palette))
	addIssue(&doc.Issues, invalid > 0, "有 %d 个方块索引超出调色板，已按 palette[0] 处理", invalid)
	off, ok := readVec3List(container.Get("Offset"))
	origin := pick(ok, off, model.Vec3{})
	region, err := model.NewRegion("Schematic", origin, model.Vec3{X: width, Y: height, Z: length}, palette, indices)
	if err != nil {
		return nil, err
	}
	decodeSignHolders(region, []nbt.Value{container, root, blocksNode}, "BlockEntities", "TileEntities")
	doc.Issues = append(doc.Issues, decodeSchemEntities([]nbt.Value{container, root, blocksNode}, region)...)
	doc.Name = pick(doc.Name == "", "Schematic", doc.Name)
	doc.AddRegion(region)
	return doc, nil
}
func readUnsignedShort(v nbt.Value) int {
	n, ok := v.AsInt()
	return pick(v.Type == nbt.TagShort, int(uint16(int16(v.Int))), pick(ok, n, 0))
}
func firstOf(node nbt.Value, keys ...string) (nbt.Value, bool) {
	for _, k := range keys {
		if v, ok := node.Lookup(k); ok {
			return v, true
		}
	}
	return nbt.Value{}, false
}
func firstIn(holders []nbt.Value, keys ...string) (nbt.Value, bool) {
	for _, h := range holders {
		if v, ok := firstOf(h, keys...); ok {
			return v, true
		}
	}
	return nbt.Value{}, false
}
func decodeSchemPalette(v nbt.Value) ([]model.BlockState, []string) {
	entries, ok := v.AsCompound()
	if !ok || len(entries) == 0 {
		return []model.BlockState{model.AirState()}, []string{"Palette 为空，按单一空气处理"}
	}
	byIndex := map[int]model.BlockState{}
	maxIndex := -1
	var issues []string
	badStates := 0
	for _, e := range entries {
		idx, ok := e.Value.AsInt()
		if !ok || idx < 0 || idx > 1<<20 {
			issues = append(issues, fmt.Sprintf("Palette 条目 %q 的索引无效，已忽略", e.Name))
			continue
		}
		st, err := model.ParseState(e.Name)
		if err != nil {
			badStates++
			st = model.AirState()
		}
		byIndex[idx] = st
		maxIndex = max(maxIndex, idx)
	}
	addIssue(&issues, badStates > 0, "Palette 中有 %d 个方块状态无法解析，已用空气占位", badStates)
	if maxIndex < 0 {
		return []model.BlockState{model.AirState()}, append(issues, "Palette 没有有效条目，按单一空气处理")
	}
	palette := make([]model.BlockState, maxIndex+1)
	for i := range palette {
		st, ok := byIndex[i]
		palette[i] = pick(ok, st, model.AirState())
	}
	return palette, issues
}
func decodeVarintIndices(data []byte, volume int) (indices []uint32, missing int, err error) {
	indices = make([]uint32, volume)
	pos := 0
	for i := range volume {
		if pos >= len(data) {
			missing = volume - i
			break
		}
		v, n := binary.Uvarint(data[pos:])
		if n == 0 {
			return nil, 0, fmt.Errorf("%s", pick(len(data)-pos >= 5, "varint 超过 5 字节", fmt.Sprintf("varint 在第 %d 字节处截断", len(data))))
		}
		if n < 0 || n > 5 || v > 0xffffffff {
			return nil, 0, fmt.Errorf("%s", pick(n < 0 || n > 5, "varint 超过 5 字节", "varint 超出 32 位"))
		}
		pos += n
		indices[i] = uint32(v)
	}
	return indices, missing, nil
}
func encodeVarints(indices []uint32) []byte {
	out := make([]byte, 0, len(indices))
	for _, v := range indices {
		out = binary.AppendUvarint(out, uint64(v))
	}
	return out
}
func encodeSchem(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}
	if flat.Size.X > 65535 || flat.Size.Y > 65535 || flat.Size.Z > 65535 {
		return EncodeResult{}, fmt.Errorf("尺寸 %dx%dx%d 超出 Sponge 投影的 unsigned short 范围", flat.Size.X, flat.Size.Y, flat.Size.Z)
	}
	keys := make([]string, 0, len(flat.Palette))
	keyIndex := make(map[string]int, len(flat.Palette))
	remap := make([]uint32, len(flat.Palette))
	paletteEntries := make([]nbt.Entry, 0, len(flat.Palette))
	warnings := legacyExportWarnings(doc.Regions)
	collapsed := 0
	for i, st := range flat.Palette {
		st.Name = pick(st.Name == "", "minecraft:air", st.Name)
		key := st.String()
		idx, ok := keyIndex[key]
		if !ok {
			idx = len(keys)
			keyIndex[key] = idx
			keys = append(keys, key)
			paletteEntries = append(paletteEntries, eInt(key, int32(idx)))
		} else if st.Legacy != nil {
			collapsed++
		}
		remap[i] = uint32(idx)
	}
	if collapsed > 0 {
		warnings = append(warnings, fmt.Sprintf("%d 个旧版方块状态在 .schem 中合并为同一现代状态", collapsed))
	}
	indices := make([]uint32, len(flat.Blocks))
	for i, idx := range flat.Blocks {
		if int(idx) < len(remap) {
			indices[i] = remap[idx]
		}
	}
	metadata := nbt.NewCompound(eStr("Name", pick(doc.Name != "", doc.Name, "LiteCat Schematic")), eStr("Author", doc.Author))
	blockEntities := make([]nbt.Value, 0)
	for _, se := range sortedSignEntities(flat) {
		p := se.Pos
		blockEntities = append(blockEntities, nbt.NewCompound(eStr("Id", pick(se.Entity.ID == "", "minecraft:sign", se.Entity.ID)), ent("Pos", nbt.NewIntArray([]int32{int32(p.X), int32(p.Y), int32(p.Z)})), ent("NBT", encodeSignCompound(se.Entity.ID, se.Entity.Sign))))
	}
	blocks := nbt.NewCompound(ent("Palette", nbt.NewCompound(paletteEntries...)), ent("Data", nbt.NewByteArray(encodeVarints(indices))), ent("BlockEntities", nbt.NewList(nbt.TagCompound, blockEntities)))
	entities := make([]nbt.Value, 0, len(flat.Entities))
	for _, e := range flat.Entities {
		if e == nil {
			continue
		}
		payload := entityPayload(e)
		id := model.CanonicalEntityID(stringOr(payload.Get("id"), e.ID))
		data, err := nbt.Encode("", payload)
		if err != nil {
			continue
		}
		entities = append(entities, nbt.NewCompound(eStr("Id", id), ent("Pos", writeVec3Doubles(e.Pos)), ent("Data", nbt.NewByteArray(data))))
	}
	root := nbt.NewCompound(eInt("Version", 2), eInt("DataVersion", dvOr(doc)), ent("Metadata", metadata), eShort("Width", int16(uint16(flat.Size.X))), eShort("Height", int16(uint16(flat.Size.Y))), eShort("Length", int16(uint16(flat.Size.Z))), ent("Offset", writeVec3List(flat.Origin)), eInt("PaletteMax", int32(len(keys))), ent("Blocks", blocks), ent("Entities", nbt.NewList(nbt.TagCompound, entities)))
	return finish(root, "Schematic", warnings)
}
func byteAt(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}
func decodeSchematic(root nbt.Value) (*model.Document, error) {
	sub, _ := root.Lookup("Schematic")
	container := pick(isComp(sub) && !root.Has("Blocks"), sub, root)
	width, height, length := readUnsignedShort(container.Get("Width")), readUnsignedShort(container.Get("Height")), readUnsignedShort(container.Get("Length"))
	if width <= 0 || height <= 0 || length <= 0 {
		return nil, fmt.Errorf("MCEdit 投影缺少有效的 Width/Height/Length")
	}
	volume := int64(width) * int64(height) * int64(length)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("MCEdit 投影体积 %d 超过上限 %d", volume, model.MaxVolume)
	}
	blocksVal, ok := container.Lookup("Blocks")
	if !ok || blocksVal.Type != nbt.TagByteArray {
		return nil, fmt.Errorf("MCEdit 投影缺少 Blocks 字节数组")
	}
	blocks := blocksVal.Bytes
	var meta, add []byte
	if dataVal, ok := container.Lookup("Data"); ok && dataVal.Type == nbt.TagByteArray {
		meta = dataVal.Bytes
	}
	if addVal, ok := container.Lookup("AddBlocks"); ok && addVal.Type == nbt.TagByteArray {
		add = addVal.Bytes
	}
	doc := model.NewDocument(model.FormatSchematic)
	doc.FormatVersion, doc.Software, doc.DataVersion = 0, "LiteCat", model.DefaultDataVersion
	palette := make([]model.BlockState, 0, 32)
	lookup := map[uint32]uint32{}
	indices := make([]uint32, int(volume))
	missingBlocks := 0
	for i := range indices {
		if i >= len(blocks) {
			missingBlocks = int(volume) - i
			break
		}
		id := uint16(blocks[i]) | uint16(byteAt(add, i>>1)>>((i&1)*4)&0x0f)<<8
		m := byteAt(meta, i) & 0x0f
		key := uint32(id)<<4 | uint32(m)
		pidx, ok := lookup[key]
		if !ok {
			pidx = uint32(len(palette))
			lookup[key] = pidx
			palette = append(palette, legacyToState(id, m))
		}
		indices[i] = pidx
	}
	missingMeta := pick(meta != nil, max(0, min(len(blocks), int(volume))-len(meta)), 0)
	addIssue(&doc.Issues, missingBlocks > 0, "Blocks 数组短于体积，缺失的 %d 个方块按空气处理", missingBlocks)
	addIssue(&doc.Issues, missingMeta > 0, "Data 数组短于体积，%d 个方块的元数据按 0 处理", missingMeta)
	region, err := model.NewRegion("Schematic", model.Vec3{}, model.Vec3{X: width, Y: height, Z: length}, palette, indices)
	if err != nil {
		return nil, err
	}
	decodeSignHolders(region, []nbt.Value{container, root}, "TileEntities")
	if listVal, ok := firstListIn([]nbt.Value{container, root}, "Entities", "entities"); ok {
		doc.Issues = append(doc.Issues, decodeDirectEntities(listVal, region)...)
	}
	doc.AddRegion(region)
	return doc, nil
}
func encodeSchematic(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}
	if flat.Size.X > 32767 || flat.Size.Y > 32767 || flat.Size.Z > 32767 {
		return EncodeResult{}, fmt.Errorf("尺寸 %dx%dx%d 超出 MCEdit .schematic 的 short 范围（最大 32767）", flat.Size.X, flat.Size.Y, flat.Size.Z)
	}
	volume := len(flat.Blocks)
	blocks, meta, signCells := make([]byte, volume), make([]byte, volume), make([]bool, volume)
	var add []byte
	warnings := legacyExportWarnings(doc.Regions)
	unmapped := map[string]bool{}
	fallbackCount := 0
	for i, pidx := range flat.Blocks {
		st := flat.StateOf(pidx)
		lk, ok := stateToLegacy(st)
		if !ok || lk.add != 0 || lk.id > 0x0fff {
			unmapped[st.String()] = true
			fallbackCount++
			lk = legacyKey{id: 1}
		}
		blocks[i] = byte(lk.id & 0xff)
		meta[i] = lk.meta & 0x0f
		if lk.id == 63 || lk.id == 68 {
			signCells[i] = true
		}
		if high := lk.id >> 8 & 0x0f; high != 0 {
			if add == nil {
				add = make([]byte, (volume+1)/2)
			}
			add[i/2] |= byte(high << ((i & 1) * 4))
		}
	}
	if fallbackCount > 0 {
		names := slices.Sorted(maps.Keys(unmapped))
		if len(names) > 5 {
			names = append(names[:5], fmt.Sprintf("… 共 %d 种", len(names)))
		}
		warnings = append(warnings, fmt.Sprintf("%d 个方块无法映射到旧版数字 ID（%s），已用石头占位", fallbackCount, strings.Join(names, ", ")))
	}
	tileEntities := make([]nbt.Value, 0)
	for _, se := range sortedSignEntities(flat) {
		p := se.Pos
		if p.X < 0 || p.Y < 0 || p.Z < 0 || p.X >= flat.Size.X || p.Y >= flat.Size.Y || p.Z >= flat.Size.Z || !signCells[flat.Index(p.X, p.Y, p.Z)] {
			continue
		}
		comp := encodeLegacySignCompound(se.Entity.Sign)
		setPos(&comp, p)
		tileEntities = append(tileEntities, comp)
	}
	entities := make([]nbt.Value, 0, len(flat.Entities))
	for _, e := range flat.Entities {
		if e != nil {
			entities = append(entities, entityPayload(e))
		}
	}
	root := nbt.NewCompound(eStr("Materials", "Alpha"), eShort("Width", int16(flat.Size.X)), eShort("Height", int16(flat.Size.Y)), eShort("Length", int16(flat.Size.Z)), ent("Blocks", nbt.NewByteArray(blocks)), ent("Data", nbt.NewByteArray(meta)), ent("Entities", nbt.NewList(nbt.TagCompound, entities)), ent("TileEntities", nbt.NewList(nbt.TagCompound, tileEntities)))
	if add != nil {
		root.Set("AddBlocks", nbt.NewByteArray(add))
	}
	return finish(root, "Schematic", warnings)
}
func decodeStructure(root nbt.Value) (*model.Document, error) {
	container := root
	if !root.Has("size") && !root.Has("blocks") && root.Get("Schematic").Type == nbt.TagCompound {
		container = root.Get("Schematic")
	}
	sizeVal, ok := container.Lookup("size")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 size 列表")
	}
	size, ok := readVec3List(sizeVal)
	if !ok || size.X <= 0 || size.Y <= 0 || size.Z <= 0 {
		return nil, fmt.Errorf("原版结构文件的 size 无效")
	}
	volume := int64(size.X) * int64(size.Y) * int64(size.Z)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("原版结构体积 %d 超过上限 %d", volume, model.MaxVolume)
	}
	paletteVal, ok := container.Lookup("palette")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 palette")
	}
	paletteList, ok := paletteVal.AsList()
	if !ok {
		return nil, fmt.Errorf("原版结构文件的 palette 不是 List")
	}
	palette, badStates := paletteFromList(paletteList)
	palette = pick(len(palette) == 0, []model.BlockState{model.AirState()}, palette)
	airIndex := slices.IndexFunc(palette, model.BlockState.IsAir)
	if airIndex < 0 {
		airIndex = len(palette)
		palette = append(palette, model.AirState())
	}
	doc := model.NewDocument(model.FormatNBT)
	dv := int32Or(container.Get("DataVersion"), 0)
	doc.FormatVersion, doc.DataVersion = dv, pick(dv > 0, dv, doc.DataVersion)
	author, ok := container.Get("author").AsString()
	doc.Author = pick(ok, author, doc.Author)
	addIssue(&doc.Issues, badStates > 0, "palette 中有 %d 个非法条目，已用空气占位", badStates)
	indices := slices.Repeat([]uint32{uint32(airIndex)}, int(volume))
	blocksVal, ok := container.Lookup("blocks")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 blocks 列表")
	}
	blockList, ok := blocksVal.AsList()
	if !ok {
		return nil, fmt.Errorf("原版结构文件的 blocks 不是 List")
	}
	skippedPos, skippedState := 0, 0
	var pendingEntities []signEntityEntry
	for _, item := range blockList {
		if item.Type != nbt.TagCompound {
			continue
		}
		pos, ok := readVec3List(item.Get("pos"))
		if !ok || pos.X < 0 || pos.Y < 0 || pos.Z < 0 || pos.X >= size.X || pos.Y >= size.Y || pos.Z >= size.Z {
			skippedPos++
			continue
		}
		state, ok := item.Get("state").AsInt()
		if !ok || state < 0 || state >= len(palette) {
			skippedState++
			continue
		}
		indices[(pos.Y*size.Z+pos.Z)*size.X+pos.X] = uint32(state)
		if nb, ok := item.Lookup("nbt"); ok {
			if id, sign := decodeSignEntity(nb); sign != nil {
				pendingEntities = append(pendingEntities, signEntityEntry{Pos: pos, Entity: &model.BlockEntity{ID: id, Sign: sign}})
			}
		}
	}
	addIssue(&doc.Issues, skippedPos > 0, "%d 个方块的 pos 越界，已跳过", skippedPos)
	addIssue(&doc.Issues, skippedState > 0, "%d 个方块的 state 超出调色板，已跳过", skippedState)
	region, err := model.NewRegion("Structure", model.Vec3{}, size, palette, indices)
	if err != nil {
		return nil, err
	}
	for _, se := range pendingEntities {
		region.SetBlockEntity(se.Pos.X, se.Pos.Y, se.Pos.Z, se.Entity)
	}
	doc.Issues = append(doc.Issues, decodeStructureEntities(container, region)...)
	doc.AddRegion(region)
	return doc, nil
}
func encodeStructure(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}
	blocks := make([]nbt.Value, 0, min(len(flat.Blocks), 1<<16))
	sx, sz := flat.Size.X, flat.Size.Z
	for idx, pidx := range flat.Blocks {
		if flat.StateOf(pidx).IsAir() {
			continue
		}
		pidx = pick(int(pidx) >= len(flat.Palette), 0, pidx)
		x, z, y := idx%sx, idx/sx%sz, idx/(sx*sz)
		entries := []nbt.Entry{ent("pos", writeVec3List(model.Vec3{X: x, Y: y, Z: z})), eInt("state", int32(pidx))}
		if e := flat.BlockEntityAt(x, y, z); e != nil && e.Sign != nil {
			entries = append(entries, ent("nbt", encodeSignCompound(e.ID, e.Sign)))
		}
		blocks = append(blocks, nbt.NewCompound(entries...))
	}
	entities := make([]nbt.Value, 0, len(flat.Entities))
	for _, e := range flat.Entities {
		if e == nil {
			continue
		}
		entities = append(entities, nbt.NewCompound(ent("pos", writeVec3Doubles(e.Pos)), ent("blockPos", writeVec3List(floorVec3(e.Pos))), ent("nbt", entityPayload(e))))
	}
	root := nbt.NewCompound(eInt("DataVersion", dvOr(doc)), ent("size", writeVec3List(flat.Size)), ent("palette", paletteList(flat.Palette, true)), ent("blocks", nbt.NewList(nbt.TagCompound, blocks)), ent("entities", nbt.NewList(nbt.TagCompound, entities)))
	if doc.Author != "" {
		root.Set("author", nbt.NewString(doc.Author))
	}
	return finish(root, "", legacyExportWarnings(doc.Regions))
}
func BitsPerBlock(n int) int { return pick(n > 1, max(2, bits.Len(uint(max(n-1, 0)))), 0) }
func PackedLongCount(volume, paletteSize int) int {
	b := BitsPerBlock(paletteSize)
	return pick(b == 0 || volume <= 0, 0, int((int64(volume)*int64(b)+63)/64))
}
func longAt(d []int64, i int) int64 {
	if i >= 0 && i < len(d) {
		return d[i]
	}
	return 0
}
func UnpackBlockStates(data []int64, volume, paletteSize int) (indices []uint32, missingTail int) {
	indices = make([]uint32, volume)
	b := BitsPerBlock(paletteSize)
	if b == 0 || volume <= 0 {
		return indices, 0
	}
	mask := (uint64(1) << uint(b)) - 1
	valid := min(volume, (len(data)*64+b-1)/b)
	missingTail = volume - valid
	for i := range valid {
		bitIndex := int64(i) * int64(b)
		startLong, startBit := int(bitIndex>>6), uint(bitIndex&63)
		indices[i] = uint32((uint64(data[startLong])>>startBit | uint64(longAt(data, startLong+1))<<(64-startBit)) & mask)
	}
	return indices, missingTail
}
func PackBlockStates(indices []uint32, paletteSize int) []int64 {
	b := BitsPerBlock(paletteSize)
	if b == 0 || len(indices) == 0 {
		return nil
	}
	data := make([]int64, PackedLongCount(len(indices), paletteSize))
	mask := (uint64(1) << uint(b)) - 1
	for i, raw := range indices {
		value := uint64(raw) & mask
		bitIndex := int64(i) * int64(b)
		startLong, startBit := int(bitIndex>>6), uint(bitIndex&63)
		data[startLong] |= int64(value << startBit)
		if startBit+uint(b) > 64 {
			data[startLong+1] |= int64(value >> (64 - startBit))
		}
	}
	return data
}
