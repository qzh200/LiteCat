package render

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"litecat/internal/model"
	"litecat/internal/modres"
)

func modTestPNG(t *testing.T, c color.NRGBA, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			px := c
			if w == 16 && h == 32 && y >= 16 {
				px = color.NRGBA{G: 200, B: 200, A: 255}
			}
			if c.A == 0 && x == 0 && y == 0 {
				px = color.NRGBA{R: 200, A: 255}
			}
			img.SetNRGBA(x, y, px)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func loadRenderTestMod(t *testing.T) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "mods")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	solid := func(r, g, b uint8) []byte { return modTestPNG(t, color.NRGBA{R: r, G: g, B: b, A: 255}, 16, 16) }
	entries := map[string][]byte{
		"assets/demo/textures/block/core.png":         solid(220, 20, 20),
		"assets/demo/textures/block/front.png":        solid(230, 140, 20),
		"assets/demo/textures/block/side.png":         solid(120, 120, 120),
		"assets/demo/textures/block/top.png":          solid(230, 230, 20),
		"assets/demo/textures/block/custom.png":       solid(20, 200, 180),
		"assets/demo/textures/block/cross.png":        solid(30, 200, 40),
		"assets/demo/textures/block/anim.png":         modTestPNG(t, color.NRGBA{R: 200, B: 200, A: 255}, 16, 32),
		"assets/demo/textures/block/cutout_glass.png": modTestPNG(t, color.NRGBA{}, 16, 16),
		"assets/demo/blockstates/core.json":           []byte(`{"variants":{"":{"model":"demo:block/core"}}}`),
		"assets/demo/blockstates/facing.json":         []byte(`{"variants":{"facing=east":{"model":"demo:block/facing","y":90},"facing=north":{"model":"demo:block/facing"}}}`),
		"assets/demo/blockstates/custom.json":         []byte(`{"variants":{"":{"model":"demo:block/custom"}}}`),
		"assets/demo/blockstates/cross.json":          []byte(`{"variants":{"":{"model":"demo:block/cross"}}}`),
		"assets/demo/blockstates/anim.json":           []byte(`{"variants":{"":{"model":"demo:block/anim"}}}`),
		"assets/demo/blockstates/cutout_glass.json":   []byte(`{"variants":{"":{"model":"demo:block/cutout_glass"}}}`),
		"assets/demo/blockstates/test_slab.json":      []byte(`{"variants":{"type=bottom":{"model":"demo:block/test_slab"}}}`),
		"assets/demo/models/block/core.json":          []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/core"}}`),
		"assets/demo/models/block/facing.json":        []byte(`{"parent":"minecraft:block/orientable","textures":{"front":"demo:block/front","side":"demo:block/side","top":"demo:block/top"}}`),
		"assets/demo/models/block/custom.json":        []byte(`{"textures":{"all":"demo:block/custom"},"elements":[{"from":[2,0,2],"to":[14,10,14],"faces":{"north":{"texture":"#all"},"south":{"texture":"#all"},"east":{"texture":"#all"},"west":{"texture":"#all"},"up":{"texture":"#all"},"down":{"texture":"#all"}}}]}`),
		"assets/demo/models/block/cross.json":         []byte(`{"parent":"minecraft:block/cross","textures":{"cross":"demo:block/cross"}}`),
		"assets/demo/models/block/anim.json":          []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/anim"}}`),
		"assets/demo/models/block/cutout_glass.json":  []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/cutout_glass"}}`),
		"assets/demo/models/block/test_slab.json":     []byte(`{"parent":"minecraft:block/slab","textures":{"top":"demo:block/top","bottom":"demo:block/side","side":"demo:block/side"}}`),
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for n, data := range entries {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.jar"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := modres.LoadDir(dir); err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	t.Cleanup(modres.Reset)
}

func TestModBlockModelsTexturesIconsAndScene(t *testing.T) {
	loadRenderTestMod(t)
	state := func(name string, kv ...string) model.BlockState {
		props := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			props[kv[i]] = kv[i+1]
		}
		if len(props) == 0 {
			props = nil
		}
		return model.BlockState{Name: "demo:" + name, Props: props}
	}
	red, orange, yellow, teal, green := RGBA{220, 20, 20, 255}, RGBA{230, 140, 20, 255}, RGBA{230, 230, 20, 255}, RGBA{20, 200, 180, 255}, RGBA{30, 200, 40, 255}
	core := state("core")
	for fi := range 6 {
		if tex := TextureForFace(core, fi); tex == nil || tex.Pix[0] != red {
			t.Fatalf("core face %d = %+v", fi, tex)
		}
	}
	if cm := buildBlockModel(core); !cm.fullOpaque || len(cm.tex.Parts) != 1 {
		t.Fatalf("core model = %+v", cm)
	}
	if icon := TextureForIcon(core); icon == nil || icon.Pix[0] != red {
		t.Fatalf("core icon = %+v", icon)
	}
	facing := state("facing", "facing", "east")
	if tex := TextureForFace(facing, 0); tex.Pix[0] != orange {
		t.Fatalf("facing east front = %+v", tex.Pix[0])
	}
	if tex := TextureForFace(facing, 2); tex.Pix[0] != yellow {
		t.Fatalf("facing east top = %+v", tex.Pix[0])
	}
	if tex := TextureForIcon(facing); tex.Pix[0] != orange {
		t.Fatalf("facing icon = %+v", tex.Pix[0])
	}
	custom := state("custom")
	if um := buildBlockModel(custom); len(um.quads) != 6 || um.quads[0].Tex != 0 || len(um.tex.Extra) != 1 {
		t.Fatalf("custom model = %+v", um)
	}
	scene := BuildScene(solidDoc(model.Vec3{X: 1, Y: 1, Z: 1}, custom), LayerFilter{})
	if len(scene.Voxels) != 1 || len(scene.Shapes[scene.Voxels[0].ShapeID].Quads) != 6 {
		t.Fatalf("custom scene = %+v", scene)
	}
	fr := Render(scene, DefaultCamera(), 128, 128, 1, DefaultRenderOptions())
	if fr.FacesDrawn == 0 {
		t.Fatal("custom model rendered no faces")
	}
	tealSeen := false
	for i := 0; i+3 < len(fr.Image.Pix); i += 4 {
		if fr.Image.Pix[i+3] != 0 && fr.Image.Pix[i] == teal.R && fr.Image.Pix[i+1] == teal.G && fr.Image.Pix[i+2] == teal.B {
			tealSeen = true
		}
	}
	if !tealSeen {
		t.Fatal("custom model rendered without its teal texture")
	}
	cross := state("cross")
	if cm2 := buildBlockModel(cross); len(cm2.quads) != 2 || !cm2.quads[0].TwoSided || !cm2.quads[1].TwoSided {
		t.Fatalf("cross model = %+v", cm2)
	}
	if icon := TextureForIcon(cross); icon == nil || icon.Pix[0] != green {
		t.Fatalf("cross icon = %+v", icon)
	}
	if tex := TextureForFace(state("anim"), 0); tex.Pix[0] != (RGBA{200, 0, 200, 255}) {
		t.Fatalf("anim top frame = %+v", tex.Pix[0])
	}
	if gm := buildBlockModel(state("cutout_glass")); gm.fullOpaque {
		t.Fatal("cutout glass marked full opaque")
	}
	slab := state("test_slab", "type", "bottom")
	sm := buildBlockModel(slab)
	if len(sm.boxes) != 1 || sm.boxes[0].Y1 != 0.5 || sm.fullOpaque || sm.tex.Parts[0][2].Pix[0] != yellow {
		t.Fatalf("slab model = %+v", sm)
	}
	if tex := TextureForFace(model.BlockState{Name: "demo:not_in_jar"}, 0); tex == nil {
		t.Fatal("unknown modded block has no fallback texture")
	}
	modres.Reset()
	if tex := TextureForFace(core, 0); tex != nil && tex.Pix[0] == red {
		t.Fatal("stale mod texture after reset")
	}
}
