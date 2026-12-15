package screen

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"litecat/internal/editor"
	"litecat/internal/model"
	"litecat/internal/render"
)

// Layout constants. canvasSize must mirror the actual layout below so the
// software render matches the viewport 1:1 (no stretching or overlay drift).
const (
	headerHeight   = 58
	bodyPad        = 14
	bodyGap        = 14
	leftWidth      = 274
	rightWidth     = 314
	centerToolbarH = 44
	centerStatusH  = 32
	centerDividerH = 1
)

func canvasSize(windowW, windowH int) (int, int) {
	canvasW := windowW - 2*bodyPad - leftWidth - rightWidth - 2*bodyGap - 2
	canvasH := windowH - headerHeight - 2*bodyPad - 2 - centerToolbarH - centerDividerH - centerStatusH
	return canvasW, canvasH
}

func (s *State) buildViewport(c *ui.Context, tk *theme.Tokens, windowW, windowH int) ui.Element {
	canvasW, canvasH := canvasSize(windowW, windowH)
	moving := false
	if s.Camera.Spectator {
		moving = s.spectatorTick(c)
	}
	if s.hasGeometry() && canvasW >= 8 && canvasH >= 8 {
		s.ensureFrame(canvasW, canvasH)
	}
	if s.Camera.Spectator && s.frameValid && canvasW >= 8 && canvasH >= 8 {
		s.updateHover(float32(canvasW)/2, float32(canvasH)/2)
	}
	if moving {
		c.AnimationFrame()
	}

	cardCol := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Radius(13).
		Background(cardBg(tk)).Border(1, cardBorder(tk)).Clip()

	cardCol.Children(func() {
		s.viewportToolbar(c, tk)
		dividerLine(c, tk)
		s.viewportCanvas(c, tk, canvasW, canvasH)
		s.viewportStatus(c, tk)
	})
	return cardCol
}

func (s *State) viewportToolbar(c *ui.Context, tk *theme.Tokens) {
	ui.Row(c).Height(centerToolbarH).Shrink(0).Padding(0, 12).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, lucide.Cuboid()).FontSize(15).TextColor(tk.TextSecondary).Shrink(0)
		ui.Text(c, "3D 视口").FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
		ui.Box(c).Width(6)
		verticalDivider(c, tk)
		if action.ActionIcon(c, lucide.RotateCcw(), action.ActionIconProps{Size: theme.Small, Title: "重置视角"}).Clicked() {
			s.resetCamera()
		}
		if action.ActionIcon(c, lucide.ScanEye(), action.ActionIconProps{Size: theme.Small, Title: "俯视图"}).Clicked() {
			s.topView()
		}
		specTitle := "旁观模式"
		if s.Camera.Spectator {
			specTitle = "退出旁观模式"
		}
		specBtn := action.ActionIcon(c, lucide.Glasses(), action.ActionIconProps{
			Size: theme.Small, Title: specTitle, Active: s.Camera.Spectator,
		}).Disabled(!s.hasGeometry())
		if specBtn.Clicked() {
			s.toggleSpectator()
		}
		ui.Box(c).Width(4)
		zoomInTitle, zoomOutTitle := "放大", "缩小"
		if s.Camera.Spectator {
			zoomInTitle, zoomOutTitle = "加速", "减速"
		}
		if action.ActionIcon(c, lucide.ZoomIn(), action.ActionIconProps{Size: theme.Small, Title: zoomInTitle}).Clicked() {
			s.zoomBy(1.25)
		}
		if action.ActionIcon(c, lucide.ZoomOut(), action.ActionIconProps{Size: theme.Small, Title: zoomOutTitle}).Clicked() {
			s.zoomBy(0.8)
		}
		ui.Spacer(c).Grow(1)
		if (s.scene != nil && s.scene.Truncated) || s.drawTruncated {
			pill(c, "方块过多，已简化显示", ui.RGBA(255, 180, 0, 0.16), tk.Warning)
			ui.Box(c).Width(4)
		}
		label := "全部图层"
		switch s.LayerMode {
		case LayerSingle:
			label = fmt.Sprintf("单层 Y = %d", s.layerWorldY())
		case LayerBelow:
			label = fmt.Sprintf("≤ Y = %d", s.layerWorldY())
		case LayerAbove:
			label = fmt.Sprintf("≥ Y = %d", s.layerWorldY())
		}
		ui.Row(c).Padding(4, 9).Radius(999).Background(subtleFill(tk)).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.Layers()).FontSize(12).TextColor(tk.TextSecondary)
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(tk.TextSecondary).SingleLine()
		})
	})
}

func (s *State) viewportCanvas(c *ui.Context, tk *theme.Tokens, canvasW, canvasH int) {
	cursor := ui.CursorDefault
	if s.hasGeometry() {
		switch {
		case s.Camera.Spectator:
			cursor = ui.CursorNone
		case s.dragActive && (s.dragMode == dragOrbit || s.dragMode == dragPan):
			cursor = ui.CursorGrabbing
		case s.App.Tool == editor.ToolSelect:
			cursor = ui.CursorGrab
		default:
			cursor = ui.CursorCrosshair
		}
	}
	canvas := ui.Column(c).Grow(1).Basis(0).MinHeight(120).Clip().AlignItems(ui.Center).Justify(ui.Center).
		Cursor(cursor)
	if s.Camera.Spectator {
		// Keep keyboard focus off toolbar buttons so Space flies up instead
		// of activating the button that entered the mode.
		canvas = canvas.Focusable()
		if s.spectatorFocusPending {
			canvas = canvas.Focus()
			s.spectatorFocusPending = false
		}
		// Re-entering the viewport starts mouse-look from a fresh anchor
		// instead of applying the jump from the pointer's old position.
		if !s.dragActive && !canvas.Hovered() {
			s.pointerSeen = false
		}
	}
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		s.paintViewport(c, tk, p, r)
	})
	canvas.HandleInput(func(ev ui.InputEvent) bool {
		return s.handleViewportInput(ev, float32(canvasW), float32(canvasH))
	})

	canvas.Children(func() {
		if !s.hasDoc() {
			s.emptyState(c, tk)
			return
		}
		if !s.hasGeometry() {
			ui.Icon(c, lucide.TriangleAlert()).FontSize(28).TextColor(tk.Warning)
			ui.Text(c, "投影中没有可显示的方块").FontSize(15).FontWeight(600).TextColor(tk.Text)
			ui.Text(c, "请检查解析提示或重新导入文件").FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		// Subtle interaction hint in the top-left corner.
		hint := "拖动旋转 · 滚轮缩放 · 右键吸取 · Shift 平移"
		hintIcon := lucide.MousePointer2
		if s.Camera.Spectator {
			hint = "旁观 · WASD 移动 · 空格/Shift 升降 · 移动鼠标转向 · 点击编辑 · V 退出"
			hintIcon = lucide.Glasses
		}
		ui.Row(c).Absolute().Top(10).Left(12).IgnoreInput(true).Padding(4, 9).Radius(999).
			Background(subtleFill(tk)).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, hintIcon()).FontSize(12).TextColor(tk.TextTertiary)
			ui.Text(c, hint).FontSize(10.5).
				TextColor(tk.TextTertiary).SingleLine()
		})
	})
}

func (s *State) emptyState(c *ui.Context, tk *theme.Tokens) {
	ui.Column(c).Gap(10).AlignItems(ui.Center).MaxWidth(420).Children(func() {
		ui.Column(c).Size(62, 62).Radius(18).Background(brandSoft(tk)).AlignItems(ui.Center).Justify(ui.Center).
			Children(func() {
				ui.Icon(c, lucide.Cuboid()).FontSize(30).TextColor(brandColor(tk))
			})
		ui.Text(c, "打开一个 Minecraft 投影文件").FontSize(19).FontWeight(650).TextColor(tk.Text).TextAlign(ui.Center)
		ui.Text(c, "浏览 3D 结构、查看方块属性，并直接在视口中替换、放置、填充或擦除方块。").
			FontSize(12.5).TextColor(tk.TextTertiary).TextAlign(ui.Center)
		ui.Row(c).Gap(6).Margin(4, 0).Children(func() {
			for _, f := range []string{".litematic", ".schem", ".schematic", ".nbt"} {
				ui.Row(c).Padding(3, 9).Radius(999).Background(subtleFill(tk)).Children(func() {
					ui.Text(c, f).FontSize(11).FontWeight(550).TextColor(tk.TextSecondary).SingleLine()
				})
			}
		})
		if btn := iconTextButton(c, lucide.FolderOpen(), "打开投影文件", action.Primary, theme.Middle); btn.Clicked() {
			s.OpenViaHost()
		}
		ui.Text(c, "支持导入与导出以上四种格式").FontSize(11).TextColor(tk.TextTertiary)
	})
}

func (s *State) viewportStatus(c *ui.Context, tk *theme.Tokens) {
	ui.Row(c).Height(centerStatusH).Shrink(0).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		switch {
		case s.Hover != nil:
			textureSwatch(c, tk, s.Hover.State, 14)
			text := fmt.Sprintf("(%d, %d, %d)  %s", s.Hover.World.X, s.Hover.World.Y, s.Hover.World.Z, shortState(s.Hover.State))
			ui.Text(c, truncateRunes(text, 46)).FontSize(11.5).TextColor(tk.Text).SingleLine()
		case s.hasGeometry():
			hint := "点击方块与右侧工具交互"
			if s.LastAction != "" {
				hint = s.LastAction
			} else if s.App.Tool == editor.ToolSelect {
				hint = "点击选择方块 · 拖动旋转视角 · 滚轮缩放"
			} else {
				hint = toolMeta[s.App.Tool].Hint
			}
			ui.Text(c, truncateRunes(hint, 52)).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
		default:
			ui.Text(c, "尚未打开投影文件").FontSize(11.5).TextColor(tk.TextTertiary).SingleLine()
		}
		ui.Spacer(c).Grow(1)
		if s.hasGeometry() {
			if s.Camera.Spectator {
				ex, ey, ez := s.Camera.EyePosition()
				ui.Text(c, fmt.Sprintf("速度 %.0f 格/秒", s.spectatorSpeedValue())).
					FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				ui.Box(c).Size(3, 3).Radius(2).Background(tk.TextQuaternary)
				ui.Text(c, fmt.Sprintf("(%.1f, %.1f, %.1f)", ex, ey, ez)).
					FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			} else {
				zoom := int(math.Round(s.Camera.Zoom * 100))
				ui.Text(c, fmt.Sprintf("缩放 %d%%", zoom)).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				ui.Box(c).Size(3, 3).Radius(2).Background(tk.TextQuaternary)
				if s.scene != nil {
					ui.Text(c, fmt.Sprintf("%s 个可见方块", formatCount(int64(len(s.scene.Voxels))))).
						FontSize(11).TextColor(tk.TextTertiary).SingleLine()
				}
			}
		}
	})
}

func (s *State) paintViewport(c *ui.Context, tk *theme.Tokens, p *ui.Painter, r ui.Rect) {
	// Backdrop gradient + soft glow.
	p.FillGradient(r, ui.LinearGradient{From: viewportTop(tk), To: viewportBottom(tk), Angle: 180}, 0)
	glow := ui.RGBA(96, 128, 255, 0.10)
	if tk.Dark {
		glow = ui.RGBA(110, 145, 255, 0.12)
	}
	p.FillRadialGradient(r, ui.RadialGradient{
		Stops:  []ui.GradientStop{{Color: glow, At: 0}, {Color: ui.RGBA(0, 0, 0, 0), At: 1}},
		Center: ui.Point{X: 0.5, Y: 0.28},
		Radius: r.W * 0.72,
	}, 0)

	if !s.hasGeometry() || !s.frameValid {
		return
	}
	proj := s.frame.Projection
	p.Clip(r, 0, func() {
		s.drawScene(p, r, proj)
	})
	accent := brandColor(tk)
	projPoint := func(x, y float64) (float32, float32) {
		return r.X + float32(x), r.Y + float32(y)
	}
	fillLoop := func(loop [][2]float64, fill ui.Color, stroke ui.Color, width float32) {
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
		if fill.A > 0 {
			p.FillPath(path, fill)
		}
		if stroke.A > 0 {
			p.StrokePath(path, width, stroke)
		}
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

	// Hover highlight.
	if s.Hover != nil {
		hover := s.Hover
		if s.App.Tool == editor.ToolPlace && hover.Face != (model.Vec3{}) {
			if quad, ok := proj.FaceQuadDIP(hover.World.X, hover.World.Y, hover.World.Z, hover.Face); ok {
				loop := append(quad, quad[0])
				fillLoop(loop, accent.Alpha(0.10), accent.Alpha(0.55), 1.4)
			}
			target := hover.World.Add(hover.Face)
			loops := proj.WireCubeDIP(target.X, target.Y, target.Z)
			strokeLoops(loops, 1.6, accent.Alpha(0.85))
		} else if quad, ok := proj.FaceQuadDIP(hover.World.X, hover.World.Y, hover.World.Z, hover.Face); ok {
			loop := append(quad, quad[0])
			fillLoop(loop, accent.Alpha(0.16), accent.Alpha(0.9), 1.5)
		} else {
			strokeLoops(proj.WireCubeDIP(hover.World.X, hover.World.Y, hover.World.Z), 1.5, accent.Alpha(0.75))
		}
	}

	// Selection wire cube with a soft outer glow stroke.
	if sel := s.App.Selected; sel != nil {
		loops := proj.WireCubeDIP(sel.World.X, sel.World.Y, sel.World.Z)
		strokeLoops(loops, 4.5, accent.Alpha(0.22))
		strokeLoops(loops, 2.0, accent.Alpha(0.98))
	}

	// Axis gizmo in the bottom-left.
	s.paintAxisGizmo(p, r, proj, tk)

	if s.Camera.Spectator {
		paintCrosshair(p, r)
	}
}

func paintCrosshair(p *ui.Painter, r ui.Rect) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	dark := ui.RGBA(0, 0, 0, 0.55)
	light := ui.RGBA(255, 255, 255, 0.95)
	p.Fill(ui.Rect{X: cx - 8, Y: cy - 1.5, W: 16, H: 3}, dark, 1.5)
	p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 8, W: 3, H: 16}, dark, 1.5)
	p.Fill(ui.Rect{X: cx - 7, Y: cy - 0.75, W: 14, H: 1.5}, light, 0.75)
	p.Fill(ui.Rect{X: cx - 0.75, Y: cy - 7, W: 1.5, H: 14}, light, 0.75)
}

func (s *State) paintAxisGizmo(p *ui.Painter, r ui.Rect, proj render.Projection, tk *theme.Tokens) {
	ox, oy := r.X+44, r.Y+r.H-40
	axes := []struct {
		axis  int
		label string
		col   ui.Color
	}{
		{2, "Z", ui.RGB(86, 156, 255)},
		{0, "X", ui.RGB(239, 107, 107)},
		{1, "Y", ui.RGB(92, 190, 118)},
	}
	length := float32(22)
	for _, ax := range axes {
		dx, dy := proj.AxisDIP(ax.axis)
		ex := ox + float32(dx)*length
		ey := oy + float32(dy)*length
		col := ax.col
		if tk.Dark {
			// keep axis colors readable on dark
			col = col.Alpha(0.95)
		}
		p.StrokePolyline([][2]float32{{ox, oy}, {ex, ey}}, 2.2, col)
		lx := ex + float32(dx)*9 - 3
		ly := ey + float32(dy)*9 + 3
		p.Text(lx, ly, ax.label, 10, col)
	}
	p.Fill(ui.Rect{X: ox - 2.5, Y: oy - 2.5, W: 5, H: 5}, tk.TextSecondary, 2.5)
}

func (s *State) handleViewportInput(ev ui.InputEvent, w, h float32) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		if !s.hasGeometry() || ev.Button > 2 {
			return false
		}
		s.dragActive = true
		s.dragMode = dragNone
		s.dragButton = ev.Button
		s.pressX, s.pressY = ev.X, ev.Y
		s.lastX, s.lastY = ev.X, ev.Y
		s.pressMoved = false
		if s.Camera.Spectator {
			s.pointerX, s.pointerY = ev.X, ev.Y
			s.pointerSeen = true
		}
		if ev.Button == 2 && !s.Camera.Spectator { // middle button pans immediately
			s.dragMode = dragPan
		}
		s.needsFrame = true
		return true
	case ui.InputPointerMove:
		if s.Camera.Spectator {
			var dx, dy float32
			if s.pointerSeen {
				dx, dy = ev.X-s.pointerX, ev.Y-s.pointerY
			}
			s.pointerX, s.pointerY = ev.X, ev.Y
			s.pointerSeen = true
			if s.dragActive && !s.pressMoved &&
				absF32(ev.X-s.pressX)+absF32(ev.Y-s.pressY) > 5 {
				s.pressMoved = true
			}
			if dx != 0 || dy != 0 {
				s.spectatorLook(float64(dx), float64(dy))
			}
			return s.hasGeometry()
		}
		if s.dragActive {
			dx := ev.X - s.lastX
			dy := ev.Y - s.lastY
			s.lastX, s.lastY = ev.X, ev.Y
			if !s.pressMoved && (absF32(ev.X-s.pressX)+absF32(ev.Y-s.pressY) > 5) {
				s.pressMoved = true
				switch {
				case s.dragButton == 1 || s.dragButton == 2 || ev.Mods&ui.Shift != 0:
					s.dragMode = dragPan
				default:
					s.dragMode = dragOrbit
				}
			}
			if s.pressMoved {
				switch s.dragMode {
				case dragOrbit:
					// Content follows the cursor: dragging down raises the
					// camera (shows more of the top), dragging right turns the
					// model to the right.
					s.Camera.Yaw -= float64(dx) * 0.009
					s.Camera.Pitch += float64(dy) * 0.009
					s.Camera = s.Camera.Clamp()
					s.Hover = nil
					s.invalidateCamera()
				case dragPan:
					// All pan buttons move the content with the cursor on
					// both axes.
					s.panContent(float64(dx), float64(dy))
				}
			}
			return true
		}
		if s.hasGeometry() {
			s.updateHover(ev.X, ev.Y)
			return true
		}
		return false
	case ui.InputPointerUp:
		if !s.dragActive {
			return false
		}
		moved := s.pressMoved
		button := s.dragButton
		px, py := s.pressX, s.pressY
		s.dragActive = false
		s.dragMode = dragNone
		s.dragButton = 0
		s.pressMoved = false
		s.needsFrame = true
		if !ev.Canceled && !moved {
			// The projection may have been refreshed between press and release;
			// use the latest frame for the pick. Spectator edits at the
			// crosshair in the viewport center.
			if s.Camera.Spectator {
				s.applyClick(button, w/2, h/2)
			} else {
				s.applyClick(button, px, py)
			}
		}
		return true
	case ui.InputScroll:
		if !s.hasGeometry() || (ev.DX == 0 && ev.DY == 0) {
			return s.hasGeometry()
		}
		if s.dragActive {
			// A stray wheel/touchpad event during a drag must not change zoom.
			return true
		}
		if s.Camera.Spectator {
			if ev.DY != 0 {
				s.adjustSpectatorSpeed(adjustSpectatorSpeedWheel(ev.DY))
			}
			return true
		}
		if ev.Precise && ev.Mods&ui.Ctrl == 0 {
			// Two-finger touchpad scrolling pans the view instead of
			// jumping the zoom; pinch and Ctrl+scroll still zoom.
			s.panContent(-float64(ev.DX), -float64(ev.DY))
			return true
		}
		s.zoomAt(math.Exp(-float64(ev.DY)*0.0015), ev.X, ev.Y, w, h)
		return true
	case ui.InputZoom:
		if !s.hasGeometry() || ev.Scale <= 0 {
			return s.hasGeometry()
		}
		if s.dragActive || s.Camera.Spectator {
			return true
		}
		s.zoomAt(float64(ev.Scale), ev.X, ev.Y, w, h)
		return true
	}
	return false
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
