package screen

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/render"
)

// Host is the platform boundary: dialogs, confirmation and system theme.
// Keeping it an interface lets the whole screen run headlessly in tests.
type Host interface {
	OpenFileDialog() (string, error)
	SaveFileDialog(suggested string, format model.Format) (string, error)
	Confirm(title, message string, buttons []string) (int, error)
	ToggleTheme(dark bool)
}

// ToastSpec is a pending toast queued by an action or a shortcut.
type ToastSpec struct {
	Title string
	Desc  string
	Type  feedback.ToastType
}

// Drag modes for the viewport.
const (
	dragNone = iota
	dragOrbit
	dragPan
)

// LayerMode selects how the viewport slices the model vertically.
type LayerMode int

const (
	LayerAll LayerMode = iota
	LayerSingle
	LayerBelow
	LayerAbove
)

// State owns all UI state. It is deliberately plain data plus action methods
// so tests can drive it without a real window.
type State struct {
	App   *editor.App
	Store editor.Store
	Host  Host

	Camera    render.Camera
	Layer     int // zero-based layer relative to document bounds Min.Y
	LayerMode LayerMode
	Query     string

	// Spectator mode state (noclip free flight in perspective).
	orbitCamera           render.Camera // orbit camera restored when leaving
	spectatorSpeed        float64       // blocks per second
	lastSpectator         time.Time
	spectatorFocusPending bool
	pointerX, pointerY    float32
	pointerSeen           bool

	ExportOpen   bool
	ExportFormat model.Format

	// Render caches.
	scene         *render.Scene
	sceneDoc      *model.Document
	sceneFilter   render.LayerFilter
	frame         render.Frame
	frameValid    bool
	frameW        int
	frameH        int
	drawTruncated bool

	// Pointer interaction.
	Hover      *render.Hit
	dragActive bool
	dragMode   int
	dragButton int
	pressX     float32
	pressY     float32
	lastX      float32
	lastY      float32
	pressMoved bool

	needsFrame bool
	Toasts     []ToastSpec
	LastAction string
}

// NewState builds the UI state around an editor App. Nil store/host/app are
// replaced with safe defaults.
func NewState(app *editor.App, store editor.Store, host Host) *State {
	if app == nil {
		app = editor.New(nil, "")
	}
	if store == nil {
		store = editor.OSStore{}
	}
	s := &State{
		App:          app,
		Store:        store,
		Host:         host,
		Camera:       render.DefaultCamera(),
		ExportFormat: model.FormatLitematic,
	}
	s.syncAfterLoad()
	return s
}

func (s *State) hasDoc() bool { return s.App != nil && s.App.Doc != nil }

func (s *State) bounds() model.Bounds {
	if !s.hasDoc() {
		return model.Bounds{}
	}
	return s.App.Doc.Bounds()
}

func (s *State) hasGeometry() bool { return s.bounds().Valid }

func (s *State) syncAfterLoad() {
	s.Camera = render.DefaultCamera()
	s.orbitCamera = render.DefaultCamera()
	s.spectatorSpeed = 0
	s.lastSpectator = time.Time{}
	s.spectatorFocusPending = false
	s.LayerMode = LayerAll
	s.Query = ""
	s.Hover = nil
	s.dragActive = false
	s.dragMode = dragNone
	s.scene = nil
	s.frameValid = false
	s.needsFrame = true
	s.LastAction = ""
	if s.hasDoc() {
		b := s.bounds()
		if b.Valid {
			s.Layer = clampInt(topmostNonEmptyLayer(s.App.Doc), 0, max(b.Size().Y-1, 0))
		} else {
			s.Layer = 0
		}
		s.ExportFormat = s.App.Doc.Format
	} else {
		s.Layer = 0
	}
	if s.ExportFormat == "" {
		s.ExportFormat = model.FormatLitematic
	}
}

func (s *State) toast(title, desc string, typ feedback.ToastType) {
	s.Toasts = append(s.Toasts, ToastSpec{Title: title, Desc: desc, Type: typ})
}

func (s *State) invalidateScene() {
	s.scene = nil
	s.frameValid = false
	s.Hover = nil
	s.needsFrame = true
}

func (s *State) invalidateCamera() {
	s.frameValid = false
	s.needsFrame = true
}

// topmostNonEmptyLayer returns the highest layer relative to bounds.Min.Y
// that contains a non-air block, so toggling "only this layer" right after
// opening shows real geometry instead of empty headroom.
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
		if r.Volume() == 0 || len(r.Palette) == 0 {
			continue
		}
		air := make([]bool, len(r.Palette))
		for i, st := range r.Palette {
			air[i] = st.IsAir()
		}
		layerStride := r.Size.X * r.Size.Z
		if layerStride <= 0 {
			continue
		}
		for idx, pidx := range r.Blocks {
			isAir := true
			if int(pidx) < len(air) {
				isAir = air[pidx]
			} else {
				isAir = air[0]
			}
			if isAir {
				continue
			}
			rel := r.Origin.Y + idx/layerStride - b.Min.Y
			if rel > top {
				top = rel
			}
		}
	}
	return top
}

func (s *State) layerCount() int {
	b := s.bounds()
	if !b.Valid {
		return 0
	}
	return b.Size().Y
}

// layerFilter is the current vertical slice filter.
func (s *State) layerFilter() render.LayerFilter {
	if s.LayerMode == LayerAll || !s.hasGeometry() {
		return render.LayerFilter{}
	}
	b := s.bounds()
	layers := b.Size().Y
	if layers <= 0 {
		return render.LayerFilter{}
	}
	layer := clampInt(s.Layer, 0, layers-1)
	y := b.Min.Y + layer
	switch s.LayerMode {
	case LayerSingle:
		return render.LayerFilter{Enabled: true, YMin: y, YMax: y}
	case LayerBelow:
		return render.LayerFilter{Enabled: true, YMin: b.Min.Y, YMax: y}
	case LayerAbove:
		return render.LayerFilter{Enabled: true, YMin: y, YMax: b.Max.Y}
	}
	return render.LayerFilter{}
}

func layerModeValue(mode LayerMode) string {
	switch mode {
	case LayerSingle:
		return "single"
	case LayerBelow:
		return "below"
	case LayerAbove:
		return "above"
	default:
		return "all"
	}
}

func layerModeFromValue(value string) LayerMode {
	switch value {
	case "single":
		return LayerSingle
	case "below":
		return LayerBelow
	case "above":
		return LayerAbove
	default:
		return LayerAll
	}
}

func layerHint(tk *theme.Tokens, mode LayerMode, noGeo bool) string {
	if noGeo {
		return "打开投影后可按层查看与拾取方块"
	}
	switch mode {
	case LayerSingle:
		return "仅显示并拾取当前 Y 层"
	case LayerBelow:
		return "显示当前层及下方所有方块"
	case LayerAbove:
		return "显示当前层及上方所有方块"
	default:
		return "显示全部图层；拖动滑块选择切片高度"
	}
}

func (s *State) setLayerMode(mode LayerMode) {
	if s.LayerMode == mode {
		return
	}
	s.LayerMode = mode
	s.invalidateScene()
}

func (s *State) layerWorldY() int {
	b := s.bounds()
	if !b.Valid {
		return 0
	}
	return b.Min.Y + clampInt(s.Layer, 0, max(b.Size().Y-1, 0))
}

// OpenViaHost asks for a file and loads it, confirming first when the current
// document has unsaved edits.
func (s *State) OpenViaHost() {
	if s.Host == nil {
		return
	}
	if s.App.Dirty {
		res, err := s.Host.Confirm("未保存的修改", "当前投影有未保存的修改，仍要打开其他文件吗？", []string{"继续打开", "取消"})
		if err != nil || res != 0 {
			return
		}
	}
	path, err := s.Host.OpenFileDialog()
	if err != nil {
		s.toast("打开失败", err.Error(), feedback.ToastError)
		return
	}
	if strings.TrimSpace(path) == "" {
		return
	}
	_ = s.OpenPath(path)
}

// OpenPath loads a projection from path through the configured Store.
func (s *State) OpenPath(path string) error {
	if err := s.App.Open(s.Store, path); err != nil {
		s.toast("打开失败", err.Error(), feedback.ToastError)
		return err
	}
	s.syncAfterLoad()
	name := filepath.Base(path)
	if b := s.bounds(); b.Valid {
		size := b.Size()
		s.toast("已打开 "+name, fmt.Sprintf("%s · %d × %d × %d · %s 个方块",
			s.App.Doc.Format.Label(), size.X, size.Y, size.Z, formatCount(s.App.Doc.NonAirCount())), feedback.ToastSuccess)
	} else {
		s.toast("已打开 "+name, "文件中没有可显示的方块", feedback.ToastWarning)
	}
	return nil
}

func (s *State) suggestedName(format model.Format) string {
	base := "project"
	if s.hasDoc() && s.App.Path != "" {
		base = strings.TrimSuffix(filepath.Base(s.App.Path), filepath.Ext(s.App.Path))
	} else if s.hasDoc() && s.App.Doc.Name != "" {
		base = s.App.Doc.Name
	}
	return base + format.Ext()
}

// ExportViaHost asks where to save in format and writes the document there.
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
	if model.FormatFromPath(path) == "" {
		path += format.Ext()
	}
	_, _ = s.SavePath(path, format)
}

// SavePath encodes and writes the document in format to path.
func (s *State) SavePath(path string, format model.Format) (editor.SaveResult, error) {
	res, err := s.App.SaveTo(s.Store, path, format)
	if err != nil {
		s.toast("导出失败", err.Error(), feedback.ToastError)
		return res, err
	}
	name := filepath.Base(path)
	if len(res.Warnings) > 0 {
		s.toast("已导出 "+name, fmt.Sprintf("有 %d 条提示：%s", len(res.Warnings), strings.Join(res.Warnings, "；")), feedback.ToastWarning)
	} else {
		s.toast("已导出 "+name, fmt.Sprintf("%s · %s", format.Label(), formatCount(s.App.Doc.NonAirCount())+" 个方块"), feedback.ToastSuccess)
	}
	s.needsFrame = true
	return res, nil
}

// QuickSave saves in place when the document has a path, else opens the
// export dialog.
func (s *State) QuickSave() {
	if !s.hasDoc() {
		return
	}
	if s.App.Path != "" {
		format := model.FormatFromPath(s.App.Path)
		if format == "" {
			format = s.App.Doc.Format
		}
		if format == "" {
			format = model.FormatLitematic
		}
		_, _ = s.SavePath(s.App.Path, format)
		return
	}
	s.ExportOpen = true
}

func (s *State) undo() {
	if s.App.Undo() {
		s.invalidateScene()
		s.LastAction = "已撤销"
	}
}

func (s *State) redo() {
	if s.App.Redo() {
		s.invalidateScene()
		s.LastAction = "已重做"
	}
}

func (s *State) resetCamera() {
	if s.Camera.Spectator {
		s.Camera = render.DefaultCamera().EnterSpectator(s.bounds())
		s.lastSpectator = time.Time{}
	} else {
		s.Camera = render.DefaultCamera()
	}
	s.Hover = nil
	s.invalidateCamera()
}

func (s *State) topView() {
	s.Camera = render.Camera{Yaw: 0, Pitch: 1.35, Zoom: 1}
	s.Hover = nil
	s.invalidateCamera()
}

func (s *State) rotateYaw(delta float64) {
	s.Camera.Yaw += delta
	s.Camera = s.Camera.Clamp()
	s.invalidateCamera()
}

// panContent moves the rendered scene by (dx, dy) viewport DIPs, clamped to
// keep the model reachable.
func (s *State) panContent(dx, dy float64) {
	s.Camera.PanX = math.Max(-4000, math.Min(4000, s.Camera.PanX+dx))
	s.Camera.PanY = math.Max(-4000, math.Min(4000, s.Camera.PanY+dy))
	s.Hover = nil
	s.invalidateCamera()
}

func (s *State) zoomBy(factor float64) {
	if s.Camera.Spectator {
		s.adjustSpectatorSpeed(factor)
		return
	}
	newZoom := s.Camera.Zoom * factor
	if newZoom < 0.05 {
		newZoom = 0.05
	}
	if newZoom > 128 {
		newZoom = 128
	}
	s.Camera.Zoom = newZoom
	s.invalidateCamera()
}

func (s *State) zoomAt(factor float64, x, y, w, h float32) {
	if !s.hasGeometry() || factor <= 0 || w <= 0 || h <= 0 || s.Camera.Spectator {
		return
	}
	newZoom := s.Camera.Zoom * factor
	if newZoom < 0.05 {
		newZoom = 0.05
	}
	if newZoom > 128 {
		newZoom = 128
	}
	actual := newZoom / s.Camera.Zoom
	if actual == 1 {
		return
	}
	rx := float64(x) - float64(w)/2 - s.Camera.PanX
	ry := float64(y) - float64(h)/2 - s.Camera.PanY
	s.Camera.PanX += rx * (1 - actual)
	s.Camera.PanY += ry * (1 - actual)
	s.Camera.Zoom = newZoom
	s.Camera = s.Camera.Clamp()
	s.invalidateCamera()
}

// ensureFrame rebuilds the scene when the document/filter changed and
// refreshes the projection when the camera or viewport size changed.
func (s *State) ensureFrame(dipW, dipH int) {
	if !s.hasGeometry() || dipW < 8 || dipH < 8 {
		s.frameValid = false
		return
	}
	b := s.bounds()
	layers := b.Size().Y
	if layers > 0 {
		clamped := clampInt(s.Layer, 0, layers-1)
		if clamped != s.Layer {
			s.Layer = clamped
		}
	}
	filter := s.layerFilter()
	if s.scene == nil || s.sceneDoc != s.App.Doc || s.sceneFilter != filter {
		s.scene = render.BuildScene(s.App.Doc, filter)
		s.sceneDoc = s.App.Doc
		s.sceneFilter = filter
		s.frameValid = false
	}
	if !s.frameValid || s.frameW != dipW || s.frameH != dipH {
		s.frame = render.Frame{
			Projection: render.BuildProjection(s.bounds(), s.Camera, dipW, dipH, 1),
			Truncated:  s.scene != nil && s.scene.Truncated,
		}
		s.frameW, s.frameH = dipW, dipH
		s.frameValid = true
	}
}

func (s *State) pickAt(x, y float32) (render.Hit, bool) {
	if !s.hasGeometry() || !s.frameValid || s.App == nil || s.App.Doc == nil {
		return render.Hit{}, false
	}
	return render.PickAtDIP(s.App.Doc, s.frame.Projection, float64(x), float64(y), s.layerFilter())
}

func (s *State) updateHover(x, y float32) {
	hit, ok := s.pickAt(x, y)
	if ok {
		if s.Hover == nil || s.Hover.Region != hit.Region || s.Hover.World != hit.World || s.Hover.Face != hit.Face {
			copied := hit
			s.Hover = &copied
			s.needsFrame = true
		}
		return
	}
	if s.Hover != nil {
		s.Hover = nil
		s.needsFrame = true
	}
}

func (s *State) applyClick(button int, x, y float32) {
	if !s.hasGeometry() || !s.frameValid {
		return
	}
	hit, ok := s.pickAt(x, y)
	if !ok {
		if button == 0 && s.App.Tool == editor.ToolSelect && s.App.Selected != nil {
			s.App.ClearSelection()
			s.needsFrame = true
		}
		return
	}
	// Secondary click (MyGo button 1) anywhere is a quick eyedropper.
	if button == 1 {
		if s.App.PickActiveAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z) {
			s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
			s.LastAction = "已吸取 " + blockLabel(s.App.ActiveBlock)
			s.needsFrame = true
		}
		return
	}
	if button != 0 {
		return
	}
	switch s.App.Tool {
	case editor.ToolSelect:
		s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
		s.LastAction = "已选中 " + blockLabel(hit.State)
	case editor.ToolPaint:
		if n := s.App.PaintAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z); n > 0 {
			s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
			s.invalidateScene()
			s.LastAction = "已替换为 " + blockLabel(s.App.ActiveBlock)
		}
	case editor.ToolPlace:
		n, err := s.App.PlaceAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z, hit.Face)
		if err != nil {
			s.toast("无法放置", err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			target := hit.Local.Add(hit.Face)
			s.App.SelectAt(hit.Region, target.X, target.Y, target.Z)
			s.invalidateScene()
			s.LastAction = "已放置 " + blockLabel(s.App.ActiveBlock)
		}
	case editor.ToolFill:
		n, err := s.App.FillAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
		if err != nil {
			s.toast("无法填充", err.Error(), feedback.ToastWarning)
		} else if n > 0 {
			s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
			s.invalidateScene()
			s.LastAction = fmt.Sprintf("已填充 %d 个方块", n)
		}
	case editor.ToolErase:
		if n := s.App.EraseAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z); n > 0 {
			if s.App.Selected != nil && s.App.Selected.World == hit.World {
				s.App.ClearSelection()
			}
			s.invalidateScene()
			s.LastAction = "已擦除方块"
		}
	case editor.ToolEyedropper:
		if s.App.PickActiveAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z) {
			s.App.SelectAt(hit.Region, hit.Local.X, hit.Local.Y, hit.Local.Z)
			s.LastAction = "已吸取 " + blockLabel(s.App.ActiveBlock)
			s.needsFrame = true
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
