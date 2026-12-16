package formats

import (
	"errors"
	"litecat/internal/model"
	"litecat/internal/nbt"
	"litecat/internal/sample"
	"slices"
	"testing"
)

func must(t *testing.T, ok bool, f string, a ...any) {
	if !ok {
		t.Fatalf(f, a...)
	}
}
func dec(t *testing.T, data []byte, f model.Format) *model.Document {
	doc, err := Decode(data, f)
	must(t, err == nil, "decode: %v", err)
	return doc
}
func enc(t *testing.T, d *model.Document, f model.Format) EncodeResult {
	res, err := Encode(d, f)
	must(t, err == nil, "encode: %v", err)
	return res
}
func mustNBT(t *testing.T, name string, root nbt.Value) []byte {
	data, err := nbt.EncodeAny(name, root, nbt.GZip)
	must(t, err == nil, "encode fixture: %v", err)
	return data
}
func v3(x, y, z int) model.Vec3 { return model.Vec3{X: x, Y: y, Z: z} }
func stateComp(name string, extra ...nbt.Entry) nbt.Value {
	return nbt.NewCompound(append([]nbt.Entry{eStr("Name", name)}, extra...)...)
}
func regionNode(pos, size model.Vec3, palette []nbt.Value, extra ...nbt.Entry) nbt.Value {
	return nbt.NewCompound(append([]nbt.Entry{ent("Position", writeVec3Compound(pos)), ent("Size", writeVec3Compound(size)), ent("BlockStatePalette", nbt.NewList(nbt.TagCompound, palette))}, extra...)...)
}
func testEntity(t *testing.T, id string, pos [3]float64, extra ...nbt.Entry) *model.Entity {
	entries := append([]nbt.Entry{eStr("id", id), ent("Pos", writeVec3Doubles(pos)), ent("Rotation", nbt.NewList(nbt.TagFloat, []nbt.Value{nbt.NewFloat(90), nbt.NewFloat(0)}))}, extra...)
	data, err := nbt.Encode("", nbt.NewCompound(entries...))
	must(t, err == nil, "encode entity: %v", err)
	return &model.Entity{ID: id, Pos: pos, Rotation: [2]float32{90, 0}, RotationSet: true, Data: data}
}
func TestEntitiesAcrossFormats(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("main", v3(4, 2, -3), v3(4, 4, 4))
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	villager := testEntity(t, "minecraft:villager", [3]float64{1.5, 1, 2.25}, eStr("CustomName", `"Bob"`))
	robot := testEntity(t, "mymod:robot", [3]float64{0.25, 3.5, 0.75})
	r.Entities = []*model.Entity{villager, robot}
	doc.AddRegion(r)
	for _, f := range model.AllFormats {
		res := enc(t, doc, f)
		back := dec(t, res.Data, f)
		must(t, back.EntityCount() == 2, "%s entity count = %d, want 2", f, back.EntityCount())
		got := back.Regions[0].Entities
		for i, want := range []*model.Entity{villager, robot} {
			must(t, got[i].ID == want.ID && got[i].Pos == want.Pos && got[i].Rotation == want.Rotation && got[i].RotationSet == want.RotationSet,
				"%s entity %d = %+v, want %s %v rot=%v", f, i, got[i], want.ID, want.Pos, want.Rotation)
			v, _, err := nbt.Decode(got[i].Data)
			must(t, err == nil && v.Type == nbt.TagCompound, "%s entity %d payload invalid: %v", f, i, err)
			must(t, stringOr(v.Get("id"), "") == want.ID, "%s entity %d id payload = %q", f, i, stringOr(v.Get("id"), ""))
			pos, ok := readVec3Doubles(v.Get("Pos"))
			must(t, ok && pos == want.Pos, "%s entity %d payload Pos = %v ok=%v", f, i, pos, ok)
		}
		v, _, err := nbt.Decode(got[0].Data)
		must(t, err == nil && stringOr(v.Get("CustomName"), "") == `"Bob"` && v.Has("Rotation"), "%s entity payload fields lost: %s", f, v.DebugString())
	}
	// Model edits drive the canonical payload on export: new entity without
	// Data, changed id/position/rotation.
	edited := model.NewDocument(model.FormatLitematic)
	er := model.EmptyRegion("edit", v3(1, 0, 2), v3(2, 2, 2))
	er.Entities = []*model.Entity{{ID: "Pig", Pos: [3]float64{0.5, 1, 0.5}, Rotation: [2]float32{45, -10}, RotationSet: true}}
	edited.AddRegion(er)
	for _, f := range model.AllFormats {
		back := dec(t, enc(t, edited, f).Data, f)
		e := back.Regions[0].Entities[0]
		must(t, e.ID == "minecraft:pig" && e.Pos == [3]float64{0.5, 1, 0.5} && e.RotationSet && e.Rotation == [2]float32{45, -10},
			"%s edited entity round-trip = %+v", f, e)
	}
	root, _, _, err := nbt.DecodeAny(enc(t, doc, model.FormatSchem).Data)
	must(t, err == nil, "schem entities decode: %v", err)
	list, _ := root.Get("Entities").AsList()
	must(t, len(list) == 2 && list[0].Has("Id") && list[0].Get("Pos").Type == nbt.TagList && list[0].Get("Data").Type == nbt.TagByteArray, "schem entities schema wrong: %s", root.Get("Entities").DebugString())
	payload, _, _, err := nbt.DecodeAny(list[0].Get("Data").Bytes)
	must(t, err == nil && stringOr(payload.Get("id"), "") == "minecraft:villager" && stringOr(payload.Get("CustomName"), "") == `"Bob"`, "schem entity Data wrong: %s err=%v", payload.DebugString(), err)
	sroot, _, _, err := nbt.DecodeAny(enc(t, doc, model.FormatNBT).Data)
	must(t, err == nil, "structure entities decode: %v", err)
	elist, _ := sroot.Get("entities").AsList()
	must(t, len(elist) == 2 && elist[0].Has("pos") && elist[0].Get("blockPos").Type == nbt.TagList && elist[0].Get("nbt").Type == nbt.TagCompound, "structure entities schema wrong: %s", sroot.Get("entities").DebugString())
}
func TestEntityDecodeVariants(t *testing.T) {
	pig := nbt.NewCompound(eStr("id", "Pig"), ent("Pos", nbt.NewList(nbt.TagDouble, []nbt.Value{nbt.NewDouble(1.25), nbt.NewDouble(2), nbt.NewDouble(3.5)})), eStr("CustomName", "oink"))
	sheepNoPos := nbt.NewCompound(eStr("id", "Sheep"))
	litRoot := nbt.NewCompound(eInt("Version", 6), ent("Regions", nbt.NewCompound(ent("R", nbt.NewCompound(ent("Position", writeVec3Compound(v3(0, 0, 0))), ent("Size", writeVec3Compound(v3(2, 4, 4))), ent("BlockStatePalette", paletteList([]model.BlockState{model.AirState()}, false)), ent("Entities", nbt.NewList(nbt.TagCompound, []nbt.Value{pig, sheepNoPos})))))))
	lit := dec(t, mustNBT(t, "", litRoot), model.FormatLitematic)
	must(t, lit.EntityCount() == 1 && len(lit.Issues) > 0, "litematic entities count=%d issues=%v", lit.EntityCount(), lit.Issues)
	pe := lit.Regions[0].Entities[0]
	must(t, pe.ID == "minecraft:pig" && pe.Pos == [3]float64{1.25, 2, 3.5}, "litematic entity = %+v", pe)
	payload, _, err := nbt.Decode(pe.Data)
	must(t, err == nil && stringOr(payload.Get("CustomName"), "") == "oink" && stringOr(payload.Get("id"), "") == "minecraft:pig", "litematic payload = %s", payload.DebugString())

	cowPayload, err := nbt.Encode("", nbt.NewCompound(eStr("id", "minecraft:cow"), eStr("CustomName", "moo")))
	must(t, err == nil, "%v", err)
	schemRoot := nbt.NewCompound(eShort("Width", 2), eShort("Height", 2), eShort("Length", 2), ent("Offset", writeVec3List(v3(10, 20, 30))), ent("Palette", nbt.NewCompound(eInt("minecraft:air", 0))), ent("BlockData", nbt.NewByteArray(encodeVarints([]uint32{0, 0, 0, 0, 0, 0, 0, 0}))), ent("Entities", nbt.NewList(nbt.TagCompound, []nbt.Value{
		nbt.NewCompound(eStr("Id", "minecraft:cow"), ent("Pos", writeVec3Doubles([3]float64{1.5, 0.5, 0.5})), ent("Data", nbt.NewByteArray(cowPayload))),
		nbt.NewCompound(eStr("Id", "minecraft:sheep"), ent("Pos", writeVec3Doubles([3]float64{0.5, 3, 1.5})), ent("Data", nbt.NewCompound(eStr("id", "minecraft:sheep"), eStr("CustomName", "baa")))),
	})))
	schem := dec(t, mustNBT(t, "", schemRoot), model.FormatSchem)
	must(t, schem.EntityCount() == 2 && schem.Regions[0].Origin == v3(10, 20, 30), "schem entities count=%d origin=%v", schem.EntityCount(), schem.Regions[0].Origin)
	ce, se := schem.Regions[0].Entities[0], schem.Regions[0].Entities[1]
	must(t, ce.ID == "minecraft:cow" && ce.Pos == [3]float64{1.5, 0.5, 0.5} && se.ID == "minecraft:sheep" && se.Pos == [3]float64{0.5, 3, 1.5}, "schem entities = %+v %+v", ce, se)
	for _, e := range []*model.Entity{ce, se} {
		v, _, err := nbt.Decode(e.Data)
		must(t, err == nil && v.Type == nbt.TagCompound && v.Has("CustomName"), "%s payload = %s err=%v", e.ID, v.DebugString(), err)
	}

	legacyRoot := nbt.NewCompound(eStr("Materials", "Alpha"), eShort("Width", 2), eShort("Height", 2), eShort("Length", 2), ent("Blocks", nbt.NewByteArray([]byte{1})), ent("Data", nbt.NewByteArray([]byte{0})), ent("Entities", nbt.NewList(nbt.TagCompound, []nbt.Value{
		nbt.NewCompound(eStr("id", "Sheep"), ent("Pos", writeVec3Doubles([3]float64{0.5, 1, 0.5})), eStr("Color", "1")),
	})))
	legacy := dec(t, mustNBT(t, "Schematic", legacyRoot), model.FormatSchematic)
	must(t, legacy.EntityCount() == 1 && legacy.Regions[0].Entities[0].ID == "minecraft:sheep" && legacy.Regions[0].Entities[0].Pos == [3]float64{0.5, 1, 0.5}, "legacy entity = %+v", legacy.Regions[0].Entities)

	nbtRoot := nbt.NewCompound(eInt("DataVersion", 3465), ent("size", writeVec3List(v3(2, 2, 2))), ent("palette", nbt.NewList(nbt.TagCompound, []nbt.Value{stateComp("minecraft:air")})), ent("blocks", nbt.NewList(nbt.TagCompound, nil)), ent("entities", nbt.NewList(nbt.TagCompound, []nbt.Value{
		nbt.NewCompound(ent("pos", writeVec3Doubles([3]float64{1.5, 0.25, 0.5})), ent("blockPos", writeVec3List(v3(1, 0, 0))), ent("nbt", nbt.NewCompound(eStr("id", "minecraft:bat"), ent("Pos", nbt.NewList(nbt.TagDouble, []nbt.Value{nbt.NewDouble(999), nbt.NewDouble(999), nbt.NewDouble(999)}))))),
	})))
	str := dec(t, mustNBT(t, "", nbtRoot), model.FormatNBT)
	be := str.Regions[0].Entities[0]
	must(t, be.ID == "minecraft:bat" && be.Pos == [3]float64{1.5, 0.25, 0.5}, "structure entity = %+v", be)
	bv, _, err := nbt.Decode(be.Data)
	bpos, _ := readVec3Doubles(bv.Get("Pos"))
	must(t, err == nil && bpos == be.Pos, "structure entity payload Pos = %v", bpos)
}

func TestBitstream(t *testing.T) {
	for _, c := range []struct{ p, w int }{{0, 0}, {1, 0}, {2, 2}, {3, 2}, {4, 2}, {5, 3}, {8, 3}, {9, 4}, {459, 9}} {
		must(t, BitsPerBlock(c.p) == c.w, "BitsPerBlock(%d) = %d, want %d", c.p, BitsPerBlock(c.p), c.w)
	}
	must(t, PackedLongCount(64, 5) == 3 && PackedLongCount(1000, 1) == 0, "PackedLongCount wrong")
	const volume, paletteSize = 1000, 459
	indices := make([]uint32, volume)
	for i := range indices {
		indices[i] = uint32((i*37 + 11) % paletteSize)
	}
	data := PackBlockStates(indices, paletteSize)
	must(t, len(data) == PackedLongCount(volume, paletteSize), "packed longs = %d, want %d", len(data), PackedLongCount(volume, paletteSize))
	got, missing := UnpackBlockStates(data, volume, paletteSize)
	must(t, missing == 0 && slices.Equal(got, indices), "missing = %d, indices mismatch", missing)
	short, missing := UnpackBlockStates(data[:len(data)-1], volume, paletteSize)
	must(t, missing > 0 && slices.Equal(short[volume-missing:], make([]uint32, missing)), "truncated tail wrong: missing=%d", missing)
	palette, blocks := []model.BlockState{{Name: "minecraft:stone"}, {Name: "minecraft:dirt"}}, []uint32{1, 1, 0, 1}
	packed := PackBlockStates(blocks, len(palette))
	must(t, len(packed) == 1 && packed[0] == 0x45, "packed = %v, want [0x45]", packed)
	got, _ = UnpackBlockStates(packed, 4, len(palette))
	must(t, slices.Equal(got, blocks), "got = %v, want %v", got, blocks)
}
func TestLitematic(t *testing.T) {
	const crossVol = 41
	crossPalette := []nbt.Value{stateComp("minecraft:air"), stateComp("minecraft:oak_stairs", ent("Properties", nbt.NewCompound(eStr("facing", "east"), eByte("half", 1)))), nbt.NewCompound(), stateComp("minecraft:stone"), stateComp("minecraft:glowstone")}
	crossIndices := make([]uint32, crossVol)
	for i := range crossIndices {
		crossIndices[i] = uint32(i % 5)
	}
	crossPacked := PackBlockStates(crossIndices, len(crossPalette))
	regions := nbt.NewCompound(ent("Neg", regionNode(v3(10, 0, 0), v3(-2, 1, 1), []nbt.Value{stateComp("minecraft:stone"), stateComp("minecraft:dirt")}, ent("BlockStates", nbt.NewLongArray(PackBlockStates([]uint32{1, 0}, 2))))), ent("Single", regionNode(model.Vec3{}, v3(1, 4, 1), []nbt.Value{stateComp("minecraft:gold_block")})), ent("Cross", regionNode(model.Vec3{}, v3(crossVol, 1, 1), crossPalette, ent("BlockStates", nbt.NewList(nbt.TagLong, []nbt.Value{nbt.NewLong(crossPacked[0]), nbt.NewLong(crossPacked[1])})))), ent("Trunc", regionNode(model.Vec3{}, v3(10, 1, 1), []nbt.Value{stateComp("minecraft:air"), stateComp("minecraft:stone")}, ent("BlockStates", nbt.NewLongArray([]int64{-1})))))
	doc := dec(t, mustNBT(t, "NotTheRootName", nbt.NewCompound(eInt("Version", 6), eInt("MinecraftDataVersion", 3465), ent("Metadata", nbt.NewCompound(eStr("Name", "Edge Cases"))), ent("Regions", regions))), model.FormatLitematic)
	must(t, doc.Name == "Edge Cases" && doc.DataVersion == 3465 && doc.LitematicVersion == 6 && len(doc.Regions) == 4, "metadata/regions wrong: %+v", doc)
	must(t, doc.Regions[0].Origin == v3(8, 0, 0) && doc.Regions[0].Size == v3(2, 1, 1) && doc.Regions[0].StateAt(0, 0, 0).Name == "minecraft:dirt" && doc.Regions[0].StateAt(1, 0, 0).Name == "minecraft:stone", "negative region wrong: %v %v %v", doc.Regions[0].Origin, doc.Regions[0].Size, doc.Regions[0].StateAt(0, 0, 0))
	must(t, doc.Regions[1].Volume() == 4 && doc.Regions[1].StateAt(0, 3, 0).Equal(model.BlockState{Name: "minecraft:gold_block"}), "single palette region wrong: %v", doc.Regions[1].StateAt(0, 3, 0))
	cross := doc.Regions[2]
	must(t, len(cross.Palette) == 5 && cross.Palette[1].Name == "minecraft:oak_stairs" && cross.Palette[1].Props["half"] == "1" && cross.Palette[2].IsAir(), "cross palette wrong: %+v", cross.Palette)
	for i := range crossVol {
		must(t, cross.StateIndexAt(i, 0, 0) == uint32(i%5), "cross cell %d = %d, want %d", i, cross.StateIndexAt(i, 0, 0), uint32(i%5))
	}
	must(t, doc.Regions[3].StateAt(9, 0, 0).IsAir() && len(doc.Issues) > 0, "truncated tail/issues wrong: %v %v", doc.Regions[3].StateAt(9, 0, 0), doc.Issues)
	_, err := Decode(mustNBT(t, "", nbt.NewCompound(eInt("Version", 6))), model.FormatLitematic)
	must(t, err != nil, "non-litematic accepted")
	round := model.NewDocument(model.FormatLitematic)
	round.Name, round.Author, round.DataVersion = "Round Trip", "Tester", 3465
	r1 := model.EmptyRegion("main", v3(-4, 2, 7), v3(5, 3, 2))
	states := []model.BlockState{{Name: "minecraft:air"}, {Name: "minecraft:stone"}, {Name: "minecraft:oak_stairs", Props: map[string]string{"half": "top", "facing": "east"}}, {Name: "minecraft:glowstone"}, {Name: "minecraft:water", Props: map[string]string{"level": "0"}}, {Name: "minecraft:glass"}, {Name: "minecraft:dirt"}}
	idxs := make([]uint32, len(states))
	for i := range states {
		idxs[i] = r1.Intern(states[i])
	}
	for i := range r1.Blocks {
		r1.Blocks[i] = idxs[i%len(idxs)]
	}
	round.AddRegion(r1)
	r2 := model.EmptyRegion("single", v3(10, 0, 0), v3(2, 1, 2))
	r2.SetLocal(0, 0, 0, r2.Intern(model.BlockState{Name: "minecraft:diamond_block"}))
	r2.SetLocal(1, 0, 1, r2.Intern(model.BlockState{Name: "minecraft:emerald_block"}))
	round.AddRegion(r2)
	res := enc(t, round, model.FormatLitematic)
	must(t, len(res.Warnings) == 0 && len(res.Data) >= 2 && res.Data[0] == 0x1f && res.Data[1] == 0x8b, "litematic export gzip/warnings wrong: %v", res.Warnings)
	got := dec(t, res.Data, model.FormatLitematic)
	must(t, got.Name == round.Name && got.Author == round.Author && len(got.Regions) == 2, "round-trip metadata/regions wrong: %+v", got)
	for ri, want := range round.Regions {
		have := got.Regions[ri]
		must(t, have.Name == want.Name && have.Origin == want.Origin && have.Size == want.Size && have.Volume() == want.Volume(), "region %d geometry mismatch", ri)
		for i := range want.Blocks {
			ws, hs := want.StateOf(want.Blocks[i]), have.StateOf(have.Blocks[i])
			must(t, ws.Equal(hs), "region %d block %d: got %v, want %v", ri, i, hs, ws)
		}
	}
}
func TestSchem(t *testing.T) {
	v1Root := nbt.NewCompound(eShort("Width", 2), eShort("Height", 1), eShort("Length", 2), eInt("DataVersion", 3465), ent("Palette", nbt.NewCompound(eInt("minecraft:air", 0), eInt("minecraft:stone", 1), eInt("minecraft:oak_stairs[facing=east,half=top]", 2))), ent("BlockData", nbt.NewByteArray(encodeVarints([]uint32{0, 1, 2, 1}))))
	doc := dec(t, mustNBT(t, "Schematic", v1Root), model.FormatSchem)
	must(t, doc.FormatVersion == 1 && doc.Regions[0].Size == v3(2, 1, 2) && doc.Regions[0].StateAt(1, 0, 0).Name == "minecraft:stone" && doc.Regions[0].StateAt(0, 0, 1).Props["facing"] == "east" && doc.Regions[0].StateAt(0, 0, 1).Props["half"] == "top", "v1 doc/block wrong: %+v", doc)
	v2Root := nbt.NewCompound(eInt("Version", 2), eInt("DataVersion", 3465), ent("Metadata", nbt.NewCompound(eStr("Name", "V2"), eStr("Author", "Someone"))), eShort("Width", 2), eShort("Height", 1), eShort("Length", 2), ent("Offset", writeVec3List(v3(3, 4, 5))), ent("Blocks", nbt.NewCompound(ent("Palette", nbt.NewCompound(eInt("minecraft:air", 0), eInt("minecraft:red_wool", 1))), ent("Data", nbt.NewByteArray(encodeVarints([]uint32{0, 1, 1, 0}))))))
	doc2 := dec(t, mustNBT(t, "Schematic", v2Root), model.FormatSchem)
	must(t, doc2.Name == "V2" && doc2.Author == "Someone" && doc2.FormatVersion == 2 && doc2.Regions[0].Origin == v3(3, 4, 5) && doc2.Regions[0].StateAt(1, 0, 0).Name == "minecraft:red_wool", "v2 doc = %+v", doc2)
	v3Inner := nbt.NewCompound(eInt("Version", 3), eInt("DataVersion", 3955), eShort("Width", 1), eShort("Height", 2), eShort("Length", 1), ent("Blocks", nbt.NewCompound(ent("BlockPalette", nbt.NewCompound(eInt("minecraft:air", 0), eInt("minecraft:glass", 1))), ent("Data", nbt.NewByteArray(encodeVarints([]uint32{1, 0}))))))
	doc3 := dec(t, mustNBT(t, "", nbt.NewCompound(ent("Schematic", v3Inner))), model.FormatSchem)
	must(t, doc3.FormatVersion == 3 && doc3.Regions[0].Size == v3(1, 2, 1) && doc3.Regions[0].StateAt(0, 0, 0).Name == "minecraft:glass" && doc3.Regions[0].StateAt(0, 1, 0).IsAir(), "v3 doc = %+v", doc3)
	modern := model.NewDocument(model.FormatSchem)
	modern.Name, modern.Author = "Modern", "LiteCat"
	r := model.EmptyRegion("Schematic", model.Vec3{}, v3(3, 2, 1))
	for i, s := range []model.BlockState{{Name: "minecraft:stone"}, {Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north", "half": "bottom"}}, {Name: "minecraft:red_wool"}} {
		r.SetLocal(i, 0, 0, r.Intern(s))
	}
	r.SetLocal(0, 1, 0, r.Intern(model.BlockState{Name: "minecraft:glowstone"}))
	modern.AddRegion(r)
	back := dec(t, enc(t, modern, model.FormatSchem).Data, "")
	must(t, back.Format == model.FormatSchem && back.Name == "Modern" && back.Regions[0].Size == v3(3, 2, 1), "schem round-trip doc = %+v", back)
	for _, tc := range []struct {
		x, y int
		want string
	}{{0, 0, "minecraft:stone"}, {1, 0, "minecraft:oak_stairs"}, {2, 0, "minecraft:red_wool"}, {0, 1, "minecraft:glowstone"}, {1, 1, "minecraft:air"}} {
		must(t, back.Regions[0].StateAt(tc.x, tc.y, 0).Name == tc.want, "schem cell (%d,%d) = %v, want %s", tc.x, tc.y, back.Regions[0].StateAt(tc.x, tc.y, 0), tc.want)
	}
	must(t, back.Regions[0].StateAt(1, 0, 0).Props["facing"] == "north", "schem props lost: %v", back.Regions[0].StateAt(1, 0, 0))
	root := nbt.NewCompound(eStr("Materials", "Alpha"), eShort("Width", 5), eShort("Height", 1), eShort("Length", 1), ent("Blocks", nbt.NewByteArray([]byte{1, 35, 95, 159, 5})), ent("Data", nbt.NewByteArray([]byte{3, 14, 11, 1, 0})), ent("AddBlocks", nbt.NewByteArray([]byte{0x00, 0x00, 0x01})))
	legacyDoc := dec(t, mustNBT(t, "Schematic", root), model.FormatSchematic)
	lr := legacyDoc.Regions[0]
	for x, want := range []string{"minecraft:diorite", "minecraft:red_wool", "minecraft:blue_stained_glass", "minecraft:orange_terracotta", "legacy:261"} {
		must(t, lr.StateAt(x, 0, 0).Name == want, "cell%d = %v", x, lr.StateAt(x, 0, 0))
	}
	must(t, lr.StateAt(3, 0, 0).Legacy != nil && lr.StateAt(3, 0, 0).Legacy.ID == 159 && lr.StateAt(3, 0, 0).Legacy.Meta == 1, "legacy tag missing: %+v", lr.StateAt(3, 0, 0))
	legacyBack := dec(t, enc(t, legacyDoc, model.FormatSchematic).Data, model.FormatSchematic)
	for x := range 5 {
		must(t, legacyBack.Regions[0].StateAt(x, 0, 0).Equal(lr.StateAt(x, 0, 0)), "schematic round-trip cell %d: %v vs %v", x, legacyBack.Regions[0].StateAt(x, 0, 0), lr.StateAt(x, 0, 0))
	}
	modern2 := model.NewDocument(model.FormatSchematic)
	rr := model.EmptyRegion("Schematic", model.Vec3{}, v3(2, 1, 1))
	rr.SetLocal(0, 0, 0, rr.Intern(model.BlockState{Name: "minecraft:red_wool"}))
	rr.SetLocal(1, 0, 0, rr.Intern(model.BlockState{Name: "mymod:reactor_core"}))
	modern2.AddRegion(rr)
	res2 := enc(t, modern2, model.FormatSchematic)
	must(t, len(res2.Warnings) > 0, "expected fallback warning for modded block")
	back2 := dec(t, res2.Data, model.FormatSchematic)
	must(t, back2.Regions[0].StateAt(0, 0, 0).Name == "minecraft:red_wool" && back2.Regions[0].StateAt(1, 0, 0).Name == "minecraft:stone", "fallback/red wool wrong: %v %v", back2.Regions[0].StateAt(0, 0, 0), back2.Regions[0].StateAt(1, 0, 0))
}
func TestStructureAndDetection(t *testing.T) {
	doc := model.NewDocument(model.FormatNBT)
	d := model.EmptyRegion("Structure", model.Vec3{}, v3(2, 2, 1))
	d.SetLocal(0, 0, 0, d.Intern(model.BlockState{Name: "minecraft:stone"}))
	d.SetLocal(1, 0, 0, d.Intern(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north"}}))
	d.SetLocal(0, 1, 0, d.Intern(model.BlockState{Name: "minecraft:air"}))
	d.SetLocal(1, 1, 0, d.Intern(model.BlockState{Name: "minecraft:glowstone"}))
	doc.AddRegion(d)
	doc.Author = "StructureAuthor"
	back := dec(t, enc(t, doc, model.FormatNBT).Data, "")
	must(t, back.Format == model.FormatNBT && back.Regions[0].Size == v3(2, 2, 1) && back.Author == "StructureAuthor", "structure round-trip = %+v", back)
	for _, tc := range []struct {
		x, y int
		want string
	}{{0, 0, "minecraft:stone"}, {1, 0, "minecraft:oak_stairs"}, {0, 1, "minecraft:air"}, {1, 1, "minecraft:glowstone"}} {
		must(t, back.Regions[0].StateAt(tc.x, tc.y, 0).Name == tc.want, "structure (%d,%d) = %v, want %s", tc.x, tc.y, back.Regions[0].StateAt(tc.x, tc.y, 0), tc.want)
	}
	root := nbt.NewCompound(eInt("DataVersion", 3465), ent("size", writeVec3List(v3(2, 1, 2))), ent("palette", nbt.NewList(nbt.TagCompound, []nbt.Value{stateComp("minecraft:stone")})), ent("blocks", nbt.NewList(nbt.TagCompound, []nbt.Value{nbt.NewCompound(ent("pos", writeVec3List(v3(1, 0, 1))), eInt("state", 0))})))
	got := dec(t, mustNBT(t, "", root), model.FormatNBT)
	must(t, got.Regions[0].StateAt(0, 0, 0).IsAir() && got.Regions[0].StateAt(1, 0, 1).Name == "minecraft:stone", "structure block decode wrong: %v %v", got.Regions[0].StateAt(0, 0, 0), got.Regions[0].StateAt(1, 0, 1))
	_, err := Decode([]byte{}, "")
	must(t, err != nil, "empty data accepted")
	_, err = Decode([]byte("not nbt at all"), "")
	must(t, err != nil, "garbage accepted")
	good := mustNBT(t, "Schematic", nbt.NewCompound(eShort("Width", 1), eShort("Height", 1), eShort("Length", 1), ent("Palette", nbt.NewCompound(eInt("minecraft:stone", 0))), ent("BlockData", nbt.NewByteArray(encodeVarints([]uint32{0})))))
	_, err = Decode(good[:len(good)/2], "")
	must(t, err != nil, "truncated gzip accepted")
	_, err = Decode(good, model.FormatLitematic)
	must(t, err != nil, "schem accepted as litematic")
	_, _, _, err = nbt.DecodeAny([]byte("junk"))
	must(t, err != nil && !errors.Is(err, nbt.ErrEmpty), "junk decode error wrong: %v", err)
	base := model.NewDocument(model.FormatLitematic)
	rr := model.EmptyRegion("r", model.Vec3{}, v3(2, 1, 1))
	rr.SetLocal(0, 0, 0, rr.Intern(model.BlockState{Name: "minecraft:stone"}))
	rr.SetLocal(1, 0, 0, rr.Intern(model.BlockState{Name: "minecraft:red_wool"}))
	base.AddRegion(rr)
	for _, f := range model.AllFormats {
		res := enc(t, base, f)
		det := dec(t, res.Data, "")
		must(t, det.Format == f && det.NonAirCount() == 2, "%s detected as %s with non-air %d", f, det.Format, det.NonAirCount())
	}
	house := sample.BuildHouse()
	size := house.Bounds().Size()
	sx, sy, sz := size.X, size.Y, size.Z
	for _, f := range model.AllFormats {
		res := enc(t, house, f)
		must(t, len(res.Warnings) == 0, "%s unexpected warnings: %v", f, res.Warnings)
		hb := dec(t, res.Data, "")
		must(t, hb.Format == f && hb.NonAirCount() == house.NonAirCount() && hb.Bounds().Size() == size, "%s round-trip summary wrong: format=%s nonair=%d bounds=%v", f, hb.Format, hb.NonAirCount(), hb.Bounds().Size())
		r, src := hb.Regions[0], house.Regions[0]
		for idx := range sx * sy * sz {
			x, z, y := idx%sx, idx/sx%sz, idx/(sx*sz)
			want, cell := src.StateAt(x, y, z), r.StateAt(x, y, z)
			must(t, want.IsAir() == cell.IsAir(), "%s cell (%d,%d,%d): air mismatch %v vs %v", f, x, y, z, cell, want)
			if !want.IsAir() {
				if f == model.FormatSchematic {
					must(t, cell.Name == want.Name, "%s cell (%d,%d,%d): got %v, want name %s", f, x, y, z, cell, want.Name)
				} else {
					must(t, cell.Equal(want), "%s cell (%d,%d,%d): got %v, want %v", f, x, y, z, cell, want)
				}
			}
		}
	}
}
