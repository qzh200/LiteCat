package model

import "testing"

func ck(t *testing.T, ok bool, f string, a ...any) {
	if !ok {
		t.Fatalf(f, a...)
	}
}
func TestModel(t *testing.T) {
	st, err := ParseState("oak_stairs[facing=north,half=bottom]")
	ck(t, err == nil, "%v", err)
	ck(t, st.Name == "minecraft:oak_stairs" && st.Property("facing") == "north" && st.Property("half") == "bottom", "state = %+v", st)
	ck(t, st.String() == "minecraft:oak_stairs[facing=north,half=bottom]", "String = %q", st.String())
	_, err = ParseState("stone[a]")
	ck(t, err != nil, "bad property accepted")
	_, err = ParseState("")
	ck(t, err != nil, "empty accepted")
	for _, name := range []string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
		ck(t, (BlockState{Name: name}).IsAir(), "%s not air", name)
	}
	ck(t, !(BlockState{Name: "minecraft:glass"}).IsAir(), "glass is air")
	size, blocks := Vec3{2, 2, 2}, []uint32{0, 1, 2, 0, 1, 0, 0, 0}
	palette := []BlockState{AirState(), {Name: "minecraft:stone"}, {Name: "minecraft:dirt"}}
	r, err := NewRegion("r", Vec3{10, 20, 30}, size, palette, blocks)
	ck(t, err == nil, "%v", err)
	ck(t, r.Index(1, 0, 0) == 1 && r.Index(0, 0, 1) == 2 && r.Index(0, 1, 0) == 4, "index order wrong")
	st, ok := r.StateAtWorld(Vec3{11, 20, 30})
	ck(t, ok && st.Name == "minecraft:stone", "world = %v, %v", st, ok)
	_, ok = r.StateAtWorld(Vec3{9, 20, 30})
	ck(t, !ok, "outside region reported inside")
	r.Blocks[3] = 99
	ck(t, r.StateAt(1, 0, 1).IsAir(), "out-of-palette did not fall back to palette[0]")
	b := EmptyRegion("neg", Vec3{-2, -3, -4}, Vec3{2, 3, 4}).Bounds()
	ck(t, b.Min == (Vec3{-2, -3, -4}) && b.Max == (Vec3{-1, -1, -1}), "bounds = %+v", b)
	r1, r2 := EmptyRegion("a", Vec3{0, 0, 0}, Vec3{2, 1, 1}), EmptyRegion("b", Vec3{3, 0, 0}, Vec3{1, 1, 1})
	stone, dirt := BlockState{Name: "minecraft:stone"}, BlockState{Name: "minecraft:dirt"}
	r1.SetLocal(0, 0, 0, r1.Intern(stone))
	r1.SetLocal(1, 0, 0, r1.Intern(dirt))
	r2.SetLocal(0, 0, 0, r2.Intern(stone))
	doc := NewDocument(FormatLitematic)
	doc.Regions = []*Region{r1, r2}
	ck(t, doc.Bounds().Size() == (Vec3{4, 1, 1}), "bounds size = %v", doc.Bounds().Size())
	ck(t, doc.NonAirCount() == 3, "non-air = %d", doc.NonAirCount())
	usage := doc.PaletteUsage()
	ck(t, len(usage) == 2 && usage[0].State.Name == "minecraft:stone" && usage[0].Count == 2 && usage[1].State.Name == "minecraft:dirt", "usage = %+v", usage)
	flat, err := doc.Flatten()
	ck(t, err == nil, "%v", err)
	ck(t, flat.Size == (Vec3{4, 1, 1}), "flat size = %v", flat.Size)
	for x, want := range []string{"minecraft:stone", "minecraft:dirt", "minecraft:air", "minecraft:stone"} {
		ck(t, flat.StateAt(x, 0, 0).Name == want, "flat[%d] = %s, want %s", x, flat.StateAt(x, 0, 0).Name, want)
	}
	flat.SetLocal(0, 0, 0, flat.Intern(BlockState{Name: "minecraft:gold_block"}))
	ck(t, r1.StateAt(0, 0, 0).Name == "minecraft:stone", "flatten aliased source blocks")
	la := BlockState{Name: "minecraft:water", Legacy: &Legacy{ID: 8}}
	lb := BlockState{Name: "minecraft:water", Legacy: &Legacy{ID: 9}}
	ck(t, la.Key() != lb.Key(), "legacy states merged in palette key")
	ck(t, la.String() == lb.String(), "legacy leaked into display string")
	lr := EmptyRegion("r", Vec3{}, Vec3{2, 1, 1})
	ia, ib := lr.Intern(la), lr.Intern(lb)
	ck(t, ia != ib && len(lr.Palette) == 3, "legacy states merged: %d %d len=%d", ia, ib, len(lr.Palette))
	er := EmptyRegion("e", Vec3{10, 0, 0}, Vec3{1, 1, 1})
	er.Entities = []*Entity{{ID: "minecraft:pig", Pos: [3]float64{0.5, 0, 0.5}, Data: []byte{1, 2, 3}}}
	ec := er.Clone()
	ec.Entities[0].Data[0] = 9
	ck(t, er.Entities[0].Data[0] == 1 && ec.Entities[0].ID == "minecraft:pig", "entity clone aliased data")
	adoc := NewDocument(FormatSchematic)
	adoc.Regions = []*Region{r1, er}
	ck(t, adoc.EntityCount() == 1, "EntityCount = %d", adoc.EntityCount())
	aflat, err := adoc.Flatten()
	ck(t, err == nil && len(aflat.Entities) == 1 && aflat.Entities[0].Pos == [3]float64{10.5, 0, 0.5}, "flatten entity = %+v, err=%v", aflat.Entities, err)
	cr := EmptyRegion("r", Vec3{}, Vec3{1, 1, 1})
	cr.SetLocal(0, 0, 0, cr.Intern(BlockState{Name: "minecraft:stone"}))
	cdoc := NewDocument(FormatLitematic)
	cdoc.AddRegion(cr)
	cp := cdoc.Clone()
	cp.Regions[0].SetLocal(0, 0, 0, 0)
	ck(t, cdoc.Regions[0].StateAt(0, 0, 0).Name == "minecraft:stone", "clone aliases original")
	for path, want := range map[string]Format{"a.LITEMATIC": FormatLitematic, "b.schem": FormatSchem, "c.schematic": FormatSchematic, "d.nbt": FormatNBT, "e.txt": ""} {
		ck(t, FormatFromPath(path) == want, "%s -> %q, want %q", path, FormatFromPath(path), want)
	}
}
