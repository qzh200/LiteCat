package model

import "testing"

func TestParseState(t *testing.T) {
	st, err := ParseState("oak_stairs[facing=north,half=bottom]")
	if err != nil {
		t.Fatal(err)
	}
	if st.Name != "minecraft:oak_stairs" {
		t.Fatalf("name = %q", st.Name)
	}
	if st.Property("facing") != "north" || st.Property("half") != "bottom" {
		t.Fatalf("props = %v", st.Props)
	}
	got := st.String()
	want := "minecraft:oak_stairs[facing=north,half=bottom]"
	if got != want {
		t.Fatalf("String = %q, want %q", got, want)
	}
	if _, err := ParseState("stone[a]"); err == nil {
		t.Fatal("bad property accepted")
	}
	if _, err := ParseState(""); err == nil {
		t.Fatal("empty accepted")
	}
}

func TestAirVariants(t *testing.T) {
	for _, name := range []string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
		if !(BlockState{Name: name}).IsAir() {
			t.Fatalf("%s not air", name)
		}
	}
	if (BlockState{Name: "minecraft:glass"}).IsAir() {
		t.Fatal("glass is air")
	}
}

func TestRegionIndexOrderAndFallback(t *testing.T) {
	// 2x2x2 region; set (1,0,0), (0,1,0), (0,0,1).
	size := Vec3{2, 2, 2}
	blocks := make([]uint32, 8)
	palette := []BlockState{AirState(), {Name: "minecraft:stone"}, {Name: "minecraft:dirt"}}
	blocks[0] = 0
	blocks[1] = 1 // x=1
	blocks[2] = 2 // z=1
	blocks[4] = 1 // y=1
	r, err := NewRegion("r", Vec3{10, 20, 30}, size, palette, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if r.Index(1, 0, 0) != 1 || r.Index(0, 0, 1) != 2 || r.Index(0, 1, 0) != 4 {
		t.Fatal("index order is not x-fastest, then z, then y")
	}
	if st, ok := r.StateAtWorld(Vec3{11, 20, 30}); !ok || st.Name != "minecraft:stone" {
		t.Fatalf("world (11,20,30) = %v, %v", st, ok)
	}
	if _, ok := r.StateAtWorld(Vec3{9, 20, 30}); ok {
		t.Fatal("outside region reported inside")
	}
	// Out-of-palette index falls back to palette[0] (air).
	r.Blocks[3] = 99
	if !r.StateAt(1, 0, 1).IsAir() {
		t.Fatal("out-of-palette did not fall back to palette[0]")
	}
}

func TestPaletteUsageAndFlatten(t *testing.T) {
	r1 := EmptyRegion("a", Vec3{0, 0, 0}, Vec3{2, 1, 1})
	stone := BlockState{Name: "minecraft:stone"}
	dirt := BlockState{Name: "minecraft:dirt"}
	r1.SetLocal(0, 0, 0, r1.Intern(stone))
	r1.SetLocal(1, 0, 0, r1.Intern(dirt))

	r2 := EmptyRegion("b", Vec3{3, 0, 0}, Vec3{1, 1, 1})
	r2.SetLocal(0, 0, 0, r2.Intern(stone))

	doc := NewDocument(FormatLitematic)
	doc.AddRegion(r1)
	doc.AddRegion(r2)

	b := doc.Bounds()
	if b.Size() != (Vec3{4, 1, 1}) {
		t.Fatalf("bounds size = %v", b.Size())
	}
	if doc.NonAirCount() != 3 {
		t.Fatalf("non-air = %d", doc.NonAirCount())
	}
	usage := doc.PaletteUsage()
	if len(usage) != 2 || usage[0].State.Name != "minecraft:stone" || usage[0].Count != 2 || usage[1].State.Name != "minecraft:dirt" {
		t.Fatalf("usage = %+v", usage)
	}
	flat, err := doc.Flatten()
	if err != nil {
		t.Fatal(err)
	}
	if flat.Size != (Vec3{4, 1, 1}) {
		t.Fatalf("flat size = %v", flat.Size)
	}
	for x, want := range []string{"minecraft:stone", "minecraft:dirt", "minecraft:air", "minecraft:stone"} {
		if got := flat.StateAt(x, 0, 0).Name; got != want {
			t.Fatalf("flat[%d] = %s, want %s", x, got, want)
		}
	}
	// Flattening must not alias the source palette or blocks.
	flat.SetLocal(0, 0, 0, flat.Intern(BlockState{Name: "minecraft:gold_block"}))
	if r1.StateAt(0, 0, 0).Name != "minecraft:stone" {
		t.Fatal("flatten aliased source blocks")
	}
}

func TestNegativeNormalizedRegionOriginAndBounds(t *testing.T) {
	r := EmptyRegion("neg", Vec3{-2, -3, -4}, Vec3{2, 3, 4})
	if r.Bounds().Min != (Vec3{-2, -3, -4}) || r.Bounds().Max != (Vec3{-1, -1, -1}) {
		t.Fatalf("bounds = %+v", r.Bounds())
	}
}

func TestLegacyDistinguishesStatesInPalette(t *testing.T) {
	a := BlockState{Name: "minecraft:water", Legacy: &Legacy{ID: 8}}
	b := BlockState{Name: "minecraft:water", Legacy: &Legacy{ID: 9}}
	if a.Key() == b.Key() {
		t.Fatal("legacy states merged in palette key")
	}
	if a.String() != b.String() {
		t.Fatal("legacy leaked into display string")
	}
	r := EmptyRegion("r", Vec3{}, Vec3{2, 1, 1})
	ia := r.Intern(a)
	ib := r.Intern(b)
	if ia == ib || len(r.Palette) != 3 {
		t.Fatalf("legacy states merged: %d %d len=%d", ia, ib, len(r.Palette))
	}
}

func TestCloneIsDeep(t *testing.T) {
	r := EmptyRegion("r", Vec3{}, Vec3{1, 1, 1})
	r.SetLocal(0, 0, 0, r.Intern(BlockState{Name: "minecraft:stone"}))
	doc := NewDocument(FormatLitematic)
	doc.AddRegion(r)
	cp := doc.Clone()
	cp.Regions[0].SetLocal(0, 0, 0, 0)
	if doc.Regions[0].StateAt(0, 0, 0).Name != "minecraft:stone" {
		t.Fatal("clone aliases original")
	}
}

func TestFormatDetection(t *testing.T) {
	cases := map[string]Format{
		"a.LITEMATIC": FormatLitematic,
		"b.schem":     FormatSchem,
		"c.schematic": FormatSchematic,
		"d.nbt":       FormatNBT,
		"e.txt":       "",
	}
	for path, want := range cases {
		if got := FormatFromPath(path); got != want {
			t.Fatalf("%s -> %q, want %q", path, got, want)
		}
	}
}
