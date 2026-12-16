package formats

import (
	"litecat/internal/model"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func examplePaths(t *testing.T) []string {
	dir := filepath.Join("..", "..", "example")
	entries, err := os.ReadDir(dir)
	if err != nil && os.IsNotExist(err) {
		t.Skip("example/ not present (local ignored test fixtures)")
	}
	must(t, err == nil, "read example/: %v", err)
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && model.FormatFromPath(e.Name()) != "" {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	must(t, len(paths) > 0, "example/ contains no supported schematic files")
	slices.Sort(paths)
	return paths
}
func TestExampleFiles(t *testing.T) {
	paths := examplePaths(t)
	counts := map[model.Format]int{}
	for _, path := range paths {
		name := filepath.Base(path)
		data, err := os.ReadFile(path)
		must(t, err == nil, "%s: read: %v", name, err)
		sourceFormat := model.FormatFromPath(path)
		doc, err := Decode(data, sourceFormat)
		must(t, err == nil, "%s: decode: %v", name, err)
		must(t, doc.Format == sourceFormat && len(doc.Regions) > 0 && doc.Bounds().Valid, "%s: invalid doc format/regions/bounds", name)
		for ri, r := range doc.Regions {
			must(t, len(r.Palette) > 0 && r.Volume() == int64(len(r.Blocks)), "%s: region %d palette/volume wrong", name, ri)
			must(t, !slices.ContainsFunc(r.Blocks, func(p uint32) bool { return int(p) >= len(r.Palette) }), "%s: region %d palette index out of range", name, ri)
		}
		counts[sourceFormat]++
		native := enc(t, doc, sourceFormat)
		nativeBack := dec(t, native.Data, sourceFormat)
		must(t, len(nativeBack.Regions) == len(doc.Regions), "%s: native regions = %d, want %d", name, len(nativeBack.Regions), len(doc.Regions))
		must(t, nativeBack.EntityCount() == doc.EntityCount(), "%s: native entities = %d, want %d", name, nativeBack.EntityCount(), doc.EntityCount())
		for ri := range doc.Regions {
			want, got := doc.Regions[ri], nativeBack.Regions[ri]
			must(t, got.Origin == want.Origin && got.Size == want.Size && got.Volume() == want.Volume(), "%s: region %d geometry wrong", name, ri)
			must(t, len(got.Entities) == len(want.Entities), "%s: region %d entities = %d, want %d", name, ri, len(got.Entities), len(want.Entities))
			for ei := range want.Entities {
				we, ge := want.Entities[ei], got.Entities[ei]
				must(t, ge.ID == we.ID && ge.Pos == we.Pos && string(ge.Data) == string(we.Data), "%s: region %d entity %d mismatch: got %s %v, want %s %v", name, ri, ei, ge.ID, ge.Pos, we.ID, we.Pos)
			}
			for i := range want.Blocks {
				ws, gs := want.StateOf(want.Blocks[i]), got.StateOf(got.Blocks[i])
				must(t, ws.Equal(gs), "%s: native region %d cell %d = %v, want %v", name, ri, i, gs, ws)
			}
		}
		for _, target := range model.AllFormats {
			if target == sourceFormat {
				continue
			}
			res := enc(t, doc, target)
			back := dec(t, res.Data, target)
			must(t, back.NonAirCount() == doc.NonAirCount(), "%s -> %s: non-air = %d, want %d", name, target, back.NonAirCount(), doc.NonAirCount())
			must(t, back.EntityCount() == doc.EntityCount(), "%s -> %s: entities = %d, want %d", name, target, back.EntityCount(), doc.EntityCount())
			compareExampleCells(t, name, sourceFormat, target, doc, back, target != model.FormatSchematic && sourceFormat != model.FormatSchematic)
		}
	}
	must(t, counts[model.FormatLitematic] > 0 && counts[model.FormatNBT] > 0, "expected .litematic and .nbt examples, got %v", counts)
}
func compareExampleCells(t *testing.T, name string, sourceFormat, target model.Format, want, got *model.Document, fullStates bool) {
	wb, gb := want.Bounds(), got.Bounds()
	if !wb.Valid {
		return
	}
	must(t, gb.Valid && wb.Size() == gb.Size(), "%s -> %s: bounds size = %v, want %v", name, target, gb.Size(), wb.Size())
	relSize := wb.Size()
	sx, sy, sz := relSize.X, relSize.Y, relSize.Z
	for idx := range sx * sy * sz {
		dx, dz, dy := idx%sx, idx/sx%sz, idx/(sx*sz)
		w := model.Vec3{X: wb.Min.X + dx, Y: wb.Min.Y + dy, Z: wb.Min.Z + dz}
		g := model.Vec3{X: gb.Min.X + dx, Y: gb.Min.Y + dy, Z: gb.Min.Z + dz}
		ws, wok := exampleStateAt(want, w)
		gs, gok := exampleStateAt(got, g)
		must(t, wok && gok, "%s -> %s: missing cell rel=(%d,%d,%d) want=%v got=%v", name, target, dx, dy, dz, wok, gok)
		must(t, ws.IsAir() == gs.IsAir(), "%s -> %s: cell rel=(%d,%d,%d) air mismatch got=%v want=%v", name, target, dx, dy, dz, gs, ws)
		if fullStates {
			must(t, ws.String() == gs.String(), "%s -> %s: cell rel=(%d,%d,%d) state mismatch got=%v want=%v", name, target, dx, dy, dz, gs, ws)
		}
	}
}
func exampleStateAt(doc *model.Document, w model.Vec3) (model.BlockState, bool) {
	for _, r := range doc.Regions {
		if st, ok := r.StateAtWorld(w); ok {
			return st, true
		}
	}
	return model.BlockState{}, false
}
