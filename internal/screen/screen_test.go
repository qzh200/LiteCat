package screen

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"litecat/internal/editor"
	"litecat/internal/formats"
	"litecat/internal/model"
	"litecat/internal/sample"
)

type fakeHost struct {
	openPath      string
	savePath      string
	confirmButton int
	confirmCalls  int
	openCalls     int
	saveCalls     int
	themeCalls    []bool
}

func (h *fakeHost) OpenFileDialog() (string, error) {
	h.openCalls++
	return h.openPath, nil
}
func (h *fakeHost) SaveFileDialog(_ string, _ model.Format) (string, error) {
	h.saveCalls++
	return h.savePath, nil
}
func (h *fakeHost) Confirm(_ string, _ string, _ []string) (int, error) {
	h.confirmCalls++
	return h.confirmButton, nil
}
func (h *fakeHost) ToggleTheme(dark bool) { h.themeCalls = append(h.themeCalls, dark) }

const (
	testW = 1320
	testH = 860
)

func canvasOrigin() (float32, float32) {
	return float32(bodyPad + leftWidth + bodyGap + 1), float32(headerHeight + bodyPad + 1 + centerToolbarH + centerDividerH)
}

func newStateWithDoc(t *testing.T, doc *model.Document, path string) (*State, *ui.Tester, *fakeHost, *editor.MemoryStore) {
	t.Helper()
	store := editor.NewMemoryStore()
	if path != "" && doc != nil {
		f := model.FormatFromPath(path)
		if f == "" {
			f = model.FormatLitematic
		}
		res, err := formats.Encode(doc, f)
		if err != nil {
			t.Fatalf("encode fixture: %v", err)
		}
		if err := store.WriteFile(path, res.Data); err != nil {
			t.Fatal(err)
		}
	}
	host := &fakeHost{openPath: path}
	app := editor.New(nil, "")
	st := NewState(app, store, host)
	if path != "" {
		if err := st.OpenPath(path); err != nil {
			t.Fatalf("open fixture: %v", err)
		}
	}
	tt := ui.NewTester(View(st), testW, testH)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	return st, tt, host, store
}

func clickWorld(t *testing.T, tt *ui.Tester, st *State, w model.Vec3) {
	t.Helper()
	ox, oy := canvasOrigin()
	dx, dy := st.frame.Projection.ProjectDIP(float64(w.X)+0.5, float64(w.Y)+0.5, float64(w.Z)+0.5)
	tt.ClickAt(ox+float32(dx), oy+float32(dy))
	tt.Frame()
}

func cellState(st *State, region, x, y, z int) model.BlockState {
	return st.App.Doc.Regions[region].StateAt(x, y, z)
}

func smallCubeDoc() *model.Document {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Name = "Hole Cube"
	r := model.EmptyRegion("cube", model.Vec3{}, model.Vec3{X: 2, Y: 2, Z: 2})
	stone := r.Intern(model.BlockState{Name: "minecraft:stone"})
	gold := r.Intern(model.BlockState{Name: "minecraft:gold_block"})
	for i := range r.Blocks {
		r.Blocks[i] = stone
	}
	r.SetLocal(0, 1, 1, 0) // air hole
	r.SetLocal(0, 1, 0, gold)
	doc.AddRegion(r)
	return doc
}

func storeFileNames(s *editor.MemoryStore) []string {
	var names []string
	for k := range s.Files {
		names = append(names, k)
	}
	return names
}

func TestEmptyStateAndHeaderOpenFlow(t *testing.T) {
	doc := smallCubeDoc()
	store := editor.NewMemoryStore()
	res, err := formats.Encode(doc, model.FormatLitematic)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.WriteFile("cube.litematic", res.Data)
	host := &fakeHost{openPath: "cube.litematic"}
	st := NewState(editor.New(nil, ""), store, host)
	tt := ui.NewTester(View(st), testW, testH)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()

	if !tt.HasText("打开一个 Minecraft 投影文件") || !tt.HasText("尚未打开文件") {
		t.Fatalf("empty state text missing; texts=%v", tt.Texts())
	}
	for _, ext := range []string{".litematic", ".schem", ".schematic", ".nbt"} {
		if !tt.HasText(ext) {
			t.Fatalf("empty state format pill %s missing", ext)
		}
	}
	if err := tt.Click("打开投影文件"); err != nil {
		t.Fatalf("click open: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !st.hasDoc() || host.openCalls != 1 {
		t.Fatalf("doc not loaded via empty state button; calls=%d", host.openCalls)
	}
	if !tt.HasText("2 × 2 × 2") {
		t.Fatalf("dimensions not shown; texts=%v", tt.Texts())
	}
	if !tt.HasText("已打开 cube.litematic") {
		t.Fatalf("open toast missing; texts=%v", tt.Texts())
	}
	if !tt.HasText("gold_block") || !tt.HasText("stone") {
		t.Fatalf("palette rows missing; texts=%v", tt.Texts())
	}
}

func TestOpenDiscardConfirmAndCancel(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, host, _ := newStateWithDoc(t, doc, "cube.litematic")
	st.App.Dirty = true
	host.confirmButton = 1 // cancel
	tt.Frame()
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if host.confirmCalls != 1 || host.openCalls != 0 {
		t.Fatalf("cancel should confirm once and not open: confirm=%d open=%d", host.confirmCalls, host.openCalls)
	}
	host.confirmButton = 0
	st.App.Dirty = true
	tt.Frame()
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if host.openCalls != 1 {
		t.Fatalf("open calls = %d", host.openCalls)
	}
}

func TestPaletteToolPaintSelectAndUndoRedoUI(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, _ := newStateWithDoc(t, doc, "cube.litematic")
	if err := tt.Click("gold_block"); err != nil {
		t.Fatalf("palette click: %v", err)
	}
	tt.Frame()
	if st.App.ActiveBlock.Name != "minecraft:gold_block" {
		t.Fatalf("active block = %v", st.App.ActiveBlock)
	}
	if err := tt.Click("替换"); err != nil {
		t.Fatalf("tool click: %v", err)
	}
	tt.Frame()
	if st.App.Tool != editor.ToolPaint {
		t.Fatalf("tool = %v", st.App.Tool)
	}
	target := model.Vec3{X: 1, Y: 1, Z: 0}
	if cellState(st, 0, target.X, target.Y, target.Z).Name != "minecraft:stone" {
		t.Fatalf("fixture target not stone: %v", cellState(st, 0, target.X, target.Y, target.Z))
	}
	clickWorld(t, tt, st, target)
	if got := cellState(st, 0, target.X, target.Y, target.Z); got.Name != "minecraft:gold_block" {
		t.Fatalf("paint via UI did not apply: %v", got)
	}
	if !st.App.Dirty || !st.App.CanUndo() {
		t.Fatal("dirty/undo flags not set after paint")
	}
	if st.LastAction != "已替换为 金块" {
		t.Fatalf("LastAction = %q", st.LastAction)
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatalf("undo click: %v", err)
	}
	tt.Frame()
	if got := cellState(st, 0, target.X, target.Y, target.Z); got.Name != "minecraft:stone" {
		t.Fatalf("undo via UI failed: %v", got)
	}
	if err := tt.Click("重做"); err != nil {
		t.Fatalf("redo click: %v", err)
	}
	tt.Frame()
	if got := cellState(st, 0, target.X, target.Y, target.Z); got.Name != "minecraft:gold_block" {
		t.Fatalf("redo via UI failed: %v", got)
	}

	if err := tt.Click("选择"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickWorld(t, tt, st, target)
	if st.App.Selected == nil {
		t.Fatal("selection empty after select-tool click")
	}
	if st.App.Selected.State.Name != "minecraft:gold_block" {
		t.Fatalf("selected state = %v", st.App.Selected.State)
	}
	if !tt.HasText("世界坐标") || !tt.HasText("(1, 1, 0)") {
		t.Fatalf("selection details missing; texts=%v", tt.Texts())
	}
}

func TestPlaceEraseAndReplaceSameUI(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, _ := newStateWithDoc(t, doc, "cube.litematic")
	if err := tt.Click("gold_block"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("放置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickWorld(t, tt, st, model.Vec3{X: 0, Y: 0, Z: 1})
	if got := cellState(st, 0, 0, 1, 1); got.Name != "minecraft:gold_block" {
		t.Fatalf("place via UI did not fill hole: %v (LastAction=%q)", got, st.LastAction)
	}
	if st.App.Selected == nil || st.App.Selected.World != (model.Vec3{X: 0, Y: 1, Z: 1}) {
		t.Fatalf("placed block not selected: %+v", st.App.Selected)
	}
	if err := tt.Click("stone"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("替换同类"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := cellState(st, 0, 0, 1, 1); got.Name != "minecraft:stone" {
		t.Fatalf("replace-same failed: %v", got)
	}
	if got := cellState(st, 0, 0, 1, 0); got.Name != "minecraft:stone" {
		t.Fatalf("original gold not replaced: %v", got)
	}
	if err := tt.Click("删除选中方块"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !cellState(st, 0, 0, 1, 1).IsAir() {
		t.Fatalf("delete selected failed: %v", cellState(st, 0, 0, 1, 1))
	}
	if st.App.Selected != nil {
		t.Fatal("selection not cleared after delete")
	}
	if err := tt.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := cellState(st, 0, 0, 1, 1); got.Name != "minecraft:stone" {
		t.Fatalf("undo delete failed: %v", got)
	}
}

func TestLayerToggleAndSliceRender(t *testing.T) {
	doc := sample.BuildHouse()
	st, tt, _, _ := newStateWithDoc(t, doc, "cottage.litematic")
	if st.Layer != 8 {
		t.Fatalf("default layer = %d, want topmost non-empty layer 8", st.Layer)
	}
	fullVoxels := len(st.scene.Voxels)
	if fullVoxels < 100 {
		t.Fatalf("full scene voxels = %d", fullVoxels)
	}
	if err := tt.Click("单层"); err != nil {
		t.Fatalf("layer mode click: %v", err)
	}
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if st.LayerMode != LayerSingle {
		t.Fatal("single-layer mode did not activate")
	}
	scene := st.scene
	if scene == nil || len(scene.Voxels) == 0 {
		t.Fatal("single layer scene empty")
	}
	if len(scene.Voxels) >= fullVoxels {
		t.Fatalf("slice should have fewer voxels: slice=%d full=%d", len(scene.Voxels), fullVoxels)
	}
	for _, v := range scene.Voxels {
		if v.Y != 8 {
			t.Fatalf("voxel y=%d outside slice y=8", v.Y)
		}
	}
	ox, oy := canvasOrigin()
	dx, dy := st.frame.Projection.ProjectDIP(5.5, 8.5, 5.5)
	hit, ok := st.pickAt(ox+float32(dx), oy+float32(dy))
	if ok && hit.World.Y != 8 {
		t.Fatalf("slice pick hit y=%d", hit.World.Y)
	}
	st.Layer = 7
	st.frameValid = false
	tt.Frame()
	for _, v := range st.scene.Voxels {
		if v.Y != 7 {
			t.Fatalf("after layer change voxel y=%d", v.Y)
		}
	}
	if len(st.scene.Voxels) == 0 {
		t.Fatal("layer 7 empty")
	}
	// Below/above modes keep each side of the slice and still hide the rest.
	if err := tt.Click("以下"); err != nil {
		t.Fatalf("below mode click: %v", err)
	}
	tt.Frame()
	if st.LayerMode != LayerBelow {
		t.Fatalf("layer mode = %v, want below", st.LayerMode)
	}
	if len(st.scene.Voxels) == 0 {
		t.Fatal("below scene empty")
	}
	for _, v := range st.scene.Voxels {
		if v.Y > 7 {
			t.Fatalf("below voxel y=%d above slice y=7", v.Y)
		}
	}
	if err := tt.Click("以上"); err != nil {
		t.Fatalf("above mode click: %v", err)
	}
	tt.Frame()
	if st.LayerMode != LayerAbove {
		t.Fatalf("layer mode = %v, want above", st.LayerMode)
	}
	if len(st.scene.Voxels) == 0 {
		t.Fatal("above scene empty")
	}
	for _, v := range st.scene.Voxels {
		if v.Y < 7 {
			t.Fatalf("above voxel y=%d below slice y=7", v.Y)
		}
	}
}

func TestExportModalFormatSaveAndExtension(t *testing.T) {
	doc := sample.BuildHouse()
	st, tt, host, store := newStateWithDoc(t, doc, "cottage.litematic")
	if err := tt.Click("导出"); err != nil {
		t.Fatalf("export click: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !st.ExportOpen {
		t.Fatal("export modal did not open")
	}
	if !tt.HasText("导出 / 另存为") || !tt.HasText("Sponge .schem") || !tt.HasText("原版结构 .nbt") {
		t.Fatalf("export modal content missing; texts=%v", tt.Texts())
	}
	if err := tt.Click("Sponge .schem"); err != nil {
		t.Fatalf("format click: %v", err)
	}
	tt.Frame()
	if st.ExportFormat != model.FormatSchem {
		t.Fatalf("export format = %v", st.ExportFormat)
	}
	host.savePath = "out.schem"
	if err := tt.Click("选择保存位置"); err != nil {
		t.Fatalf("save button click: %v", err)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if host.saveCalls != 1 {
		t.Fatalf("save dialog calls = %d", host.saveCalls)
	}
	if st.ExportOpen {
		t.Fatal("modal should close after save")
	}
	if st.App.Dirty || st.App.Path != "out.schem" {
		t.Fatalf("after export dirty=%v path=%q format=%v", st.App.Dirty, st.App.Path, st.App.Doc.Format)
	}
	raw, ok := store.Files["out.schem"]
	if !ok || len(raw) == 0 {
		t.Fatal("out.schem not written to store")
	}
	decoded, err := formats.Decode(raw, "")
	if err != nil {
		t.Fatalf("exported .schem invalid: %v", err)
	}
	if decoded.NonAirCount() != doc.NonAirCount() {
		t.Fatalf("exported block count = %d, want %d", decoded.NonAirCount(), doc.NonAirCount())
	}
	if !tt.HasText("已导出 out.schem") {
		t.Fatalf("export toast missing; texts=%v", tt.Texts())
	}

	if err := tt.Click("导出"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("原版结构 .nbt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	host.savePath = "noext"
	if err := tt.Click("选择保存位置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(150 * time.Millisecond)
	tt.Frame()
	if _, ok := store.Files["noext.nbt"]; !ok {
		t.Fatalf("noext.nbt not written; files=%v", storeFileNames(store))
	}
	if st.App.Path != "noext.nbt" || st.App.Doc.Format != model.FormatNBT {
		t.Fatalf("path/format after nbt save: %q %v", st.App.Path, st.App.Doc.Format)
	}
}

func TestThemeToggleAndDarkSnapshot(t *testing.T) {
	doc := sample.BuildHouse()
	st, tt, host, _ := newStateWithDoc(t, doc, "cottage.litematic")
	_ = st
	if err := tt.Click("切换明暗主题"); err != nil {
		t.Fatalf("theme toggle click: %v", err)
	}
	tt.Frame()
	if len(host.themeCalls) != 1 || host.themeCalls[0] != true {
		t.Fatalf("theme calls = %v", host.themeCalls)
	}
	tt.SetDark(true)
	tt.Advance(450 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("LiteCat") || !tt.HasText("方块列表") || !tt.HasText("编辑工具") {
		t.Fatalf("dark theme lost main UI; texts=%v", tt.Texts())
	}
	img := tt.Image()
	opaque := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] == 255 {
			opaque++
		}
	}
	if opaque < testW*testH/2 {
		t.Fatalf("dark snapshot unexpectedly empty: opaque=%d", opaque)
	}
	path := filepath.Join(t.TempDir(), "litecat-dark.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("snapshot not written: %v", err)
	}
}

func TestNoGeometryDocumentShowsWarning(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Issues = append(doc.Issues, "文件中没有可用的区域")
	st := NewState(editor.New(doc, "empty.litematic"), editor.NewMemoryStore(), &fakeHost{})
	tt := ui.NewTester(View(st), testW, testH)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if !st.hasDoc() {
		t.Fatal("expected loaded document with no geometry")
	}
	if !tt.HasText("投影中没有可显示的方块") {
		t.Fatalf("missing no-geometry message; texts=%v", tt.Texts())
	}
	if !tt.HasText("解析提示 1 条") || !tt.HasText("文件中没有可用的区域") {
		t.Fatalf("issue details missing; texts=%v", tt.Texts())
	}
}

func TestViewportHoverRightClickAndCameraInput(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, _ := newStateWithDoc(t, doc, "cube.litematic")
	ox, oy := canvasOrigin()
	proj := func(w model.Vec3) (float32, float32) {
		dx, dy := st.frame.Projection.ProjectDIP(float64(w.X)+0.5, float64(w.Y)+0.5, float64(w.Z)+0.5)
		return ox + float32(dx), oy + float32(dy)
	}
	// Hover a visible block updates state and status text.
	hx, hy := proj(model.Vec3{X: 1, Y: 1, Z: 0})
	tt.Move(hx, hy)
	tt.Frame()
	if st.Hover == nil {
		t.Fatal("hover did not pick a block")
	}
	if st.Hover.World != (model.Vec3{X: 1, Y: 1, Z: 0}) {
		t.Fatalf("hover world = %v", st.Hover.World)
	}
	if !tt.HasText("(1, 1, 0)") {
		// Hover info shows in the status bar.
		t.Fatalf("hover status text missing; texts=%v", tt.Texts())
	}

	// Right-click quick eyedropper picks the exposed gold block into the brush.
	gx, gy := proj(model.Vec3{X: 0, Y: 1, Z: 0})
	tt.RightClickAt(gx, gy)
	tt.Frame()
	if st.App.ActiveBlock.Name != "minecraft:gold_block" {
		t.Fatalf("right-click eyedropper active = %v (selected=%+v)", st.App.ActiveBlock, st.App.Selected)
	}

	// Wheel up zooms in; wheel down zooms back out.
	before := st.Camera.Zoom
	tt.Wheel(ox+300, oy+300, 0, -120)
	tt.Frame()
	if st.Camera.Zoom <= before {
		t.Fatalf("wheel up did not zoom in: %v -> %v", before, st.Camera.Zoom)
	}
	zoomed := st.Camera.Zoom
	tt.Wheel(ox+300, oy+300, 0, 120)
	tt.Frame()
	if st.Camera.Zoom >= zoomed {
		t.Fatalf("wheel down did not zoom out: %v -> %v", zoomed, st.Camera.Zoom)
	}

	// Drag orbits the camera and does not edit blocks.
	yaw := st.Camera.Yaw
	pitch := st.Camera.Pitch
	// Switch to paint first to prove a drag is not treated as a click.
	st.App.Tool = editor.ToolPaint
	st.App.ActiveBlock = model.BlockState{Name: "minecraft:gold_block"}
	tt.Frame()
	tt.Press(ox+300, oy+300)
	tt.Move(ox+340, oy+318)
	tt.Release(ox+340, oy+318)
	tt.Frame()
	if st.Camera.Yaw == yaw || st.Camera.Pitch == pitch {
		t.Fatalf("drag did not orbit: yaw %v->%v pitch %v->%v", yaw, st.Camera.Yaw, pitch, st.Camera.Pitch)
	}
	if cellState(st, 0, 1, 1, 0).Name != "minecraft:stone" {
		t.Fatal("orbit drag edited a block")
	}

	// Reset view button restores the default camera.
	if err := tt.Click("重置视角"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	def := st.Camera
	if def.Yaw < 0.7 || def.Yaw > 0.85 || def.Pitch < 0.55 || def.Pitch > 0.7 || def.Zoom != 1 {
		t.Fatalf("reset camera = %+v", def)
	}
}

func TestShortcutsUndoRedoAndQuickSave(t *testing.T) {
	doc := smallCubeDoc()
	st, tt, _, store := newStateWithDoc(t, doc, "cube.litematic")
	st.App.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	st.App.PaintAt(0, 0, 0, 0)
	st.invalidateScene()
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if got := cellState(st, 0, 0, 0, 0); got.Name != "minecraft:stone" {
		t.Fatalf("ctrl+z did not undo: %v", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	tt.Frame()
	if got := cellState(st, 0, 0, 0, 0); got.Name != "minecraft:gold_block" {
		t.Fatalf("ctrl+shift+z did not redo: %v", got)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if st.App.Dirty {
		t.Fatal("quick save did not clear dirty")
	}
	if _, ok := store.Files["cube.litematic"]; !ok {
		t.Fatalf("quick save did not write store; files=%v", storeFileNames(store))
	}
}
