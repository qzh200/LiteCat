package screen

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"litecat/internal/editor"
	"litecat/internal/formats"
	"litecat/internal/gamedata"
	"litecat/internal/model"
	"litecat/internal/modres"
)

type fakeHost struct {
	openPath                            string
	openCalls, confirmCalls, confirmBtn int
}

func (h *fakeHost) OpenFileDialog() (string, error)                     { h.openCalls++; return h.openPath, nil }
func (h *fakeHost) SaveFileDialog(string, model.Format) (string, error) { return "", nil }
func (h *fakeHost) Confirm(string, string, []string) (int, error) {
	h.confirmCalls++
	return h.confirmBtn, nil
}
func (*fakeHost) ToggleTheme(bool) {}
func ck(t *testing.T, cond bool, f string, a ...any) {
	t.Helper()
	if !cond {
		t.Fatalf(f, a...)
	}
}
func useVanilla(t *testing.T) {
	store, err := modres.LoadOfficialDir(filepath.Join("..", "testdata", "mc"))
	ck(t, err == nil, "LoadOfficialDir: %v", err)
	modres.SetVanillaStore(store)
	t.Cleanup(func() { modres.SetVanillaStore(nil) })
}
func newTestState(t *testing.T, doc *model.Document, path string) (*State, *ui.Tester, *fakeHost) {
	t.Helper()
	store := editor.NewMemoryStore()
	if doc != nil {
		res, err := formats.Encode(doc, model.FormatLitematic)
		ck(t, err == nil, "encode: %v", err)
		ck(t, store.WriteFile(path, res.Data) == nil, "write")
	}
	host := &fakeHost{openPath: path}
	st := NewState(editor.New(nil, ""), store, host)
	st.UseVersionManager(gamedata.NewManager(t.TempDir()))
	useVanilla(t)
	if path != "" {
		ck(t, st.OpenPath(path) == nil, "open")
	}
	tt := ui.NewTester(View(st), 1320, 860)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	return st, tt, host
}
func smallCubeDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("cube", model.Vec3{}, model.Vec3{X: 2, Y: 2, Z: 2})
	stone := r.Intern(model.BlockState{Name: "minecraft:stone"})
	for i := range r.Blocks {
		r.Blocks[i] = stone
	}
	doc.AddRegion(r)
	return doc
}
func TestScreenCore(t *testing.T) {
	st, tt, host := newTestState(t, smallCubeDoc(), "cube.litematic")
	ck(t, tt.HasText("2 × 2 × 2") && tt.HasText("方块列表") && tt.HasText("gold_block"), "main UI text missing; texts=%v", tt.Texts())
	st.setBrush(model.BlockState{Name: "minecraft:gold_block"})
	ck(t, tt.Click("实体库") == nil, "entity tab click failed")
	tt.Frame()
	ck(t, st.App.ActiveBlock.Name == "minecraft:gold_block" && tt.HasText("实体列表") && tt.HasText("猪") && tt.HasText("盔甲架"), "palette/entity UI wrong: %v", tt.Texts())
	st.ActiveEntity = "minecraft:pig"
	ck(t, tt.Click("放置实体") == nil && st.App.Tool == editor.ToolPlaceEntity, "entity tool failed")
	st.App.Dirty = true
	host.confirmBtn = 1
	ck(t, tt.Click("打开") == nil, "open click")
	tt.Frame()
	ck(t, host.confirmCalls == 1 && host.openCalls == 0, "dirty confirm failed: %d/%d", host.confirmCalls, host.openCalls)
	ck(t, tt.Click("导出") == nil, "export click")
	tt.Frame()
	ck(t, st.ExportOpen && tt.HasText("导出 / 另存为"), "export modal failed")
	ck(t, tt.Click("取消") == nil, "cancel click")
	tt.Frame()
}
