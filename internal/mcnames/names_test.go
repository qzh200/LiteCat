package mcnames

import (
	"os"
	"path/filepath"
	"testing"

	"litecat/internal/model"
	"litecat/internal/modres"
)

func TestRuntimeVersionEnglishOnlyLangKeepsChineseFallback(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, data string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("assets/minecraft/blockstates/stone.json", `{"variants":{"":{"model":"minecraft:block/stone"}}}`)
	write("assets/minecraft/lang/en_us.json", `{"block.minecraft.stone":"Stone"}`)
	st, err := modres.LoadOfficialDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	modres.SetVanillaStore(st)
	t.Cleanup(func() { modres.SetVanillaStore(nil) })
	if got := BlockNameByID("minecraft:stone"); got != "石头" {
		t.Fatalf("English-only runtime lang overrode Chinese fallback: %q", got)
	}
	write("assets/minecraft/lang/zh_cn.json", `{"block.minecraft.brand_new":"新版本方块"}`)
	st2, err := modres.LoadOfficialDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	modres.SetVanillaStore(st2)
	if got := BlockNameByID("minecraft:brand_new"); got != "新版本方块" {
		t.Fatalf("runtime zh_cn name = %q", got)
	}
}

func TestBlockNames(t *testing.T) {
	cases := map[string]string{"minecraft:cobblestone": "圆石", "minecraft:smooth_stone_slab": "平滑石头台阶", "minecraft:oak_leaves": "橡树树叶", "minecraft:light_blue_wool": "淡蓝色羊毛", "minecraft:red_stained_glass": "红色染色玻璃", "minecraft:stripped_oak_log": "去皮橡木原木", "minecraft:stone_brick_stairs": "石砖楼梯", "create:item_vault": "create:item_vault", "minecraft:redstone_repeater": "redstone_repeater", "minecraft:oak_fence_gate": "橡木栅栏门"}
	for id, want := range cases {
		if got := BlockName(model.BlockState{Name: id}); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}
