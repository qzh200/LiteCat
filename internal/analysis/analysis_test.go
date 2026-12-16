package analysis

import "testing"
import "litecat/internal/model"

func TestAnalyze(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 2})
	r.SetLocal(0, 0, 0, r.Intern(model.BlockState{Name: "minecraft:stone"}))
	r.SetLocal(1, 0, 0, r.Intern(model.BlockState{Name: "minecraft:observer"}))
	r.SetLocal(0, 0, 1, r.Intern(model.BlockState{Name: "minecraft:water"}))
	doc.AddRegion(r)
	st := Analyze(doc)
	if st.Volume != 4 || st.Blocks != 3 || st.Kinds != 3 || st.Density != 75 || st.RedstoneBlocks != 1 || st.FluidBlocks != 1 || st.Category == "空白" {
		t.Fatalf("stats = %+v", st)
	}
}
