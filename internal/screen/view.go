package screen

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/choice"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"litecat/internal/editor"
	"litecat/internal/model"
)

type formatInfo struct {
	Icon func() *ui.SVG
	Desc string
}

var formatMeta = map[model.Format]formatInfo{
	model.FormatLitematic: {
		Icon: lucide.Cuboid,
		Desc: "Litematica 投影，保留多个区域、方块状态与属性",
	},
	model.FormatSchem: {
		Icon: lucide.FileBox,
		Desc: "Sponge Schematic v2，WorldEdit / Litematica 通用，单包围盒",
	},
	model.FormatSchematic: {
		Icon: lucide.FileArchive,
		Desc: "MCEdit 经典格式，旧版数字 ID + 元数据（模组方块会退化）",
	},
	model.FormatNBT: {
		Icon: lucide.Boxes,
		Desc: "原版结构方块 .nbt，单包围盒，适合结构方块与数据包",
	},
}

// View returns the root view function for a State.
func View(s *State) func(c *ui.Context) {
	return func(c *ui.Context) { s.view(c) }
}

func (s *State) view(c *ui.Context) {
	theme.Apply(c)
	tk := theme.TokensOf(c)
	if s.App == nil {
		s.App = editor.New(nil, "")
	}
	winWf, winHf := c.Size()
	winW, winH := int(math.Round(float64(winWf))), int(math.Round(float64(winHf)))
	if winW <= 0 {
		winW = 1320
	}
	if winH <= 0 {
		winH = 860
	}

	s.handleShortcuts(c)

	root := ui.Column(c).Fill().Background(appBg(tk))
	root.Children(func() {
		s.header(c, tk)
		bodyH := winH - headerHeight - 2*bodyPad
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Padding(bodyPad).Gap(bodyGap).
			AlignItems(ui.Stretch).Children(func() {
			s.leftSidebar(c, tk, bodyH)
			s.buildViewport(c, tk, winW, winH)
			s.rightSidebar(c, tk, bodyH)
		})
		s.flushToasts(c)
		s.exportModal(c, tk)
		feedback.ToastHost(c, feedback.ToastHostProps{Placement: feedback.ToastBottomRight})
	})
	if s.needsFrame {
		s.needsFrame = false
		c.AnimationFrame()
	}
}

func (s *State) handleShortcuts(c *ui.Context) {
	if c.Shortcut(ui.Cmd, ui.KeyO) {
		s.OpenViaHost()
	}
	if !s.hasDoc() {
		return
	}
	if c.Shortcut(0, ui.KeyV) && !c.ShortcutRepeated() {
		s.toggleSpectator()
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		s.undo()
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Cmd, ui.KeyY) {
		s.redo()
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		s.QuickSave()
	}
}

func (s *State) flushToasts(c *ui.Context) {
	if len(s.Toasts) == 0 {
		return
	}
	pending := s.Toasts
	s.Toasts = nil
	for _, t := range pending {
		feedback.ShowToast(c, feedback.ToastProps{
			Title:       t.Title,
			Description: t.Desc,
			Type:        t.Type,
			Timeout:     4500 * time.Millisecond,
		})
	}
}

// ---------------------------------------------------------------------------
// Header

func (s *State) header(c *ui.Context, tk *theme.Tokens) {
	bar := c.TitleBar()
	row := ui.Row(c).Height(headerHeight).Shrink(0).AlignItems(ui.Center).
		Padding(0, bar.Right+16, 0, bar.Left+16).DragWindow()
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, cardBorder(tk), 0)
	})
	row.Children(func() {
		iconImage(c)
		ui.Box(c).Width(2)
		ui.Column(c).Gap(0).Shrink(0).Children(func() {
			ui.Text(c, "LiteCat").FontSize(17).FontWeight(700).TextColor(tk.Text).SingleLine()
			ui.Text(c, "Minecraft 投影编辑器").FontSize(10).TextColor(tk.TextTertiary).SingleLine()
		})
		verticalDivider(c, tk)

		if s.hasDoc() {
			name := filepathBase(s.App.Path)
			if name == "" {
				name = s.App.Doc.Name
			}
			if name == "" {
				name = "未命名投影"
			}
			fileBox := ui.Row(c).Gap(7).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, truncateRunes(name, 34)).FontSize(13).FontWeight(550).
					TextColor(tk.Text).SingleLine()
				formatPill(c, tk, s.App.Doc.Format)
				if s.App.Dirty {
					pill(c, "未保存", ui.RGBA(255, 180, 0, 0.16), tk.Warning)
				}
			})
			if s.App.Path != "" {
				overlay.Tooltip(c, fileBox, s.App.Path, overlay.TooltipProps{})
			}
		} else {
			ui.Text(c, "尚未打开文件").FontSize(12.5).TextColor(tk.TextTertiary).SingleLine()
		}

		ui.Spacer(c).Grow(1)

		undo := action.ActionIcon(c, lucide.Undo(), action.ActionIconProps{
			Size: theme.Small, Title: "撤销",
		}).Disabled(!s.hasDoc() || !s.App.CanUndo())
		if undo.Clicked() {
			s.undo()
		}
		redo := action.ActionIcon(c, lucide.Redo(), action.ActionIconProps{
			Size: theme.Small, Title: "重做",
		}).Disabled(!s.hasDoc() || !s.App.CanRedo())
		if redo.Clicked() {
			s.redo()
		}
		verticalDivider(c, tk)

		themeIcon := lucide.Moon()
		if tk.Dark {
			themeIcon = lucide.Sun()
		}
		if action.ActionIcon(c, themeIcon, action.ActionIconProps{
			Size: theme.Small, Title: "切换明暗主题",
		}).Clicked() {
			if s.Host != nil {
				s.Host.ToggleTheme(!tk.Dark)
			}
		}
		ui.Box(c).Width(4)

		openBtn := iconTextButton(c, lucide.FolderOpen(), "打开", action.Default, theme.Middle)
		if openBtn.Clicked() {
			s.OpenViaHost()
		}
		exportBtn := iconTextButton(c, lucide.Download(), "导出", action.Primary, theme.Middle).
			Disabled(!s.hasDoc())
		if exportBtn.Clicked() {
			if s.hasDoc() {
				if f := s.App.Doc.Format; f != "" {
					s.ExportFormat = f
				}
				s.ExportOpen = true
			}
		}
	})
}

func filepathBase(path string) string {
	if path == "" {
		return ""
	}
	path = strings.ReplaceAll(path, "\\", "/")
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// ---------------------------------------------------------------------------
// Left sidebar: info, layers, palette

func (s *State) leftSidebar(c *ui.Context, tk *theme.Tokens, bodyH int) {
	ui.Column(c).Width(leftWidth).Height(float32(bodyH)).Shrink(0).Gap(12).Children(func() {
		s.fileCard(c, tk)
		s.layerCard(c, tk)
		s.paletteCard(c, tk)
	})
}

func (s *State) fileCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "投影信息", lucide.FileBox(), func() {
		if !s.hasDoc() {
			ui.Text(c, "打开投影后，这里会显示尺寸、方块统计与版本信息。").
				FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		doc := s.App.Doc
		b := s.bounds()
		size := b.Size()
		usage := doc.PaletteUsage()
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, fmt.Sprintf("%d × %d × %d", size.X, size.Y, size.Z)).
				FontSize(20).FontWeight(700).TextColor(tk.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			formatPill(c, tk, doc.Format)
		})
		ui.Text(c, "包围盒尺寸（X × Y × Z）").FontSize(10.5).TextColor(tk.TextTertiary).Margin(-2, 0, 0, 0)

		ui.Row(c).Gap(6).Children(func() {
			miniStat(c, tk, formatCount(doc.NonAirCount()), "方块")
			miniStat(c, tk, fmt.Sprintf("%d", len(doc.Regions)), "区域")
			miniStat(c, tk, fmt.Sprintf("%d", len(usage)), "种类")
		})

		var meta []string
		switch doc.Format {
		case model.FormatLitematic:
			if doc.LitematicVersion > 0 {
				meta = append(meta, fmt.Sprintf("Litematic v%d", doc.LitematicVersion))
			}
		case model.FormatSchem:
			if doc.FormatVersion > 0 {
				meta = append(meta, fmt.Sprintf("Sponge v%d", doc.FormatVersion))
			}
		}
		if doc.DataVersion > 0 {
			meta = append(meta, "MC "+mcVersionForDataVersion(doc.DataVersion))
		}
		if doc.Name != "" {
			meta = append(meta, doc.Name)
		}
		if len(meta) > 0 {
			ui.Text(c, truncateRunes(strings.Join(meta, " · "), 40)).FontSize(11).
				TextColor(tk.TextSecondary).SingleLine()
		}
		if doc.Author != "" {
			ui.Text(c, "作者  "+truncateRunes(doc.Author, 30)).FontSize(11).
				TextColor(tk.TextTertiary).SingleLine()
		}
		if len(doc.Issues) > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(6, 8).Radius(8).
				Background(ui.RGBA(255, 170, 0, 0.13)).Children(func() {
				ui.Icon(c, lucide.TriangleAlert()).FontSize(13).TextColor(tk.Warning).Shrink(0)
				ui.Text(c, fmt.Sprintf("解析提示 %d 条", len(doc.Issues))).FontSize(11.5).
					FontWeight(550).TextColor(tk.Warning).SingleLine()
			})
		}
	})
}

func (s *State) layerCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "图层切片", lucide.Layers(), func() {
		hasGeo := s.hasGeometry()
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			selected := []string{layerModeValue(s.LayerMode)}
			item := func(value, label string) choice.ToggleItem {
				return choice.ToggleItem{Value: value, Label: label, Disabled: !hasGeo}
			}
			choice.ToggleGroup(c, &selected, choice.ToggleGroupProps{
				Items:   []choice.ToggleItem{item("all", "全部"), item("single", "单层"), item("below", "以下"), item("above", "以上")},
				Variant: choice.ToggleSegmented,
				Size:    theme.Small,
			})
			if hasGeo && len(selected) == 1 {
				mode := layerModeFromValue(selected[0])
				if mode != s.LayerMode {
					s.setLayerMode(mode)
				}
			}
		})
		ui.Text(c, layerHint(tk, s.LayerMode, !hasGeo)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()

		val := float64(s.Layer)
		maxLayer := 0.0
		if hasGeo {
			maxLayer = float64(max(s.layerCount()-1, 0))
		}
		ui.Column(c).AlignItems(ui.Stretch).Children(func() {
			choice.Slider(c, &val, choice.SliderProps{
				Min: 0, Max: maxLayer, Step: 1, Disabled: !hasGeo,
			})
		})
		if hasGeo {
			newLayer := clampInt(int(math.Round(val)), 0, max(s.layerCount()-1, 0))
			if newLayer != s.Layer {
				s.Layer = newLayer
				s.invalidateScene()
				s.needsFrame = true
			}
		}

		if hasGeo {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				pill(c, fmt.Sprintf("Y = %d", s.layerWorldY()), brandSoft(tk), brandColor(tk))
				ui.Text(c, fmt.Sprintf("第 %d / %d 层", clampInt(s.Layer, 0, max(s.layerCount()-1, 0))+1, s.layerCount())).
					FontSize(11).TextColor(tk.TextSecondary).SingleLine()
				ui.Spacer(c).Grow(1)
				if s.scene != nil {
					ui.Text(c, fmt.Sprintf("%d 个方块", len(s.scene.Voxels))).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				}
			})
		} else {
			ui.Text(c, "打开投影后可按层查看与拾取方块").FontSize(11.5).TextColor(tk.TextTertiary)
		}
	})
}

func (s *State) paletteCard(c *ui.Context, tk *theme.Tokens) {
	usage := []model.BlockCount(nil)
	if s.hasDoc() {
		usage = s.App.Doc.PaletteUsage()
	}
	col := ui.Column(c).Grow(1).Basis(0).MinHeight(150).Padding(14).Gap(9).Radius(13).
		Background(cardBg(tk)).Border(1, cardBorder(tk))
	col.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.Palette()).FontSize(15).TextColor(tk.TextSecondary).Shrink(0)
			ui.Text(c, "方块列表").FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			pill(c, fmt.Sprintf("%d 种", len(usage)), subtleFill(tk), tk.TextTertiary)
		})
		ui.Column(c).AlignItems(ui.Stretch).Children(func() {
			field.SearchBar(c, &s.Query, field.SearchBarProps{
				Placeholder: "搜索方块…",
				Size:        theme.Small,
			})
		})
		if !s.hasDoc() {
			ui.Text(c, "打开投影后显示调色板，点击方块设为画笔。").
				FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		query := strings.ToLower(strings.TrimSpace(s.Query))
		filtered := make([]model.BlockCount, 0, len(usage))
		for _, row := range usage {
			if query == "" || strings.Contains(strings.ToLower(row.State.String()), query) ||
				strings.Contains(strings.ToLower(shortState(row.State)), query) {
				filtered = append(filtered, row)
			}
		}
		if len(filtered) == 0 {
			ui.Text(c, "没有匹配的方块").FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		const maxRows = 300
		displayRows := filtered
		if len(displayRows) > maxRows {
			displayRows = displayRows[:maxRows]
		}
		activeKey := s.App.ActiveBlock.String()
		scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
			ui.Column(c).Gap(2).Children(func() {
				for i, row := range displayRows {
					st := row.State
					selected := st.String() == activeKey
					btn := ui.ButtonBase(c).Label(shortState(st)).Key(fmt.Sprintf("palette-%d-%s", i, st.String())).
						Row().AlignSelf(ui.Stretch).Gap(8).Padding(5, 7).Radius(8).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if selected {
						btn.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.55))
					} else if btn.Hovered() {
						btn.Background(subtleFill(tk))
					}
					btn.Children(func() {
						textureSwatch(c, tk, st, 18)
						ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(0).Children(func() {
							ui.Text(c, truncateRunes(shortBlockPath(st.Name), 22)).FontSize(12.5).
								FontWeight(550).TextColor(tk.Text).SingleLine()
							if props := propsText(st); props != "" {
								ui.Text(c, truncateRunes(props, 26)).FontSize(10.5).
									TextColor(tk.TextTertiary).SingleLine()
							}
						})
						ui.Text(c, formatCount(row.Count)).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
					})
					if btn.Clicked() {
						s.App.SetActiveBlock(st.Clone())
						s.LastAction = "画笔已设为 " + shortState(st)
						s.needsFrame = true
					}
				}
				if len(filtered) > maxRows {
					ui.Text(c, fmt.Sprintf("…还有 %d 种，请输入关键词筛选", len(filtered)-maxRows)).
						FontSize(11).TextColor(tk.TextTertiary).Padding(4, 6)
				}
			})
		})
		scroll.Grow(1).Basis(0).MinHeight(90)
	})
}

// ---------------------------------------------------------------------------
// Right sidebar: warnings, tools, selection, regions

func (s *State) rightSidebar(c *ui.Context, tk *theme.Tokens, bodyH int) {
	scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
		ui.Column(c).Width(rightWidth - 10).Gap(12).Children(func() {
			if s.hasDoc() && len(s.App.Doc.Issues) > 0 {
				s.issuesCard(c, tk)
			}
			s.toolCard(c, tk)
			s.selectionCard(c, tk)
			if s.hasDoc() && len(s.App.Doc.Regions) > 0 {
				s.regionsCard(c, tk)
			}
		})
	})
	scroll.Width(rightWidth).Height(float32(bodyH)).Shrink(0)
}

func (s *State) issuesCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "解析提示", lucide.TriangleAlert(), func() {
		issues := s.App.Doc.Issues
		limit := len(issues)
		if limit > 8 {
			limit = 8
		}
		for _, issue := range issues[:limit] {
			ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(5, 5).Radius(3).Background(tk.Warning).Margin(4, 0, 0, 0).Shrink(0)
				ui.Text(c, issue).FontSize(11.5).TextColor(tk.TextSecondary).Grow(1).MaxWidth(240)
			})
		}
		if len(issues) > limit {
			ui.Text(c, fmt.Sprintf("…还有 %d 条提示", len(issues)-limit)).FontSize(11).
				TextColor(tk.TextTertiary)
		}
	})
}

func (s *State) toolCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "编辑工具", lucide.SlidersHorizontal(), func() {
		tools := s.App.Tool
		for row := 0; row < 2; row++ {
			ui.Row(c).Gap(6).Children(func() {
				for col := 0; col < 3; col++ {
					tool := toolOrder[row*3+col]
					info := toolMeta[tool]
					variant := action.Default
					if tools == tool {
						variant = action.Primary
					}
					btn := iconTextButton(c, info.Icon(), info.Label, variant, theme.Middle).
						Grow(1).Basis(0).PaddingX(6).Gap(4)
					if btn.Clicked() {
						s.App.Tool = tool
						s.Hover = nil
						s.needsFrame = true
					}
				}
			})
		}

		info := toolMeta[s.App.Tool]
		ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Children(func() {
			ui.Text(c, info.Hint).FontSize(11.5).TextColor(tk.TextSecondary)
		})

		dividerLine(c, tk)
		active := s.App.ActiveBlock
		brush := ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			textureSwatch(c, tk, active, 26)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, "当前画笔").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				ui.Text(c, truncateRunes(shortState(active), 34)).FontSize(12.5).FontWeight(600).
					TextColor(tk.Text).SingleLine()
			})
		})
		overlay.Tooltip(c, brush, active.String(), overlay.TooltipProps{})
	})
}

func (s *State) selectionCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "选中方块", lucide.MousePointer2(), func() {
		sel := s.App.Selected
		if sel == nil {
			ui.Text(c, "点击视口中的方块查看名称、属性与坐标。").
				FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		st := sel.State
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			textureSwatch(c, tk, st, 28)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, truncateRunes(shortBlockPath(st.Name), 28)).FontSize(14).FontWeight(600).
					TextColor(tk.Text).SingleLine()
				ui.Text(c, truncateRunes(st.Name, 34)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
			})
		})
		if keys := model.SortedKeys(st.Props); len(keys) > 0 {
			limit := len(keys)
			if limit > 6 {
				limit = 6
			}
			ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Gap(4).Children(func() {
				for _, k := range keys[:limit] {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, k).FontSize(11.5).TextColor(tk.TextTertiary).Width(76).SingleLine()
						ui.Text(c, truncateRunes(st.Props[k], 22)).FontSize(11.5).
							TextColor(tk.Text).FontWeight(500).SingleLine()
					})
				}
				if len(keys) > limit {
					ui.Text(c, fmt.Sprintf("…还有 %d 个属性", len(keys)-limit)).FontSize(10.5).
						TextColor(tk.TextTertiary)
				}
			})
		}
		coordRow := func(label string, v model.Vec3) {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(tk.TextTertiary).Width(52).SingleLine()
				ui.Text(c, fmt.Sprintf("(%d, %d, %d)", v.X, v.Y, v.Z)).FontSize(11.5).
					TextColor(tk.TextSecondary).SingleLine()
			})
		}
		coordRow("世界坐标", sel.World)
		if n := len(s.App.Doc.Regions); n > 1 || (sel.Region >= 0 && sel.Region < n && s.App.Doc.Regions[sel.Region].Name != "Schematic" && s.App.Doc.Regions[sel.Region].Name != "Structure") {
			coordRow("局部坐标", sel.Local)
			if sel.Region >= 0 && sel.Region < n {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "所属区域").FontSize(11).TextColor(tk.TextTertiary).Width(52).SingleLine()
					ui.Text(c, truncateRunes(s.App.Doc.Regions[sel.Region].Name, 30)).FontSize(11.5).
						TextColor(tk.TextSecondary).SingleLine()
				})
			}
		}

		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if btn := iconTextButton(c, lucide.Pipette(), "设为画笔", action.Default, theme.Middle); btn.Clicked() {
				s.App.SetActiveBlock(st.Clone())
				s.LastAction = "画笔已设为 " + shortState(st)
				s.needsFrame = true
			}
			if btn := iconTextButton(c, lucide.Replace(), "替换同类", action.Default, theme.Middle); btn.Clicked() {
				if n := s.App.ReplaceSelectedWithActive(); n > 0 {
					s.invalidateScene()
					s.LastAction = fmt.Sprintf("已把 %d 个同类方块替换为画笔", n)
				} else {
					s.LastAction = "没有可替换的同类方块"
				}
				s.needsFrame = true
			}
			ui.Spacer(c).Grow(1)
			del := action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{
				Size: theme.Small, Title: "删除选中方块", Danger: true,
			})
			if del.Clicked() {
				if s.App.EraseAt(sel.Region, sel.Local.X, sel.Local.Y, sel.Local.Z) > 0 {
					s.App.ClearSelection()
					s.invalidateScene()
					s.LastAction = "已擦除方块"
				}
				s.needsFrame = true
			}
		})
	})
}

func (s *State) regionsCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "区域", lucide.Boxes(), func() {
		regions := s.App.Doc.Regions
		limit := len(regions)
		if limit > 8 {
			limit = 8
		}
		for i, r := range regions[:limit] {
			name := r.Name
			if name == "" {
				name = fmt.Sprintf("Region %d", i+1)
			}
			ui.Column(c).Gap(2).Padding(7, 9).Radius(9).Background(subtleFill(tk)).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, truncateRunes(name, 20)).FontSize(12).FontWeight(600).
						TextColor(tk.Text).SingleLine()
					ui.Spacer(c).Grow(1)
					ui.Text(c, fmt.Sprintf("%d × %d × %d", r.Size.X, r.Size.Y, r.Size.Z)).
						FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				})
				ui.Text(c, fmt.Sprintf("原点 (%d, %d, %d) · %s 个方块", r.Origin.X, r.Origin.Y, r.Origin.Z, formatCount(r.NonAirCount()))).
					FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
			})
		}
		if len(regions) > limit {
			ui.Text(c, fmt.Sprintf("…还有 %d 个区域", len(regions)-limit)).FontSize(11).
				TextColor(tk.TextTertiary)
		}
	})
}

// ---------------------------------------------------------------------------
// Export modal

func (s *State) exportModal(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() {
		return
	}
	if s.ExportFormat == "" {
		s.ExportFormat = s.App.Doc.Format
	}
	ok := feedback.Modal(c, &s.ExportOpen, feedback.ModalProps{
		Title:      "导出 / 另存为",
		Width:      560,
		OkText:     "选择保存位置",
		CancelText: "取消",
	}, func() {
		ui.Text(c, "选择导出格式，保存后当前文档路径与格式会随新文件更新。").
			FontSize(12.5).TextColor(tk.TextSecondary)
		ui.Column(c).Gap(6).Children(func() {
			for _, f := range model.AllFormats {
				meta := formatMeta[f]
				selected := s.ExportFormat == f
				row := ui.ButtonBase(c).Label(f.Label()).AlignSelf(ui.Stretch).
					Row().Gap(10).Padding(9, 11).Radius(10).AlignItems(ui.Center).
					Cursor(ui.CursorPointer)
				row.Border(1, cardBorder(tk))
				if selected {
					row.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.6))
				} else if row.Hovered() {
					row.Background(subtleFill(tk))
				}
				row.Children(func() {
					ui.Column(c).Size(34, 34).Radius(9).Background(subtleFill(tk)).
						AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						col := tk.TextSecondary
						if selected {
							col = brandColor(tk)
						}
						ui.Icon(c, meta.Icon()).FontSize(17).TextColor(col)
					})
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, f.Label()).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
							ui.Text(c, f.Ext()).FontSize(11).FontWeight(600).TextColor(brandColor(tk)).SingleLine()
							ui.Spacer(c).Grow(1)
							if selected {
								ui.Icon(c, lucide.CircleCheck()).FontSize(16).TextColor(brandColor(tk))
							}
						})
						ui.Text(c, meta.Desc).FontSize(11.5).TextColor(tk.TextTertiary)
					})
				})
				if row.Clicked() {
					s.ExportFormat = f
					s.needsFrame = true
				}
			}
		})

		b := s.bounds()
		size := b.Size()
		ui.Column(c).Gap(4).Padding(10, 12).Radius(10).Background(subtleFill(tk)).Children(func() {
			summaryRow := func(label, value string) {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, label).FontSize(11.5).TextColor(tk.TextTertiary).Width(96).SingleLine()
					ui.Text(c, value).FontSize(11.5).TextColor(tk.Text).FontWeight(500).SingleLine()
				})
			}
			summaryRow("目标格式", s.ExportFormat.Label()+"  "+s.ExportFormat.Ext())
			summaryRow("包围盒尺寸", fmt.Sprintf("%d × %d × %d", size.X, size.Y, size.Z))
			summaryRow("非空气方块", formatCount(s.App.Doc.NonAirCount()))
			summaryRow("区域数量", fmt.Sprintf("%d", len(s.App.Doc.Regions)))
			if s.ExportFormat != model.FormatLitematic && len(s.App.Doc.Regions) > 1 {
				ui.Text(c, "多区域将合并为一个包围盒，空隙以空气填充。").
					FontSize(11).TextColor(tk.Warning)
			}
			if s.ExportFormat == model.FormatSchematic {
				ui.Text(c, "旧版数字 ID 无法表示的方块会以石头占位并给出提示。").
					FontSize(11).TextColor(tk.Warning)
			}
		})
	})
	if ok {
		s.ExportOpen = false
		format := s.ExportFormat
		s.ExportViaHost(format)
	}
}
