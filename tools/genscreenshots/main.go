package main

import "image/png"
import "os"
import "path/filepath"
import "time"
import "github.com/egoist/mygo/ui"
import "litecat/internal/editor"
import "litecat/internal/gamedata"
import "litecat/internal/model"
import "litecat/internal/modres"
import "litecat/internal/sample"
import "litecat/internal/screen"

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
	f, err := os.Create(filepath.Join(dir, name))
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
	app := editor.New(sample.BuildHouse(), "samples/cottage.litematic")
	st := screen.NewState(app, editor.NewMemoryStore(), demoHost{})
	versions, err := os.MkdirTemp("", "litecat-shots-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(versions)
	blocksDir := filepath.Join(versions, "1.20.1", "assets", "minecraft", "blockstates")
	if err := os.MkdirAll(blocksDir, 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(blocksDir, "stone.json"), []byte(`{"variants":{"":{"model":"minecraft:block/stone"}}}`), 0o644); err != nil {
		panic(err)
	}
	manager := gamedata.NewManager(versions)
	if err := manager.SetCurrent("1.20.1"); err != nil {
		panic(err)
	}
	st.UseVersionManager(manager)
	official, err := modres.LoadOfficialDir(filepath.Join("internal", "testdata", "mc"))
	if err != nil {
		panic(err)
	}
	modres.SetVanillaStore(official)
	tt := ui.NewTester(screen.View(st), w, h)
	save(tt, dir, "ui-light.png")
	app.Tool = editor.ToolPaint
	app.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	app.SelectAt(0, 5, 4, 3)
	st.LastAction = "已选中 bricks"
	tt.Frame()
	save(tt, dir, "ui-select.png")
	app.Tool = editor.ToolSelect
	app.ClearSelection()
	st.ExportFormat = model.FormatSchem
	st.ExportOpen = true
	tt.SetDark(true)
	save(tt, dir, "ui-dark-export.png")
	empty := screen.NewState(editor.New(nil, ""), editor.NewMemoryStore(), demoHost{})
	et := ui.NewTester(screen.View(empty), w, h)
	save(et, dir, "ui-empty.png")
}
