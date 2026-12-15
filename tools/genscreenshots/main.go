// Command genscreenshots renders the app headlessly through MyGo's Tester and
// writes README snapshots into docs/images/.
package main

import (
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"

	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/sample"
	"litecat/internal/screen"
)

type demoHost struct{}

func (demoHost) OpenFileDialog() (string, error)                     { return "", nil }
func (demoHost) SaveFileDialog(string, model.Format) (string, error) { return "", nil }
func (demoHost) Confirm(string, string, []string) (int, error)       { return 0, nil }
func (demoHost) ToggleTheme(bool)                                    {}

func save(tt *ui.Tester, dir, name string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		panic(err)
	}
}

func main() {
	dir := "docs/images"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	const w, h = 1320, 860

	doc := sample.BuildHouse()
	app := editor.New(doc, "samples/cottage.litematic")
	st := screen.NewState(app, editor.NewMemoryStore(), demoHost{})
	tt := ui.NewTester(screen.View(st), w, h)
	save(tt, dir, "ui-light.png")

	// Selection + paint tool on the same document.
	app.Tool = editor.ToolPaint
	app.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	app.SelectAt(0, 5, 4, 3)
	st.LastAction = "已选中 bricks"
	tt.Frame()
	save(tt, dir, "ui-select.png")

	// Dark theme export modal.
	app.Tool = editor.ToolSelect
	app.ClearSelection()
	st.ExportFormat = model.FormatSchem
	st.ExportOpen = true
	tt.SetDark(true)
	save(tt, dir, "ui-dark-export.png")

	// Empty state.
	empty := screen.NewState(editor.New(nil, ""), editor.NewMemoryStore(), demoHost{})
	et := ui.NewTester(screen.View(empty), w, h)
	save(et, dir, "ui-empty.png")
}
