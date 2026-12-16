package screen

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/render"
	"math"
)

const (
	headerHeight, bodyPad, bodyGap                = 58, 14, 14
	leftWidth, rightWidth                         = 274, 314
	centerToolbarH, centerStatusH, centerDividerH = 44, 32, 1
)

func canvasSize(windowW, windowH int) (int, int) {
	return windowW - 2*bodyPad - leftWidth - rightWidth - 2*bodyGap - 2, windowH - headerHeight - 2*bodyPad - 2 - centerToolbarH - centerDividerH - centerStatusH
}
func canvasOriginDIP() (float32, float32) {
	return float32(bodyPad + leftWidth + bodyGap + 1), float32(headerHeight + bodyPad + 1 + centerToolbarH + centerDividerH)
}
func (s *State) syncSpectatorPointerLock(canvasW, canvasH, windowW, windowH int) {
	host, ok := s.Host.(PointerLockHost)
	if !ok {
		return
	}
	want := s.Camera.Spectator && s.hasGeometry() && canvasW >= 8 && canvasH >= 8
	if !want {
		when(s.pointerLocked, func() { host.UpdatePointerLock(false, 0, 0, 0, 0, 0, 0); s.pointerLocked = false })
		s.spectatorLockPending = false
		return
	}
	ox, oy := canvasOriginDIP()
	host.UpdatePointerLock(true, ox, oy, float32(canvasW), float32(canvasH), float32(windowW), float32(windowH))
	s.pointerLocked = true
	when(s.spectatorLockPending, func() {
		do(func() { host.CenterLockedPointer() }, func() {
			s.pointerX, s.pointerY, s.pointerSeen, s.spectatorLockPending = float32(canvasW)/2, float32(canvasH)/2, false, false
		})
	})
}
func (s *State) buildViewport(c *ui.Context, tk *theme.Tokens, windowW, windowH int) ui.Element {
	canvasW, canvasH := canvasSize(windowW, windowH)
	s.syncSpectatorPointerLock(canvasW, canvasH, windowW, windowH)
	moving := s.Camera.Spectator && s.spectatorTick(c)
	mount(when(s.hasGeometry() && canvasW >= 8 && canvasH >= 8, func() { s.ensureFrame(canvasW, canvasH) }), when(s.Camera.Spectator && s.frameValid && canvasW >= 8 && canvasH >= 8, func() { s.updateHover(float32(canvasW)/2, float32(canvasH)/2) }), when(moving, c.AnimationFrame))
	cardCol := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Radius(13).Background(cardBg(tk)).Border(1, cardBorder(tk)).Clip()
	cardCol.Children(func() {
		s.viewportToolbar(c, tk)
		mount(dividerLine(c, tk), do(func() { s.viewportCanvas(c, tk, canvasW, canvasH) }, func() { s.viewportStatus(c, tk) }))
	})
	return cardCol
}
func (s *State) viewportToolbar(c *ui.Context, tk *theme.Tokens) {
	ui.Row(c).Height(centerToolbarH).Shrink(0).Padding(0, 12).Gap(4).AlignItems(ui.Center).Children(func() {
		mount(ui.Icon(c, lucide.Cuboid()).FontSize(15).TextColor(tk.TextSecondary).Shrink(0), ui.Text(c, "3D 视口").FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine(), ui.Box(c).Width(6), verticalDivider(c, tk))
		actionButton(c, lucide.RotateCcw(), action.ActionIconProps{Size: theme.Small, Title: "重置视角"}, false, s.resetCamera)
		actionButton(c, lucide.ScanEye(), action.ActionIconProps{Size: theme.Small, Title: "俯视图"}, false, s.topView)
		actionButton(c, lucide.Glasses(), action.ActionIconProps{Size: theme.Small, Title: choose(s.Camera.Spectator, "退出旁观模式", "旁观模式"), Active: s.Camera.Spectator}, !s.hasGeometry(), s.toggleSpectator)
		ui.Box(c).Width(4)
		actionButton(c, lucide.ZoomIn(), action.ActionIconProps{Size: theme.Small, Title: choose(s.Camera.Spectator, "加速", "放大")}, false, func() { s.zoomBy(1.25) })
		actionButton(c, lucide.ZoomOut(), action.ActionIconProps{Size: theme.Small, Title: choose(s.Camera.Spectator, "减速", "缩小")}, false, func() { s.zoomBy(0.8) })
		ui.Spacer(c).Grow(1)
		when(s.scene != nil && s.scene.Truncated, func() {
			mount(pill(c, "方块过多，已简化显示", ui.RGBA(255, 180, 0, 0.16), tk.Warning), ui.Box(c).Width(4))
		})
		y := s.layerWorldY()
		label := choose(s.LayerMode == LayerSingle, fmt.Sprintf("单层 Y = %d", y), choose(s.LayerMode == LayerBelow, fmt.Sprintf("≤ Y = %d", y), choose(s.LayerMode == LayerAbove, fmt.Sprintf("≥ Y = %d", y), "全部图层")))
		ui.Row(c).Padding(4, 9).Radius(999).Background(subtleFill(tk)).Gap(5).AlignItems(ui.Center).Children(func() {
			mount(ui.Icon(c, lucide.Layers()).FontSize(12).TextColor(tk.TextSecondary), ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tk.TextSecondary).SingleLine())
		})
	})
}
func (s *State) viewportCanvas(c *ui.Context, tk *theme.Tokens, canvasW, canvasH int) {
	cursor := choose(s.hasGeometry(), choose(s.Camera.Spectator, ui.CursorNone, choose(s.dragActive && (s.dragMode == dragOrbit || s.dragMode == dragPan), ui.CursorGrabbing, choose(s.App.Tool == editor.ToolSelect, ui.CursorGrab, ui.CursorCrosshair))), ui.CursorDefault)
	canvas := ui.Column(c).Grow(1).Basis(0).MinHeight(120).Clip().AlignItems(ui.Center).Justify(ui.Center).Cursor(cursor)
	mount(when(s.Camera.Spectator, func() { canvas = canvas.Focusable() }), when(s.Camera.Spectator && s.spectatorFocusPending, func() { canvas = canvas.Focus(); s.spectatorFocusPending = false }), when(s.Camera.Spectator && !s.dragActive && !canvas.Hovered(), func() { s.pointerSeen = false }))
	canvas.Draw(func(p *ui.Painter, r ui.Rect) { s.paintViewport(c, tk, p, r) })
	canvas.HandleInput(func(ev ui.InputEvent) bool { return s.handleViewportInput(ev, float32(canvasW), float32(canvasH)) })
	canvas.Children(func() {
		if !s.hasDoc() {
			s.emptyState(c, tk)
			return
		}
		if !s.hasGeometry() {
			mount(ui.Icon(c, lucide.TriangleAlert()).FontSize(28).TextColor(tk.Warning), ui.Text(c, "投影中没有可显示的方块").FontSize(15).FontWeight(600).TextColor(tk.Text), ui.Text(c, "请检查解析提示或重新导入文件").FontSize(12).TextColor(tk.TextTertiary))
			return
		}
		hint := choose(s.Camera.Spectator, "旁观 · 鼠标已被限制在视口内 · WASD 移动 · 空格/Shift 升降 · V 退出", "拖动旋转 · 滚轮缩放 · 右键吸取 · Shift 平移")
		hintIcon := choose(s.Camera.Spectator, lucide.Glasses, lucide.MousePointer2)
		ui.Row(c).Absolute().Top(10).Left(12).IgnoreInput(true).Padding(4, 9).Radius(999).Background(subtleFill(tk)).Gap(5).AlignItems(ui.Center).Children(func() {
			mount(ui.Icon(c, hintIcon()).FontSize(12).TextColor(tk.TextTertiary), ui.Text(c, hint).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine())
		})
	})
}
func (s *State) emptyState(c *ui.Context, tk *theme.Tokens) {
	ui.Column(c).Gap(10).AlignItems(ui.Center).MaxWidth(420).Children(func() {
		ui.Column(c).Size(62, 62).Radius(18).Background(brandSoft(tk)).AlignItems(ui.Center).Justify(ui.Center).Children(func() { ui.Icon(c, lucide.Cuboid()).FontSize(30).TextColor(brandColor(tk)) })
		ui.Text(c, "打开一个 Minecraft 投影文件").FontSize(19).FontWeight(650).TextColor(tk.Text).TextAlign(ui.Center)
		ui.Text(c, "浏览 3D 结构、查看方块属性，并直接在视口中替换、放置、填充或擦除方块。").FontSize(12.5).TextColor(tk.TextTertiary).TextAlign(ui.Center)
		ui.Row(c).Gap(6).Margin(4, 0).Children(func() {
			for _, f := range []string{".litematic", ".schem", ".schematic", ".nbt"} {
				ui.Row(c).Padding(3, 9).Radius(999).Background(subtleFill(tk)).Children(func() { ui.Text(c, f).FontSize(11).FontWeight(550).TextColor(tk.TextSecondary).SingleLine() })
			}
		})
		mount(when(iconTextButton(c, lucide.FolderOpen(), "打开投影文件", action.Primary, theme.Middle).Clicked(), s.OpenViaHost), ui.Text(c, "支持导入与导出以上四种格式").FontSize(11).TextColor(tk.TextTertiary))
	})
}
func (s *State) viewportStatus(c *ui.Context, tk *theme.Tokens) {
	ui.Row(c).Height(centerStatusH).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case s.Hover != nil:
			textureSwatch(c, tk, s.Hover.State, 14)
			ui.Text(c, truncateRunes(fmt.Sprintf("(%d, %d, %d)  %s", s.Hover.World.X, s.Hover.World.Y, s.Hover.World.Z, blockDisplayLabel(s.Hover.State)), 46)).FontSize(11.5).TextColor(tk.Text).SingleLine()
		case s.hasGeometry():
			hint := choose(s.LastAction != "", s.LastAction, choose(s.App.Tool == editor.ToolSelect, "点击选择方块 · 拖动旋转视角 · 滚轮缩放", toolMeta[s.App.Tool].Hint))
			ui.Text(c, truncateRunes(hint, 52)).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
		default:
			ui.Text(c, "尚未打开投影文件").FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
		}
		ui.Spacer(c).Grow(1)
		if !s.hasGeometry() {
			return
		}
		dot := func() { ui.Box(c).Size(3, 3).Radius(2).Background(tk.TextQuaternary) }
		if s.Camera.Spectator {
			ex, ey, ez := s.Camera.EyePosition()
			ui.Text(c, fmt.Sprintf("速度 %.0f 格/秒", s.spectatorSpeedValue())).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			dot()
			ui.Text(c, fmt.Sprintf("(%.1f, %.1f, %.1f)", ex, ey, ez)).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		} else {
			ui.Text(c, fmt.Sprintf("缩放 %d%%", int(math.Round(s.Camera.Zoom*100)))).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			dot()
			when(s.scene != nil, func() {
				ui.Text(c, fmt.Sprintf("%s 个可见方块", formatCount(int64(len(s.scene.Voxels))))).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			})
		}
	})
}
func (s *State) paintViewport(c *ui.Context, tk *theme.Tokens, p *ui.Painter, r ui.Rect) {
	p.FillGradient(r, ui.LinearGradient{From: viewportTop(tk), To: viewportBottom(tk), Angle: 180}, 0)
	glow := choose(tk.Dark, ui.RGBA(110, 145, 255, 0.12), ui.RGBA(96, 128, 255, 0.10))
	p.FillRadialGradient(r, ui.RadialGradient{Stops: []ui.GradientStop{{Color: glow, At: 0}, {Color: ui.RGBA(0, 0, 0, 0), At: 1}}, Center: ui.Point{X: 0.5, Y: 0.28}, Radius: r.W * 0.72}, 0)
	if !s.hasGeometry() || !s.frameValid {
		return
	}
	proj := s.frame.Projection
	p.Clip(r, 0, func() { s.drawScene(p, r, proj); s.drawEntityMarkers(p, r, proj, tk) })
	accent := brandColor(tk)
	projPoint := func(x, y float64) (float32, float32) { return r.X + float32(x), r.Y + float32(y) }
	fillLoop := func(loop [][2]float64, fill, stroke ui.Color, width float32) {
		if len(loop) < 3 {
			return
		}
		path := &ui.Path{}
		for i, pt := range loop {
			x, y := projPoint(pt[0], pt[1])
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		path.Close()
		mount(when(fill.A > 0, func() { p.FillPath(path, fill) }), when(stroke.A > 0, func() { p.StrokePath(path, width, stroke) }))
	}
	strokeLoops := func(loops [][][2]float64, width float32, col ui.Color) {
		for _, loop := range loops {
			pts := make([][2]float32, 0, len(loop))
			for _, pt := range loop {
				x, y := projPoint(pt[0], pt[1])
				pts = append(pts, [2]float32{x, y})
			}
			p.StrokePolyline(pts, width, col)
		}
	}
	if h := s.Hover; h != nil {
		isPlace := s.App.Tool == editor.ToolPlace && h.Face != (model.Vec3{})
		quad, ok := proj.FaceQuadDIP(h.World.X, h.World.Y, h.World.Z, h.Face)
		if ok {
			fillLoop(append(quad, quad[0]), accent.Alpha(choose[float32](isPlace, 0.10, 0.16)), accent.Alpha(choose[float32](isPlace, 0.55, 0.9)), choose[float32](isPlace, 1.4, 1.5))
		} else if !isPlace {
			strokeLoops(proj.WireCubeDIP(h.World.X, h.World.Y, h.World.Z), 1.5, accent.Alpha(0.75))
		}
		if isPlace {
			target := h.World.Add(h.Face)
			strokeLoops(proj.WireCubeDIP(target.X, target.Y, target.Z), 1.6, accent.Alpha(0.85))
		}
	}
	if sel := s.App.Selected; sel != nil {
		loops := proj.WireCubeDIP(sel.World.X, sel.World.Y, sel.World.Z)
		do(func() { strokeLoops(loops, 4.5, accent.Alpha(0.22)) }, func() { strokeLoops(loops, 2.0, accent.Alpha(0.98)) })
	}
	s.paintAxisGizmo(p, r, proj, tk)
	when(s.Camera.Spectator, func() { paintCrosshair(p, r) })
}
func paintCrosshair(p *ui.Painter, r ui.Rect) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	dark, light := ui.RGBA(0, 0, 0, 0.55), ui.RGBA(255, 255, 255, 0.95)
	do(func() { p.Fill(ui.Rect{X: cx - 8, Y: cy - 1.5, W: 16, H: 3}, dark, 1.5) }, func() { p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 8, W: 3, H: 16}, dark, 1.5) }, func() { p.Fill(ui.Rect{X: cx - 7, Y: cy - 0.75, W: 14, H: 1.5}, light, 0.75) }, func() { p.Fill(ui.Rect{X: cx - 0.75, Y: cy - 7, W: 1.5, H: 14}, light, 0.75) })
}
func (s *State) paintAxisGizmo(p *ui.Painter, r ui.Rect, proj render.Projection, tk *theme.Tokens) {
	ox, oy := r.X+44, r.Y+r.H-40
	axes := []struct {
		axis  int
		label string
		col   ui.Color
	}{{2, "Z", ui.RGB(86, 156, 255)}, {0, "X", ui.RGB(239, 107, 107)}, {1, "Y", ui.RGB(92, 190, 118)}}
	for _, ax := range axes {
		dx, dy := proj.AxisDIP(ax.axis)
		ex, ey := ox+float32(dx)*22, oy+float32(dy)*22
		col := choose(tk.Dark, ax.col.Alpha(0.95), ax.col)
		do(func() { p.StrokePolyline([][2]float32{{ox, oy}, {ex, ey}}, 2.2, col) }, func() { p.Text(ex+float32(dx)*9-3, ey+float32(dy)*9+3, ax.label, 10, col) })
	}
	p.Fill(ui.Rect{X: ox - 2.5, Y: oy - 2.5, W: 5, H: 5}, tk.TextSecondary, 2.5)
}
func (s *State) handleViewportInput(ev ui.InputEvent, w, h float32) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if !s.hasGeometry() || ev.Button > 2 {
			return false
		}
		s.dragActive, s.dragMode, s.dragButton = true, dragNone, ev.Button
		s.pressX, s.pressY, s.lastX, s.lastY, s.pressMoved = ev.X, ev.Y, ev.X, ev.Y, false
		when(s.Camera.Spectator, func() { s.pointerX, s.pointerY, s.pointerSeen = ev.X, ev.Y, true })
		s.dragMode = choose(ev.Button == 2 && !s.Camera.Spectator, dragPan, dragNone)
		s.needsFrame = true
		return true
	case ui.InputPointerMove:
		if s.Camera.Spectator {
			dx, dy := choose(s.pointerSeen, ev.X-s.pointerX, 0), choose(s.pointerSeen, ev.Y-s.pointerY, 0)
			do(func() { s.pointerX, s.pointerY, s.pointerSeen = ev.X, ev.Y, true }, func() {
				s.pressMoved = s.pressMoved || (s.dragActive && absF32(ev.X-s.pressX)+absF32(ev.Y-s.pressY) > 5)
			})
			when(dx != 0 || dy != 0, func() { s.spectatorLook(float64(dx), float64(dy)) })
			if host, ok := s.Host.(PointerLockHost); ok && s.pointerLocked {
				margin := min(float32(48), w*0.2, h*0.2)
				when(ev.X < margin || ev.X > w-margin || ev.Y < margin || ev.Y > h-margin, func() { host.CenterLockedPointer(); s.pointerX, s.pointerY, s.pointerSeen = w/2, h/2, false })
			}
			return s.hasGeometry()
		}
		if s.dragActive {
			dx, dy := ev.X-s.lastX, ev.Y-s.lastY
			s.lastX, s.lastY = ev.X, ev.Y
			if !s.pressMoved && absF32(ev.X-s.pressX)+absF32(ev.Y-s.pressY) > 5 {
				s.pressMoved, s.dragMode = true, choose(s.dragButton == 1 || s.dragButton == 2 || ev.Mods&ui.Shift != 0, dragPan, dragOrbit)
			}
			if s.pressMoved {
				switch s.dragMode {
				case dragOrbit:
					s.Camera.Yaw -= float64(dx) * 0.009
					s.Camera.Pitch += float64(dy) * 0.009
					s.Camera, s.Hover = s.Camera.Clamp(), nil
					s.invalidateCamera()
				case dragPan:
					s.panContent(float64(dx), float64(dy))
				}
			}
			return true
		}
		when(s.hasGeometry(), func() { s.updateHover(ev.X, ev.Y) })
		return s.hasGeometry()
	case ui.InputPointerUp:
		if !s.dragActive {
			return false
		}
		moved, button, px, py := s.pressMoved, s.dragButton, s.pressX, s.pressY
		s.dragActive, s.dragMode, s.dragButton, s.pressMoved = false, dragNone, 0, false
		s.needsFrame = true
		when(!ev.Canceled && !moved, func() { s.applyClick(button, choose(s.Camera.Spectator, w/2, px), choose(s.Camera.Spectator, h/2, py)) })
		return true
	case ui.InputScroll:
		if !s.hasGeometry() || (ev.DX == 0 && ev.DY == 0) {
			return s.hasGeometry()
		}
		if s.dragActive {
			return true
		}
		if s.Camera.Spectator {
			when(ev.DY != 0, func() { s.adjustSpectatorSpeed(math.Exp(-float64(ev.DY) * 0.0015)) })
			return true
		}
		pan := ev.Precise && ev.Mods&ui.Ctrl == 0
		when(pan, func() { s.panContent(-float64(ev.DX), -float64(ev.DY)) })
		when(!pan, func() { s.zoomAt(math.Exp(-float64(ev.DY)*0.0015), ev.X, ev.Y, w, h) })
		return true
	case ui.InputZoom:
		if !s.hasGeometry() || ev.Scale <= 0 {
			return s.hasGeometry()
		}
		when(!s.dragActive && !s.Camera.Spectator, func() { s.zoomAt(float64(ev.Scale), ev.X, ev.Y, w, h) })
		return true
	}
	return false
}
func absF32(v float32) float32 { return choose(v < 0, -v, v) }
