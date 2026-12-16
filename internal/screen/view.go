package screen

import (
	"fmt"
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
	"litecat/internal/modres"
	"math"
	"sort"
	"strings"
	"time"
)

type formatInfo struct {
	Icon func() *ui.SVG
	Desc string
}

var formatMeta = map[model.Format]formatInfo{
	model.FormatLitematic: {lucide.Cuboid, "Litematica 投影，保留多个区域、方块状态与属性"},
	model.FormatSchem:     {lucide.FileBox, "Sponge Schematic v2，WorldEdit / Litematica 通用，单包围盒"},
	model.FormatSchematic: {lucide.FileArchive, "MCEdit 经典格式，旧版数字 ID + 元数据（模组方块会退化）"},
	model.FormatNBT:       {lucide.Boxes, "原版结构方块 .nbt，单包围盒，适合结构方块与数据包"},
}

func View(s *State) func(c *ui.Context) { return func(c *ui.Context) { s.view(c) } }
func (s *State) view(c *ui.Context) {
	theme.Apply(c)
	s.drainVersionEvents()
	tk := theme.TokensOf(c)
	if s.App == nil {
		s.App = editor.New(nil, "")
	}
	winWf, winHf := c.Size()
	winW, winH := max(int(math.Round(float64(winWf))), 1320), max(int(math.Round(float64(winHf))), 860)
	s.handleShortcuts(c)
	root := ui.Column(c).Fill().Background(appBg(tk))
	root.Children(func() {
		s.header(c, tk)
		bodyH := winH - headerHeight - 2*bodyPad
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).Padding(bodyPad).Gap(bodyGap).AlignItems(ui.Stretch).Children(func() { s.leftSidebar(c, tk, bodyH); s.buildViewport(c, tk, winW, winH); s.rightSidebar(c, tk, bodyH) })
		s.flushToasts(c)
		s.blockEditorModal(c, tk)
		s.entityEditorModal(c, tk)
		s.exportModal(c, tk)
		feedback.ToastHost(c, feedback.ToastHostProps{Placement: feedback.ToastBottomRight})
	})
	when(s.needsFrame || s.versionBusy || s.versionFetching, func() { s.needsFrame = false; c.AnimationFrame() })
}
func (s *State) handleShortcuts(c *ui.Context) {
	when(c.Shortcut(ui.Cmd, ui.KeyO), s.OpenViaHost)
	if !s.hasDoc() {
		return
	}
	when(c.Shortcut(0, ui.KeyV) && !c.ShortcutRepeated(), s.toggleSpectator)
	when(c.Shortcut(ui.Cmd, ui.KeyZ), s.undo)
	when(c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Cmd, ui.KeyY), s.redo)
	when(c.Shortcut(ui.Cmd, ui.KeyS), s.QuickSave)
}
func (s *State) flushToasts(c *ui.Context) {
	if len(s.Toasts) == 0 {
		return
	}
	pending := s.Toasts
	s.Toasts = nil
	for _, t := range pending {
		feedback.ShowToast(c, feedback.ToastProps{Title: t.Title, Description: t.Desc, Type: t.Type, Timeout: 4500 * time.Millisecond})
	}
}
func (s *State) header(c *ui.Context, tk *theme.Tokens) {
	bar := c.TitleBar()
	row := ui.Row(c).Height(headerHeight).Shrink(0).AlignItems(ui.Center).Padding(0, bar.Right+16, 0, bar.Left+16).DragWindow()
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
			name := choose(filepathBase(s.App.Path) != "", filepathBase(s.App.Path), choose(s.App.Doc.Name != "", s.App.Doc.Name, "未命名投影"))
			fileBox := ui.Row(c).Gap(7).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, truncateRunes(name, 34)).FontSize(13).FontWeight(550).TextColor(tk.Text).SingleLine()
				formatPill(c, tk, s.App.Doc.Format)
				when(s.App.Dirty, func() { pill(c, "未保存", ui.RGBA(255, 180, 0, 0.16), tk.Warning) })
			})
			when(s.App.Path != "", func() { overlay.Tooltip(c, fileBox, s.App.Path, overlay.TooltipProps{}) })
		} else {
			ui.Text(c, "尚未打开文件").FontSize(12.5).TextColor(tk.TextTertiary).SingleLine()
		}
		ui.Spacer(c).Grow(1)
		actionButton(c, lucide.Undo(), action.ActionIconProps{Size: theme.Small, Title: "撤销"}, !s.hasDoc() || !s.App.CanUndo(), s.undo)
		actionButton(c, lucide.Redo(), action.ActionIconProps{Size: theme.Small, Title: "重做"}, !s.hasDoc() || !s.App.CanRedo(), s.redo)
		verticalDivider(c, tk)
		themeIcon := choose(tk.Dark, lucide.Sun(), lucide.Moon())
		when(action.ActionIcon(c, themeIcon, action.ActionIconProps{Size: theme.Small, Title: "切换明暗主题"}).Clicked() && s.Host != nil, func() { s.Host.ToggleTheme(!tk.Dark) })
		ui.Box(c).Width(4)
		when(iconTextButton(c, lucide.FolderOpen(), "打开", action.Default, theme.Middle).Clicked(), s.OpenViaHost)
		exportBtn := iconTextButton(c, lucide.Download(), "导出", action.Primary, theme.Middle).Disabled(!s.hasDoc())
		when(exportBtn.Clicked() && s.hasDoc(), func() {
			s.ExportFormat = choose(s.App.Doc.Format != "", s.App.Doc.Format, s.ExportFormat)
			s.ExportOpen = true
		})
	})
}
func filepathBase(path string) string {
	path = strings.ReplaceAll(path, "\\", "/")
	return path[strings.LastIndexByte(path, '/')+1:]
}
func (s *State) leftSidebar(c *ui.Context, tk *theme.Tokens, bodyH int) {
	ui.Column(c).Width(leftWidth).Height(float32(bodyH)).Shrink(0).Gap(12).Children(func() { s.fileCard(c, tk); s.layerCard(c, tk); s.paletteCard(c, tk) })
}
func (s *State) modResourceLine(c *ui.Context, tk *theme.Tokens) {
	report := modres.Summary()
	suffix := choose(report.Names > 0, fmt.Sprintf(" · %d 中文名", report.Names), "")
	text := choose(report.ModCount() > 0, fmt.Sprintf("模组资源：%d 个模组 · %d 材质%s", report.ModCount(), report.Textures, suffix), "模组资源：未加载（将 .jar 放入 mods/ 后重启）")
	line := ui.Text(c, truncateRunes(text, 42)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
	dir := choose(report.Dir != "", report.Dir, "mods/")
	overlay.Tooltip(c, line, choose(report.ModCount() > 0, dir+"\n"+strings.Join(report.Mods, "、"), dir), overlay.TooltipProps{})
}
func (s *State) fileCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "投影信息", lucide.FileBox(), func() {
		if !s.hasDoc() {
			ui.Text(c, "打开投影后，这里会显示尺寸、方块统计与版本信息。").FontSize(12).TextColor(tk.TextTertiary)
			s.modResourceLine(c, tk)
			return
		}
		doc := s.App.Doc
		size, usage := s.bounds().Size(), doc.PaletteUsage()
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, fmt.Sprintf("%d × %d × %d", size.X, size.Y, size.Z)).FontSize(20).FontWeight(700).TextColor(tk.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			formatPill(c, tk, doc.Format)
		})
		ui.Text(c, "包围盒尺寸（X × Y × Z）").FontSize(10.5).TextColor(tk.TextTertiary).Margin(-2, 0, 0, 0)
		ui.Row(c).Gap(6).Children(func() {
			miniStat(c, tk, formatCount(doc.NonAirCount()), "方块")
			miniStat(c, tk, fmt.Sprintf("%d", len(doc.Regions)), "区域")
			miniStat(c, tk, fmt.Sprintf("%d", len(usage)), "种类")
			miniStat(c, tk, fmt.Sprintf("%d", doc.EntityCount()), "实体")
		})
		var meta []string
		ver := choose(doc.Format == model.FormatLitematic && doc.LitematicVersion > 0, fmt.Sprintf("Litematic v%d", doc.LitematicVersion), choose(doc.Format == model.FormatSchem && doc.FormatVersion > 0, fmt.Sprintf("Sponge v%d", doc.FormatVersion), ""))
		when(ver != "", func() { meta = append(meta, ver) })
		when(doc.DataVersion > 0, func() { meta = append(meta, "MC "+mcVersionForDataVersion(doc.DataVersion)) })
		when(doc.Name != "", func() { meta = append(meta, doc.Name) })
		when(len(meta) > 0, func() {
			ui.Text(c, truncateRunes(strings.Join(meta, " · "), 40)).FontSize(11).TextColor(tk.TextSecondary).SingleLine()
		})
		when(doc.Author != "", func() {
			ui.Text(c, "作者  "+truncateRunes(doc.Author, 30)).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
		})
		if len(doc.Issues) > 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(6, 8).Radius(8).Background(ui.RGBA(255, 170, 0, 0.13)).Children(func() {
				ui.Icon(c, lucide.TriangleAlert()).FontSize(13).TextColor(tk.Warning).Shrink(0)
				ui.Text(c, fmt.Sprintf("解析提示 %d 条", len(doc.Issues))).FontSize(11.5).FontWeight(550).TextColor(tk.Warning).SingleLine()
			})
		}
		s.modResourceLine(c, tk)
	})
}
func (s *State) layerCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "图层切片", lucide.Layers(), func() {
		hasGeo := s.hasGeometry()
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			selected := []string{choose(s.LayerMode == LayerSingle, "single", choose(s.LayerMode == LayerBelow, "below", choose(s.LayerMode == LayerAbove, "above", "all")))}
			item := func(value, label string) choice.ToggleItem {
				return choice.ToggleItem{Value: value, Label: label, Disabled: !hasGeo}
			}
			choice.ToggleGroup(c, &selected, choice.ToggleGroupProps{
				Items:   []choice.ToggleItem{item("all", "全部"), item("single", "单层"), item("below", "以下"), item("above", "以上")},
				Variant: choice.ToggleSegmented,
				Size:    theme.Small,
			})
			when(hasGeo && len(selected) == 1, func() {
				s.setLayerMode(choose(selected[0] == "single", LayerSingle, choose(selected[0] == "below", LayerBelow, choose(selected[0] == "above", LayerAbove, LayerAll))))
			})
		})
		ui.Text(c, choose(!hasGeo, "打开投影后可按层查看与拾取方块", choose(s.LayerMode == LayerSingle, "仅显示并拾取当前 Y 层", choose(s.LayerMode == LayerBelow, "显示当前层及下方所有方块", choose(s.LayerMode == LayerAbove, "显示当前层及上方所有方块", "显示全部图层；拖动滑块选择切片高度"))))).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
		val, maxLayer := float64(s.Layer), choose(hasGeo, float64(max(s.layerCount()-1, 0)), 0.0)
		ui.Column(c).AlignItems(ui.Stretch).Children(func() { choice.Slider(c, &val, choice.SliderProps{Min: 0, Max: maxLayer, Step: 1, Disabled: !hasGeo}) })
		if hasGeo {
			if newLayer := clampInt(int(math.Round(val)), 0, max(s.layerCount()-1, 0)); newLayer != s.Layer {
				s.Layer = newLayer
				s.invalidateScene()
				s.needsFrame = true
			}
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				pill(c, fmt.Sprintf("Y = %d", s.layerWorldY()), brandSoft(tk), brandColor(tk))
				ui.Text(c, fmt.Sprintf("第 %d / %d 层", clampInt(s.Layer, 0, max(s.layerCount()-1, 0))+1, s.layerCount())).FontSize(11).TextColor(tk.TextSecondary).SingleLine()
				ui.Spacer(c).Grow(1)
				when(s.scene != nil, func() {
					ui.Text(c, fmt.Sprintf("%d 个方块", len(s.scene.Voxels))).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				})
			})
		} else {
			ui.Text(c, "打开投影后可按层查看与拾取方块").FontSize(11.5).TextColor(tk.TextTertiary)
		}
	})
}
func (s *State) paletteCard(c *ui.Context, tk *theme.Tokens) {
	blocks := s.refreshPalette()
	entities := s.refreshEntityPalette()
	hasModels := modres.VanillaStore() != nil
	entityTab := s.paletteTab == "entity"
	col := ui.Column(c).Grow(1).Basis(0).MinHeight(150).Padding(14).Gap(8).Radius(13).Background(cardBg(tk)).Border(1, cardBorder(tk))
	col.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, lucide.Palette()).FontSize(15).TextColor(tk.TextSecondary).Shrink(0)
			ui.Text(c, choose(entityTab, "实体列表", "方块列表")).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
			ui.Spacer(c).Grow(1)
			when(hasModels, func() {
				count := choose(entityTab, len(entities), len(blocks))
				pill(c, fmt.Sprintf("%d 种", count), subtleFill(tk), tk.TextTertiary)
			})
		})
		s.versionControls(c, tk)
		if hasModels {
			selectedTab := []string{choose(entityTab, "entity", "block")}
			choice.ToggleGroup(c, &selectedTab, choice.ToggleGroupProps{
				Items:   []choice.ToggleItem{{Value: "block", Label: "方块库"}, {Value: "entity", Label: "实体库"}},
				Variant: choice.ToggleSegmented,
				Size:    theme.Small,
			})
			if len(selectedTab) == 1 {
				wantEntity := selectedTab[0] == "entity"
				if wantEntity != entityTab {
					s.paletteTab = choose(wantEntity, "entity", "")
					s.needsFrame = true
				}
			}
		}
		if !hasModels {
			ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Center).Justify(ui.Center).Gap(4).Padding(10, 8).Children(func() {
				ui.Icon(c, lucide.PackageOpen()).FontSize(20).TextColor(tk.TextTertiary)
				ui.Text(c, "尚未加载方块模型信息").FontSize(12).FontWeight(550).TextColor(tk.TextSecondary).SingleLine()
				ui.Text(c, "请选择并下载 Minecraft 版本").FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			})
			return
		}
		when(entityTab, func() { s.entityPaletteContent(c, tk, entities) })
		when(!entityTab, func() { s.blockPaletteContent(c, tk, blocks) })
	})
}
func (s *State) blockPaletteContent(c *ui.Context, tk *theme.Tokens, blocks []paletteBlock) {
	ui.Column(c).AlignItems(ui.Stretch).Children(func() {
		field.SearchBar(c, &s.Query, field.SearchBarProps{Placeholder: "搜索方块 ID / 名称…", Size: theme.Small})
	})
	query := strings.ToLower(strings.TrimSpace(s.Query))
	filtered := make([]paletteBlock, 0, len(blocks))
	for _, b := range blocks {
		if query == "" || strings.Contains(strings.ToLower(b.ID), query) ||
			strings.Contains(strings.ToLower(b.Label), query) {
			filtered = append(filtered, b)
		}
	}
	if len(filtered) == 0 {
		ui.Text(c, "没有匹配的方块").FontSize(12).TextColor(tk.TextTertiary)
		return
	}
	if query != "" {
		rank := func(b paletteBlock) int {
			id, label := strings.ToLower(b.ID), strings.ToLower(b.Label)
			short := id
			if i := strings.LastIndexByte(short, ':'); i >= 0 {
				short = short[i+1:]
			}
			switch {
			case id == query || short == query || label == query:
				return 0
			case strings.HasPrefix(short, query) || strings.HasPrefix(label, query):
				return 1
			default:
				return 2
			}
		}
		sort.SliceStable(filtered, func(i, j int) bool { return rank(filtered[i]) < rank(filtered[j]) })
	}
	const maxRows = 120
	displayRows := filtered[:min(len(filtered), maxRows)]
	activeID := s.App.ActiveBlock.Name
	scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
		ui.Column(c).Gap(2).Children(func() {
			for i, b := range displayRows {
				selected := b.ID == activeID
				btn := ui.ButtonBase(c).Label(b.ID).Key(fmt.Sprintf("palette-%d-%s", i, b.ID)).Row().AlignSelf(ui.Stretch).Gap(8).Padding(5, 7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				when(selected, func() { btn.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.55)) })
				when(!selected && btn.Hovered(), func() { btn.Background(subtleFill(tk)) })
				btn.Children(func() {
					textureSwatch(c, tk, b.State, 18)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(0).Children(func() {
						ui.Text(c, truncateRunes(b.Label, 22)).FontSize(12.5).FontWeight(550).TextColor(tk.Text).SingleLine()
						ui.Text(c, truncateRunes(b.ID, 28)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					})
				})
				overlay.Tooltip(c, btn, b.Label+" · "+b.ID, overlay.TooltipProps{})
				when(btn.Clicked(), func() { s.setBrush(b.State) })
			}
			when(len(filtered) > maxRows, func() {
				ui.Text(c, fmt.Sprintf("…还有 %d 种，请输入关键词筛选", len(filtered)-maxRows)).FontSize(11).TextColor(tk.TextTertiary).Padding(4, 6)
			})
		})
	})
	scroll.Grow(1).Basis(0).MinHeight(90)
}
func (s *State) entityPaletteContent(c *ui.Context, tk *theme.Tokens, entities []paletteEntity) {
	ui.Column(c).AlignItems(ui.Stretch).Children(func() {
		field.SearchBar(c, &s.EntityQuery, field.SearchBarProps{Placeholder: "搜索实体 ID / 名称…", Size: theme.Small})
	})
	active := model.CanonicalEntityID(s.ActiveEntity)
	hint := choose(active != "", "当前实体画笔："+entityLabel(active)+" · 用“放置实体”点击视口", "点击实体设为画笔，再用“放置实体”工具点击视口")
	ui.Text(c, truncateRunes(hint, 46)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
	if len(entities) == 0 {
		ui.Text(c, "当前版本与模组没有提供实体列表").FontSize(12).TextColor(tk.TextTertiary)
		return
	}
	query := strings.ToLower(strings.TrimSpace(s.EntityQuery))
	filtered := make([]paletteEntity, 0, len(entities))
	for _, e := range entities {
		if query == "" || strings.Contains(strings.ToLower(e.ID), query) ||
			strings.Contains(strings.ToLower(e.Label), query) {
			filtered = append(filtered, e)
		}
	}
	if len(filtered) == 0 {
		ui.Text(c, "没有匹配的实体").FontSize(12).TextColor(tk.TextTertiary)
		return
	}
	if query != "" {
		rank := func(e paletteEntity) int {
			id, label := strings.ToLower(e.ID), strings.ToLower(e.Label)
			short := id
			if i := strings.LastIndexByte(short, ':'); i >= 0 {
				short = short[i+1:]
			}
			switch {
			case id == query || short == query || label == query:
				return 0
			case strings.HasPrefix(short, query) || strings.HasPrefix(label, query):
				return 1
			default:
				return 2
			}
		}
		sort.SliceStable(filtered, func(i, j int) bool { return rank(filtered[i]) < rank(filtered[j]) })
	}
	const maxRows = 120
	displayRows := filtered[:min(len(filtered), maxRows)]
	scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
		ui.Column(c).Gap(2).Children(func() {
			for i, e := range displayRows {
				selected := e.ID == active
				btn := ui.ButtonBase(c).Label(e.ID).Key(fmt.Sprintf("entity-palette-%d-%s", i, e.ID)).Row().AlignSelf(ui.Stretch).Gap(8).Padding(5, 7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				when(selected, func() { btn.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.55)) })
				when(!selected && btn.Hovered(), func() { btn.Background(subtleFill(tk)) })
				btn.Children(func() {
					entitySwatch(c, tk, e.ID, 20)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(0).Children(func() {
						ui.Text(c, truncateRunes(e.Label, 22)).FontSize(12.5).FontWeight(550).TextColor(tk.Text).SingleLine()
						ui.Text(c, truncateRunes(e.ID, 28)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					})
				})
				overlay.Tooltip(c, btn, e.Label+" · "+e.ID, overlay.TooltipProps{})
				when(btn.Clicked(), func() {
					s.ActiveEntity = e.ID
					s.LastAction = "实体画笔已设为 " + e.Label
					s.needsFrame = true
				})
			}
			when(len(filtered) > maxRows, func() {
				ui.Text(c, fmt.Sprintf("…还有 %d 种，请输入关键词筛选", len(filtered)-maxRows)).FontSize(11).TextColor(tk.TextTertiary).Padding(4, 6)
			})
		})
	})
	scroll.Grow(1).Basis(0).MinHeight(70)
}
func (s *State) rightSidebar(c *ui.Context, tk *theme.Tokens, bodyH int) {
	scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
		ui.Column(c).Width(rightWidth - 10).Gap(12).Children(func() {
			when(s.hasDoc() && len(s.App.Doc.Issues) > 0, func() { s.issuesCard(c, tk) })
			s.toolCard(c, tk)
			s.selectionCard(c, tk)
			s.entityCard(c, tk)
		})
	})
	scroll.Width(rightWidth).Height(float32(bodyH)).Shrink(0)
}
func (s *State) issuesCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "解析提示", lucide.TriangleAlert(), func() {
		issues := s.App.Doc.Issues
		limit := min(len(issues), 8)
		for _, issue := range issues[:limit] {
			ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(5, 5).Radius(3).Background(tk.Warning).Margin(4, 0, 0, 0).Shrink(0)
				ui.Text(c, issue).FontSize(11.5).TextColor(tk.TextSecondary).Grow(1).MaxWidth(240)
			})
		}
		when(len(issues) > limit, func() {
			ui.Text(c, fmt.Sprintf("…还有 %d 条提示", len(issues)-limit)).FontSize(11).TextColor(tk.TextTertiary)
		})
	})
}
func (s *State) toolCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "编辑工具", lucide.SlidersHorizontal(), func() {
		tools := s.App.Tool
		for row := range (len(toolOrder) + 2) / 3 {
			ui.Row(c).Gap(6).Children(func() {
				for col := range 3 {
					idx := row*3 + col
					if idx >= len(toolOrder) {
						continue
					}
					tool := toolOrder[idx]
					info := toolMeta[tool]
					variant := choose(tools == tool, action.Primary, action.Default)
					btn := iconTextButton(c, info.Icon(), info.Label, variant, theme.Middle).Grow(1).Basis(0).PaddingX(6).Gap(4)
					if btn.Clicked() {
						s.App.Tool = tool
						s.Hover = nil
						s.needsFrame = true
					}
				}
			})
		}
		info := toolMeta[s.App.Tool]
		ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Children(func() { ui.Text(c, info.Hint).FontSize(11.5).TextColor(tk.TextSecondary) })
		dividerLine(c, tk)
		if tools == editor.ToolPlaceEntity {
			id := model.CanonicalEntityID(s.ActiveEntity)
			brush := ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				entitySwatch(c, tk, id, 26)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, "当前实体画笔").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					label := choose(id != "", entityLabel(id), "未选择（在左侧实体库选择）")
					ui.Text(c, truncateRunes(label, 30)).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
					when(id != "", func() {
						ui.Text(c, truncateRunes(id, 34)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
					})
				})
			})
			overlay.Tooltip(c, brush, choose(id != "", entityLabel(id)+" · "+id, "尚未选择实体画笔"), overlay.TooltipProps{})
			return
		}
		active := s.App.ActiveBlock
		brush := ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			textureSwatch(c, tk, active, 26)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, "当前画笔").FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
				ui.Text(c, truncateRunes(blockDisplayLabel(active), 34)).FontSize(12.5).FontWeight(600).TextColor(tk.Text).SingleLine()
			})
		})
		overlay.Tooltip(c, brush, blockLabel(active)+" · "+active.String(), overlay.TooltipProps{})
	})
}
func (s *State) selectionCard(c *ui.Context, tk *theme.Tokens) {
	card(c, tk, "选中方块", lucide.MousePointer2(), func() {
		sel := s.App.Selected
		if sel == nil {
			ui.Text(c, "放置或点击视口中的方块后，可在这里编辑名称、属性与坐标。").FontSize(12).TextColor(tk.TextTertiary)
			return
		}
		st := sel.State
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			textureSwatch(c, tk, st, 28)
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, truncateRunes(blockLabel(st), 28)).FontSize(14).FontWeight(600).TextColor(tk.Text).SingleLine()
				ui.Text(c, truncateRunes(st.Name, 34)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
			})
		})
		if keys := model.SortedKeys(st.Props); len(keys) > 0 {
			limit := min(len(keys), 6)
			ui.Column(c).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Gap(4).Children(func() {
				for _, k := range keys[:limit] {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, k).FontSize(11.5).TextColor(tk.TextTertiary).Width(76).SingleLine()
						ui.Text(c, truncateRunes(st.Props[k], 22)).FontSize(11.5).TextColor(tk.Text).FontWeight(500).SingleLine()
					})
				}
				when(len(keys) > limit, func() {
					ui.Text(c, fmt.Sprintf("…还有 %d 个属性", len(keys)-limit)).FontSize(10.5).TextColor(tk.TextTertiary)
				})
			})
		}
		if btn := iconTextButton(c, lucide.SquarePen(), "详细编辑方块信息", action.Default, theme.Middle); btn.Clicked() {
			s.openBlockEditor()
		}
		coordRow := func(label string, v model.Vec3) {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(11).TextColor(tk.TextTertiary).Width(52).SingleLine()
				ui.Text(c, fmt.Sprintf("(%d, %d, %d)", v.X, v.Y, v.Z)).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
			})
		}
		coordRow("世界坐标", sel.World)
		n := len(s.App.Doc.Regions)
		if n > 1 || (sel.Region >= 0 && sel.Region < n && s.App.Doc.Regions[sel.Region].Name != "Schematic" && s.App.Doc.Regions[sel.Region].Name != "Structure") {
			coordRow("局部坐标", sel.Local)
			if sel.Region >= 0 && sel.Region < n {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "所属区域").FontSize(11).TextColor(tk.TextTertiary).Width(52).SingleLine()
					ui.Text(c, truncateRunes(s.App.Doc.Regions[sel.Region].Name, 30)).FontSize(11.5).TextColor(tk.TextSecondary).SingleLine()
				})
			}
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			when(iconTextButton(c, lucide.Pipette(), "设为画笔", action.Default, theme.Middle).Clicked(), func() { s.setBrush(st) })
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
			del := action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{Size: theme.Small, Title: "删除选中方块", Danger: true})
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
func (s *State) exportModal(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() {
		return
	}
	s.ExportFormat = choose(s.ExportFormat == "", s.App.Doc.Format, s.ExportFormat)
	ok := feedback.Modal(c, &s.ExportOpen, feedback.ModalProps{
		Title: "导出 / 另存为", Width: 560, OkText: "选择保存位置", CancelText: "取消",
	}, func() {
		ui.Text(c, "选择导出格式，保存后当前文档路径与格式会随新文件更新。").FontSize(12.5).TextColor(tk.TextSecondary)
		ui.Column(c).Gap(6).Children(func() {
			for _, f := range model.AllFormats {
				meta := formatMeta[f]
				selected := s.ExportFormat == f
				row := ui.ButtonBase(c).Label(f.Label()).AlignSelf(ui.Stretch).Row().Gap(10).Padding(9, 11).Radius(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				row.Border(1, cardBorder(tk))
				when(selected, func() { row.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.6)) })
				when(!selected && row.Hovered(), func() { row.Background(subtleFill(tk)) })
				row.Children(func() {
					ui.Column(c).Size(34, 34).Radius(9).Background(subtleFill(tk)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
						ui.Icon(c, meta.Icon()).FontSize(17).TextColor(choose(selected, brandColor(tk), tk.TextSecondary))
					})
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, f.Label()).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
							ui.Text(c, f.Ext()).FontSize(11).FontWeight(600).TextColor(brandColor(tk)).SingleLine()
							ui.Spacer(c).Grow(1)
							when(selected, func() { ui.Icon(c, lucide.CircleCheck()).FontSize(16).TextColor(brandColor(tk)) })
						})
						ui.Text(c, meta.Desc).FontSize(11.5).TextColor(tk.TextTertiary)
					})
				})
				when(row.Clicked(), func() { s.ExportFormat = f; s.needsFrame = true })
			}
		})
		size := s.bounds().Size()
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
			summaryRow("实体数量", fmt.Sprintf("%d", s.App.Doc.EntityCount()))
			when(s.ExportFormat != model.FormatLitematic && len(s.App.Doc.Regions) > 1, func() {
				ui.Text(c, "多区域将合并为一个包围盒，空隙以空气填充。").FontSize(11).TextColor(tk.Warning)
			})
			when(s.ExportFormat == model.FormatSchematic, func() {
				ui.Text(c, "旧版数字 ID 无法表示的方块会以石头占位并给出提示。").FontSize(11).TextColor(tk.Warning)
			})
		})
	})
	when(ok, func() { s.ExportOpen = false; s.ExportViaHost(s.ExportFormat) })
}
