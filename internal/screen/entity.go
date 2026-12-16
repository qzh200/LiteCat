package screen

import (
	"fmt"

	"github.com/egoist/mygo/ui"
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
	if len(items) == 0 {
		return
	}
	card(c, tk, "实体", lucide.Ghost(), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			pill(c, fmt.Sprintf("%d 个", len(items)), subtleFill(tk), tk.TextTertiary)
			ui.Text(c, "点击高亮，导出时保留实体数据").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
		})
		if sel, ok := s.selectedEntity(); ok {
			e := sel.Entity
			ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, truncateRunes(entityLabel(e.ID), 20)).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
					pill(c, e.ID, brandSoft(tk), brandColor(tk))
				})
				ui.Text(c, fmt.Sprintf("世界 (%.2f, %.2f, %.2f) · 局部 (%.2f, %.2f, %.2f)", sel.World[0], sel.World[1], sel.World[2], e.Pos[0], e.Pos[1], e.Pos[2])).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine()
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
