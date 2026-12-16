package editor

import (
	"testing"

	"litecat/internal/model"
)

func testDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "Test"
	r, _ := model.NewRegion("main", model.Vec3{X: 10, Y: 20, Z: 30}, model.Vec3{X: 3, Y: 3, Z: 1}, []model.BlockState{model.AirState(), {Name: "minecraft:stone"}, {Name: "minecraft:dirt"}}, []uint32{1, 1, 1, 1, 2, 1, 1, 1, 1})
	doc.AddRegion(r)
	return doc
}
func TestEditorCore(t *testing.T) {
	a := New(testDoc(), "")
	ck := func(cond bool, f string, x ...any) {
		if !cond {
			t.Fatalf(f, x...)
		}
	}
	idx, ok := a.AddEntity(0, "Pig", [3]float64{11.5, 20, 30.5}, 30, 10)
	e := a.Doc.Regions[0].Entities[0]
	ck(ok && idx == 0 && a.Dirty && e.ID == "minecraft:pig" && e.Pos == [3]float64{1.5, 0, 0.5} && e.Rotation == [2]float32{30, 10}, "entity add %+v", e)
	ck(a.UpdateEntity(0, 0, "minecraft:cow", [3]float64{12.25, 21, 30}, 90, -5) && a.Doc.Regions[0].Entities[0].ID == "minecraft:cow" && a.DeleteEntity(0, 0) && a.Undo() && a.Doc.Regions[0].Entities[0].ID == "minecraft:cow" && a.Undo() && a.Doc.Regions[0].Entities[0].ID == "minecraft:pig", "entity update/delete/undo")
	a = New(testDoc(), "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	r := a.Doc.Regions[0]
	sel, selOK := a.SelectAt(0, 1, 1, 0)
	ck(selOK && sel.State.Name == "minecraft:dirt" && sel.World == (model.Vec3{X: 11, Y: 21, Z: 30}) && a.PaintAt(0, 0, 0, 0) == 1 && a.Undo() && r.StateAt(0, 0, 0).Name == "minecraft:stone" && a.Redo() && r.StateAt(0, 0, 0).Name == "minecraft:gold_block", "paint/undo/redo")
	a.Undo()
	ck(a.EraseAt(0, 1, 1, 0) == 1 && a.Selected.State.IsAir(), "erase/refresh")
	a.Undo()
	a.SetActiveBlock(model.BlockState{Name: "minecraft:diamond_block"})
	n, err := a.FillAt(0, 0, 0, 0)
	ck(err == nil && n == 8 && r.StateAt(2, 2, 0).Name == "minecraft:diamond_block" && a.PickActiveAt(0, 1, 1, 0) && a.ActiveBlock.Name == "minecraft:dirt", "fill/pick %d %v (%v)", n, err, a.ActiveBlock)
	doc, r2 := model.NewDocument(model.FormatLitematic), model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 2})
	r2.SetLocal(0, 0, 0, r2.Intern(model.BlockState{Name: "minecraft:stone"}))
	doc.AddRegion(r2)
	a = New(doc, "")
	a.SetActiveBlock(model.BlockState{Name: "minecraft:oak_planks"})
	n, err = a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1})
	_, bad := a.PlaceAt(0, 0, 0, 0, model.Vec3{X: 1, Y: 1})
	ck(err == nil && n == 1 && bad != nil && r2.StateAt(1, 0, 0).Name == "minecraft:oak_planks", "place")
	a.SelectAt(0, 0, 0, 0)
	a.SetActiveBlock(model.BlockState{Name: "minecraft:obsidian"})
	ck(a.ReplaceSelectedWithActive() == 1 && r2.StateAt(0, 0, 0).Name == "minecraft:obsidian" && a.Undo() && r2.StateAt(0, 0, 0).Name == "minecraft:stone", "replace")
	store := NewMemoryStore()
	res, err := New(testDoc(), "").SaveTo(store, "x.schem", model.FormatSchem)
	loaded := New(model.NewDocument(model.FormatLitematic), "")
	ck(err == nil && len(res.Warnings) == 0 && loaded.Open(store, "x.schem") == nil && loaded.Doc.Format == model.FormatSchem && loaded.Doc.NonAirCount() == 9, "io %v", err)
	store.Files["bad.litematic"] = []byte("garbage")
	ck(loaded.Open(store, "bad.litematic") != nil, "bad file accepted")
}
