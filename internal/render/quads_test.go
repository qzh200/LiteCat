package render

import (
	"math"
	"testing"

	"litecat/internal/model"
)

func TestProjectSignsCullsAndProjects(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 1, Y: 2, Z: 1})
	r.SetLocal(0, 0, 0, r.Intern(state("minecraft:oak_sign", "rotation", "0", "waterlogged", "false")))
	r.SetBlockEntity(0, 0, 0, &model.BlockEntity{
		ID:   "minecraft:sign",
		Sign: &model.SignData{Front: model.SignText{Lines: [4]string{"hi", "", "", ""}}},
	})
	doc.AddRegion(r)
	scene := BuildScene(doc, LayerFilter{})
	if len(scene.Voxels) != 1 || scene.Voxels[0].Sign == nil {
		t.Fatalf("sign scene voxels = %+v", scene.Voxels)
	}
	proj := BuildProjection(doc.Bounds(), Camera{Yaw: 0, Pitch: 0.2, Zoom: 1}, 400, 300, 1)
	quads := ProjectSigns(scene, proj)
	if len(quads) != 1 || quads[0].Text == nil || quads[0].Text.Lines[0] != "hi" {
		t.Fatalf("front signs = %+v", quads)
	}
	for _, pt := range quads[0].Pts {
		if math.IsNaN(pt[0]) || math.IsNaN(pt[1]) || math.IsInf(pt[0], 0) || math.IsInf(pt[1], 0) {
			t.Fatalf("sign point = %v", pt)
		}
	}
	back := BuildProjection(doc.Bounds(), Camera{Yaw: math.Pi, Pitch: 0.2, Zoom: 1}, 400, 300, 1)
	if got := ProjectSigns(scene, back); len(got) != 0 {
		t.Fatalf("back-facing signs = %+v", got)
	}
}
