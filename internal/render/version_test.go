package render

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"litecat/internal/model"
	"litecat/internal/modres"
)

func writeVersionAsset(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeVersionStoreOverridesVanillaModelsAndTextures(t *testing.T) {
	dir := t.TempDir()
	green := modTestPNG(t, color.NRGBA{R: 20, G: 220, B: 40, A: 255}, 16, 16)
	blue := modTestPNG(t, color.NRGBA{R: 20, G: 40, B: 220, A: 255}, 16, 16)
	writeVersionAsset(t, dir, "assets/minecraft/blockstates/test_block.json", []byte(`{"variants":{"":{"model":"minecraft:block/test_block"}}}`))
	writeVersionAsset(t, dir, "assets/minecraft/models/block/test_block.json", []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/test_block"}}`))
	writeVersionAsset(t, dir, "assets/minecraft/textures/block/test_block.png", green)
	writeVersionAsset(t, dir, "assets/minecraft/blockstates/stone.json", []byte(`{"variants":{"":{"model":"minecraft:block/stone"}}}`))
	writeVersionAsset(t, dir, "assets/minecraft/models/block/stone.json", []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/stone"}}`))
	writeVersionAsset(t, dir, "assets/minecraft/textures/block/stone.png", blue)
	store, err := modres.LoadOfficialDir(dir)
	if err != nil {
		t.Fatalf("LoadOfficialDir: %v", err)
	}
	prev := modres.VanillaStore()
	modres.SetVanillaStore(store)
	t.Cleanup(func() { modres.SetVanillaStore(prev) })

	testBlock := model.BlockState{Name: "minecraft:test_block"}
	if icon := TextureForIcon(testBlock); icon == nil || icon.Pix[0] != (RGBA{20, 220, 40, 255}) {
		t.Fatalf("version-only block icon = %+v", icon)
	}
	if m := buildBlockModel(testBlock); len(m.boxes) == 0 || !m.fullOpaque {
		t.Fatalf("version-only block model = %+v", m)
	}
	stone := model.BlockState{Name: "minecraft:stone"}
	if icon := TextureForIcon(stone); icon == nil || icon.Pix[0] != (RGBA{20, 40, 220, 255}) {
		t.Fatalf("overridden stone icon = %+v", icon)
	}
	modres.SetVanillaStore(nil)
	if icon := TextureForIcon(stone); icon == nil || icon.Pix[0] == (RGBA{20, 40, 220, 255}) {
		t.Fatalf("stone icon stayed on version texture after reset: %+v", icon)
	}
	modres.SetVanillaStore(store)
}
