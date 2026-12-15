package editor

import (
	"path/filepath"
	"testing"

	"litecat/internal/model"
)

func testDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "Test"
	r := model.EmptyRegion("main", model.Vec3{X: 10, Y: 20, Z: 30}, model.Vec3{X: 3, Y: 3, Z: 1})
	stone := model.BlockState{Name: "minecraft:stone"}
	dirt := model.BlockState{Name: "minecraft:dirt"}
	// 3x3 plane, all stone except (1,1) dirt.
	for y := range 3 {
		for x := range 3 {
			r.SetLocal(x, y, 0, r.Intern(stone))
		}
	}
	r.SetLocal(1, 1, 0, r.Intern(dirt))
	doc.AddRegion(r)
	return doc
}

func TestPaintUndoRedo(t *testing.T) {
	a := New(testDoc(), "")
	if a.ActiveBlock.Name != "minecraft:dirt" && a.ActiveBlock.Name != "minecraft:stone" {
		t.Fatalf("default active = %v", a.ActiveBlock)
	}
	a.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	if got := a.PaintAt(0, 0, 0, 0); got != 1 {
		t.Fatalf("paint changed = %d", got)
	}
	if a.Doc.Regions[0].StateAt(0, 0, 0).Name != "minecraft:gold_block" {
		t.Fatal("paint did not apply")
	}
	if !a.Dirty || !a.CanUndo() || a.CanRedo() {
		t.Fatalf("dirty=%v undo=%v redo=%v", a.Dirty, a.CanUndo(), a.CanRedo())
	}
	// Painting the same block again is a no-op and adds no undo entry.
	if got := a.PaintAt(0, 0, 0, 0); got != 0 || a.UndoDepth() != 1 {
		t.Fatalf("no-op paint changed=%d depth=%d", got, a.UndoDepth())
	}
	if !a.Undo() {
		t.Fatal("undo failed")
	}
	if a.Doc.Regions[0].StateAt(0, 0, 0).Name != "minecraft:stone" {
		t.Fatalf("after undo: %v", a.Doc.Regions[0].StateAt(0, 0, 0))
	}
	if !a.CanRedo() {
		t.Fatal("redo not available")
	}
	if !a.Redo() {
		t.Fatal("redo failed")
	}
	if a.Doc.Regions[0].StateAt(0, 0, 0).Name != "minecraft:gold_block" {
		t.Fatal("redo did not reapply")
	}
	// A new edit clears the redo stack.
	a.Undo()
	a.SetActiveBlock(model.BlockState{Name: "minecraft:emerald_block"})
	a.PaintAt(0, 1, 0, 0)
	if a.CanRedo() {
		t.Fatal("redo stack should clear after new edit")
	}
}

func TestEraseAndSelectionRefresh(t *testing.T) {
	a := New(testDoc(), "")
	sel, ok := a.SelectAt(0, 1, 1, 0)
	if !ok || sel.State.Name != "minecraft:dirt" || sel.World != (model.Vec3{X: 11, Y: 21, Z: 30}) {
		t.Fatalf("selection = %+v ok=%v", sel, ok)
	}
	if got := a.EraseAt(0, 1, 1, 0); got != 1 {
		t.Fatalf("erase = %d", got)
	}
	if !a.Doc.Regions[0].StateAt(1, 1, 0).IsAir() {
		t.Fatal("block not erased")
	}
	if a.Selected == nil || !a.Selected.State.IsAir() {
		t.Fatalf("selection not refreshed: %+v", a.Selected)
	}
	a.Undo()
	if a.Selected.State.Name != "minecraft:dirt" {
		t.Fatalf("selection not refreshed on undo: %+v", a.Selected)
	}
}

func TestPickAndFillConnectivity(t *testing.T) {
	a := New(testDoc(), "")
	// (1,1) is dirt, surrounding cells are stone: only one cell should fill.
	a.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	n, err := a.FillAt(0, 1, 1, 0)
	if err != nil || n != 1 {
		t.Fatalf("fill isolated = %d, %v", n, err)
	}
	// Now fill the stone component (8 cells connected orthogonally around? The
	// 3x3 ring is connected, count 8).
	a.SetActiveBlock(model.BlockState{Name: "minecraft:diamond_block"})
	n, err = a.FillAt(0, 0, 0, 0)
	if err != nil || n != 8 {
		t.Fatalf("fill ring = %d, %v", n, err)
	}
	if a.Doc.Regions[0].StateAt(2, 2, 0).Name != "minecraft:diamond_block" {
		t.Fatal("far corner not filled")
	}
	if a.Doc.Regions[0].StateAt(1, 1, 0).Name != "minecraft:gold_block" {
		t.Fatal("different component was overwritten")
	}
	if !a.PickActiveAt(0, 1, 1, 0) || a.ActiveBlock.Name != "minecraft:gold_block" {
		t.Fatalf("pick active = %v", a.ActiveBlock)
	}
	a.Undo()
	if a.Doc.Regions[0].StateAt(0, 0, 0).Name != "minecraft:stone" {
		t.Fatal("fill undo failed")
	}
}

func TestPlaceAtAdjacentFace(t *testing.T) {
	a := New(testDoc(), "")
	// Fill the 3x3x1 region with air first by erasing (or build a fresh region).
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	doc.AddRegion(r)
	a = New(doc, "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:oak_planks"})
	if n, err := a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1}); err != nil || n != 1 {
		t.Fatalf("place = %d, %v", n, err)
	}
	if got := r.StateAt(1, 0, 0); got.Name != "minecraft:oak_planks" {
		t.Fatalf("placed block = %v", got)
	}
	// Target occupied: refuses without change.
	if _, err := a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1}); err == nil {
		t.Fatal("placing into occupied cell accepted")
	}
	// Staircase out of region bounds: refuses.
	if _, err := a.PlaceAt(0, 0, 0, 0, model.Vec3{X: -1}); err == nil {
		t.Fatal("placing outside region accepted")
	}
	// Invalid face vector refused.
	if _, err := a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1, Y: 1}); err == nil {
		t.Fatal("diagonal face accepted")
	}
	a.Undo()
	if !r.StateAt(1, 0, 0).IsAir() {
		t.Fatalf("place undo failed: %v", r.StateAt(1, 0, 0))
	}
}

func TestFillAcrossLayers(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 40, Y: 30, Z: 20})
	a := New(doc, "")
	doc.AddRegion(r)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:stone"})
	n, err := a.FillAt(0, 0, 0, 0)
	if err != nil || n != 40*30*20 {
		t.Fatalf("3D air fill = %d, %v", n, err)
	}
	if a.Doc.Regions[0].StateAt(39, 29, 19).Name != "minecraft:stone" {
		t.Fatal("far corner of 3D fill missing")
	}
}

func TestReplaceAllAcrossRegions(t *testing.T) {
	doc := testDoc()
	r2 := model.EmptyRegion("second", model.Vec3{X: 100, Y: 0, Z: 0}, model.Vec3{X: 1, Y: 1, Z: 1})
	r2.SetLocal(0, 0, 0, r2.Intern(model.BlockState{Name: "minecraft:stone"}))
	doc.AddRegion(r2)
	a := New(doc, "")
	a.SelectAt(0, 0, 0, 0)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:obsidian"})
	n := a.ReplaceSelectedWithActive()
	if n != 9 { // 8 stone in region 1 + 1 in region 2
		t.Fatalf("replace count = %d", n)
	}
	if doc.Regions[1].StateAt(0, 0, 0).Name != "minecraft:obsidian" {
		t.Fatal("second region not replaced")
	}
	if doc.Regions[0].StateAt(1, 1, 0).Name != "minecraft:dirt" {
		t.Fatal("non-matching block replaced")
	}
	a.Undo()
	if doc.Regions[1].StateAt(0, 0, 0).Name != "minecraft:stone" {
		t.Fatal("replace undo failed across regions")
	}
}

func TestOpenSaveAllFormats(t *testing.T) {
	store := NewMemoryStore()
	doc := testDoc()
	doc.Name = "Saved"
	src := New(doc, "")
	for _, f := range model.AllFormats {
		path := "example" + f.Ext()
		res, err := src.SaveTo(store, path, f)
		if err != nil {
			t.Fatalf("%s save: %v", f, err)
		}
		if len(res.Warnings) != 0 {
			t.Fatalf("%s warnings: %v", f, res.Warnings)
		}
		loaded := New(model.NewDocument(model.FormatLitematic), "old")
		if err := loaded.Open(store, path); err != nil {
			t.Fatalf("%s open: %v", f, err)
		}
		if loaded.Doc.Format != f || loaded.Doc.NonAirCount() != doc.NonAirCount() {
			t.Fatalf("%s loaded format=%s nonair=%d want %d", f, loaded.Doc.Format, loaded.Doc.NonAirCount(), doc.NonAirCount())
		}
		if loaded.Dirty || loaded.Path != path {
			t.Fatalf("%s loaded dirty=%v path=%q", f, loaded.Dirty, loaded.Path)
		}
	}
}

func TestOpenFailureKeepsState(t *testing.T) {
	a := New(testDoc(), "keep.litematic")
	store := NewMemoryStore()
	store.Files["bad.litematic"] = []byte("garbage")
	if err := a.Open(store, "bad.litematic"); err == nil {
		t.Fatal("bad file accepted")
	}
	if a.Path != "keep.litematic" || a.Doc == nil || a.Doc.NonAirCount() != 9 {
		t.Fatal("failed open mutated app state")
	}
	store.Files["missing.nbt"] = nil
	delete(store.Files, "missing.nbt")
	if err := a.Open(store, "missing.nbt"); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestSaveModdedSchematicWarning(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "mymod:reactor"}))
	doc.AddRegion(r)
	a := New(doc, "")
	store := NewMemoryStore()
	res, err := a.SaveTo(store, "mod.schematic", model.FormatSchematic)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected warning for modded block in .schematic")
	}
}

func TestOSStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.litematic")
	store := OSStore{}
	doc := testDoc()
	a := New(doc, "")
	if _, err := a.SaveTo(store, path, model.FormatLitematic); err != nil {
		t.Fatal(err)
	}
	b := New(model.NewDocument(model.FormatLitematic), "")
	if err := b.Open(store, path); err != nil {
		t.Fatal(err)
	}
	if b.Doc.NonAirCount() != 9 {
		t.Fatalf("reloaded non-air = %d", b.Doc.NonAirCount())
	}
	// Ensure formats package is linked and bytes are gzip.
	raw, err := store.ReadFile(path)
	if err != nil || len(raw) < 2 || raw[0] != 0x1f {
		t.Fatalf("written file not gzip: %v", err)
	}
}
