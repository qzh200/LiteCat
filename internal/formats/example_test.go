package formats

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"litecat/internal/model"
)

// examplePaths returns the user's local real-world schematics in example/.
// The folder is intentionally gitignored, so these tests skip on a fresh
// checkout that has no example/ directory.
func examplePaths(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join("..", "..", "example")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("example/ not present (local ignored test fixtures)")
		}
		t.Fatalf("read example/: %v", err)
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if model.FormatFromPath(e.Name()) == "" {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	if len(paths) == 0 {
		t.Skip("example/ contains no supported schematic files")
	}
	sort.Strings(paths)
	return paths
}

func TestExampleFilesDecode(t *testing.T) {
	paths := examplePaths(t)
	counts := map[model.Format]int{}
	for _, path := range paths {
		name := filepath.Base(path)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: read: %v", name, err)
			continue
		}
		format := model.FormatFromPath(path)
		doc, err := Decode(data, format)
		if err != nil {
			t.Errorf("%s: decode: %v", name, err)
			continue
		}
		if doc.Format != format {
			t.Errorf("%s: format = %s, want %s", name, doc.Format, format)
		}
		if len(doc.Regions) == 0 {
			t.Errorf("%s: decoded no regions", name)
		}
		if !doc.Bounds().Valid {
			t.Errorf("%s: invalid bounds", name)
		}
		for ri, r := range doc.Regions {
			if len(r.Palette) == 0 {
				t.Errorf("%s: region %d has empty palette", name, ri)
			}
			if r.Volume() != int64(len(r.Blocks)) {
				t.Errorf("%s: region %d volume %d != %d blocks", name, ri, r.Volume(), len(r.Blocks))
			}
			for i, pidx := range r.Blocks {
				if int(pidx) >= len(r.Palette) {
					t.Errorf("%s: region %d cell %d palette index %d out of %d", name, ri, i, pidx, len(r.Palette))
					break
				}
			}
		}
		for _, issue := range doc.Issues {
			t.Logf("%s: parser note: %s", name, issue)
		}
		counts[format]++
	}
	if counts[model.FormatLitematic] == 0 || counts[model.FormatNBT] == 0 {
		t.Fatalf("expected .litematic and .nbt examples, got %v", counts)
	}
	t.Logf("decoded %d files: %v", len(paths), counts)
}

func TestExampleFilesRoundTrip(t *testing.T) {
	paths := examplePaths(t)
	for _, path := range paths {
		name := filepath.Base(path)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: read: %v", name, err)
			continue
		}
		sourceFormat := model.FormatFromPath(path)
		doc, err := Decode(data, sourceFormat)
		if err != nil {
			t.Errorf("%s: decode: %v", name, err)
			continue
		}

		// Native round trip preserves regions, geometry and full block states.
		native, err := Encode(doc, sourceFormat)
		if err != nil {
			t.Errorf("%s: native %s encode: %v", name, sourceFormat, err)
			continue
		}
		nativeBack, err := Decode(native.Data, sourceFormat)
		if err != nil {
			t.Errorf("%s: native %s decode: %v", name, sourceFormat, err)
			continue
		}
		if len(nativeBack.Regions) != len(doc.Regions) {
			t.Errorf("%s: native regions = %d, want %d", name, len(nativeBack.Regions), len(doc.Regions))
		} else {
			for ri := range doc.Regions {
				want := doc.Regions[ri]
				got := nativeBack.Regions[ri]
				if got.Origin != want.Origin || got.Size != want.Size {
					t.Errorf("%s: region %d geometry %v/%v, want %v/%v", name, ri, got.Origin, got.Size, want.Origin, want.Size)
					continue
				}
				for i := range want.Blocks {
					ws := want.StateOf(want.Blocks[i])
					gs := got.StateOf(got.Blocks[i])
					if !ws.Equal(gs) {
						t.Errorf("%s: native region %d cell %d = %v, want %v", name, ri, i, gs, ws)
						break
					}
				}
			}
		}

		// Cross-format export: every target must decode and preserve the air
		// pattern. Structurally lossless targets also preserve full states.
		for _, target := range model.AllFormats {
			if target == sourceFormat {
				continue
			}
			res, err := Encode(doc, target)
			if err != nil {
				t.Errorf("%s: encode %s: %v", name, target, err)
				continue
			}
			back, err := Decode(res.Data, target)
			if err != nil {
				t.Errorf("%s: decode exported %s: %v", name, target, err)
				continue
			}
			if back.NonAirCount() != doc.NonAirCount() {
				t.Errorf("%s -> %s: non-air = %d, want %d", name, target, back.NonAirCount(), doc.NonAirCount())
			}
			// Legacy .schematic is lossy for properties and modded blocks.
			fullStates := target != model.FormatSchematic && sourceFormat != model.FormatSchematic
			compareExampleCells(t, name, sourceFormat, target, doc, back, fullStates)
		}
	}
}

func compareExampleCells(t *testing.T, name string, sourceFormat, target model.Format, want, got *model.Document, fullStates bool) {
	t.Helper()
	wb, gb := want.Bounds(), got.Bounds()
	if !wb.Valid {
		return
	}
	if !gb.Valid || wb.Size() != gb.Size() {
		t.Errorf("%s -> %s: bounds size = %v, want %v", name, target, gb.Size(), wb.Size())
		return
	}
	// .schematic and .nbt carry no absolute origin, so compare relative to each
	// document's own minimum corner (same dimensions required above).
	relSize := wb.Size()
	first := true
	for dy := range relSize.Y {
		for dz := range relSize.Z {
			for dx := range relSize.X {
				w := model.Vec3{X: wb.Min.X + dx, Y: wb.Min.Y + dy, Z: wb.Min.Z + dz}
				g := model.Vec3{X: gb.Min.X + dx, Y: gb.Min.Y + dy, Z: gb.Min.Z + dz}
				ws, wok := exampleStateAt(want, w)
				gs, gok := exampleStateAt(got, g)
				if !wok || !gok {
					if first {
						t.Errorf("%s -> %s: missing cell rel=(%d,%d,%d) want=%v got=%v", name, target, dx, dy, dz, wok, gok)
						first = false
					}
					continue
				}
				if ws.IsAir() != gs.IsAir() {
					if first {
						t.Errorf("%s -> %s: cell rel=(%d,%d,%d) air mismatch got=%v want=%v", name, target, dx, dy, dz, gs, ws)
						first = false
					}
					continue
				}
				if fullStates && ws.String() != gs.String() {
					if first {
						t.Errorf("%s -> %s: cell rel=(%d,%d,%d) state mismatch got=%v want=%v", name, target, dx, dy, dz, gs, ws)
						first = false
					}
				}
			}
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
