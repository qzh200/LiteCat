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
	"math"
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
func when(cond bool, fn func()) {
	if cond {
		fn()
	}
}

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

const (
	dragNone = iota
	dragOrbit
	dragPan
)

type LayerMode int

const (
	LayerAll LayerMode = iota
	LayerSingle
	LayerBelow
	LayerAbove
)

type State struct {
	App                                                                                 *editor.App
	Host                                                                                Host
	Store                                                                               editor.Store
	Camera, orbitCamera                                                                 render.Camera
	LayerMode                                                                           LayerMode
	Query, LastAction                                                                   string
	spectatorSpeed                                                                      float64
	lastSpectator                                                                       time.Time
	ExportFormat                                                                        model.Format
	BlockEditOpen                                                                       bool
	SelectedEntity                                                                      *EntityRef
	ActiveEntity                                                                        string
	paletteTab, EntityQuery                                                             string
	EntityEditOpen                                                                      bool
	entityEditID, entityEditX, entityEditY, entityEditZ                                 string
	entityEditYaw, entityEditPitch, entityEditErr                                       string
	blockEditName, blockEditNewKey, blockEditNewValue, blockEditErr                     string
	blockEditProps                                                                      []*blockEditProp
	scene                                                                               *render.Scene
	sceneDoc                                                                            *model.Document
	sceneFilter                                                                         render.LayerFilter
	frame                                                                               render.Frame
	signLayouts                                                                         map[signLayoutKey]*ui.TextLayout
	Hover                                                                               *render.Hit
	Toasts                                                                              []ToastSpec
	spectatorFocusPending, spectatorLockPending, pointerLocked, pointerSeen, ExportOpen bool
	frameValid, sceneDirty, dragActive, pressMoved, needsFrame                          bool
	Layer, dragMode, dragButton, frameW, frameH                                         int
	pointerX, pointerY, pressX, pressY, lastX, lastY                                    float32
	scenePix                                                                            *image.RGBA
	sceneBm                                                                             *ui.Bitmap
	raster                                                                              render.Renderer
	Versions                                                                            *gamedata.Manager
	Version                                                                             string
	versionInstalled                                                                    []string
	versionManifest                                                                     []gamedata.VersionInfo
	versionPick, versionSource, versionStatus                                           string
	versionBusy, versionFetching, versionMenuOpen                                       bool
	versionEvents                                                                       chan versionEvent
	paletteBlocks                                                                       []paletteBlock
	paletteKey                                                                          string
	paletteEntities                                                                     []paletteEntity
	paletteEntityKey                                                                    string
}

func NewState(app *editor.App, store editor.Store, host Host) *State {
	if app == nil {
		app = editor.New(nil, "")
	}
	store = choose[editor.Store](store == nil, editor.OSStore{}, store)
	s := &State{App: app, Store: store, Host: host, Camera: render.DefaultCamera(), ExportFormat: model.FormatLitematic}
	s.syncAfterLoad()
	s.UseVersionManager(gamedata.NewManager(gamedata.DefaultDir()))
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
	s.SelectedEntity = nil
	s.EntityEditOpen, s.entityEditErr = false, ""
	s.EntityQuery = ""
	when(s.hasDoc(), func() {
		b := s.bounds()
		s.Layer = choose(b.Valid, clampInt(topmostNonEmptyLayer(s.App.Doc), 0, max(b.Size().Y-1, 0)), 0)
		s.ExportFormat = s.App.Doc.Format
	})
	s.ExportFormat = choose(s.ExportFormat == "", model.FormatLitematic, s.ExportFormat)
}
func (s *State) toast(title, desc string, typ feedback.ToastType) {
	s.Toasts = append(s.Toasts, ToastSpec{Title: title, Desc: desc, Type: typ})
}
func (s *State) setBrush(st model.BlockState) {
	s.App.SetActiveBlock(st.Clone())
	s.LastAction = "画笔已设为 " + blockLabel(st)
	s.needsFrame = true
}
func (s *State) invalidateScene() {
	s.scene, s.signLayouts, s.frameValid, s.sceneDirty, s.Hover, s.needsFrame = nil, nil, false, true, nil, true
}
func (s *State) invalidateCamera() { s.frameValid, s.sceneDirty, s.needsFrame = false, true, true }
func topmostNonEmptyLayer(doc *model.Document) int {
	if doc == nil {
		return 0
	}
	b := doc.Bounds()
	if !b.Valid {
		return 0
	}
	top := 0
	for _, r := range doc.Regions {
		layerStride := r.Size.X * r.Size.Z
		if r.Volume() == 0 || len(r.Palette) == 0 || layerStride <= 0 {
			continue
		}
		air := make([]bool, len(r.Palette))
		for i, st := range r.Palette {
			air[i] = st.IsAir()
		}
		for idx, pidx := range r.Blocks {
			idx2 := min(int(pidx), len(air)-1)
			isAir := choose(int(pidx) < len(air), air[idx2], air[0])
			top = choose(isAir, top, max(top, r.Origin.Y+idx/layerStride-b.Min.Y))
		}
	}
	return top
}
func (s *State) layerCount() int { b := s.bounds(); return choose(b.Valid, b.Size().Y, 0) }
func (s *State) layerFilter() render.LayerFilter {
	b := s.bounds()
	m := s.LayerMode
	y := b.Min.Y + clampInt(s.Layer, 0, max(b.Size().Y-1, 0))
	enabled := (m == LayerSingle || m == LayerBelow || m == LayerAbove) && s.hasGeometry() && b.Size().Y > 0
	return choose(enabled, render.LayerFilter{Enabled: true, YMin: choose(m == LayerBelow, b.Min.Y, y), YMax: choose(m == LayerAbove, b.Max.Y, y)}, render.LayerFilter{})
}
func (s *State) setLayerMode(mode LayerMode) {
	when(s.LayerMode != mode, func() { s.LayerMode = mode; s.invalidateScene() })
}
func (s *State) layerWorldY() int {
	return choose(s.bounds().Valid, s.bounds().Min.Y+clampInt(s.Layer, 0, max(s.bounds().Size().Y-1, 0)), 0)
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
	size := b.Size()
	entityDesc := choose(s.App.Doc.EntityCount() > 0, fmt.Sprintf(" · %d 个实体", s.App.Doc.EntityCount()), "")
	desc := choose(b.Valid, fmt.Sprintf("%s · %d × %d × %d · %s 个方块%s", s.App.Doc.Format.Label(), size.X, size.Y, size.Z, formatCount(s.App.Doc.NonAirCount()), entityDesc), "文件中没有可显示的方块")
	s.toast("已打开 "+filepath.Base(path), desc, choose(b.Valid, feedback.ToastSuccess, feedback.ToastWarning))
	return nil
}
func (s *State) suggestedName(format model.Format) string {
	base := "project"
	when(s.hasDoc(), func() {
		base = choose(s.App.Path != "", strings.TrimSuffix(filepath.Base(s.App.Path), filepath.Ext(s.App.Path)), choose(s.App.Doc.Name != "", s.App.Doc.Name, base))
	})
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
	path += choose(model.FormatFromPath(path) == "", format.Ext(), "")
	_, _ = s.SavePath(path, format)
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
	s.Camera, s.Hover = render.Camera{Yaw: 0, Pitch: 1.35, Zoom: 1}, nil
	s.invalidateCamera()
}
func (s *State) panContent(dx, dy float64) {
	s.Camera.PanX, s.Camera.PanY = math.Max(-4000, math.Min(4000, s.Camera.PanX+dx)), math.Max(-4000, math.Min(4000, s.Camera.PanY+dy))
	s.Hover = nil
	s.invalidateCamera()
}
func (s *State) zoomBy(factor float64) {
	when(s.Camera.Spectator, func() { s.adjustSpectatorSpeed(factor) })
	when(!s.Camera.Spectator, func() { s.Camera.Zoom = math.Max(0.05, math.Min(128, s.Camera.Zoom*factor)); s.invalidateCamera() })
}
func (s *State) zoomAt(factor float64, x, y, w, h float32) {
	if !s.hasGeometry() || factor <= 0 || w <= 0 || h <= 0 || s.Camera.Spectator {
		return
	}
	newZoom := math.Max(0.05, math.Min(128, s.Camera.Zoom*factor))
	actual := newZoom / s.Camera.Zoom
	if actual == 1 {
		return
	}
	rx := float64(x) - float64(w)/2 - s.Camera.PanX
	ry := float64(y) - float64(h)/2 - s.Camera.PanY
	s.Camera.PanX, s.Camera.PanY = s.Camera.PanX+rx*(1-actual), s.Camera.PanY+ry*(1-actual)
	s.Camera.Zoom = newZoom
	s.Camera = s.Camera.Clamp()
	s.invalidateCamera()
}
func (s *State) ensureFrame(dipW, dipH int) {
	if !s.hasGeometry() || dipW < 8 || dipH < 8 {
		s.frameValid = false
		return
	}
	when(s.bounds().Size().Y > 0, func() { s.Layer = clampInt(s.Layer, 0, s.bounds().Size().Y-1) })
	filter := s.layerFilter()
	when(s.scene == nil || s.sceneDoc != s.App.Doc || s.sceneFilter != filter, func() {
		s.scene, s.sceneDoc, s.sceneFilter, s.frameValid, s.sceneDirty = render.BuildScene(s.App.Doc, filter), s.App.Doc, filter, false, true
	})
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
		when(s.Hover == nil || s.Hover.Region != hit.Region || s.Hover.World != hit.World || s.Hover.Face != hit.Face, func() { s.Hover = &hit; s.needsFrame = true })
		return
	}
	when(s.Hover != nil, func() { s.Hover = nil; s.needsFrame = true })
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
	switch s.App.Tool {
	case editor.ToolSelect:
		sel()
		s.LastAction = "已选中 " + blockLabel(hit.State)
	case editor.ToolPaint:
		when(s.App.PaintAt(hit.Region, loc.X, loc.Y, loc.Z) > 0, func() { sel(); s.invalidateScene(); s.LastAction = "已替换为 " + blockLabel(s.App.ActiveBlock) })
	case editor.ToolPlace:
		n, err := s.App.PlaceAt(hit.Region, loc.X, loc.Y, loc.Z, hit.Face)
		if err != nil {
			s.toast("无法放置", err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			target := loc.Add(hit.Face)
			s.App.SelectAt(hit.Region, target.X, target.Y, target.Z)
			s.invalidateScene()
			s.LastAction = "已放置 " + blockLabel(s.App.ActiveBlock)
		}
	case editor.ToolFill:
		n, err := s.App.FillAt(hit.Region, loc.X, loc.Y, loc.Z)
		if err != nil {
			s.toast("无法填充", err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			sel()
			s.invalidateScene()
			s.LastAction = fmt.Sprintf("已填充 %d 个方块", n)
		}
	case editor.ToolErase:
		if n := s.App.EraseAt(hit.Region, loc.X, loc.Y, loc.Z); n > 0 {
			when(s.App.Selected != nil && s.App.Selected.World == hit.World, s.App.ClearSelection)
			s.invalidateScene()
			s.LastAction = "已擦除方块"
		}
	case editor.ToolEyedropper:
		when(s.App.PickActiveAt(hit.Region, loc.X, loc.Y, loc.Z), func() { s.eyedrop(hit) })
	case editor.ToolPlaceEntity:
		target := hit.World
		if hit.Face != (model.Vec3{}) {
			target = hit.World.Add(hit.Face)
		}
		id := model.CanonicalEntityID(s.ActiveEntity)
		if id == "" {
			s.toast("无法放置实体", "请先在左侧实体列表选择要放置的实体", feedback.ToastWarning)
			return
		}
		worldPos := [3]float64{float64(target.X) + 0.5, float64(target.Y), float64(target.Z) + 0.5}
		if idx, ok := s.App.AddEntity(hit.Region, id, worldPos, 0, 0); ok {
			s.SelectedEntity = &EntityRef{Region: hit.Region, Index: idx}
			s.App.ClearSelection()
			s.invalidateScene()
			s.LastAction = "已放置实体 " + entityLabel(id)
		}
	}
}
func (s *State) eyedrop(hit render.Hit) {
	s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
	s.LastAction = "已吸取 " + blockLabel(s.App.ActiveBlock)
	s.needsFrame = true
}
func clampInt(v, lo, hi int) int { return max(lo, min(hi, v)) }
