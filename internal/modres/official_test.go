package modres

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeOfficialFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadOfficialDirReadsBlocksModelsTexturesAndDefaults(t *testing.T) {
	dir := t.TempDir()
	writeOfficialFile(t, dir, "assets/minecraft/blockstates/stone.json", []byte(`{"variants":{"":{"model":"minecraft:block/stone"}}}`))
	writeOfficialFile(t, dir, "assets/minecraft/blockstates/stairs.json", []byte(`{"variants":{"facing=east,half=bottom,shape=straight":{"model":"minecraft:block/stone"},"facing=north,half=bottom,shape=straight":{"model":"minecraft:block/stone"}}}`))
	writeOfficialFile(t, dir, "assets/minecraft/blockstates/fence.json", []byte(`{"multipart":[{"when":{"north":"true"},"apply":{"model":"minecraft:block/stone"}},{"apply":{"model":"minecraft:block/stone"}}]}`))
	writeOfficialFile(t, dir, "assets/minecraft/models/block/stone.json", []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/stone"}}`))
	writeOfficialFile(t, dir, "assets/minecraft/textures/block/stone.png", solidPNG(t, color.NRGBA{R: 12, G: 180, B: 90, A: 255}))
	writeOfficialFile(t, dir, "assets/minecraft/textures/entity/pig/pig.png", solidPNG(t, color.NRGBA{R: 240, G: 160, B: 170, A: 255}))
	writeOfficialFile(t, dir, "assets/minecraft/textures/entity/armorstand/wood.png", solidPNG(t, color.NRGBA{R: 180, G: 130, B: 80, A: 255}))
	writeOfficialFile(t, dir, "assets/minecraft/lang/zh_cn.json", []byte(`{"block.minecraft.stone":"版本石头","entity.minecraft.pig":"猪"}`))
	writeOfficialFile(t, dir, "assets/minecraft/lang/en_us.json", []byte(`{"block.minecraft.stone":"Version Stone","entity.minecraft.pig":"Pig","entity.minecraft.cow":"Cow","entity.minecraft.armor_stand":"Armor Stand","entity.minecraft.tropical_fish.predefined.0":"Tropical Fish","entity.not_summonable":"Not Summonable"}`))
	st, err := LoadOfficialDir(dir)
	if err != nil {
		t.Fatalf("LoadOfficialDir: %v", err)
	}
	ids := st.BlockIDs()
	want := []string{"minecraft:fence", "minecraft:stairs", "minecraft:stone"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("BlockIDs = %v, want %v", ids, want)
	}
	if cn, ok := st.BlockName("minecraft", "stone"); !ok || cn != "版本石头" {
		t.Fatalf("BlockName = %q,%v", cn, ok)
	}
	if img := st.Texture("minecraft:block/stone"); img == nil {
		t.Fatal("version texture not loaded")
	}
	model, ok := st.ResolveBlock("minecraft", "stone", nil)
	if !ok || model.Template != "cube" || model.Faces[0] != "minecraft:block/stone" {
		t.Fatalf("ResolveBlock = %+v,%v", model, ok)
	}
	if props := st.DefaultProps("minecraft", "stone"); len(props) != 0 {
		t.Fatalf("stone DefaultProps = %v", props)
	}
	stairs := st.DefaultProps("minecraft", "stairs")
	if stairs["facing"] != "north" || stairs["half"] != "bottom" || stairs["shape"] != "straight" {
		t.Fatalf("stairs DefaultProps = %v", stairs)
	}
	fence := st.DefaultProps("minecraft", "fence")
	if fence["north"] != "true" {
		t.Fatalf("fence DefaultProps = %v", fence)
	}
	entities := st.EntityIDs()
	wantEntities := []string{"minecraft:armor_stand", "minecraft:cow", "minecraft:pig"}
	if !reflect.DeepEqual(entities, wantEntities) {
		t.Fatalf("EntityIDs = %v, want %v", entities, wantEntities)
	}
	if img := st.EntityTexture("minecraft", "pig"); img == nil || img.Bounds().Dx() != 16 {
		t.Fatalf("pig texture = %v", img)
	}
	if img := st.EntityTexture("minecraft", "armor_stand"); img == nil {
		t.Fatal("armor_stand alias texture missing")
	}
	if img := st.EntityTexture("minecraft", "missing"); img != nil {
		t.Fatalf("missing entity texture = %v", img)
	}
	if _, err := LoadOfficialDir(t.TempDir()); err == nil {
		t.Fatal("LoadOfficialDir accepted a folder without blockstates")
	}
}

func TestVanillaStoreSwitchTracksGeneration(t *testing.T) {
	t.Cleanup(func() { SetVanillaStore(nil) })
	before := VanillaGeneration()
	SetVanillaStore(nil)
	if VanillaGeneration() == before || VanillaStore() != nil {
		t.Fatalf("SetVanillaStore did not bump generation: %d -> %d", before, VanillaGeneration())
	}
}
