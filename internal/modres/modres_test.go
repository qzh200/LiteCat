package modres

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func solidPNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildModJar(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	text := func(s string) []byte { return []byte(s) }
	add("assets/demo/lang/zh_cn.json", text(`{"block.demo.core":"演示核心","block.demo.facing_box":"朝向方块","block.demo.lamp":"演示灯","block.demo.custom":"自定义模型块","block.demo.cross":"演示作物","block.demo.anim":"动画方块","block.demo.child":"子模型方块","block.demo.log":"演示原木","block.demo.test_slab":"演示台阶","block.demo.guess_box":"猜测贴图方块","block.demo.only_item":"仅物品贴图方块","entity.demo.robot":"演示机器人"}`))
	add("assets/demo/lang/en_us.json", text(`{"block.demo.core":"Demo Core","block.demo.en_only":"English Only Block"}`))
	img := solidPNG(t, color.NRGBA{R: 220, G: 20, B: 20, A: 255})
	for _, n := range []string{"core", "child_parent"} {
		add("assets/demo/textures/block/"+n+".png", img)
	}
	for _, n := range []string{"facing_front", "custom", "cross", "log_side", "slab_side", "guess_box"} {
		add("assets/demo/textures/block/"+n+".png", img)
	}
	add("assets/demo/textures/item/only_item.png", img)
	add("assets/demo/textures/entity/robot.png", img)
	add("assets/demo/textures/block/anim.png", func() []byte {
		im := image.NewNRGBA(image.Rect(0, 0, 16, 32))
		for y := range 32 {
			for x := range 16 {
				im.SetNRGBA(x, y, color.NRGBA{R: 220, G: 20, B: 20, A: 255})
			}
		}
		var b bytes.Buffer
		_ = png.Encode(&b, im)
		return b.Bytes()
	}())
	add("assets/demo/blockstates/core.json", text(`{"variants":{"":{"model":"demo:block/core"}}}`))
	add("assets/demo/blockstates/facing_box.json", text(`{"variants":{"facing=north":{"model":"demo:block/facing_box"},"facing=east":{"model":"demo:block/facing_box","y":90}}}`))
	add("assets/demo/blockstates/lamp.json", text(`{"multipart":[{"when":{"OR":["facing=east","facing=west"]},"apply":{"model":"demo:block/facing_box","y":90}},{"apply":{"model":"demo:block/facing_box"}}]}`))
	add("assets/demo/blockstates/custom.json", text(`{"variants":{"":{"model":"demo:block/custom"}}}`))
	add("assets/demo/blockstates/cross.json", text(`{"variants":{"":{"model":"demo:block/cross"}}}`))
	add("assets/demo/blockstates/anim.json", text(`{"variants":{"":{"model":"demo:block/anim"}}}`))
	add("assets/demo/blockstates/child.json", text(`{"variants":{"":{"model":"demo:block/child"}}}`))
	add("assets/demo/blockstates/log.json", text(`{"variants":{"axis=y":{"model":"demo:block/log"}}}`))
	add("assets/demo/blockstates/test_slab.json", text(`{"variants":{"type=bottom":{"model":"demo:block/test_slab"}}}`))
	add("assets/demo/models/block/core.json", text(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/core"}}`))
	add("assets/demo/models/block/facing_box.json", text(`{"parent":"minecraft:block/orientable","textures":{"front":"demo:block/facing_front","side":"demo:block/facing_side","top":"demo:block/facing_top"}}`))
	add("assets/demo/models/block/custom.json", text(`{"textures":{"all":"demo:block/custom"},"elements":[{"from":[2,0,2],"to":[14,10,14],"rotation":{"origin":[8,8,8],"axis":"y","angle":22.5},"faces":{"north":{"texture":"#all","uv":[0,0,8,8],"rotation":90},"south":{"texture":"#all"},"east":{"texture":"#all"},"west":{"texture":"#all"},"up":{"texture":"#all"},"down":{"texture":"#all"}}}]}`))
	add("assets/demo/models/block/cross.json", text(`{"parent":"minecraft:block/cross","textures":{"cross":"demo:block/cross"}}`))
	add("assets/demo/models/block/anim.json", text(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/anim"}}`))
	add("assets/demo/models/block/child.json", text(`{"parent":"demo:block/child_parent","textures":{"all":"demo:block/child"}}`))
	add("assets/demo/models/block/log.json", text(`{"parent":"minecraft:block/cube_column","textures":{"end":"demo:block/log_end","side":"demo:block/log_side"}}`))
	add("assets/demo/models/block/test_slab.json", text(`{"parent":"minecraft:block/slab","textures":{"top":"demo:block/slab_top","bottom":"demo:block/slab_side","side":"demo:block/slab_side"}}`))
	add("assets/demo/models/block/cycle_a.json", text(`{"parent":"demo:block/cycle_b"}`))
	add("assets/demo/models/block/cycle_b.json", text(`{"parent":"demo:block/cycle_a"}`))
	add("assets/demo/blockstates/cycle.json", text(`{"variants":{"":{"model":"demo:block/cycle_a"}}}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestLoadDirCreatesFolderReadsJarAndResolvesModels(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mods")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo.jar"), buildModJar(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.jar"), []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "loose")
	if err := os.MkdirAll(filepath.Join(folder, "assets", "loose", "lang"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "assets", "loose", "lang", "zh_cn.json"), []byte(`{"block.loose.widget":"松散部件"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Reset)
	gen0 := Generation()
	report, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if Generation() == gen0 || report.Dir != dir || report.ModCount() != 2 || report.Textures == 0 || report.Models == 0 || report.Blockstates == 0 || report.Names == 0 || len(report.Issues) == 0 || len(report.Namespaces) < 2 {
		t.Fatalf("report = %+v gen=%d", report, Generation())
	}
	for _, tc := range []struct{ ns, block, want string }{
		{"demo", "core", "演示核心"}, {"demo", "en_only", "English Only Block"}, {"loose", "widget", "松散部件"},
	} {
		if got, ok := Active().BlockName(tc.ns, tc.block); !ok || got != tc.want {
			t.Fatalf("BlockName(%s,%s) = %q ok=%v", tc.ns, tc.block, got, ok)
		}
	}
	if _, ok := Active().BlockName("demo", "missing"); ok {
		t.Fatal("missing translation found")
	}
	resolve := func(block string, props map[string]string) (BlockModel, bool) {
		return Active().ResolveBlock("demo", block, props)
	}
	if m, ok := resolve("core", nil); !ok || m.Template != "cube" || !m.Solid || m.Faces[0] != "demo:block/core" {
		t.Fatalf("core model = %+v ok=%v", m, ok)
	}
	if north, ok := resolve("facing_box", map[string]string{"facing": "north"}); !ok || north.Faces[5] != "demo:block/facing_front" {
		t.Fatalf("north facing = %+v ok=%v", north, ok)
	}
	if east, ok := resolve("facing_box", map[string]string{"facing": "east"}); !ok || east.Faces[0] != "demo:block/facing_front" || east.Faces[1] != "demo:block/facing_side" || east.Faces[2] != "demo:block/facing_top" {
		t.Fatalf("east facing = %+v ok=%v", east, ok)
	}
	if lamp, ok := resolve("lamp", map[string]string{"facing": "east"}); !ok || lamp.Faces[0] != "demo:block/facing_front" {
		t.Fatalf("lamp multipart = %+v ok=%v", lamp, ok)
	}
	if logZ, ok := resolve("log", map[string]string{"axis": "z"}); !ok || logZ.Faces[4] != "demo:block/log_end" || logZ.Faces[0] != "demo:block/log_side" {
		t.Fatalf("log axis=z = %+v ok=%v", logZ, ok)
	}
	if logY, _ := resolve("log", map[string]string{"axis": "y"}); logY.Faces[2] != "demo:block/log_end" || logY.Faces[4] != "demo:block/log_side" {
		t.Fatalf("log axis=y = %+v", logY)
	}
	if slab, ok := resolve("test_slab", map[string]string{"type": "bottom"}); !ok || slab.Solid || slab.Faces[2] != "demo:block/slab_top" || slab.Faces[0] != "demo:block/slab_side" {
		t.Fatalf("slab = %+v ok=%v", slab, ok)
	}
	custom, ok := resolve("custom", nil)
	if !ok || custom.Template != "quads" || len(custom.Quads) != 6 {
		t.Fatalf("custom model = %+v ok=%v", custom, ok)
	}
	nonGrid, uvFound := false, false
	for _, q := range custom.Quads {
		if q.Tex != "demo:block/custom" || q.TwoSided {
			t.Fatalf("custom quad = %+v", q)
		}
		uvFound = uvFound || (q.HasUV && q.UV == [4]float64{0, 0, 8, 8} && q.UVRot == 1)
		for _, p := range q.Pts {
			for _, v := range p {
				nonGrid = nonGrid || (v != 0 && v*16 != float64(int(v*16)))
			}
		}
	}
	if !nonGrid || !uvFound {
		t.Fatalf("rotation=%v uv=%v", nonGrid, uvFound)
	}
	if cross, ok := resolve("cross", nil); !ok || cross.Template != "cross" || len(cross.Quads) != 2 || cross.Quads[0].Tex != "demo:block/cross" || !cross.Quads[0].TwoSided {
		t.Fatalf("cross = %+v ok=%v", cross, ok)
	}
	if child, ok := resolve("child", nil); !ok || child.Faces[0] != "demo:block/child" {
		t.Fatalf("child = %+v ok=%v", child, ok)
	}
	if guess, ok := resolve("guess_box", nil); !ok || guess.Faces[0] != "demo:block/guess_box" {
		t.Fatalf("guess_box = %+v ok=%v", guess, ok)
	}
	if itemGuess, ok := resolve("only_item", nil); !ok || itemGuess.Faces[0] != "demo:item/only_item" {
		t.Fatalf("only_item = %+v ok=%v", itemGuess, ok)
	}
	if m, ok := resolve("cycle", nil); ok {
		t.Fatalf("cycle unexpectedly resolved: %+v", m)
	}
	if img := Active().Texture("demo:block/anim"); img == nil || img.Bounds().Dy() != 32 {
		t.Fatalf("animated texture = %v", img)
	}
	if Active().Texture("demo:block/missing") != nil {
		t.Fatal("missing texture resolved")
	}
	if ids := Active().EntityIDs(); len(ids) != 1 || ids[0] != "demo:robot" {
		t.Fatalf("EntityIDs = %v, want [demo:robot]", ids)
	}
	if cn, ok := Active().EntityName("demo", "robot"); !ok || cn != "演示机器人" {
		t.Fatalf("EntityName = %q,%v", cn, ok)
	}
	if img := Active().EntityTexture("demo", "robot"); img == nil || img.Bounds().Dx() != 16 {
		t.Fatalf("mod entity texture = %v", img)
	}
	if Active().EntityTexture("demo", "missing") != nil {
		t.Fatal("missing mod entity texture resolved")
	}
	Reset()
	if _, ok := Active().BlockName("demo", "core"); ok {
		t.Fatal("Reset did not clear active translations")
	}
}

func TestMatchWhenConditions(t *testing.T) {
	props := map[string]string{"facing": "east", "half": "bottom"}
	for _, tc := range []struct {
		when string
		want bool
	}{
		{`"facing=east"`, true}, {`"facing=west"`, false}, {`"facing=east|west,half=bottom"`, true},
		{`{"facing":"east"}`, true}, {`{"facing":"west"}`, false}, {`{"facing":["west","east"]}`, true},
		{`{"OR":["facing=west","facing=east"]}`, true}, {`{"OR":[{"facing":"west"},{"facing":"east"}]}`, true},
		{`{"AND":["facing=east","half=bottom"]}`, true}, {`{"AND":["facing=east","half=top"]}`, false},
	} {
		if got := matchWhen([]byte(tc.when), props); got != tc.want {
			t.Errorf("matchWhen(%s) = %v, want %v", tc.when, got, tc.want)
		}
	}
}

func TestLoadDirCreatesMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "created", "mods")
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("test dir unexpectedly exists")
	}
	t.Cleanup(Reset)
	report, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || report.Dir != dir || report.ModCount() != 0 || len(report.Issues) != 0 {
		t.Fatalf("empty report = %+v", report)
	}
}
