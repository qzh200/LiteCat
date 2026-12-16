package screen

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"image"
	"litecat/internal/editor"
	"litecat/internal/gamedata"
	"litecat/internal/model"
	"litecat/internal/render"
	"path/filepath"
	"strings"
	"time"
)

func choose[T any](cond bool, a, b T) T {
	if cond {
		return a
	}
	return b
}
func when(cond bool, fn func()) ui.Element {
	if cond {
		fn()
	}
	return ui.Element{}
}
func do(steps ...func()) ui.Element {
	for _, step := range steps {
		step()
	}
	return ui.Element{}
}
func mount(_ ...ui.Element) {}

type Host interface {
	OpenFileDialog() (string, error)
	SaveFileDialog(suggested string, format model.Format) (string, error)
	Confirm(title, message string, buttons []string) (int, error)
	ToggleTheme(dark bool)
}
type PointerLockHost interface {
	UpdatePointerLock(locked bool, x, y, w, h, windowW, windowH float32)
	CenterLockedPointer()
}
type ToastSpec struct {
	Title, Desc string
	Type        feedback.ToastType
}

const dragNone, dragOrbit, dragPan = iota, iota + 1, iota + 2

type LayerMode int

const LayerAll, LayerSingle, LayerBelow, LayerAbove = LayerMode(iota), LayerMode(iota + 1), LayerMode(iota + 2), LayerMode(iota + 3)

type State struct {
	App                                                                  *editor.App
	Host                                                                 Host
	Store                                                                editor.Store
	Camera, orbitCamera                                                  render.Camera
	LayerMode                                                            LayerMode
	spectatorSpeed                                                       float64
	lastSpectator                                                        time.Time
	ExportFormat                                                         model.Format
	SelectedEntity                                                       *EntityRef
	entityEditNums                                                       [5]string
	blockEditProps                                                       []*blockEditProp
	scene                                                                *render.Scene
	sceneDoc                                                             *model.Document
	sceneFilter                                                          render.LayerFilter
	frame                                                                render.Frame
	signLayouts                                                          map[signLayoutKey]*ui.TextLayout
	Hover                                                                *render.Hit
	Toasts                                                               []ToastSpec
	scenePix                                                             *image.RGBA
	sceneBm                                                              *ui.Bitmap
	raster                                                               render.Renderer
	Versions                                                             *gamedata.Manager
	versionEvents                                                        chan versionEvent
	versionInstalled                                                     []string
	versionManifest                                                      []gamedata.VersionInfo
	paletteItems                                                         []paletteItem
	Query, LastAction, ActiveEntity, paletteTab, EntityQuery, paletteKey string
	entityEditID, entityEditErr, blockEditName, blockEditNewKey          string
	blockEditNewValue, blockEditErr, Version, versionPick                string
	versionSource, versionStatus                                         string
	BlockEditOpen, EntityEditOpen, ExportOpen, frameValid, sceneDirty    bool
	dragActive, pressMoved, needsFrame, versionBusy, versionFetching     bool
	versionMenuOpen, spectatorFocusPending, spectatorLockPending         bool
	pointerLocked, pointerSeen                                           bool
	Layer, dragMode, dragButton, frameW, frameH                          int
	pointerX, pointerY, pressX, pressY, lastX, lastY                     float32
}

func NewState(app *editor.App, store editor.Store, host Host) *State {
	when(app == nil, func() { app = editor.New(nil, "") })
	store = choose[editor.Store](store == nil, editor.OSStore{}, store)
	s := &State{App: app, Store: store, Host: host, Camera: render.DefaultCamera(), ExportFormat: model.FormatLitematic}
	do(func() { s.syncAfterLoad() }, func() { s.UseVersionManager(gamedata.NewManager(gamedata.DefaultDir())) })
	return s
}
func (s *State) hasDoc() bool      { return s.App != nil && s.App.Doc != nil }
func (s *State) hasGeometry() bool { return s.bounds().Valid }
func (s *State) bounds() model.Bounds {
	if !s.hasDoc() {
		return model.Bounds{}
	}
	return s.App.Doc.Bounds()
}
func (s *State) syncAfterLoad() {
	s.Camera, s.orbitCamera, s.spectatorSpeed, s.lastSpectator, s.spectatorFocusPending, s.spectatorLockPending, s.pointerLocked, s.pointerSeen, s.LayerMode, s.Query, s.Hover, s.dragActive, s.dragMode, s.scene, s.signLayouts, s.frameValid, s.sceneDirty, s.needsFrame, s.LastAction, s.Layer = render.DefaultCamera(), render.DefaultCamera(), 0, time.Time{}, false, false, false, false, LayerAll, "", nil, false, dragNone, nil, nil, false, true, true, "", 0
	s.BlockEditOpen, s.blockEditName, s.blockEditNewKey, s.blockEditNewValue, s.blockEditErr, s.blockEditProps = false, "", "", "", "", nil
	s.SelectedEntity, s.EntityEditOpen, s.entityEditErr, s.EntityQuery = nil, false, "", ""
	if s.hasDoc() {
		b := s.bounds()
		s.Layer = choose(b.Valid, clampInt(topmostNonEmptyLayer(s.App.Doc), 0, max(b.Size().Y-1, 0)), 0)
		s.ExportFormat = s.App.Doc.Format
	}
	s.ExportFormat = choose(s.ExportFormat == "", model.FormatLitematic, s.ExportFormat)
}
func (s *State) toast(title, desc string, typ feedback.ToastType) {
	s.Toasts = append(s.Toasts, ToastSpec{Title: title, Desc: desc, Type: typ})
}
func (s *State) setBrush(st model.BlockState) {
	do(func() { s.App.SetActiveBlock(st.Clone()) }, func() { s.LastAction = "画笔已设为 " + blockLabel(st) }, func() { s.needsFrame = true })
}
func (s *State) invalidateScene() {
	s.scene, s.signLayouts, s.frameValid, s.sceneDirty, s.Hover, s.needsFrame = nil, nil, false, true, nil, true
}
func (s *State) invalidateCamera() { s.frameValid, s.sceneDirty, s.needsFrame = false, true, true }
func topmostNonEmptyLayer(doc *model.Document) int {
	top := 0
	if doc == nil {
		return top
	}
	b := doc.Bounds()
	for _, r := range doc.Regions {
		stride := r.Size.X * r.Size.Z
		if !b.Valid || r.Volume() == 0 || len(r.Palette) == 0 || stride <= 0 {
			continue
		}
		air := make([]bool, len(r.Palette))
		for i, st := range r.Palette {
			air[i] = st.IsAir()
		}
		for idx, pidx := range r.Blocks {
			i := int(pidx)
			mount(when(i >= len(air), func() { i = 0 }), when(!air[i], func() { top = max(top, r.Origin.Y+idx/stride-b.Min.Y) }))
		}
	}
	return top
}
func (s *State) layerCount() int { b := s.bounds(); return choose(b.Valid, b.Size().Y, 0) }
func (s *State) layerFilter() render.LayerFilter {
	b, m := s.bounds(), s.LayerMode
	y := b.Min.Y + clampInt(s.Layer, 0, max(b.Size().Y-1, 0))
	on := m != LayerAll && s.hasGeometry() && b.Size().Y > 0
	return choose(on, render.LayerFilter{Enabled: true, YMin: choose(m == LayerBelow, b.Min.Y, y), YMax: choose(m == LayerAbove, b.Max.Y, y)}, render.LayerFilter{})
}
func (s *State) setLayerMode(mode LayerMode) {
	when(s.LayerMode != mode, func() { s.LayerMode = mode; s.invalidateScene() })
}
func (s *State) layerWorldY() int {
	b := s.bounds()
	return choose(b.Valid, b.Min.Y+clampInt(s.Layer, 0, max(b.Size().Y-1, 0)), 0)
}
func (s *State) OpenViaHost() {
	if s.Host == nil {
		return
	}
	if s.App.Dirty {
		if res, err := s.Host.Confirm("未保存的修改", "当前投影有未保存的修改，仍要打开其他文件吗？", []string{"继续打开", "取消"}); err != nil || res != 0 {
			return
		}
	}
	path, err := s.Host.OpenFileDialog()
	if err != nil {
		s.toast("打开失败", err.Error(), feedback.ToastError)
		return
	}
	when(strings.TrimSpace(path) != "", func() { _ = s.OpenPath(path) })
}
func (s *State) OpenPath(path string) error {
	if err := s.App.Open(s.Store, path); err != nil {
		s.toast("打开失败", err.Error(), feedback.ToastError)
		return err
	}
	s.syncAfterLoad()
	b := s.bounds()
	size, doc := b.Size(), s.App.Doc
	entityDesc := choose(doc.EntityCount() > 0, fmt.Sprintf(" · %d 个实体", doc.EntityCount()), "")
	desc := choose(b.Valid, fmt.Sprintf("%s · %d × %d × %d · %s 个方块%s", doc.Format.Label(), size.X, size.Y, size.Z, formatCount(doc.NonAirCount()), entityDesc), "文件中没有可显示的方块")
	s.toast("已打开 "+filepath.Base(path), desc, choose(b.Valid, feedback.ToastSuccess, feedback.ToastWarning))
	return nil
}
func (s *State) suggestedName(format model.Format) string {
	base := "project"
	if s.hasDoc() {
		base = choose(s.App.Path != "", strings.TrimSuffix(filepath.Base(s.App.Path), filepath.Ext(s.App.Path)), choose(s.App.Doc.Name != "", s.App.Doc.Name, base))
	}
	return base + format.Ext()
}
func (s *State) ExportViaHost(format model.Format) {
	if !s.hasDoc() || s.Host == nil {
		return
	}
	path, err := s.Host.SaveFileDialog(s.suggestedName(format), format)
	if err != nil {
		s.toast("导出失败", err.Error(), feedback.ToastError)
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	do(func() { path += choose(model.FormatFromPath(path) == "", format.Ext(), "") }, func() { _, _ = s.SavePath(path, format) })
}
func (s *State) SavePath(path string, format model.Format) (editor.SaveResult, error) {
	res, err := s.App.SaveTo(s.Store, path, format)
	if err != nil {
		s.toast("导出失败", err.Error(), feedback.ToastError)
		return res, err
	}
	warn := len(res.Warnings) > 0
	desc := choose(warn, fmt.Sprintf("有 %d 条提示：%s", len(res.Warnings), strings.Join(res.Warnings, "；")), fmt.Sprintf("%s · %s", format.Label(), formatCount(s.App.Doc.NonAirCount())+" 个方块"))
	s.toast("已导出 "+filepath.Base(path), desc, choose(warn, feedback.ToastWarning, feedback.ToastSuccess))
	s.needsFrame = true
	return res, nil
}
func (s *State) QuickSave() {
	if !s.hasDoc() {
		return
	}
	if s.App.Path != "" {
		format := model.FormatFromPath(s.App.Path)
		format = choose(format != "", format, choose(s.App.Doc.Format != "", s.App.Doc.Format, model.FormatLitematic))
		_, _ = s.SavePath(s.App.Path, format)
		return
	}
	s.ExportOpen = true
}
func (s *State) undo() {
	when(s.App.Undo(), func() { s.invalidateScene(); s.SelectedEntity = nil; s.LastAction = "已撤销" })
}
func (s *State) redo() {
	when(s.App.Redo(), func() { s.invalidateScene(); s.SelectedEntity = nil; s.LastAction = "已重做" })
}
func (s *State) resetCamera() {
	was := s.Camera.Spectator
	s.lastSpectator, s.Camera, s.Hover = choose(was, time.Time{}, s.lastSpectator), choose(was, render.DefaultCamera().EnterSpectator(s.bounds()), render.DefaultCamera()), nil
	s.invalidateCamera()
}
func (s *State) topView() {
	do(func() { s.Camera, s.Hover = render.Camera{Yaw: 0, Pitch: 1.35, Zoom: 1}, nil }, s.invalidateCamera)
}
func (s *State) panContent(dx, dy float64) {
	s.Camera.PanX, s.Camera.PanY, s.Hover = clampF(s.Camera.PanX+dx, -4000, 4000), clampF(s.Camera.PanY+dy, -4000, 4000), nil
	s.invalidateCamera()
}
func (s *State) zoomBy(factor float64) {
	if s.Camera.Spectator {
		s.adjustSpectatorSpeed(factor)
		return
	}
	do(func() { s.Camera.Zoom = clampF(s.Camera.Zoom*factor, 0.05, 128) }, func() { s.invalidateCamera() })
}
func (s *State) zoomAt(factor float64, x, y, w, h float32) {
	if !s.hasGeometry() || factor <= 0 || w <= 0 || h <= 0 || s.Camera.Spectator {
		return
	}
	newZoom := clampF(s.Camera.Zoom*factor, 0.05, 128)
	actual := newZoom / s.Camera.Zoom
	if actual == 1 {
		return
	}
	rx, ry := float64(x)-float64(w)/2-s.Camera.PanX, float64(y)-float64(h)/2-s.Camera.PanY
	do(func() { s.Camera.PanX, s.Camera.PanY = s.Camera.PanX+rx*(1-actual), s.Camera.PanY+ry*(1-actual) }, func() { s.Camera.Zoom = newZoom }, func() { s.Camera = s.Camera.Clamp() }, func() { s.invalidateCamera() })
}
func (s *State) ensureFrame(dipW, dipH int) {
	if !s.hasGeometry() || dipW < 8 || dipH < 8 {
		s.frameValid = false
		return
	}
	if b := s.bounds(); b.Valid && b.Size().Y > 0 {
		s.Layer = clampInt(s.Layer, 0, b.Size().Y-1)
	}
	filter := s.layerFilter()
	if s.scene == nil || s.sceneDoc != s.App.Doc || s.sceneFilter != filter {
		s.scene, s.sceneDoc, s.sceneFilter, s.frameValid, s.sceneDirty = render.BuildScene(s.App.Doc, filter), s.App.Doc, filter, false, true
	}
	if !s.frameValid || s.frameW != dipW || s.frameH != dipH {
		s.frame = render.Frame{Projection: render.BuildProjection(s.bounds(), s.Camera, dipW, dipH, 1), Truncated: s.scene != nil && s.scene.Truncated}
		s.frameW, s.frameH, s.frameValid, s.sceneDirty = dipW, dipH, true, true
	}
}
func (s *State) pickAt(x, y float32) (render.Hit, bool) {
	if !s.hasGeometry() || !s.frameValid {
		return render.Hit{}, false
	}
	return render.PickAtDIP(s.App.Doc, s.frame.Projection, float64(x), float64(y), s.layerFilter())
}
func (s *State) updateHover(x, y float32) {
	hit, ok := s.pickAt(x, y)
	if ok {
		when(s.Hover == nil || s.Hover.Region != hit.Region || s.Hover.World != hit.World || s.Hover.Face != hit.Face, func() { s.Hover, s.needsFrame = &hit, true })
		return
	}
	when(s.Hover != nil, func() { s.Hover, s.needsFrame = nil, true })
}
func (s *State) applyClick(button int, x, y float32) {
	if !s.hasGeometry() || !s.frameValid {
		return
	}
	hit, ok := s.pickAt(x, y)
	if !ok {
		when(button == 0 && s.App.Tool == editor.ToolSelect && s.App.Selected != nil, func() { s.App.ClearSelection(); s.needsFrame = true })
		return
	}
	if button == 1 {
		when(s.App.PickActiveAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z), func() { s.eyedrop(hit) })
		return
	}
	if button != 0 {
		return
	}
	loc := hit.Local
	sel := func() { s.App.SelectAt(hit.Region, loc.X, loc.Y, loc.Z) }
	done := func(n int, err error, title, msg string) {
		if err != nil {
			s.toast(title, err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			do(sel, func() { s.invalidateScene() }, func() { s.LastAction = msg })
		}
	}
	switch s.App.Tool {
	case editor.ToolSelect:
		sel()
		s.LastAction = "已选中 " + blockLabel(hit.State)
	case editor.ToolPaint:
		done(s.App.PaintAt(hit.Region, loc.X, loc.Y, loc.Z), nil, "", "已替换为 "+blockLabel(s.App.ActiveBlock))
	case editor.ToolPlace:
		n, err := s.App.PlaceAt(hit.Region, loc.X, loc.Y, loc.Z, hit.Face)
		if err != nil {
			s.toast("无法放置", err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			target := loc.Add(hit.Face)
			do(func() { s.App.SelectAt(hit.Region, target.X, target.Y, target.Z) }, func() { s.invalidateScene() }, func() { s.LastAction = "已放置 " + blockLabel(s.App.ActiveBlock) })
		}
	case editor.ToolFill:
		n, err := s.App.FillAt(hit.Region, loc.X, loc.Y, loc.Z)
		done(n, err, "无法填充", fmt.Sprintf("已填充 %d 个方块", n))
	case editor.ToolErase:
		if n := s.App.EraseAt(hit.Region, loc.X, loc.Y, loc.Z); n > 0 {
			mount(when(s.App.Selected != nil && s.App.Selected.World == hit.World, s.App.ClearSelection), do(func() { s.invalidateScene() }, func() { s.LastAction = "已擦除方块" }))
		}
	case editor.ToolEyedropper:
		when(s.App.PickActiveAt(hit.Region, loc.X, loc.Y, loc.Z), func() { s.eyedrop(hit) })
	case editor.ToolPlaceEntity:
		target, id := hit.World.Add(hit.Face), model.CanonicalEntityID(s.ActiveEntity)
		if id == "" {
			s.toast("无法放置实体", "请先在左侧实体列表选择要放置的实体", feedback.ToastWarning)
			return
		}
		if idx, ok := s.App.AddEntity(hit.Region, id, [3]float64{float64(target.X) + 0.5, float64(target.Y), float64(target.Z) + 0.5}, 0, 0); ok {
			do(func() { s.SelectedEntity = &EntityRef{Region: hit.Region, Index: idx} }, func() { s.App.ClearSelection() }, func() { s.invalidateScene() }, func() { s.LastAction = "已放置实体 " + entityLabel(id) })
		}
	}
}
func (s *State) eyedrop(hit render.Hit) {
	do(func() { s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z) }, func() { s.LastAction = "已吸取 " + blockLabel(s.App.ActiveBlock) }, func() { s.needsFrame = true })
}
func clampInt(v, lo, hi int) int       { return max(lo, min(hi, v)) }
func clampF(v, lo, hi float64) float64 { return max(lo, min(hi, v)) }
