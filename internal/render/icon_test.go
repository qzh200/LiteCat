package render

import (
	"strings"
	"testing"

	"litecat/internal/model"
)

func iconState(name string, kv ...string) model.BlockState {
	props := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		props[kv[i]] = kv[i+1]
	}
	if len(props) == 0 {
		props = nil
	}
	return model.BlockState{Name: "minecraft:" + name, Props: props}
}

func TestTextureForIconUsesModelTextures(t *testing.T) {
	// Lever: official model draws a cobblestone base and a handle; the icon
	// prefers the texture named after the block (the handle).
	lever := iconState("lever", "facing", "east", "face", "floor", "powered", "false")
	if got := TextureForIcon(lever); got == nil || got.Name != "lever" {
		t.Fatalf("lever icon = %+v, want handle", got)
	}

	// Chest: a wood face from the official model, preferring the front side.
	chest := iconState("chest", "facing", "east", "type", "single", "waterlogged", "false")
	if got := TextureForIcon(chest); got == nil || got.Name != "chest" || opaquePixels(got) == 0 {
		t.Fatalf("chest icon = %+v", got)
	}

	// Repeater: top-face texture named after the block.
	rep := iconState("repeater", "facing", "east", "delay", "1", "locked", "false", "powered", "false")
	if got := TextureForIcon(rep); got == nil || !strings.HasPrefix(got.Name, "repeater") {
		t.Fatalf("repeater icon = %+v", got)
	}

	if got := TextureForIcon(iconState("ladder", "facing", "east", "waterlogged", "false")); got == nil || got.Name != "ladder" {
		t.Fatalf("ladder icon = %+v", got)
	}

	for _, st := range []model.BlockState{
		iconState("torch"),
		iconState("redstone_wire", "power", "15", "north", "side"),
		iconState("rail", "shape", "north_south", "powered", "false"),
		iconState("observer", "facing", "north", "powered", "false"),
		iconState("lantern", "hanging", "false", "waterlogged", "false"),
		iconState("tripwire", "north", "true"),
		iconState("tripwire_hook", "facing", "north", "attached", "false"),
		iconState("oak_planks"),
		iconState("glass"),
		iconState("white_bed", "facing", "north", "part", "foot"),
		iconState("white_banner", "rotation", "0"),
		iconState("skeleton_skull", "rotation", "0"),
	} {
		tex := TextureForIcon(st)
		if tex == nil || opaquePixels(tex) == 0 {
			t.Fatalf("%s: bad icon texture %+v", st.Name, tex)
		}
	}
}

func TestTextureForIconCached(t *testing.T) {
	st := iconState("chest", "facing", "north")
	if TextureForIcon(st) != TextureForIcon(st) {
		t.Fatal("icon texture should be cached per state")
	}
}
