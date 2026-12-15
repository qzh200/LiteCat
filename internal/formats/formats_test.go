package formats

import (
	"bytes"
	"errors"
	"testing"

	"litecat/internal/model"
	"litecat/internal/nbt"
	"litecat/internal/sample"
)

func mustEncodeNBT(t *testing.T, rootName string, root nbt.Value) []byte {
	t.Helper()
	data, err := nbt.EncodeAny(rootName, root, nbt.GZip)
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	return data
}

func TestBitsPerBlockAndPackedLongCount(t *testing.T) {
	cases := []struct {
		palette, want int
	}{
		{0, 0}, {1, 0}, {2, 2}, {3, 2}, {4, 2}, {5, 3}, {8, 3}, {9, 4}, {459, 9},
	}
	for _, c := range cases {
		if got := BitsPerBlock(c.palette); got != c.want {
			t.Fatalf("BitsPerBlock(%d) = %d, want %d", c.palette, got, c.want)
		}
	}
	if got := PackedLongCount(64, 5); got != 3 {
		// 64 * 3 bits = 192 bits = 3 longs.
		t.Fatalf("PackedLongCount = %d", got)
	}
	if got := PackedLongCount(1000, 1); got != 0 {
		t.Fatalf("single palette longs = %d", got)
	}
}

func TestBitstreamStraddlesLongBoundary(t *testing.T) {
	const volume = 1000
	paletteSize := 459 // 9 bits: crosses a 64-bit boundary every few blocks
	indices := make([]uint32, volume)
	for i := range indices {
		indices[i] = uint32((i*37 + 11) % paletteSize)
	}
	if got := len(PackBlockStates(indices, paletteSize)); got != PackedLongCount(volume, paletteSize) {
		t.Fatalf("packed longs = %d, want %d", got, PackedLongCount(volume, paletteSize))
	}
	data := PackBlockStates(indices, paletteSize)
	got, missing := UnpackBlockStates(data, volume, paletteSize)
	if missing != 0 {
		t.Fatalf("missing = %d", missing)
	}
	for i := range indices {
		if got[i] != indices[i] {
			t.Fatalf("index %d = %d, want %d", i, got[i], indices[i])
		}
	}
	// Truncation leaves the tail at palette[0] and reports the missing count.
	short, missing := UnpackBlockStates(data[:len(data)-1], volume, paletteSize)
	if missing <= 0 {
		t.Fatal("truncated array reported no missing tail")
	}
	for i := volume - missing; i < volume; i++ {
		if short[i] != 0 {
			t.Fatalf("truncated tail[%d] = %d", i, short[i])
		}
	}
}

func TestLitematicTwoBitMinimum(t *testing.T) {
	// Palette of 2 entries must still use 2 bits per block, not 1.
	palette := []model.BlockState{{Name: "minecraft:stone"}, {Name: "minecraft:dirt"}}
	blocks := []uint32{1, 1, 0, 1}
	packed := PackBlockStates(blocks, len(palette))
	if len(packed) != 1 || packed[0] != 0x45 {
		t.Fatalf("packed = %v, want [0x45]", packed)
	}
	got, _ := UnpackBlockStates(packed, 4, len(palette))
	for i, want := range blocks {
		if got[i] != want {
			t.Fatalf("got[%d] = %d, want %d", i, got[i], want)
		}
	}
}

func TestDecodeLitematicReferenceEdgeCases(t *testing.T) {
	// Negative size region normalized to min corner + abs size.
	negBlocks := PackBlockStates([]uint32{1, 0}, 2)
	// Cross-boundary region: 41 cells, 5-entry palette (3 bits -> 123 bits ->
	// 2 longs, cells cross the 64-bit boundary).
	const crossVol = 41
	crossPalette := []nbt.Value{
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:air")}),
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:oak_stairs")},
			nbt.Entry{Name: "Properties", Value: nbt.NewCompound(
				nbt.Entry{Name: "facing", Value: nbt.NewString("east")},
				nbt.Entry{Name: "half", Value: nbt.NewByte(1)},
			)}),
		nbt.NewCompound(), // missing Name: index 2 becomes air without shifting later entries
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:stone")}),
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:glowstone")}),
	}
	crossIndices := make([]uint32, crossVol)
	for i := range crossIndices {
		crossIndices[i] = uint32(i % 5)
	}
	crossPacked := PackBlockStates(crossIndices, len(crossPalette))

	// Truncated region: 10 cells, 2 palette, needs 5 longs at 2 bits; give 1.
	truncPalette := nbt.NewList(nbt.TagCompound, []nbt.Value{
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:air")}),
		nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:stone")}),
	})
	truncPacked := []int64{-1}

	regions := nbt.NewCompound(
		nbt.Entry{Name: "Neg", Value: nbt.NewCompound(
			nbt.Entry{Name: "Position", Value: writeVec3Compound(model.Vec3{X: 10, Y: 0, Z: 0})},
			nbt.Entry{Name: "Size", Value: writeVec3Compound(model.Vec3{X: -2, Y: 1, Z: 1})},
			nbt.Entry{Name: "BlockStatePalette", Value: nbt.NewList(nbt.TagCompound, []nbt.Value{
				nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:stone")}),
				nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:dirt")}),
			})},
			nbt.Entry{Name: "BlockStates", Value: nbt.NewLongArray(negBlocks)},
		)},
		nbt.Entry{Name: "Single", Value: nbt.NewCompound(
			nbt.Entry{Name: "Position", Value: writeVec3Compound(model.Vec3{})},
			nbt.Entry{Name: "Size", Value: writeVec3Compound(model.Vec3{X: 1, Y: 4, Z: 1})},
			nbt.Entry{Name: "BlockStatePalette", Value: nbt.NewList(nbt.TagCompound, []nbt.Value{
				nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:gold_block")}),
			})},
			// No BlockStates: single-state palette.
		)},
		nbt.Entry{Name: "Cross", Value: nbt.NewCompound(
			nbt.Entry{Name: "Position", Value: writeVec3Compound(model.Vec3{})},
			nbt.Entry{Name: "Size", Value: writeVec3Compound(model.Vec3{X: crossVol, Y: 1, Z: 1})},
			nbt.Entry{Name: "BlockStatePalette", Value: nbt.NewList(nbt.TagCompound, crossPalette)},
			nbt.Entry{Name: "BlockStates", Value: nbt.NewList(nbt.TagLong, []nbt.Value{
				nbt.NewLong(crossPacked[0]), nbt.NewLong(crossPacked[1]),
			})},
		)},
		nbt.Entry{Name: "Trunc", Value: nbt.NewCompound(
			nbt.Entry{Name: "Position", Value: writeVec3Compound(model.Vec3{})},
			nbt.Entry{Name: "Size", Value: writeVec3Compound(model.Vec3{X: 10, Y: 1, Z: 1})},
			nbt.Entry{Name: "BlockStatePalette", Value: truncPalette},
			nbt.Entry{Name: "BlockStates", Value: nbt.NewLongArray(truncPacked)},
		)},
	)
	root := nbt.NewCompound(
		nbt.Entry{Name: "Version", Value: nbt.NewInt(6)},
		nbt.Entry{Name: "MinecraftDataVersion", Value: nbt.NewInt(3465)},
		nbt.Entry{Name: "Metadata", Value: nbt.NewCompound(
			nbt.Entry{Name: "Name", Value: nbt.NewString("Edge Cases")},
		)},
		nbt.Entry{Name: "Regions", Value: regions},
	)
	data := mustEncodeNBT(t, "NotTheRootName", root)
	doc, err := Decode(data, model.FormatLitematic)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != "Edge Cases" || doc.DataVersion != 3465 || doc.LitematicVersion != 6 {
		t.Fatalf("metadata = %+v", doc)
	}
	if len(doc.Regions) != 4 {
		t.Fatalf("regions = %d", len(doc.Regions))
	}
	neg := doc.Regions[0]
	if neg.Origin != (model.Vec3{X: 8}) || neg.Size != (model.Vec3{X: 2, Y: 1, Z: 1}) {
		t.Fatalf("negative region normalized to origin %v size %v", neg.Origin, neg.Size)
	}
	if neg.StateAt(0, 0, 0).Name != "minecraft:dirt" || neg.StateAt(1, 0, 0).Name != "minecraft:stone" {
		t.Fatalf("negative region blocks wrong: %v %v", neg.StateAt(0, 0, 0), neg.StateAt(1, 0, 0))
	}
	single := doc.Regions[1]
	if single.Volume() != 4 || !single.StateAt(0, 3, 0).Equal(model.BlockState{Name: "minecraft:gold_block"}) {
		t.Fatalf("single palette region wrong: %v", single.StateAt(0, 3, 0))
	}
	cross := doc.Regions[2]
	if len(cross.Palette) != 5 {
		t.Fatalf("cross palette len = %d", len(cross.Palette))
	}
	if cross.Palette[1].Name != "minecraft:oak_stairs" || cross.Palette[1].Props["half"] != "1" {
		t.Fatalf("property stringification wrong: %+v", cross.Palette[1])
	}
	if !cross.Palette[2].IsAir() {
		t.Fatalf("bad palette entry did not occupy index 2: %+v", cross.Palette)
	}
	for i := range crossVol {
		want := uint32(i % 5)
		gotIdx := cross.StateIndexAt(i, 0, 0)
		if gotIdx != want {
			t.Fatalf("cross cell %d = %d, want %d", i, gotIdx, want)
		}
	}
	trunc := doc.Regions[3]
	if !trunc.StateAt(9, 0, 0).IsAir() {
		t.Fatalf("truncated tail should resolve to palette[0], got %v", trunc.StateAt(9, 0, 0))
	}
	if len(doc.Issues) == 0 {
		t.Fatal("expected issues for bad palette entry and truncated BlockStates")
	}

	// Missing Regions must fail, not silently decode.
	bad := nbt.NewCompound(nbt.Entry{Name: "Version", Value: nbt.NewInt(6)})
	if _, err := Decode(mustEncodeNBT(t, "", bad), model.FormatLitematic); err == nil {
		t.Fatal("non-litematic accepted")
	}
}

func TestLitematicRoundTrip(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "Round Trip"
	doc.Author = "Tester"
	doc.DataVersion = 3465

	r1 := model.EmptyRegion("main", model.Vec3{X: -4, Y: 2, Z: 7}, model.Vec3{X: 5, Y: 3, Z: 2})
	states := []model.BlockState{
		{Name: "minecraft:air"},
		{Name: "minecraft:stone"},
		{Name: "minecraft:oak_stairs", Props: map[string]string{"half": "top", "facing": "east"}},
		{Name: "minecraft:glowstone"},
		{Name: "minecraft:water", Props: map[string]string{"level": "0"}},
		{Name: "minecraft:glass"},
		{Name: "minecraft:dirt"},
	}
	idxs := make([]uint32, len(states))
	for i := range states {
		idxs[i] = r1.Intern(states[i])
	}
	for i := range r1.Blocks {
		r1.Blocks[i] = idxs[i%len(idxs)]
	}
	doc.AddRegion(r1)

	r2 := model.EmptyRegion("single", model.Vec3{X: 10, Y: 0, Z: 0}, model.Vec3{X: 2, Y: 1, Z: 2})
	r2.SetLocal(0, 0, 0, r2.Intern(model.BlockState{Name: "minecraft:diamond_block"}))
	r2.SetLocal(1, 0, 1, r2.Intern(model.BlockState{Name: "minecraft:emerald_block"}))
	doc.AddRegion(r2)

	res, err := Encode(doc, model.FormatLitematic)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", res.Warnings)
	}
	if len(res.Data) < 2 || res.Data[0] != 0x1f || res.Data[1] != 0x8b {
		t.Fatal("litematic export is not gzip")
	}
	got, err := Decode(res.Data, model.FormatLitematic)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != doc.Name || got.Author != doc.Author || len(got.Regions) != 2 {
		t.Fatalf("round-trip metadata/regions wrong: %+v", got)
	}
	for ri, want := range doc.Regions {
		have := got.Regions[ri]
		if have.Name != want.Name || have.Origin != want.Origin || have.Size != want.Size {
			t.Fatalf("region %d geometry %v %v vs %v %v", ri, have.Origin, have.Size, want.Origin, want.Size)
		}
		if have.Volume() != want.Volume() {
			t.Fatalf("region %d volume mismatch", ri)
		}
		for i := range want.Blocks {
			ws := want.StateOf(want.Blocks[i])
			hs := have.StateOf(have.Blocks[i])
			if !ws.Equal(hs) {
				t.Fatalf("region %d block %d: got %v, want %v", ri, i, hs, ws)
			}
		}
	}
}

func TestSchemVersionsAndRoundTrip(t *testing.T) {
	// v1: root-level Palette + BlockData varints.
	data := encodeVarints([]uint32{0, 1, 2, 1})
	v1Root := nbt.NewCompound(
		nbt.Entry{Name: "Width", Value: nbt.NewShort(2)},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(2)},
		nbt.Entry{Name: "Palette", Value: nbt.NewCompound(
			nbt.Entry{Name: "minecraft:air", Value: nbt.NewInt(0)},
			nbt.Entry{Name: "minecraft:stone", Value: nbt.NewInt(1)},
			nbt.Entry{Name: "minecraft:oak_stairs[facing=east,half=top]", Value: nbt.NewInt(2)},
		)},
		nbt.Entry{Name: "BlockData", Value: nbt.NewByteArray(data)},
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(3465)},
	)
	doc, err := Decode(mustEncodeNBT(t, "Schematic", v1Root), model.FormatSchem)
	if err != nil {
		t.Fatal(err)
	}
	if doc.FormatVersion != 1 || doc.Regions[0].Size != (model.Vec3{X: 2, Y: 1, Z: 2}) {
		t.Fatalf("v1 doc = %+v", doc)
	}
	if doc.Regions[0].StateAt(1, 0, 0).Name != "minecraft:stone" {
		t.Fatalf("v1 block = %v", doc.Regions[0].StateAt(1, 0, 0))
	}
	st := doc.Regions[0].StateAt(0, 0, 1)
	if st.Props["facing"] != "east" || st.Props["half"] != "top" {
		t.Fatalf("v1 props = %+v", st)
	}

	// v2: nested Blocks {Palette, Data}, Offset and Metadata.
	v2Blocks := nbt.NewCompound(
		nbt.Entry{Name: "Palette", Value: nbt.NewCompound(
			nbt.Entry{Name: "minecraft:air", Value: nbt.NewInt(0)},
			nbt.Entry{Name: "minecraft:red_wool", Value: nbt.NewInt(1)},
		)},
		nbt.Entry{Name: "Data", Value: nbt.NewByteArray(encodeVarints([]uint32{0, 1, 1, 0}))},
	)
	v2Root := nbt.NewCompound(
		nbt.Entry{Name: "Version", Value: nbt.NewInt(2)},
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(3465)},
		nbt.Entry{Name: "Metadata", Value: nbt.NewCompound(
			nbt.Entry{Name: "Name", Value: nbt.NewString("V2")},
			nbt.Entry{Name: "Author", Value: nbt.NewString("Someone")},
		)},
		nbt.Entry{Name: "Width", Value: nbt.NewShort(2)},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(2)},
		nbt.Entry{Name: "Offset", Value: writeVec3List(model.Vec3{X: 3, Y: 4, Z: 5})},
		nbt.Entry{Name: "Blocks", Value: v2Blocks},
	)
	doc2, err := Decode(mustEncodeNBT(t, "Schematic", v2Root), model.FormatSchem)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Name != "V2" || doc2.Author != "Someone" || doc2.FormatVersion != 2 {
		t.Fatalf("v2 metadata = %+v", doc2)
	}
	if doc2.Regions[0].Origin != (model.Vec3{X: 3, Y: 4, Z: 5}) {
		t.Fatalf("v2 offset = %v", doc2.Regions[0].Origin)
	}
	if doc2.Regions[0].StateAt(1, 0, 0).Name != "minecraft:red_wool" {
		t.Fatalf("v2 block wrong: %v", doc2.Regions[0].StateAt(1, 0, 0))
	}

	// v3: root -> Schematic -> Blocks {BlockPalette, Data}.
	v3Inner := nbt.NewCompound(
		nbt.Entry{Name: "Version", Value: nbt.NewInt(3)},
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(3955)},
		nbt.Entry{Name: "Width", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(2)},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Blocks", Value: nbt.NewCompound(
			nbt.Entry{Name: "BlockPalette", Value: nbt.NewCompound(
				nbt.Entry{Name: "minecraft:air", Value: nbt.NewInt(0)},
				nbt.Entry{Name: "minecraft:glass", Value: nbt.NewInt(1)},
			)},
			nbt.Entry{Name: "Data", Value: nbt.NewByteArray(encodeVarints([]uint32{1, 0}))},
		)},
	)
	v3Root := nbt.NewCompound(nbt.Entry{Name: "Schematic", Value: v3Inner})
	doc3, err := Decode(mustEncodeNBT(t, "", v3Root), model.FormatSchem)
	if err != nil {
		t.Fatal(err)
	}
	if doc3.FormatVersion != 3 || doc3.Regions[0].Size != (model.Vec3{X: 1, Y: 2, Z: 1}) {
		t.Fatalf("v3 doc = %+v", doc3)
	}
	if doc3.Regions[0].StateAt(0, 0, 0).Name != "minecraft:glass" || !doc3.Regions[0].StateAt(0, 1, 0).IsAir() {
		t.Fatalf("v3 order wrong: %v / %v", doc3.Regions[0].StateAt(0, 0, 0), doc3.Regions[0].StateAt(0, 1, 0))
	}

	// Sponge v2 export round trip.
	modern := model.NewDocument(model.FormatSchem)
	modern.Name = "Modern"
	modern.Author = "LiteCat"
	r := model.EmptyRegion("Schematic", model.Vec3{}, model.Vec3{X: 3, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(1, 0, 0, r.Intern(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north", "half": "bottom"}}))
	r.SetLocal(2, 0, 0, r.Intern(model.BlockState{Name: "minecraft:red_wool"}))
	r.SetLocal(0, 1, 0, r.Intern(model.BlockState{Name: "minecraft:glowstone"}))
	modern.AddRegion(r)

	res, err := Encode(modern, model.FormatSchem)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(res.Data, "")
	if err != nil {
		t.Fatal(err)
	}
	if back.Format != model.FormatSchem || back.Name != "Modern" || back.Regions[0].Size != (model.Vec3{X: 3, Y: 2, Z: 1}) {
		t.Fatalf("schem round-trip doc = %+v", back)
	}
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{0, 0, "minecraft:stone"}, {1, 0, "minecraft:oak_stairs"}, {2, 0, "minecraft:red_wool"},
		{0, 1, "minecraft:glowstone"}, {1, 1, "minecraft:air"},
	} {
		got := back.Regions[0].StateAt(tc.x, tc.y, 0)
		if got.Name != tc.want {
			t.Fatalf("schem cell (%d,%d) = %v, want %s", tc.x, tc.y, got, tc.want)
		}
	}
	if back.Regions[0].StateAt(1, 0, 0).Props["facing"] != "north" {
		t.Fatalf("schem props lost: %v", back.Regions[0].StateAt(1, 0, 0))
	}
}

func TestSchematicLegacyMappingAndRoundTrip(t *testing.T) {
	// Width 5, Height 1, Length 1. Last cell uses AddBlocks high nibble
	// (id 0x105 = 261) to exercise the extended id path.
	width, height, length := 5, 1, 1
	blocks := []byte{1, 35, 95, 159, 5}
	meta := []byte{3, 14, 11, 1, 0} // diorite, red wool, blue stained glass, orange terracotta, id 5 low=5
	// index 4 is even, so its AddBlocks high bits live in the low nibble of byte 2.
	add := []byte{0x00, 0x00, 0x01}
	root := nbt.NewCompound(
		nbt.Entry{Name: "Materials", Value: nbt.NewString("Alpha")},
		nbt.Entry{Name: "Width", Value: nbt.NewShort(int16(width))},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(int16(height))},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(int16(length))},
		nbt.Entry{Name: "Blocks", Value: nbt.NewByteArray(blocks)},
		nbt.Entry{Name: "Data", Value: nbt.NewByteArray(meta)},
		nbt.Entry{Name: "AddBlocks", Value: nbt.NewByteArray(add)},
	)
	doc, err := Decode(mustEncodeNBT(t, "Schematic", root), model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	r := doc.Regions[0]
	if got := r.StateAt(0, 0, 0); got.Name != "minecraft:diorite" {
		t.Fatalf("cell0 = %v", got)
	}
	if got := r.StateAt(1, 0, 0); got.Name != "minecraft:red_wool" {
		t.Fatalf("cell1 = %v", got)
	}
	if got := r.StateAt(2, 0, 0); got.Name != "minecraft:blue_stained_glass" {
		t.Fatalf("cell2 = %v", got)
	}
	if got := r.StateAt(3, 0, 0); got.Name != "minecraft:orange_terracotta" {
		t.Fatalf("cell3 = %v", got)
	}
	if got := r.StateAt(4, 0, 0); got.Name != "legacy:261" {
		t.Fatalf("cell4 = %v, want legacy:261", got)
	}
	if r.StateAt(3, 0, 0).Legacy == nil || r.StateAt(3, 0, 0).Legacy.ID != 159 || r.StateAt(3, 0, 0).Legacy.Meta != 1 {
		t.Fatalf("legacy tag missing: %+v", r.StateAt(3, 0, 0))
	}

	// Direct .schematic round trip preserves exact legacy ids and metadata.
	res, err := Encode(doc, model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(res.Data, model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	for x := range width {
		if !back.Regions[0].StateAt(x, 0, 0).Equal(r.StateAt(x, 0, 0)) {
			t.Fatalf("schematic round-trip cell %d: %v vs %v", x, back.Regions[0].StateAt(x, 0, 0), r.StateAt(x, 0, 0))
		}
	}

	// Modern -> .schematic: known states map, unknown modded states fall back
	// to stone with a warning.
	modern := model.NewDocument(model.FormatSchematic)
	rr := model.EmptyRegion("Schematic", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 1})
	rr.SetLocal(0, 0, 0, rr.Intern(model.BlockState{Name: "minecraft:red_wool"}))
	rr.SetLocal(1, 0, 0, rr.Intern(model.BlockState{Name: "mymod:reactor_core"}))
	modern.AddRegion(rr)
	res2, err := Encode(modern, model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.Warnings) == 0 {
		t.Fatal("expected fallback warning for modded block")
	}
	back2, err := Decode(res2.Data, model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	if back2.Regions[0].StateAt(0, 0, 0).Name != "minecraft:red_wool" {
		t.Fatalf("red wool lost: %v", back2.Regions[0].StateAt(0, 0, 0))
	}
	if back2.Regions[0].StateAt(1, 0, 0).Name != "minecraft:stone" {
		t.Fatalf("fallback = %v", back2.Regions[0].StateAt(1, 0, 0))
	}
}

func TestStructureNBT(t *testing.T) {
	doc := model.NewDocument(model.FormatNBT)
	d := model.EmptyRegion("Structure", model.Vec3{}, model.Vec3{X: 2, Y: 2, Z: 1})
	d.SetLocal(0, 0, 0, d.Intern(model.BlockState{Name: "minecraft:stone"}))
	d.SetLocal(1, 0, 0, d.Intern(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north"}}))
	d.SetLocal(0, 1, 0, d.Intern(model.BlockState{Name: "minecraft:air"}))
	d.SetLocal(1, 1, 0, d.Intern(model.BlockState{Name: "minecraft:glowstone"}))
	doc.AddRegion(d)
	doc.Author = "StructureAuthor"

	res, err := Encode(doc, model.FormatNBT)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(res.Data, "")
	if err != nil {
		t.Fatal(err)
	}
	if back.Format != model.FormatNBT || back.Regions[0].Size != (model.Vec3{X: 2, Y: 2, Z: 1}) {
		t.Fatalf("structure round-trip = %+v", back)
	}
	if back.Author != "StructureAuthor" {
		t.Fatalf("author = %q", back.Author)
	}
	for _, tc := range []struct {
		x, y int
		want string
	}{
		{0, 0, "minecraft:stone"}, {1, 0, "minecraft:oak_stairs"}, {0, 1, "minecraft:air"}, {1, 1, "minecraft:glowstone"},
	} {
		if got := back.Regions[0].StateAt(tc.x, tc.y, 0); got.Name != tc.want {
			t.Fatalf("structure (%d,%d) = %v, want %s", tc.x, tc.y, got, tc.want)
		}
	}

	// Handcrafted vanilla structure: palette[0] is NOT air, missing positions
	// must still be air, and explicit positions fill the rest.
	root := nbt.NewCompound(
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(3465)},
		nbt.Entry{Name: "size", Value: writeVec3List(model.Vec3{X: 2, Y: 1, Z: 2})},
		nbt.Entry{Name: "palette", Value: nbt.NewList(nbt.TagCompound, []nbt.Value{
			nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString("minecraft:stone")}),
		})},
		nbt.Entry{Name: "blocks", Value: nbt.NewList(nbt.TagCompound, []nbt.Value{
			nbt.NewCompound(
				nbt.Entry{Name: "pos", Value: writeVec3List(model.Vec3{X: 1, Y: 0, Z: 1})},
				nbt.Entry{Name: "state", Value: nbt.NewInt(0)},
			),
		})},
	)
	got, err := Decode(mustEncodeNBT(t, "", root), model.FormatNBT)
	if err != nil {
		t.Fatal(err)
	}
	if got.Regions[0].StateAt(0, 0, 0).IsAir() == false {
		t.Fatal("unlisted position should be air")
	}
	if got.Regions[0].StateAt(1, 0, 1).Name != "minecraft:stone" {
		t.Fatalf("listed position wrong: %v", got.Regions[0].StateAt(1, 0, 1))
	}
}

func TestDecodeRejectsGarbageAndTruncation(t *testing.T) {
	if _, err := Decode([]byte{}, ""); err == nil {
		t.Fatal("empty data accepted")
	}
	if _, err := Decode([]byte("not nbt at all"), ""); err == nil {
		t.Fatal("garbage accepted")
	}
	good := mustEncodeNBT(t, "Schematic", nbt.NewCompound(
		nbt.Entry{Name: "Width", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(1)},
		nbt.Entry{Name: "Palette", Value: nbt.NewCompound(nbt.Entry{Name: "minecraft:stone", Value: nbt.NewInt(0)})},
		nbt.Entry{Name: "BlockData", Value: nbt.NewByteArray(encodeVarints([]uint32{0}))},
	))
	if _, err := Decode(good[:len(good)/2], ""); err == nil {
		t.Fatal("truncated gzip accepted")
	}
	if _, err := Decode(good, model.FormatLitematic); err == nil {
		t.Fatal("schem accepted as litematic")
	}
}

func TestDetectFormatFromContent(t *testing.T) {
	// Round-trip each format through auto-detection.
	base := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(1, 0, 0, r.Intern(model.BlockState{Name: "minecraft:red_wool"}))
	base.AddRegion(r)
	for _, f := range model.AllFormats {
		res, err := Encode(base, f)
		if err != nil {
			t.Fatalf("%s encode: %v", f, err)
		}
		doc, err := Decode(res.Data, "")
		if err != nil {
			t.Fatalf("%s auto decode: %v", f, err)
		}
		if doc.Format != f {
			t.Fatalf("%s detected as %s", f, doc.Format)
		}
		if doc.NonAirCount() != 2 {
			t.Fatalf("%s non-air = %d", f, doc.NonAirCount())
		}
	}
}

func TestHouseRoundTripAllFormats(t *testing.T) {
	doc := sample.BuildHouse()
	b := doc.Bounds()
	size := b.Size()
	for _, f := range model.AllFormats {
		res, err := Encode(doc, f)
		if err != nil {
			t.Fatalf("%s encode: %v", f, err)
		}
		if len(res.Warnings) > 0 {
			t.Fatalf("%s unexpected warnings: %v", f, res.Warnings)
		}
		back, err := Decode(res.Data, "")
		if err != nil {
			t.Fatalf("%s decode: %v", f, err)
		}
		if back.Format != f {
			t.Fatalf("%s detected as %s", f, back.Format)
		}
		if back.NonAirCount() != doc.NonAirCount() {
			t.Fatalf("%s non-air = %d, want %d", f, back.NonAirCount(), doc.NonAirCount())
		}
		if back.Bounds().Size() != size {
			// Legacy .schematic uses a bounding box too, so all formats should
			// preserve the house bounding box exactly.
			t.Fatalf("%s bounds = %v, want %v", f, back.Bounds().Size(), size)
		}
		r := back.Regions[0]
		src := doc.Regions[0]
		for y := range size.Y {
			for z := range size.Z {
				for x := range size.X {
					want := src.StateAt(x, y, z)
					got := r.StateAt(x, y, z)
					if want.IsAir() != got.IsAir() {
						t.Fatalf("%s cell (%d,%d,%d): air mismatch %v vs %v", f, x, y, z, got, want)
					}
					if want.IsAir() {
						continue
					}
					if f == model.FormatSchematic {
						// Classic format stores no modern properties; names must survive.
						if got.Name != want.Name {
							t.Fatalf("%s cell (%d,%d,%d): got %v, want name %s", f, x, y, z, got, want.Name)
						}
					} else if !got.Equal(want) {
						t.Fatalf("%s cell (%d,%d,%d): got %v, want %v", f, x, y, z, got, want)
					}
				}
			}
		}
	}
}

func TestErrorsAreWrapped(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("junk")
	_, _, _, err := nbt.DecodeAny(buf.Bytes())
	if err == nil {
		t.Fatal("junk decoded")
	}
	if errors.Is(err, nbt.ErrEmpty) {
		t.Fatal("junk reported as empty")
	}
}
