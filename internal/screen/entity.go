package screen

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/render"
)

type EntityRef struct {
	Region, Index int
}

type entityItem struct {
	Region, Index int
	Entity        *model.Entity
	World         [3]float64
}

func entityLabel(id string) string { return mcnames.EntityNameByID(id) }

func (s *State) docEntities() []entityItem {
	if !s.hasDoc() {
		return nil
	}
	out := make([]entityItem, 0, s.App.Doc.EntityCount())
	for ri, r := range s.App.Doc.Regions {
		for ei, e := range r.Entities {
			if e == nil {
				continue
			}
			out = append(out, entityItem{
				Region: ri, Index: ei, Entity: e,
				World: [3]float64{float64(r.Origin.X) + e.Pos[0], float64(r.Origin.Y) + e.Pos[1], float64(r.Origin.Z) + e.Pos[2]},
			})
		}
	}
	return out
}

func (s *State) selectedEntity() (entityItem, bool) {
	if !s.hasDoc() || s.SelectedEntity == nil {
		return entityItem{}, false
	}
	ri := s.SelectedEntity.Region
	if ri < 0 || ri >= len(s.App.Doc.Regions) {
		return entityItem{}, false
	}
	r := s.App.Doc.Regions[ri]
	ei := s.SelectedEntity.Index
	if ei < 0 || ei >= len(r.Entities) || r.Entities[ei] == nil {
		return entityItem{}, false
	}
	e := r.Entities[ei]
	return entityItem{
		Region: ri, Index: ei, Entity: e,
		World: [3]float64{float64(r.Origin.X) + e.Pos[0], float64(r.Origin.Y) + e.Pos[1], float64(r.Origin.Z) + e.Pos[2]},
	}, true
}

func (s *State) entityCard(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() {
		return
	}
	items := s.docEntities()
	card(c, tk, "实体", lucide.Ghost(), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			pill(c, fmt.Sprintf("%d 个", len(items)), subtleFill(tk), tk.TextTertiary)
			ui.Text(c, "点击高亮，可编辑、删除或撤销").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
		})
		if len(items) == 0 {
			ui.Text(c, "暂无实体：在左侧切换到“实体库”选择实体，再使用“放置实体”工具点击视口添加。").FontSize(11.5).TextColor(tk.TextTertiary)
			return
		}
		if sel, ok := s.selectedEntity(); ok {
			e := sel.Entity
			ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, truncateRunes(entityLabel(e.ID), 20)).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
					pill(c, e.ID, brandSoft(tk), brandColor(tk))
				})
				ui.Text(c, fmt.Sprintf("世界 (%.2f, %.2f, %.2f) · 局部 (%.2f, %.2f, %.2f)", sel.World[0], sel.World[1], sel.World[2], e.Pos[0], e.Pos[1], e.Pos[2])).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine()
				ui.Text(c, fmt.Sprintf("朝向 Yaw %.1f° · 俯仰 Pitch %.1f°", e.Rotation[0], e.Rotation[1])).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine()
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				when(iconTextButton(c, lucide.SquarePen(), "编辑实体信息", action.Default, theme.Middle).Clicked(), s.openEntityEditor)
				when(iconTextButton(c, lucide.Trash2(), "删除实体", action.Default, theme.Middle).Clicked(), func() {
					if s.App.DeleteEntity(sel.Region, sel.Index) {
						s.SelectedEntity = nil
						s.invalidateScene()
						s.LastAction = "已删除实体 " + entityLabel(sel.Entity.ID)
					}
					s.needsFrame = true
				})
			})
		}
		const maxRows = 30
		rows := items[:min(len(items), maxRows)]
		ui.Column(c).Gap(2).Children(func() {
			for _, item := range rows {
				selected := s.SelectedEntity != nil && s.SelectedEntity.Region == item.Region && s.SelectedEntity.Index == item.Index
				name := entityLabel(item.Entity.ID)
				coord := fmt.Sprintf("(%.1f, %.1f, %.1f)", item.World[0], item.World[1], item.World[2])
				btn := ui.ButtonBase(c).Label(item.Entity.ID).Key(fmt.Sprintf("entity-%d-%d", item.Region, item.Index)).Row().AlignSelf(ui.Stretch).Gap(8).Padding(5, 7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				when(selected, func() { btn.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.55)) })
				when(!selected && btn.Hovered(), func() { btn.Background(subtleFill(tk)) })
				btn.Children(func() {
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(0).Children(func() {
						ui.Text(c, truncateRunes(name, 22)).FontSize(12.5).FontWeight(550).TextColor(tk.Text).SingleLine()
						ui.Text(c, truncateRunes(item.Entity.ID, 30)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					})
					ui.Text(c, coord).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine().Shrink(0)
				})
				when(btn.Clicked(), func() {
					s.SelectedEntity = &EntityRef{Region: item.Region, Index: item.Index}
					s.LastAction = "已选中实体 " + name
					s.needsFrame = true
				})
			}
		})
		when(len(items) > maxRows, func() {
			ui.Text(c, fmt.Sprintf("…还有 %d 个实体未列出", len(items)-maxRows)).FontSize(11).TextColor(tk.TextTertiary)
		})
	})
}

func (s *State) openEntityEditor() {
	sel, ok := s.selectedEntity()
	if !ok {
		return
	}
	e := sel.Entity
	s.entityEditID = e.ID
	s.entityEditX = formatCoord(sel.World[0])
	s.entityEditY = formatCoord(sel.World[1])
	s.entityEditZ = formatCoord(sel.World[2])
	s.entityEditYaw = formatCoord(float64(e.Rotation[0]))
	s.entityEditPitch = formatCoord(float64(e.Rotation[1]))
	s.entityEditErr = ""
	s.EntityEditOpen = true
	s.needsFrame = true
}

func (s *State) applyEntityEditor() {
	sel, ok := s.selectedEntity()
	if !ok {
		s.EntityEditOpen, s.entityEditErr = false, ""
		s.needsFrame = true
		return
	}
	id := model.CanonicalEntityID(s.entityEditID)
	if id == "" || strings.ContainsAny(id, " \t\r\n") {
		s.entityEditErr = "实体 ID 不能为空或包含空白"
		s.needsFrame = true
		return
	}
	x, errX := parseCoord(s.entityEditX)
	y, errY := parseCoord(s.entityEditY)
	z, errZ := parseCoord(s.entityEditZ)
	yaw32, errYaw := parseCoord(s.entityEditYaw)
	pitch32, errPitch := parseCoord(s.entityEditPitch)
	if errX != nil || errY != nil || errZ != nil {
		s.entityEditErr = "坐标必须是有效数字"
		s.needsFrame = true
		return
	}
	if errYaw != nil || errPitch != nil {
		s.entityEditErr = "朝向必须是有效数字"
		s.needsFrame = true
		return
	}
	if !s.App.UpdateEntity(sel.Region, sel.Index, id, [3]float64{x, y, z}, float32(yaw32), float32(pitch32)) {
		s.entityEditErr = "更新实体失败"
		s.needsFrame = true
		return
	}
	s.EntityEditOpen, s.entityEditErr = false, ""
	s.invalidateScene()
	s.LastAction = "已更新实体信息"
	s.needsFrame = true
}

func (s *State) entityEditorModal(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() || !s.EntityEditOpen {
		return
	}
	ok := feedback.Modal(c, &s.EntityEditOpen, feedback.ModalProps{Title: "编辑实体信息", Width: 520, OkText: "应用", CancelText: "取消"}, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, "修改实体 ID、世界坐标与朝向，应用后可撤销。").FontSize(12.5).TextColor(tk.TextSecondary)
			field.Input(c, &s.entityEditID, field.InputProps{Size: theme.Small, Placeholder: "minecraft:pig"}).Label("实体 ID")
			ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
				field.Input(c, &s.entityEditX, field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label("X").Grow(1).Basis(0)
				field.Input(c, &s.entityEditY, field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label("Y").Grow(1).Basis(0)
				field.Input(c, &s.entityEditZ, field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label("Z").Grow(1).Basis(0)
			})
			ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
				field.Input(c, &s.entityEditYaw, field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label("Yaw").Grow(1).Basis(0)
				field.Input(c, &s.entityEditPitch, field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label("Pitch").Grow(1).Basis(0)
			})
			if s.entityEditErr != "" {
				ui.Text(c, s.entityEditErr).FontSize(12).TextColor(tk.Error)
			}
		})
	})
	if ok {
		s.applyEntityEditor()
	}
}

func formatCoord(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func parseCoord(text string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number")
	}
	return v, nil
}

func entityBoxEdges(pos [3]float64) [12][2][3]float64 {
	x0, y0, z0 := pos[0]-0.35, pos[1], pos[2]-0.35
	x1, y1, z1 := pos[0]+0.35, pos[1]+1.8, pos[2]+0.35
	return [12][2][3]float64{
		{{x0, y0, z0}, {x1, y0, z0}}, {{x1, y0, z0}, {x1, y0, z1}}, {{x1, y0, z1}, {x0, y0, z1}}, {{x0, y0, z1}, {x0, y0, z0}},
		{{x0, y1, z0}, {x1, y1, z0}}, {{x1, y1, z0}, {x1, y1, z1}}, {{x1, y1, z1}, {x0, y1, z1}}, {{x0, y1, z1}, {x0, y1, z0}},
		{{x0, y0, z0}, {x0, y1, z0}}, {{x1, y0, z0}, {x1, y1, z0}}, {{x1, y0, z1}, {x1, y1, z1}}, {{x0, y0, z1}, {x0, y1, z1}},
	}
}

func (s *State) drawEntityMarkers(p *ui.Painter, r ui.Rect, proj render.Projection, tk *theme.Tokens) {
	if s.scene == nil || len(s.scene.Entities) == 0 {
		return
	}
	accent := brandColor(tk)
	amber := ui.RGB(240, 150, 50)
	showLabels := len(s.scene.Entities) <= 16
	for _, e := range s.scene.Entities {
		if proj.Perspective {
			if _, _, zc := proj.CameraSpace(e.Pos[0], e.Pos[1]+0.9, e.Pos[2]); zc <= 0.05 {
				continue
			}
		}
		dx, dy := proj.ProjectDIP(e.Pos[0], e.Pos[1]+0.9, e.Pos[2])
		if dx < 0 || dy < 0 || dx > float64(r.W) || dy > float64(r.H) {
			continue
		}
		x, y := r.X+float32(dx), r.Y+float32(dy)
		selected := s.SelectedEntity != nil && s.SelectedEntity.Region == e.Region && s.SelectedEntity.Index == e.Index
		col := choose(selected, accent, amber)
		p.Fill(ui.Rect{X: x - 4.5, Y: y - 4.5, W: 9, H: 9}, ui.RGBA(0, 0, 0, 0.45), 4.5)
		p.Fill(ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}, col, 3)
		if selected {
			for _, edge := range entityBoxEdges(e.Pos) {
				ax, ay := proj.ProjectDIP(edge[0][0], edge[0][1], edge[0][2])
				bx, by := proj.ProjectDIP(edge[1][0], edge[1][1], edge[1][2])
				p.StrokePolyline([][2]float32{{r.X + float32(ax), r.Y + float32(ay)}, {r.X + float32(bx), r.Y + float32(by)}}, 2.0, col.Alpha(0.95))
			}
		}
		if selected || showLabels {
			p.Text(x+7, y-8, truncateRunes(entityLabel(e.ID), 12), 10.5, choose(selected, accent, tk.TextSecondary))
		}
	}
}
