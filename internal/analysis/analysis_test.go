package analysis

import (
	"testing"

	"litecat/internal/model"
)

func TestAnalyze(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("r", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 2})
	add := func(x, z int, name string) {
		r.SetLocal(x, 0, z, r.Intern(model.BlockState{Name: name}))
	}
	add(0, 0, "minecraft:stone")
	add(1, 0, "minecraft:observer")
	add(0, 1, "minecraft:water")
	// (1,1) air
	doc.AddRegion(r)
	st := Analyze(doc)
	if st.Volume != 4 || st.Blocks != 3 || st.Kinds != 3 {
		t.Fatalf("stats = %+v", st)
	}
	if st.Density != 75 {
		t.Fatalf("density = %v", st.Density)
	}
	if st.RedstoneBlocks != 1 || st.FluidBlocks != 1 {
		t.Fatalf("redstone/fluid = %d/%d", st.RedstoneBlocks, st.FluidBlocks)
	}
	if st.Category != "" && st.Category == "空白" {
		t.Fatalf("category = %q", st.Category)
	}
}
