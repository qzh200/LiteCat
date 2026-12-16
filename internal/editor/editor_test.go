package editor

import (
	"litecat/internal/model"
	"path/filepath"
	"testing"
)

func ck(t *testing.T, ok bool, f string, a ...any) {
	if !ok {
		t.Fatalf(f, a...)
	}
}
func testDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "Test"
	r, _ := model.NewRegion("main", model.Vec3{X: 10, Y: 20, Z: 30}, model.Vec3{X: 3, Y: 3, Z: 1}, []model.BlockState{model.AirState(), model.BlockState{Name: "minecraft:stone"}, model.BlockState{Name: "minecraft:dirt"}}, []uint32{1, 1, 1, 1, 2, 1, 1, 1, 1})
	doc.AddRegion(r)
	return doc
}
func TestEditorEntityAddEditDeleteUndo(t *testing.T) {
	a := New(testDoc(), "")
	idx, ok := a.AddEntity(0, "Pig", [3]float64{11.5, 20, 30.5}, 30, 10)
	ck(t, ok && idx == 0 && a.Doc.EntityCount() == 1 && a.Dirty, "add entity idx=%d ok=%v", idx, ok)
	e := a.Doc.Regions[0].Entities[0]
	ck(t, e.ID == "minecraft:pig" && e.Pos == [3]float64{1.5, 0, 0.5} && e.Rotation == [2]float32{30, 10} && e.RotationSet, "added entity = %+v", e)
	ck(t, a.UpdateEntity(0, 0, "minecraft:cow", [3]float64{12.25, 21, 30}, 90, -5), "update failed")
	e = a.Doc.Regions[0].Entities[0]
	ck(t, e.ID == "minecraft:cow" && e.Pos == [3]float64{2.25, 1, 0} && e.Rotation == [2]float32{90, -5}, "updated entity = %+v", e)
	ck(t, !a.UpdateEntity(0, 5, "minecraft:cow", [3]float64{}, 0, 0), "invalid index updated")
	ck(t, a.DeleteEntity(0, 0) && a.Doc.EntityCount() == 0, "delete failed")
	ck(t, a.Undo() && a.Doc.EntityCount() == 1 && a.Doc.Regions[0].Entities[0].ID == "minecraft:cow", "undo delete failed")
	ck(t, a.Undo() && a.Doc.Regions[0].Entities[0].ID == "minecraft:pig", "undo edit failed")
	ck(t, a.Undo() && a.Doc.EntityCount() == 0, "undo add failed")
	ck(t, a.Redo() && a.Doc.EntityCount() == 1 && a.Doc.Regions[0].Entities[0].ID == "minecraft:pig", "redo add failed")
}
func TestEditorTools(t *testing.T) {
	a := New(testDoc(), "")
	ck(t, a.ActiveBlock.Name == "minecraft:dirt" || a.ActiveBlock.Name == "minecraft:stone", "default active = %v", a.ActiveBlock)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	ck(t, a.PaintAt(0, 0, 0, 0) == 1 && a.Doc.Regions[0].StateAt(0, 0, 0).Name == "minecraft:gold_block", "paint failed")
	r := a.Doc.Regions[0]
	ck(t, a.Dirty && a.CanUndo() && !a.CanRedo(), "dirty=%v undo=%v redo=%v", a.Dirty, a.CanUndo(), a.CanRedo())
	ck(t, a.PaintAt(0, 0, 0, 0) == 0 && a.UndoDepth() == 1, "no-op paint depth=%d", a.UndoDepth())
	ck(t, a.Undo() && r.StateAt(0, 0, 0).Name == "minecraft:stone", "undo failed: %v", r.StateAt(0, 0, 0))
	ck(t, a.CanRedo(), "redo not available")
	ck(t, a.Redo() && r.StateAt(0, 0, 0).Name == "minecraft:gold_block", "redo failed: %v", r.StateAt(0, 0, 0))
	a.Undo()
	a.SetActiveBlock(model.BlockState{Name: "minecraft:emerald_block"})
	a.PaintAt(0, 1, 0, 0)
	ck(t, !a.CanRedo(), "redo stack should clear after new edit")
	a = New(testDoc(), "")
	sel, ok := a.SelectAt(0, 1, 1, 0)
	ck(t, ok && sel.State.Name == "minecraft:dirt" && sel.World == (model.Vec3{X: 11, Y: 21, Z: 30}), "selection = %+v ok=%v", sel, ok)
	ck(t, a.EraseAt(0, 1, 1, 0) == 1 && a.Doc.Regions[0].StateAt(1, 1, 0).IsAir(), "erase failed")
	ck(t, a.Selected != nil && a.Selected.State.IsAir(), "selection not refreshed: %+v", a.Selected)
	a.Undo()
	ck(t, a.Selected.State.Name == "minecraft:dirt", "selection not refreshed on undo: %+v", a.Selected)
	a = New(testDoc(), "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	n, err := a.FillAt(0, 1, 1, 0)
	ck(t, err == nil && n == 1, "fill isolated = %d, %v", n, err)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:diamond_block"})
	n, err = a.FillAt(0, 0, 0, 0)
	ck(t, err == nil && n == 8, "fill ring = %d, %v", n, err)
	r = a.Doc.Regions[0]
	ck(t, r.StateAt(2, 2, 0).Name == "minecraft:diamond_block" && r.StateAt(1, 1, 0).Name == "minecraft:gold_block", "fill connectivity wrong")
	ck(t, a.PickActiveAt(0, 1, 1, 0) && a.ActiveBlock.Name == "minecraft:gold_block", "pick active = %v", a.ActiveBlock)
	a.Undo()
	ck(t, r.StateAt(0, 0, 0).Name == "minecraft:stone", "fill undo failed")
	doc, br := model.NewDocument(model.FormatLitematic), model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 40, Y: 30, Z: 20})
	doc.AddRegion(br)
	a = New(doc, "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:stone"})
	n, err = a.FillAt(0, 0, 0, 0)
	ck(t, err == nil && n == 40*30*20 && br.StateAt(39, 29, 19).Name == "minecraft:stone", "3D fill = %d, %v", n, err)
	doc, r = model.NewDocument(model.FormatLitematic), model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	doc.AddRegion(r)
	a = New(doc, "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:oak_planks"})
	n, err = a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1})
	ck(t, err == nil && n == 1 && r.StateAt(1, 0, 0).Name == "minecraft:oak_planks", "place = %d, %v, %v", n, err, r.StateAt(1, 0, 0))
	for _, face := range []model.Vec3{{X: 1}, {X: -1}, {X: 1, Y: 1}} {
		_, err = a.PlaceAt(0, 0, 0, 0, face)
		ck(t, err != nil, "invalid placement accepted: %v", face)
	}
	a.Undo()
	ck(t, r.StateAt(1, 0, 0).IsAir(), "place undo failed: %v", r.StateAt(1, 0, 0))
	doc, r2 := testDoc(), model.EmptyRegion("second", model.Vec3{X: 100, Y: 0, Z: 0}, model.Vec3{X: 1, Y: 1, Z: 1})
	r2.SetLocal(0, 0, 0, r2.Intern(model.BlockState{Name: "minecraft:stone"}))
	doc.AddRegion(r2)
	a = New(doc, "")
	a.SelectAt(0, 0, 0, 0)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:obsidian"})
	ck(t, a.ReplaceSelectedWithActive() == 9, "replace count = %d", 9)
	ck(t, doc.Regions[1].StateAt(0, 0, 0).Name == "minecraft:obsidian" && doc.Regions[0].StateAt(1, 1, 0).Name == "minecraft:dirt", "replace mismatch")
	a.Undo()
	ck(t, doc.Regions[1].StateAt(0, 0, 0).Name == "minecraft:stone", "replace undo failed across regions")
}
func TestEditorIO(t *testing.T) {
	store, doc := NewMemoryStore(), testDoc()
	doc.Name = "Saved"
	src := New(doc, "")
	for _, f := range model.AllFormats {
		path := "example" + f.Ext()
		res, err := src.SaveTo(store, path, f)
		ck(t, err == nil && len(res.Warnings) == 0, "%s save: %v %v", f, err, res.Warnings)
		loaded := New(model.NewDocument(model.FormatLitematic), "old")
		err = loaded.Open(store, path)
		ck(t, err == nil, "%s open: %v", f, err)
		ck(t, loaded.Doc.Format == f && loaded.Doc.NonAirCount() == doc.NonAirCount() && !loaded.Dirty && loaded.Path == path, "%s loaded format=%s nonair=%d dirty=%v path=%q", f, loaded.Doc.Format, loaded.Doc.NonAirCount(), loaded.Dirty, loaded.Path)
	}
	a, store2 := New(testDoc(), "keep.litematic"), NewMemoryStore()
	store2.Files["bad.litematic"] = []byte("garbage")
	ck(t, a.Open(store2, "bad.litematic") != nil && a.Path == "keep.litematic" && a.Doc != nil && a.Doc.NonAirCount() == 9, "bad file accepted or state mutated")
	ck(t, a.Open(store2, "missing.nbt") != nil, "missing file accepted")
	mdoc, mr := model.NewDocument(model.FormatLitematic), model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 1})
	mr.SetLocal(0, 0, 0, mr.Intern(model.BlockState{Name: "mymod:reactor"}))
	mdoc.AddRegion(mr)
	res2, err := New(mdoc, "").SaveTo(NewMemoryStore(), "mod.schematic", model.FormatSchematic)
	ck(t, err == nil && len(res2.Warnings) > 0, "save modded: %v %v", err, res2.Warnings)
	path := filepath.Join(t.TempDir(), "out.litematic")
	fs, a2 := OSStore{}, New(testDoc(), "")
	_, err = a2.SaveTo(fs, path, model.FormatLitematic)
	ck(t, err == nil, "%v", err)
	b := New(model.NewDocument(model.FormatLitematic), "")
	ck(t, b.Open(fs, path) == nil && b.Doc.NonAirCount() == 9, "reloaded non-air = %d", b.Doc.NonAirCount())
	raw, err := fs.ReadFile(path)
	ck(t, err == nil && len(raw) >= 2 && raw[0] == 0x1f, "written file not gzip: %v", err)
}
