package screen

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/render"
	"math"
	"strconv"
	"strings"
)

type EntityRef struct{ Region, Index int }
type entityItem struct {
	Region, Index int
	Entity        *model.Entity
	World         [3]float64
}

func entityLabel(id string) string { return mcnames.EntityNameByID(id) }
func (s *State) entityAt(ri, ei int) (entityItem, bool) {
	if !s.hasDoc() || ri < 0 || ri >= len(s.App.Doc.Regions) {
		return entityItem{}, false
	}
	r := s.App.Doc.Regions[ri]
	if ei < 0 || ei >= len(r.Entities) || r.Entities[ei] == nil {
		return entityItem{}, false
	}
	e, o := r.Entities[ei], r.Origin
	return entityItem{Region: ri, Index: ei, Entity: e, World: [3]float64{float64(o.X) + e.Pos[0], float64(o.Y) + e.Pos[1], float64(o.Z) + e.Pos[2]}}, true
}
func (s *State) selectedEntity() (entityItem, bool) {
	if s.SelectedEntity == nil {
		return entityItem{}, false
	}
	return s.entityAt(s.SelectedEntity.Region, s.SelectedEntity.Index)
}
func (s *State) entityCard(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() {
		return
	}
	var items []entityItem
	for ri := range s.App.Doc.Regions {
		for ei := range s.App.Doc.Regions[ri].Entities {
			if it, ok := s.entityAt(ri, ei); ok {
				items = append(items, it)
			}
		}
	}
	card(c, tk, "实体", lucide.Ghost(), func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			mount(pill(c, fmt.Sprintf("%d 个", len(items)), subtleFill(tk), tk.TextTertiary), ui.Text(c, "点击高亮，可编辑、删除或撤销").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine())
		})
		if len(items) == 0 {
			ui.Text(c, "暂无实体：在左侧切换到“实体库”选择实体，再使用“放置实体”工具点击视口添加。").FontSize(11.5).TextColor(tk.TextTertiary)
			return
		}
		if sel, ok := s.selectedEntity(); ok {
			e := sel.Entity
			ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Gap(2).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					mount(ui.Text(c, truncateRunes(entityLabel(e.ID), 20)).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine(), pill(c, e.ID, brandSoft(tk), brandColor(tk)))
				})
				mount(ui.Text(c, fmt.Sprintf("世界 (%.2f, %.2f, %.2f) · 局部 (%.2f, %.2f, %.2f)", sel.World[0], sel.World[1], sel.World[2], e.Pos[0], e.Pos[1], e.Pos[2])).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine(), ui.Text(c, fmt.Sprintf("朝向 Yaw %.1f° · 俯仰 Pitch %.1f°", e.Rotation[0], e.Rotation[1])).FontSize(10.5).TextColor(tk.TextSecondary).SingleLine())
			})
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				when(iconTextButton(c, lucide.SquarePen(), "编辑实体信息", action.Default, theme.Middle).Clicked(), s.openEntityEditor)
				when(iconTextButton(c, lucide.Trash2(), "删除实体", action.Default, theme.Middle).Clicked(), func() {
					if s.App.DeleteEntity(sel.Region, sel.Index) {
						do(func() { s.SelectedEntity, s.LastAction = nil, "已删除实体 "+entityLabel(sel.Entity.ID) }, func() { s.invalidateScene() })
					}
				})
			})
		}
		const maxRows = 30
		ui.Column(c).Gap(2).Children(func() {
			for _, it := range items[:min(len(items), maxRows)] {
				selected := s.SelectedEntity != nil && s.SelectedEntity.Region == it.Region && s.SelectedEntity.Index == it.Index
				name := entityLabel(it.Entity.ID)
				btn := selectRow(c, tk, it.Entity.ID, fmt.Sprintf("entity-%d-%d", it.Region, it.Index), selected)
				btn.Children(func() {
					rowLabels(c, tk, name, it.Entity.ID)
					ui.Text(c, fmt.Sprintf("(%.1f, %.1f, %.1f)", it.World[0], it.World[1], it.World[2])).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine().Shrink(0)
				})
				when(btn.Clicked(), func() {
					s.SelectedEntity, s.LastAction, s.needsFrame = &EntityRef{Region: it.Region, Index: it.Index}, "已选中实体 "+name, true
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
	s.entityEditID = sel.Entity.ID
	for i, v := range [5]float64{sel.World[0], sel.World[1], sel.World[2], float64(sel.Entity.Rotation[0]), float64(sel.Entity.Rotation[1])} {
		s.entityEditNums[i] = strconv.FormatFloat(v, 'g', -1, 64)
	}
	s.entityEditErr, s.EntityEditOpen, s.needsFrame = "", true, true
}
func (s *State) applyEntityEditor() {
	fail := func(msg string) { s.entityEditErr, s.needsFrame = msg, true }
	sel, ok := s.selectedEntity()
	if !ok {
		s.EntityEditOpen, s.needsFrame = false, true
		return
	}
	id := model.CanonicalEntityID(s.entityEditID)
	if id == "" || strings.ContainsAny(id, " \t\r\n") {
		fail("实体 ID 不能为空或包含空白")
		return
	}
	var n [5]float64
	for i, raw := range s.entityEditNums {
		v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			fail(choose(i < 3, "坐标必须是有效数字", "朝向必须是有效数字"))
			return
		}
		n[i] = v
	}
	if !s.App.UpdateEntity(sel.Region, sel.Index, id, [3]float64{n[0], n[1], n[2]}, float32(n[3]), float32(n[4])) {
		fail("更新实体失败")
		return
	}
	do(func() { s.EntityEditOpen, s.entityEditErr = false, "" }, func() { s.invalidateScene() }, func() { s.LastAction = "已更新实体信息" })
}
func (s *State) entityEditorModal(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() || !s.EntityEditOpen {
		return
	}
	ok := feedback.Modal(c, &s.EntityEditOpen, feedback.ModalProps{Title: "编辑实体信息", Width: 520, OkText: "应用", CancelText: "取消"}, func() {
		ui.Column(c).Gap(10).Children(func() {
			mount(ui.Text(c, "修改实体 ID、世界坐标与朝向，应用后可撤销。").FontSize(12.5).TextColor(tk.TextSecondary), field.Input(c, &s.entityEditID, field.InputProps{Size: theme.Small, Placeholder: "minecraft:pig"}).Label("实体 ID"))
			labels := [5]string{"X", "Y", "Z", "Yaw", "Pitch"}
			for _, row := range [][]int{{0, 1, 2}, {3, 4}} {
				ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
					for _, i := range row {
						field.Input(c, &s.entityEditNums[i], field.InputProps{Size: theme.Small, Variant: field.InputFilled}).Label(labels[i]).Grow(1).Basis(0)
					}
				})
			}
			when(s.entityEditErr != "", func() { ui.Text(c, s.entityEditErr).FontSize(12).TextColor(tk.Error) })
		})
	})
	when(ok, func() { s.applyEntityEditor() })
}

var boxEdges = [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6}, {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7}}

func (s *State) drawEntityMarkers(p *ui.Painter, r ui.Rect, proj render.Projection, tk *theme.Tokens) {
	if s.scene == nil || len(s.scene.Entities) == 0 {
		return
	}
	accent, amber, showLabels := brandColor(tk), ui.RGB(240, 150, 50), len(s.scene.Entities) <= 16
	for _, e := range s.scene.Entities {
		_, _, zc := proj.CameraSpace(e.Pos[0], e.Pos[1]+0.9, e.Pos[2])
		if proj.Perspective && zc <= 0.05 {
			continue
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
			x0, y0, z0 := e.Pos[0]-0.35, e.Pos[1], e.Pos[2]-0.35
			x1, y1, z1 := e.Pos[0]+0.35, e.Pos[1]+1.8, e.Pos[2]+0.35
			corners := [8][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y0, z1}, {x0, y0, z1}, {x0, y1, z0}, {x1, y1, z0}, {x1, y1, z1}, {x0, y1, z1}}
			for _, pair := range boxEdges {
				a, b := corners[pair[0]], corners[pair[1]]
				ax, ay := proj.ProjectDIP(a[0], a[1], a[2])
				bx, by := proj.ProjectDIP(b[0], b[1], b[2])
				p.StrokePolyline([][2]float32{{r.X + float32(ax), r.Y + float32(ay)}, {r.X + float32(bx), r.Y + float32(by)}}, 2.0, col.Alpha(0.95))
			}
		}
		if selected || showLabels {
			p.Text(x+7, y-8, truncateRunes(entityLabel(e.ID), 12), 10.5, choose(selected, accent, tk.TextSecondary))
		}
	}
}
