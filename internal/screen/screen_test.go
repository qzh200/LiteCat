package screen

import (
	"archive/zip"
	"bytes"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"image/png"
	"litecat/internal/editor"
	"litecat/internal/formats"
	"litecat/internal/gamedata"
	"litecat/internal/model"
	"litecat/internal/modres"
	"litecat/internal/render"
	"litecat/internal/sample"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

type fakeHost struct {
	openPath, savePath                                           string
	confirmButton                                                int
	confirmCalls, openCalls, saveCalls, unlockCalls, centerCalls int
	themeCalls                                                   []bool
	pointerLocked                                                bool
	lastLockRect                                                 [6]float32
}

func (h *fakeHost) OpenFileDialog() (string, error) { h.openCalls++; return h.openPath, nil }
func (h *fakeHost) SaveFileDialog(_ string, _ model.Format) (string, error) {
	h.saveCalls++
	return h.savePath, nil
}
func (h *fakeHost) Confirm(_ string, _ string, _ []string) (int, error) {
	h.confirmCalls++
	return h.confirmButton, nil
}
func (h *fakeHost) ToggleTheme(dark bool) { h.themeCalls = append(h.themeCalls, dark) }
func (h *fakeHost) CenterLockedPointer()  { h.centerCalls++ }
func (h *fakeHost) UpdatePointerLock(locked bool, x, y, w, height, windowW, windowH float32) {
	h.pointerLocked = locked
	h.unlockCalls += choose(locked, 0, 1)
	when(locked, func() { h.lastLockRect = [6]float32{x, y, w, height, windowW, windowH} })
}

const (
	testW = 1320
	testH = 860
)

func eq[T comparable](t *testing.T, got, want T) { ok(t, got == want, "got %v, want %v", got, want) }
func ok(t *testing.T, cond bool, msg string, args ...any) {
	when(!cond, func() { t.Helper(); t.Fatalf(msg, args...) })
}
func all[T any](t *testing.T, items []T, pred func(T) bool, msg string) {
	for _, it := range items {
		ok(t, pred(it), "%s", msg)
	}
}
func has(t *testing.T, tt *ui.Tester, texts ...string) {
	for _, s := range texts {
		ok(t, tt.HasText(s), "missing %q; texts=%v", s, tt.Texts())
	}
}
func click(t *testing.T, tt *ui.Tester, label string) { must(t, tt.Click(label)); tt.Frame() }
func must(t *testing.T, err error)                    { ok(t, err == nil, "%v", err) }
func move(tt *ui.Tester, x, y float32)                { tt.Move(x, y); tt.Frame() }
func key(tt *ui.Tester, m ui.Modifiers, k ui.Key)     { tt.Key(m, k); tt.Frame() }
func wheel(tt *ui.Tester, x, y, dx, dy float32)       { tt.Wheel(x, y, dx, dy); tt.Frame() }
func rightClick(tt *ui.Tester, x, y float32)          { tt.RightClickAt(x, y); tt.Frame() }
func settle(tt *ui.Tester, d time.Duration)           { tt.Advance(d); tt.Frame() }
func hold(tt *ui.Tester, k ui.Key, d time.Duration) {
	tt.KeyDown(k)
	tt.Frame()
	settle(tt, d)
	tt.KeyUp(k)
	tt.Frame()
}
func drag(tt *ui.Tester, b int, x1, y1, x2, y2 float32) {
	tt.PressButton(b, x1, y1)
	tt.Move(x2, y2)
	tt.ReleaseButton(b, x2, y2)
	tt.Frame()
}
func useScreenTestVanilla(t *testing.T) {
	t.Helper()
	store, err := modres.LoadOfficialDir(filepath.Join("..", "testdata", "mc"))
	if err != nil {
		t.Fatalf("LoadOfficialDir: %v", err)
	}
	modres.SetVanillaStore(store)
	t.Cleanup(func() { modres.SetVanillaStore(nil) })
}

func newStateWithDoc(t *testing.T, doc *model.Document, path string) (*State, *ui.Tester, *fakeHost, *editor.MemoryStore) {
	store := editor.NewMemoryStore()
	if path != "" && doc != nil {
		f := model.FormatFromPath(path)
		f = choose(f != "", f, model.FormatLitematic)
		res, err := formats.Encode(doc, f)
		must(t, err)
		must(t, store.WriteFile(path, res.Data))
	}
	host := &fakeHost{openPath: path}
	st := NewState(editor.New(nil, ""), store, host)
	st.UseVersionManager(gamedata.NewManager(t.TempDir()))
	useScreenTestVanilla(t)
	when(path != "", func() { must(t, st.OpenPath(path)) })
	tt := ui.NewTester(View(st), testW, testH)
	settle(tt, 300*time.Millisecond)
	return st, tt, host, store
}
func clickWorld(t *testing.T, tt *ui.Tester, st *State, w model.Vec3) {
	ox, oy := canvasOriginDIP()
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
	r.SetLocal(0, 1, 1, 0)
	r.SetLocal(0, 1, 0, gold)
	doc.AddRegion(r)
	return doc
}
func goldBlockDoc() *model.Document {
	doc, r := model.NewDocument(model.FormatLitematic), model.EmptyRegion("gold", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 1})
	r.Blocks[0] = r.Intern(model.BlockState{Name: "minecraft:gold_block"})
	doc.AddRegion(r)
	return doc
}
func TestEmptyStateAndHeaderOpenFlow(t *testing.T) {
	res, err := formats.Encode(smallCubeDoc(), model.FormatLitematic)
	must(t, err)
	store := editor.NewMemoryStore()
	_ = store.WriteFile("cube.litematic", res.Data)
	host := &fakeHost{openPath: "cube.litematic"}
	st := NewState(editor.New(nil, ""), store, host)
	st.UseVersionManager(gamedata.NewManager(t.TempDir()))
	useScreenTestVanilla(t)
	tt := ui.NewTester(View(st), testW, testH)
	settle(tt, 300*time.Millisecond)
	has(t, tt, "打开一个 Minecraft 投影文件", "尚未打开文件", ".litematic", ".schem", ".schematic", ".nbt")
	click(t, tt, "打开投影文件")
	settle(tt, 200*time.Millisecond)
	ok(t, st.hasDoc() && host.openCalls == 1, "doc not loaded via empty state button; calls=%d", host.openCalls)
	has(t, tt, "2 × 2 × 2", "已打开 cube.litematic", "方块列表")
	func() { st.Query = "金块"; tt.Frame() }()
	has(t, tt, "金块")
}
func TestOpenDiscardConfirmAndCancel(t *testing.T) {
	st, tt, host, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	func() { st.App.Dirty = true; host.confirmButton = 1; tt.Frame() }()
	click(t, tt, "打开")
	ok(t, host.confirmCalls == 1 && host.openCalls == 0, "confirm=%d open=%d", host.confirmCalls, host.openCalls)
	func() { host.confirmButton = 0; st.App.Dirty = true; tt.Frame() }()
	click(t, tt, "打开")
	eq(t, host.openCalls, 1)
}
func TestPaletteToolPaintSelectAndUndoRedoUI(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	func() { st.Query = "金块"; tt.Frame() }()
	has(t, tt, "金块")
	ok(t, tt.Click("minecraft:stone") != nil, "Chinese palette search did not filter out stone row")
	func() { st.Query = "gold_block"; tt.Frame() }()
	click(t, tt, "minecraft:gold_block")
	ok(t, st.App.ActiveBlock.Name == "minecraft:gold_block" && st.LastAction == "画笔已设为 金块", "active=%v action=%q", st.App.ActiveBlock, st.LastAction)
	has(t, tt, "金块")
	click(t, tt, "替换")
	eq(t, st.App.Tool, editor.ToolPaint)
	target := model.Vec3{X: 1, Y: 1, Z: 0}
	eq(t, cellState(st, 0, target.X, target.Y, target.Z).Name, "minecraft:stone")
	clickWorld(t, tt, st, target)
	eq(t, cellState(st, 0, target.X, target.Y, target.Z).Name, "minecraft:gold_block")
	ok(t, st.App.Dirty && st.App.CanUndo() && st.LastAction == "已替换为 金块", "dirty/undo/action = %v,%v,%q", st.App.Dirty, st.App.CanUndo(), st.LastAction)
	click(t, tt, "撤销")
	eq(t, cellState(st, 0, target.X, target.Y, target.Z).Name, "minecraft:stone")
	click(t, tt, "重做")
	eq(t, cellState(st, 0, target.X, target.Y, target.Z).Name, "minecraft:gold_block")
	click(t, tt, "选择")
	clickWorld(t, tt, st, target)
	ok(t, st.App.Selected != nil && st.App.Selected.State.Name == "minecraft:gold_block", "selection = %+v", st.App.Selected)
	has(t, tt, "金块", "世界坐标", "(1, 1, 0)")
}
func TestPlaceEraseAndReplaceSameUI(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	func() {
		st.Query = "gold_block"
		tt.Frame()
		click(t, tt, "minecraft:gold_block")
		click(t, tt, "放置")
	}()
	clickWorld(t, tt, st, model.Vec3{X: 0, Y: 0, Z: 1})
	eq(t, cellState(st, 0, 0, 1, 1).Name, "minecraft:gold_block")
	ok(t, st.App.Selected != nil && st.App.Selected.World == (model.Vec3{X: 0, Y: 1, Z: 1}), "placed block not selected: %+v", st.App.Selected)
	func() { st.Query = "stone"; tt.Frame(); click(t, tt, "minecraft:stone"); click(t, tt, "替换同类") }()
	ok(t, cellState(st, 0, 0, 1, 1).Name == "minecraft:stone" && cellState(st, 0, 0, 1, 0).Name == "minecraft:stone", "replace-same failed: %v %v", cellState(st, 0, 0, 1, 1), cellState(st, 0, 0, 1, 0))
	click(t, tt, "删除选中方块")
	ok(t, cellState(st, 0, 0, 1, 1).IsAir() && st.App.Selected == nil, "delete/selection failed: %v %+v", cellState(st, 0, 0, 1, 1), st.App.Selected)
	click(t, tt, "撤销")
	eq(t, cellState(st, 0, 0, 1, 1).Name, "minecraft:stone")
}
func TestLayerToggleAndSliceRender(t *testing.T) {
	doc := sample.BuildHouse()
	st, tt, _, _ := newStateWithDoc(t, doc, "cottage.litematic")
	eq(t, st.Layer, 8)
	fullVoxels := len(st.scene.Voxels)
	ok(t, fullVoxels >= 100, "full scene voxels = %d", fullVoxels)
	click(t, tt, "单层")
	settle(tt, 50*time.Millisecond)
	ok(t, st.LayerMode == LayerSingle && st.scene != nil && len(st.scene.Voxels) > 0, "single layer scene empty mode=%v", st.LayerMode)
	scene := st.scene
	ok(t, len(scene.Voxels) < fullVoxels, "slice should have fewer voxels: slice=%d full=%d", len(scene.Voxels), fullVoxels)
	all(t, scene.Voxels, func(v render.Voxel) bool { return v.Y == 8 }, "voxel outside slice y=8")
	ox, oy := canvasOriginDIP()
	dx, dy := st.frame.Projection.ProjectDIP(5.5, 8.5, 5.5)
	hit, ok2 := st.pickAt(ox+float32(dx), oy+float32(dy))
	ok(t, !ok2 || hit.World.Y == 8, "slice pick hit y=%d", hit.World.Y)
	func() { st.Layer = 7; st.frameValid = false; tt.Frame() }()
	all(t, st.scene.Voxels, func(v render.Voxel) bool { return v.Y == 7 }, "after layer change voxel outside y=7")
	ok(t, len(st.scene.Voxels) > 0, "layer 7 empty")
	click(t, tt, "以下")
	ok(t, st.LayerMode == LayerBelow && len(st.scene.Voxels) > 0, "below scene empty mode=%v", st.LayerMode)
	all(t, st.scene.Voxels, func(v render.Voxel) bool { return v.Y <= 7 }, "below voxel above slice y=7")
	click(t, tt, "以上")
	ok(t, st.LayerMode == LayerAbove && len(st.scene.Voxels) > 0, "above scene empty mode=%v", st.LayerMode)
	all(t, st.scene.Voxels, func(v render.Voxel) bool { return v.Y >= 7 }, "above voxel below slice y=7")
}
func TestExportModalFormatSaveAndExtension(t *testing.T) {
	doc := sample.BuildHouse()
	st, tt, host, store := newStateWithDoc(t, doc, "cottage.litematic")
	click(t, tt, "导出")
	settle(tt, 200*time.Millisecond)
	ok(t, st.ExportOpen, "export modal did not open")
	has(t, tt, "导出 / 另存为", "Sponge .schem", "原版结构 .nbt")
	click(t, tt, "Sponge .schem")
	eq(t, st.ExportFormat, model.FormatSchem)
	host.savePath = "out.schem"
	click(t, tt, "选择保存位置")
	settle(tt, 200*time.Millisecond)
	ok(t, host.saveCalls == 1 && !st.ExportOpen, "saveCalls=%d open=%v", host.saveCalls, st.ExportOpen)
	ok(t, !st.App.Dirty && st.App.Path == "out.schem", "after export dirty=%v path=%q", st.App.Dirty, st.App.Path)
	raw, exists := store.Files["out.schem"]
	ok(t, exists && len(raw) > 0, "out.schem not written to store")
	decoded, err := formats.Decode(raw, "")
	must(t, err)
	eq(t, decoded.NonAirCount(), doc.NonAirCount())
	has(t, tt, "已导出 out.schem")
	click(t, tt, "导出")
	click(t, tt, "原版结构 .nbt")
	host.savePath = "noext"
	click(t, tt, "选择保存位置")
	settle(tt, 150*time.Millisecond)
	_, exists = store.Files["noext.nbt"]
	ok(t, exists && st.App.Path == "noext.nbt" && st.App.Doc.Format == model.FormatNBT, "path/format/files after nbt save: %q %v %v", st.App.Path, st.App.Doc.Format, store.Files)
}
func TestThemeToggleAndDarkSnapshot(t *testing.T) {
	_, tt, host, _ := newStateWithDoc(t, sample.BuildHouse(), "cottage.litematic")
	click(t, tt, "切换明暗主题")
	ok(t, len(host.themeCalls) == 1 && host.themeCalls[0], "theme calls = %v", host.themeCalls)
	tt.SetDark(true)
	settle(tt, 450*time.Millisecond)
	has(t, tt, "LiteCat", "方块列表", "编辑工具")
	img := tt.Image()
	opaque := 0
	for i := 3; i < len(img.Pix); i += 4 {
		opaque += choose(img.Pix[i] == 255, 1, 0)
	}
	ok(t, opaque >= testW*testH/2, "dark snapshot unexpectedly empty: opaque=%d", opaque)
	path := filepath.Join(t.TempDir(), "litecat-dark.png")
	f, err := os.Create(path)
	must(t, err)
	must(t, png.Encode(f, img))
	_ = f.Close()
	info, err := os.Stat(path)
	ok(t, err == nil && info.Size() > 0, "snapshot not written: %v", err)
}
func TestNoGeometryDocumentShowsWarning(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	doc.Issues = []string{"文件中没有可用的区域"}
	st := NewState(editor.New(doc, "empty.litematic"), editor.NewMemoryStore(), &fakeHost{})
	st.UseVersionManager(gamedata.NewManager(t.TempDir()))
	tt := ui.NewTester(View(st), testW, testH)
	settle(tt, 200*time.Millisecond)
	ok(t, st.hasDoc(), "expected loaded document with no geometry")
	has(t, tt, "投影中没有可显示的方块", "解析提示 1 条", "文件中没有可用的区域")
}
func TestViewportHoverRightClickAndCameraInput(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	ox, oy := canvasOriginDIP()
	proj := func(w model.Vec3) (float32, float32) {
		dx, dy := st.frame.Projection.ProjectDIP(float64(w.X)+0.5, float64(w.Y)+0.5, float64(w.Z)+0.5)
		return ox + float32(dx), oy + float32(dy)
	}
	hx, hy := proj(model.Vec3{X: 1, Y: 1, Z: 0})
	move(tt, hx, hy)
	ok(t, st.Hover != nil && st.Hover.World == (model.Vec3{X: 1, Y: 1, Z: 0}), "hover = %+v", st.Hover)
	has(t, tt, "(1, 1, 0)")
	gx, gy := proj(model.Vec3{X: 0, Y: 1, Z: 0})
	rightClick(tt, gx, gy)
	eq(t, st.App.ActiveBlock.Name, "minecraft:gold_block")
	before := st.Camera.Zoom
	wheel(tt, ox+300, oy+300, 0, -120)
	ok(t, st.Camera.Zoom > before, "wheel up did not zoom in: %v -> %v", before, st.Camera.Zoom)
	zoomed := st.Camera.Zoom
	wheel(tt, ox+300, oy+300, 0, 120)
	ok(t, st.Camera.Zoom < zoomed, "wheel down did not zoom out: %v -> %v", zoomed, st.Camera.Zoom)
	yaw, pitch := st.Camera.Yaw, st.Camera.Pitch
	st.App.Tool = editor.ToolPaint
	st.App.ActiveBlock = model.BlockState{Name: "minecraft:gold_block"}
	tt.Frame()
	drag(tt, 0, ox+300, oy+300, ox+340, oy+318)
	ok(t, st.Camera.Yaw != yaw && st.Camera.Pitch != pitch && cellState(st, 0, 1, 1, 0).Name == "minecraft:stone", "drag orbit/block: yaw %v->%v pitch %v->%v cell=%v", yaw, st.Camera.Yaw, pitch, st.Camera.Pitch, cellState(st, 0, 1, 1, 0))
	click(t, tt, "重置视角")
	def := st.Camera
	ok(t, def.Yaw >= 0.7 && def.Yaw <= 0.85 && def.Pitch >= 0.55 && def.Pitch <= 0.7 && def.Zoom == 1, "reset camera = %+v", def)
}
func TestShortcutsUndoRedoAndQuickSave(t *testing.T) {
	st, tt, _, store := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	st.App.SetActiveBlock(model.BlockState{Name: "minecraft:gold_block"})
	st.App.PaintAt(0, 0, 0, 0)
	st.invalidateScene()
	tt.Frame()
	key(tt, ui.Cmd, ui.KeyZ)
	eq(t, cellState(st, 0, 0, 0, 0).Name, "minecraft:stone")
	key(tt, ui.Cmd|ui.Shift, ui.KeyZ)
	eq(t, cellState(st, 0, 0, 0, 0).Name, "minecraft:gold_block")
	tt.Key(ui.Cmd, ui.KeyS)
	settle(tt, 100*time.Millisecond)
	_, exists := store.Files["cube.litematic"]
	ok(t, !st.App.Dirty && exists, "dirty=%v files=%v", st.App.Dirty, store.Files)
}
func TestSpectatorModeExploreEditAndExit(t *testing.T) {
	st, tt, host, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	orbitBefore := st.Camera
	click(t, tt, "旁观模式")
	ox, oy := canvasOriginDIP()
	ok(t, st.Camera.Spectator && st.frame.Projection.Perspective, "spectator mode/projection not active")
	has(t, tt, "退出旁观模式", "速度 8 格/秒")
	ok(t, host.pointerLocked && host.centerCalls > 0 && host.lastLockRect[0] == ox && host.lastLockRect[1] == oy, "pointer lock=%v center=%d rect=%v", host.pointerLocked, host.centerCalls, host.lastLockRect[:2])
	ex0, ey0, ez0 := st.Camera.EyePosition()
	hold(tt, ui.KeyW, 120*time.Millisecond)
	ex1, ey1, ez1 := st.Camera.EyePosition()
	ok(t, ex1 != ex0 || ey1 != ey0 || ez1 != ez0, "holding W did not move the spectator camera")
	eyBefore := st.Camera.Eye[1]
	hold(tt, ui.KeySpace, 100*time.Millisecond)
	ok(t, st.Camera.Eye[1] > eyBefore, "Space did not rise: %v -> %v", eyBefore, st.Camera.Eye[1])
	eyBefore = st.Camera.Eye[1]
	tt.HoldModifiers(ui.Shift)
	hold(tt, ui.KeyW, 100*time.Millisecond)
	tt.HoldModifiers(0)
	tt.Frame()
	ok(t, st.Camera.Eye[1] < eyBefore, "Shift+W did not descend: %v -> %v", eyBefore, st.Camera.Eye[1])
	cw, ch := canvasSize(testW, testH)
	cx, cy := ox+float32(cw)/2, oy+float32(ch)/2
	move(tt, cx, cy)
	yaw0, pitch0, panX0, panY0 := st.Camera.Yaw, st.Camera.Pitch, st.Camera.PanX, st.Camera.PanY
	move(tt, cx+60, cy+20)
	ok(t, st.Camera.Yaw < yaw0 && st.Camera.Pitch > pitch0 && st.Camera.PanX == panX0 && st.Camera.PanY == panY0, "look yaw %v->%v pitch %v->%v pan (%v,%v)->(%v,%v)", yaw0, st.Camera.Yaw, pitch0, st.Camera.Pitch, panX0, panY0, st.Camera.PanX, st.Camera.PanY)
	centersBefore := host.centerCalls
	move(tt, ox+float32(cw)-10, cy)
	ok(t, host.centerCalls == centersBefore+1 && host.pointerLocked, "center=%d locked=%v", host.centerCalls, host.pointerLocked)
	yawAfterEdge := st.Camera.Yaw
	move(tt, ox+float32(cw)/2, cy)
	eq(t, st.Camera.Yaw, yawAfterEdge)
	move(tt, ox+float32(cw)/2+40, cy)
	ok(t, st.Camera.Yaw != yawAfterEdge, "view did not keep turning after recenter")
	tt.PressButton(0, cx+40, cy)
	tt.Frame()
	yaw1, pitch1 := st.Camera.Yaw, st.Camera.Pitch
	tt.Move(cx-30, cy+20)
	tt.ReleaseButton(0, cx-30, cy+20)
	tt.Frame()
	ok(t, st.Camera.Yaw != yaw1 && st.Camera.Pitch != pitch1, "drag did not keep turning view: yaw %v->%v pitch %v->%v", yaw1, st.Camera.Yaw, pitch1, st.Camera.Pitch)
	zoom0 := st.Camera.Zoom
	wheel(tt, cx, cy, 0, -120)
	eq(t, st.Camera.Zoom, zoom0)
	ok(t, st.spectatorSpeedValue() > 8, "wheel up did not speed up: %v", st.spectatorSpeedValue())
	st.Camera = render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{1.5, 1.5, 4}}
	st.App.Tool = editor.ToolErase
	st.invalidateCamera()
	tt.Frame()
	ok(t, st.Hover != nil && st.Hover.World == (model.Vec3{X: 1, Y: 1, Z: 1}), "centre hover = %+v, want (1,1,1)", st.Hover)
	tt.ClickAt(cx, cy)
	tt.Frame()
	eq(t, cellState(st, 0, 1, 1, 1).Name, "minecraft:air")
	func() { st.Camera.Eye = [3]float64{1.5, 1.5, 4}; st.App.Tool = editor.ToolSelect; tt.Frame() }()
	rightClick(tt, cx, cy)
	key(tt, 0, ui.KeyV)
	ok(t, !st.Camera.Spectator && !host.pointerLocked && host.unlockCalls > 0 && st.Camera.Yaw == orbitBefore.Yaw && st.Camera.Pitch == orbitBefore.Pitch && st.Camera.Zoom == orbitBefore.Zoom, "exit failed: spectator=%v locked=%v unlocks=%d cam=%+v want=%+v", st.Camera.Spectator, host.pointerLocked, host.unlockCalls, st.Camera, orbitBefore)
}
func TestProjectiveQuadMatchesProjectionCorners(t *testing.T) {
	const yaw, pitch = 0.55, 0.3
	dir := [3]float64{math.Cos(pitch) * math.Sin(yaw), math.Sin(pitch), math.Cos(pitch) * math.Cos(yaw)}
	proj := render.BuildProjection(model.Bounds{}, render.Camera{Spectator: true, Yaw: yaw, Pitch: pitch, Eye: [3]float64{0.5 + dir[0]*4, 0.5 + dir[1]*4, 1 + dir[2]*4}}, 400, 300, 1)
	world := [4][3]float64{{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}}
	q := &render.SignQuad{World: world}
	white := image.NewRGBA(image.Rect(0, 0, 16, 16))
	copy(white.Pix, bytes.Repeat([]byte{255}, len(white.Pix)))
	bm := ui.NewBitmap(white)
	draw := func(p *ui.Painter, r ui.Rect, quad *render.SignQuad, pj render.Projection) {
		p.Fill(r, ui.RGB(0, 0, 0), 0)
		tr, ok := projectiveFace(pj, quad.World[3], quad.World[2], quad.World[0], 1, 1, r)
		if !ok {
			return
		}
		p.Transform(tr, 0, 0, func() { p.ImageRegion(bm, ui.Rect{W: 16, H: 16}, ui.Rect{W: 1, H: 1}, ui.ImageOptions{}) })
	}
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { draw(p, r, q, proj) }) }, 400, 300)
	tt.Frame()
	img := tt.Image()
	sample := func(pj render.Projection, x, y, z float64) color.RGBA {
		dx, dy := pj.ProjectDIP(x, y, z)
		ix, iy := int(dx), int(dy)
		ok(t, ix >= 0 && iy >= 0 && ix < 400 && iy < 300, "sample (%v,%v,%v) projected outside: (%v,%v)", x, y, z, dx, dy)
		return img.RGBAAt(ix, iy)
	}
	center := [3]float64{0.5, 0.5, 1}
	for _, p := range [][3]float64{center, {0.15, 0.15, 1}, {0.85, 0.15, 1}, {0.85, 0.85, 1}, {0.15, 0.85, 1}} {
		c := sample(proj, p[0], p[1], p[2])
		ok(t, c.R >= 200 && c.G >= 200 && c.B >= 200, "inside point %v not white: %+v", p, c)
	}
	cdx, cdy := proj.ProjectDIP(center[0], center[1], center[2])
	for _, w := range world {
		dx, dy := proj.ProjectDIP(w[0], w[1], w[2])
		vx, vy := dx-cdx, dy-cdy
		l := math.Hypot(vx, vy)
		x, y := int(dx+vx/l*10), int(dy+vy/l*10)
		if x < 0 || y < 0 || x >= 400 || y >= 300 {
			continue
		}
		ok(t, img.RGBAAt(x, y).R <= 60, "outside corner %v unexpectedly white at (%d,%d)", w, x, y)
	}
	floorProj := render.BuildProjection(model.Bounds{}, render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0, 0.5, 0}}, 400, 300, 1)
	floor := &render.SignQuad{World: [4][3]float64{{-4, 0, -2}, {4, 0, -2}, {4, 0, 1}, {-4, 0, 1}}}
	tt2 := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { draw(p, r, floor, floorProj) })
	}, 400, 300)
	tt2.Frame()
	img = tt2.Image()
	ok(t, img.RGBAAt(200, 250).R >= 200 && img.RGBAAt(200, 149).R <= 60, "floor/horizon wrong: %+v %+v", img.RGBAAt(200, 250), img.RGBAAt(200, 149))
}
func TestSpectatorPerspectiveDrawsAtProjectedPosition(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, goldBlockDoc(), "gold.litematic")
	st.Camera = render.Camera{Spectator: true, Yaw: 0, Pitch: 0, Eye: [3]float64{0.5, 0.5, 4}}
	st.invalidateCamera()
	tt.Frame()
	ok(t, st.frame.Projection.Perspective, "not perspective")
	ox, oy := canvasOriginDIP()
	img := tt.Image()
	sample := func(wx, wy, wz float64) color.RGBA {
		dx, dy := st.frame.Projection.ProjectDIP(wx, wy, wz)
		return img.RGBAAt(int(ox+float32(dx)), int(oy+float32(dy)))
	}
	center := sample(0.35, 0.65, 1.0)
	ok(t, int(center.R) >= int(center.B)+30 && int(center.G) >= int(center.B)+20, "projected face point not gold: %+v", center)
	outside := sample(0.5, 3.5, 1.0)
	ok(t, !(int(outside.R) > int(outside.B)+30 && int(outside.G) > int(outside.B)+20), "outside point unexpectedly gold: %+v", outside)
}
func modScreenPNG(t *testing.T) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	c := color.NRGBA{R: 40, G: 160, B: 220, A: 255}
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	must(t, png.Encode(&buf, img))
	return buf.Bytes()
}
func loadScreenTestMod(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mods")
	must(t, os.MkdirAll(dir, 0o755))
	entries := map[string][]byte{
		"assets/demo/lang/zh_cn.json":              []byte(`{"block.demo.modwidget":"演示部件","entity.demo.robot":"演示机器人"}`),
		"assets/demo/textures/block/modwidget.png": modScreenPNG(t),
		"assets/demo/textures/entity/robot.png":    modScreenPNG(t),
		"assets/demo/blockstates/modwidget.json":   []byte(`{"variants":{"":{"model":"demo:block/modwidget"}}}`),
		"assets/demo/models/block/modwidget.json":  []byte(`{"parent":"minecraft:block/cube_all","textures":{"all":"demo:block/modwidget"}}`),
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		must(t, err)
		_, err = w.Write(data)
		must(t, err)
	}
	must(t, zw.Close())
	must(t, os.WriteFile(filepath.Join(dir, "demo.jar"), buf.Bytes(), 0o644))
	_, err := modres.LoadDir(dir)
	must(t, err)
	t.Cleanup(modres.Reset)
}
func TestModBlockUsesChineseNameAndReportsResources(t *testing.T) {
	loadScreenTestMod(t)
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("demo", model.Vec3{}, model.Vec3{X: 2, Y: 1, Z: 1})
	pidx := r.Intern(model.BlockState{Name: "demo:modwidget"})
	for i := range r.Blocks {
		r.Blocks[i] = pidx
	}
	doc.AddRegion(r)
	st, tt, _, _ := newStateWithDoc(t, doc, "mod.litematic")
	has(t, tt, "演示部件", "模组资源：1 个模组", "1 中文名")
	func() { st.Query = "演示"; tt.Frame() }()
	has(t, tt, "演示部件")
	click(t, tt, "demo:modwidget")
	ok(t, st.App.ActiveBlock.Name == "demo:modwidget" && st.LastAction == "画笔已设为 演示部件" && !st.App.ActiveBlock.IsAir(), "active=%v action=%q", st.App.ActiveBlock, st.LastAction)
}
func TestPanDirectionAndZoomStability(t *testing.T) {
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	ox, oy := canvasOriginDIP()
	x, y := ox+260, oy+220
	zoom0, yaw0, pitch0 := st.Camera.Zoom, st.Camera.Yaw, st.Camera.Pitch
	drag(tt, 1, x, y, x+12, y+40)
	ok(t, st.Camera.Zoom == zoom0 && st.Camera.Yaw == yaw0 && st.Camera.Pitch == pitch0, "pan changed camera: zoom %v->%v yaw %v->%v pitch %v->%v", zoom0, st.Camera.Zoom, yaw0, st.Camera.Yaw, pitch0, st.Camera.Pitch)
	ok(t, st.Camera.PanY > 0 && st.Camera.PanX > 0, "pan direction wrong: (%v,%v)", st.Camera.PanX, st.Camera.PanY)
	panY0 := st.Camera.PanY
	tt.PressButton(2, x, y)
	move(tt, x, y+40)
	ok(t, st.Camera.PanY > panY0, "middle drag down should keep PanY increasing, got %v -> %v", panY0, st.Camera.PanY)
	wheel(tt, x, y+40, 0, -120)
	eq(t, st.Camera.Zoom, zoom0)
	func() { tt.ReleaseButton(2, x, y+40); tt.Frame() }()
	panY0 = st.Camera.PanY
	cw, ch := canvasSize(1320, 860)
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, X: 100, Y: 100}, float32(cw), float32(ch))
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerMove, Button: 0, X: 100, Y: 140, Mods: ui.Shift}, float32(cw), float32(ch))
	st.handleViewportInput(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: 100, Y: 140, Mods: ui.Shift}, float32(cw), float32(ch))
	tt.Frame()
	ok(t, st.Camera.PanY > panY0, "shift+left drag down should increase PanY, got %v -> %v", panY0, st.Camera.PanY)
	panX, panY, pitch1 := st.Camera.PanX, st.Camera.PanY, st.Camera.Pitch
	drag(tt, 0, x, y, x+12, y+40)
	ok(t, st.Camera.Pitch > pitch1, "left drag down should increase pitch, got %v -> %v", pitch1, st.Camera.Pitch)
	ok(t, st.Camera.PanX == panX && st.Camera.PanY == panY, "orbit drag changed pan: (%v,%v) -> (%v,%v)", panX, panY, st.Camera.PanX, st.Camera.PanY)
	panY = st.Camera.PanY
	tt.Scroll(x, y, 0, 24)
	tt.Frame()
	eq(t, st.Camera.Zoom, zoom0)
	ok(t, st.Camera.PanY < panY, "touchpad scroll down should pan view down content (negative PanY), got %v -> %v", panY, st.Camera.PanY)
	wheel(tt, x, y, 0, -120)
	ok(t, st.Camera.Zoom > zoom0, "wheel up did not zoom in: %v -> %v", zoom0, st.Camera.Zoom)
}
func TestBlockEditorEditsSelectedAndRegionCardHidden(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("TestRegion", model.Vec3{}, model.Vec3{X: 1, Y: 1, Z: 1})
	r.Blocks[0] = r.Intern(model.BlockState{Name: "minecraft:oak_stairs", Props: map[string]string{"facing": "north", "half": "bottom"}})
	doc.AddRegion(r)
	st, tt, _, _ := newStateWithDoc(t, doc, "edit.litematic")
	ok(t, !tt.HasText("TestRegion"), "region card still shown: %v", tt.Texts())
	click(t, tt, "选择")
	clickWorld(t, tt, st, model.Vec3{X: 0, Y: 0, Z: 0})
	ok(t, st.App.Selected != nil, "block not selected")
	click(t, tt, "详细编辑方块信息")
	settle(tt, 200*time.Millisecond)
	ok(t, st.BlockEditOpen, "block editor did not open")
	has(t, tt, "编辑方块信息", "方块 ID", "状态属性", "facing", "half")
	fieldByLabel := func(label string) ui.Rect {
		info, found := tt.AccessByRole(ui.RoleTextField, label)
		ok(t, found, "text field %q missing", label)
		return info.Bounds
	}
	clickAt := func(rect ui.Rect) { tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2); tt.Frame() }
	clickAt(fieldByLabel("新属性名"))
	tt.Type("powered")
	clickAt(fieldByLabel("新属性值"))
	tt.Type("true")
	click(t, tt, "添加属性")
	has(t, tt, "powered", "3 项")
	click(t, tt, "应用")
	settle(tt, 200*time.Millisecond)
	ok(t, !st.BlockEditOpen, "editor stayed open after apply")
	got := cellState(st, 0, 0, 0, 0)
	ok(t, got.Props["powered"] == "true" && got.Props["facing"] == "north", "edited state = %v", got)
	ok(t, st.App.CanUndo() && st.App.Dirty, "edit not undoable/dirty")
	click(t, tt, "详细编辑方块信息")
	settle(tt, 200*time.Millisecond)
	click(t, tt, "删除属性 powered")
	has(t, tt, "2 项")
	st.blockEditName = "bad[name"
	click(t, tt, "应用")
	settle(tt, 150*time.Millisecond)
	ok(t, st.BlockEditOpen, "invalid id closed editor")
	has(t, tt, "方块 ID 不能为空或包含 [ ]")
	st.blockEditName = "minecraft:spruce_stairs"
	click(t, tt, "应用")
	settle(tt, 200*time.Millisecond)
	ok(t, !st.BlockEditOpen, "editor stayed open after valid apply")
	got = cellState(st, 0, 0, 0, 0)
	ok(t, got.Name == "minecraft:spruce_stairs" && got.Props["powered"] == "" && got.Props["facing"] == "north", "edited state = %v", got)
	click(t, tt, "撤销")
	eq(t, cellState(st, 0, 0, 0, 0).Name, "minecraft:oak_stairs")
}
func TestEntityPalettePlaceEditDeleteUndo(t *testing.T) {
	loadScreenTestMod(t)
	st, tt, _, _ := newStateWithDoc(t, smallCubeDoc(), "cube.litematic")
	click(t, tt, "实体库")
	has(t, tt, "实体列表", "猪", "村民", "盔甲架")
	st.EntityQuery = "robot"
	tt.Frame()
	has(t, tt, "演示机器人", "demo:robot")
	click(t, tt, "demo:robot")
	ok(t, st.ActiveEntity == "demo:robot" && st.LastAction == "实体画笔已设为 演示机器人", "active entity=%q action=%q", st.ActiveEntity, st.LastAction)
	click(t, tt, "放置实体")
	eq(t, st.App.Tool, editor.ToolPlaceEntity)
	clickWorld(t, tt, st, model.Vec3{X: 1, Y: 1, Z: 1})
	ok(t, st.App.Doc.EntityCount() == 1 && st.SelectedEntity != nil, "entity not placed: count=%d sel=%+v", st.App.Doc.EntityCount(), st.SelectedEntity)
	placed, okSel := st.selectedEntity()
	ok(t, okSel && placed.Entity.ID == "demo:robot", "placed entity = %+v ok=%v", placed, okSel)
	has(t, tt, "演示机器人", "编辑实体信息", "删除实体", "朝向 Yaw")
	click(t, tt, "编辑实体信息")
	settle(tt, 200*time.Millisecond)
	ok(t, st.EntityEditOpen, "entity editor did not open")
	has(t, tt, "编辑实体信息", "实体 ID", "Yaw", "Pitch")
	st.entityEditID = "Pig"
	st.entityEditX, st.entityEditY, st.entityEditZ = "3.25", "0", "2.5"
	st.entityEditYaw, st.entityEditPitch = "90", "15"
	tt.Frame()
	click(t, tt, "应用")
	settle(tt, 150*time.Millisecond)
	ok(t, !st.EntityEditOpen, "entity editor stayed open: %q", st.entityEditErr)
	e := st.App.Doc.Regions[0].Entities[0]
	ok(t, e.ID == "minecraft:pig" && e.Pos == [3]float64{3.25, 0, 2.5} && e.RotationSet && e.Rotation == [2]float32{90, 15}, "edited entity = %+v", e)
	has(t, tt, "猪", "朝向 Yaw 90.0° · 俯仰 Pitch 15.0°")
	click(t, tt, "删除实体")
	ok(t, st.App.Doc.EntityCount() == 0 && st.SelectedEntity == nil, "entity not deleted: count=%d sel=%+v", st.App.Doc.EntityCount(), st.SelectedEntity)
	click(t, tt, "撤销")
	ok(t, st.App.Doc.EntityCount() == 1 && st.App.Doc.Regions[0].Entities[0].ID == "minecraft:pig", "undo delete failed: %d", st.App.Doc.EntityCount())
	click(t, tt, "撤销")
	eq(t, st.App.Doc.Regions[0].Entities[0].ID, "demo:robot")
	click(t, tt, "重做")
	eq(t, st.App.Doc.Regions[0].Entities[0].ID, "minecraft:pig")
	click(t, tt, "撤销")
	click(t, tt, "撤销")
	ok(t, st.App.Doc.EntityCount() == 0, "undo add failed: %d", st.App.Doc.EntityCount())
	click(t, tt, "重做")
	ok(t, st.App.Doc.EntityCount() == 1 && st.App.Doc.Regions[0].Entities[0].ID == "demo:robot", "redo add failed: count=%d", st.App.Doc.EntityCount())
}

func TestEntityCardSelectionAndViewportMarker(t *testing.T) {
	doc := model.NewDocument(model.FormatLitematic)
	r := model.EmptyRegion("village", model.Vec3{}, model.Vec3{X: 3, Y: 3, Z: 3})
	pidx := r.Intern(model.BlockState{Name: "minecraft:stone"})
	for i := range r.Blocks {
		r.Blocks[i] = pidx
	}
	r.Entities = []*model.Entity{{ID: "minecraft:villager", Pos: [3]float64{1.5, 1, 1.5}}}
	doc.AddRegion(r)
	st, tt, _, _ := newStateWithDoc(t, doc, "village.litematic")
	has(t, tt, "实体", "村民", "minecraft:villager")
	ok(t, st.scene != nil && len(st.scene.Entities) == 1 && st.App.Doc.EntityCount() == 1, "scene/doc entities missing: %+v", st.scene)
	ox, oy := canvasOriginDIP()
	dx, dy := st.frame.Projection.ProjectDIP(1.5, 1.9, 1.5)
	px, py := int(ox+float32(dx)), int(oy+float32(dy))
	before := tt.Image().RGBAAt(px, py)
	ok(t, int(before.R) > int(before.B)+40, "entity marker pixel not amber: %+v at (%d,%d)", before, px, py)
	click(t, tt, "minecraft:villager")
	settle(tt, 50*time.Millisecond)
	ok(t, st.SelectedEntity != nil && st.SelectedEntity.Region == 0 && st.SelectedEntity.Index == 0, "entity not selected: %+v", st.SelectedEntity)
	has(t, tt, "世界 (1.50, 1.00, 1.50)", "局部 (1.50, 1.00, 1.50)")
	after := tt.Image().RGBAAt(px, py)
	ok(t, after.B > after.R, "selected entity marker not accent: %+v at (%d,%d)", after, px, py)
}

func TestExampleFilesOpenAndRender(t *testing.T) {
	dir := filepath.Join("..", "..", "example")
	entries, err := os.ReadDir(dir)
	when(os.IsNotExist(err), func() { t.Skip("example/ not present (local ignored test fixtures)") })
	must(t, err)
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && model.FormatFromPath(e.Name()) != "" {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	when(len(paths) == 0, func() { t.Skip("example/ contains no supported schematic files") })
	sort.Strings(paths)
	st := NewState(editor.New(nil, ""), editor.OSStore{}, &fakeHost{})
	st.UseVersionManager(gamedata.NewManager(t.TempDir()))
	rendered := 0
	for _, path := range paths {
		name := filepath.Base(path)
		if err := st.OpenPath(path); err != nil {
			t.Errorf("%s: open: %v", name, err)
			continue
		}
		ok(t, st.hasDoc(), "%s: no document loaded", name)
		eq(t, st.App.Doc.Format, model.FormatFromPath(path))
		ok(t, st.App.Doc.NonAirCount() == 0 || len(st.App.Doc.PaletteUsage()) > 0, "%s: non-air blocks but empty palette usage", name)
		if b := st.bounds(); b.Valid {
			st.ensureFrame(480, 320)
			ok(t, st.frameValid, "%s: software render did not produce a frame", name)
			ok(t, st.frame.Projection.Width > 0 && st.frame.Projection.Height > 0, "%s: invalid projection %+v", name, st.frame.Projection)
			rendered++
		}
		st.Toasts = nil
		st.ExportFormat = choose(st.ExportFormat == "", st.App.Doc.Format, st.ExportFormat)
	}
	ok(t, rendered > 0, "no example files rendered")
}
