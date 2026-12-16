package screen

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"litecat/internal/editor"
	"litecat/internal/gamedata"
	"litecat/internal/model"
	"litecat/internal/modres"
)

func writeScreenVersion(t *testing.T, root, version, block, zhName string, png []byte) {
	t.Helper()
	base := filepath.Join(root, version, "assets", "minecraft")
	files := map[string][]byte{
		"blockstates/" + block + ".json":   []byte(`{"variants":{"facing=north":{"model":"minecraft:block/` + block + `"},"facing=south":{"model":"minecraft:block/` + block + `"}}}`),
		"models/block/" + block + ".json":  []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/` + block + `"}}`),
		"textures/block/" + block + ".png": png,
		"blockstates/stone.json":           []byte(`{"variants":{"":{"model":"minecraft:block/stone"}}}`),
		"models/block/stone.json":          []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"minecraft:block/stone"}}`),
		"textures/block/stone.png":         png,
		"lang/zh_cn.json":                  []byte(`{"block.minecraft.` + block + `":"` + zhName + `","block.minecraft.stone":"版本石头"}`),
	}
	for rel, data := range files {
		path := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPaletteUsesRuntimeVersionAndModsGroupedByID(t *testing.T) {
	loadScreenTestMod(t)
	root := t.TempDir()
	writeScreenVersion(t, root, "1.20.1-test", "version_only", "版本专属方块", modScreenPNG(t))
	writeScreenVersion(t, root, "1.20.2-test", "second_block", "另一版本方块", modScreenPNG(t))
	manager := gamedata.NewManager(root)
	if err := manager.SetCurrent("1.20.1-test"); err != nil {
		t.Fatal(err)
	}
	st := NewState(editor.New(nil, ""), editor.NewMemoryStore(), &fakeHost{})
	st.UseVersionManager(manager)
	t.Cleanup(func() { modres.SetVanillaStore(nil) })
	if st.Version != "1.20.1-test" {
		t.Fatalf("Version = %q, want persisted version", st.Version)
	}
	blocks := st.refreshPalette()
	seen := map[string]int{}
	byID := map[string]paletteBlock{}
	for _, b := range blocks {
		seen[b.ID]++
		byID[b.ID] = b
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("block %s listed %d times; palette must be grouped by id", id, n)
		}
	}
	if len(blocks) != 3 {
		t.Fatalf("palette = %d blocks, want version(2)+mod(1): %v", len(blocks), blocks)
	}
	vb, hasVersion := byID["minecraft:version_only"]
	if !hasVersion || vb.Label != "版本专属方块" || vb.State.Props["facing"] != "north" {
		t.Fatalf("version block = %+v, found=%v", vb, hasVersion)
	}
	if stone, hasStone := byID["minecraft:stone"]; !hasStone || stone.Label != "版本石头" {
		t.Fatalf("version lang override stone = %+v, found=%v", stone, hasStone)
	}
	if _, hasMod := byID["demo:modwidget"]; !hasMod {
		t.Fatalf("mod block missing from palette: %v", blocks)
	}
	if _, hasAir := byID["minecraft:air"]; hasAir {
		t.Fatal("air should not be listed in palette")
	}
	tt := ui.NewTester(View(st), testW, testH)
	settle(tt, 200*time.Millisecond)
	has(t, tt, "当前：1.20.1-test", "1.20.1-test", "3 种")
	ok(t, !tt.HasText("内置资源"), "embedded fallback option must not be offered")
	clickRoleButton(t, tt, "1.20.1-test")
	ok(t, st.versionMenuOpen, "version picker did not open")
	has(t, tt, "1.20.2-test", "已安装")
	clickRoleButton(t, tt, "1.20.2-test")
	ok(t, !st.versionMenuOpen && st.Version == "1.20.2-test", "version switch failed: open=%v version=%q", st.versionMenuOpen, st.Version)
	ok(t, manager.Current() == "1.20.2-test", "current = %q", manager.Current())
	switched := map[string]bool{}
	for _, b := range st.refreshPalette() {
		switched[b.ID] = true
	}
	ok(t, switched["minecraft:second_block"] && !switched["minecraft:version_only"], "palette did not switch store: %v", switched)
	st.versionPick = "1.20.1-test"
	st.applyVersionPick()
	ok(t, st.Version == "1.20.1-test", "switch back failed: %q", st.Version)
	tt.Frame()
	has(t, tt, "当前：1.20.1-test", "3 种")
	func() { st.Query = "版本专属"; tt.Frame() }()
	has(t, tt, "版本专属方块")
	click(t, tt, "minecraft:version_only")
	if st.App.ActiveBlock.Name != "minecraft:version_only" || st.App.ActiveBlock.Props["facing"] != "north" || st.LastAction != "画笔已设为 版本专属方块" {
		t.Fatalf("active after palette click = %+v action=%q", st.App.ActiveBlock, st.LastAction)
	}
}

func TestPaletteHiddenWithoutModelAndInstallsVersion(t *testing.T) {
	loadScreenTestMod(t)
	root := t.TempDir()
	manager := gamedata.NewManager(root)
	st := NewState(editor.New(nil, ""), editor.NewMemoryStore(), &fakeHost{})
	st.UseVersionManager(manager)
	t.Cleanup(func() { modres.SetVanillaStore(nil) })
	if blocks := st.refreshPalette(); len(blocks) != 0 {
		t.Fatalf("palette without version model = %v, want empty", blocks)
	}
	tt := ui.NewTester(View(st), testW, testH)
	settle(tt, 200*time.Millisecond)
	has(t, tt, "当前：未加载方块模型", "尚未加载方块模型信息", "请选择并下载 Minecraft 版本")
	ok(t, !tt.HasText("1002 种") && !tt.HasText("demo:modwidget") && !tt.HasText("内置资源"), "palette showed data without model info")
	st.handleVersionEvent(versionEvent{kind: "manifest", versions: []gamedata.VersionInfo{{ID: "1.21.4", Type: "release"}, {ID: "24w01a", Type: "snapshot"}}})
	if st.versionPick != "1.21.4" || len(st.versionManifest) != 2 {
		t.Fatalf("manifest event: pick=%q manifest=%v", st.versionPick, st.versionManifest)
	}
	if len(st.refreshPalette()) != 0 {
		t.Fatal("uninstalled pick must not populate palette")
	}
	writeScreenVersion(t, root, "1.21.4", "newer_block", "新版本方块", modScreenPNG(t))
	st.handleVersionEvent(versionEvent{kind: "install", version: "1.21.4", source: gamedata.SourceMirror})
	if st.Version != "1.21.4" || st.versionBusy || manager.Current() != "1.21.4" {
		t.Fatalf("install event: version=%q busy=%v current=%q status=%q", st.Version, st.versionBusy, manager.Current(), st.versionStatus)
	}
	found := false
	for _, b := range st.refreshPalette() {
		if b.ID == "minecraft:newer_block" && b.Label == "新版本方块" {
			found = true
		}
	}
	if !found {
		t.Fatal("newly installed version block missing from palette")
	}
	tt.Frame()
	has(t, tt, "当前：1.21.4", "3 种", "新版本方块")
	clickRoleButton(t, tt, "1.21.4")
	ok(t, st.versionMenuOpen, "version picker did not open after install")
	has(t, tt, "当前")
}

func clickRoleButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	info, found := tt.AccessByRole(ui.RoleButton, label)
	ok(t, found, "button %q missing", label)
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

func TestPlaceThenEditBlockDetailsOnRight(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	func() {
		st.Query = "gold_block"
		tt.Frame()
		click(t, tt, "minecraft:gold_block")
		click(t, tt, "放置")
	}()
	clickWorld(t, tt, st, model.Vec3{X: 0, Y: 0, Z: 1})
	target := model.Vec3{X: 0, Y: 1, Z: 1}
	if st.App.Selected == nil || st.App.Selected.World != target {
		t.Fatalf("placed block not selected: %+v", st.App.Selected)
	}
	has(t, tt, "选中方块", "详细编辑方块信息")
	click(t, tt, "详细编辑方块信息")
	settle(tt, 200*time.Millisecond)
	if !st.BlockEditOpen {
		t.Fatal("right-side detail editor did not open after placing")
	}
	fieldByLabel := func(label string) ui.Rect {
		info, found := tt.AccessByRole(ui.RoleTextField, label)
		ok(t, found, "text field %q missing", label)
		return info.Bounds
	}
	clickAt := func(rect ui.Rect) { tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2); tt.Frame() }
	clickAt(fieldByLabel("新属性名"))
	tt.Type("note")
	clickAt(fieldByLabel("新属性值"))
	tt.Type("placed")
	click(t, tt, "添加属性")
	click(t, tt, "应用")
	settle(tt, 200*time.Millisecond)
	if st.BlockEditOpen {
		t.Fatal("editor stayed open after apply")
	}
	got := cellState(st, 0, target.X, target.Y, target.Z)
	if got.Name != "minecraft:gold_block" || got.Props["note"] != "placed" {
		t.Fatalf("edited placed block = %v", got)
	}
	if !st.App.Dirty || !st.App.CanUndo() {
		t.Fatal("editing a placed block should be dirty and undoable")
	}
	click(t, tt, "撤销")
	got = cellState(st, 0, target.X, target.Y, target.Z)
	if got.Props["note"] != "" {
		t.Fatalf("undo kept edited props: %v", got)
	}
}
