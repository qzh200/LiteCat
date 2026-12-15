package screen

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"litecat/internal/editor"
	"litecat/internal/model"
)

// TestExampleFilesOpenAndRender feeds every real file in the gitignored
// example/ folder through decoding, scene building, software rendering and
// the export modal state. It skips when example/ is absent.
func TestExampleFilesOpenAndRender(t *testing.T) {
	dir := filepath.Join("..", "..", "example")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("example/ not present (local ignored test fixtures)")
		}
		t.Fatal(err)
	}
	var paths []string
	for _, e := range entries {
		if e.IsDir() || model.FormatFromPath(e.Name()) == "" {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
	}
	if len(paths) == 0 {
		t.Skip("example/ contains no supported schematic files")
	}
	sort.Strings(paths)

	st := NewState(editor.New(nil, ""), editor.OSStore{}, &fakeHost{})
	rendered := 0
	for _, path := range paths {
		name := filepath.Base(path)
		if err := st.OpenPath(path); err != nil {
			t.Errorf("%s: open: %v", name, err)
			continue
		}
		if !st.hasDoc() {
			t.Errorf("%s: no document loaded", name)
			continue
		}
		expected := model.FormatFromPath(path)
		if st.App.Doc.Format != expected {
			t.Errorf("%s: format = %s, want %s", name, st.App.Doc.Format, expected)
		}
		usage := st.App.Doc.PaletteUsage()
		if st.App.Doc.NonAirCount() > 0 && len(usage) == 0 {
			t.Errorf("%s: non-air blocks but empty palette usage", name)
		}
		// No real file should fail with decode issues today; report them if one
		// starts to so regressions are visible.
		for _, issue := range st.App.Doc.Issues {
			t.Logf("%s: parser note: %s", name, issue)
		}
		if b := st.bounds(); b.Valid {
			st.ensureFrame(480, 320)
			if !st.frameValid {
				t.Errorf("%s: software render did not produce a frame", name)
			}
			if st.frame.Projection.Width <= 0 || st.frame.Projection.Height <= 0 {
				t.Errorf("%s: invalid projection %+v", name, st.frame.Projection)
			}
			rendered++
		}
		st.Toasts = nil
		if st.ExportFormat == "" {
			st.ExportFormat = st.App.Doc.Format
		}
	}
	if rendered == 0 {
		t.Fatal("no example files rendered")
	}
	t.Logf("opened and rendered %d/%d example files", rendered, len(paths))
}
