package mcnames

import (
	"testing"

	"litecat/internal/model"
)

func TestBlockNames(t *testing.T) {
	cases := map[string]string{
		"minecraft:cobblestone":        "圆石",
		"minecraft:smooth_stone_slab":  "平滑石头台阶",
		"minecraft:oak_leaves":         "橡树树叶",
		"minecraft:light_blue_wool":    "淡蓝色羊毛",
		"minecraft:red_stained_glass":  "红色染色玻璃",
		"minecraft:stripped_oak_log":   "去皮橡木原木",
		"minecraft:stone_brick_stairs": "石砖楼梯",
		"create:item_vault":            "create:item_vault",
		"minecraft:redstone_repeater":  "redstone_repeater",
		"minecraft:oak_fence_gate":     "橡木栅栏门",
	}
	for id, want := range cases {
		if got := BlockName(model.BlockState{Name: id}); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}
