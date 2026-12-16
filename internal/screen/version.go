package screen

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/overlay"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/gamedata"
	"litecat/internal/modres"
	"litecat/internal/render"
	"strings"
	"time"
)

type versionEvent struct {
	kind     string
	versions []gamedata.VersionInfo
	source   gamedata.Source
	version  string
	progress gamedata.Progress
	err      error
}

func (s *State) UseVersionManager(m *gamedata.Manager) {
	s.Versions = m
	when(s.versionEvents == nil, func() { s.versionEvents = make(chan versionEvent, 128) })
	do(func() { s.versionInstalled, s.versionManifest = nil, nil }, func() { s.versionPick, s.versionStatus, s.Version = "", "", "" }, func() { s.versionBusy, s.versionFetching, s.versionMenuOpen = false, false, false }, func() { s.versionSource = string(gamedata.SourceMirror) }, func() { s.paletteItems, s.paletteKey = nil, "" })
	when(modres.VanillaStore() != nil, func() { modres.SetVanillaStore(nil) })
	s.invalidateScene()
	if m == nil {
		return
	}
	s.versionInstalled = m.Installed()
	if cur := m.Current(); cur != "" {
		if err := s.activateVersion(cur); err != nil {
			s.versionStatus = "载入版本失败：" + err.Error()
		}
	}
	s.versionPick = choose(s.Version == "", "", s.versionPick)
}

func (s *State) activateVersion(version string) error {
	if s.Versions == nil {
		return fmt.Errorf("版本管理器未初始化")
	}
	if !s.Versions.IsInstalled(version) {
		return fmt.Errorf("版本 %s 尚未下载", version)
	}
	store, err := modres.LoadOfficialDir(s.Versions.VersionDir(version))
	if err != nil {
		return err
	}
	do(func() { modres.SetVanillaStore(store) }, func() { _ = s.Versions.SetCurrent(version) }, func() { s.versionInstalled = s.Versions.Installed() }, func() { s.Version = version }, func() { s.versionPick = version }, func() { s.paletteItems, s.paletteKey = nil, "" }, func() { blockIconCache = map[*render.Texture]*ui.Bitmap{} }, func() { s.invalidateScene() }, func() { s.needsFrame = true })
	return nil
}
func (s *State) applyVersionPick() {
	pick := strings.TrimSpace(s.versionPick)
	switch {
	case pick == "":
		s.versionStatus = ""
	case s.Versions != nil && s.Versions.IsInstalled(pick):
		if pick != s.Version {
			if err := s.activateVersion(pick); err != nil {
				do(func() { s.versionStatus = "切换失败：" + err.Error() }, func() { s.toast("版本载入失败", err.Error(), feedback.ToastError) }, func() { s.versionPick = s.Version })
			} else {
				s.versionStatus = ""
			}
		}
	default:
		s.versionStatus = "点击下载获取 " + pick + " 的官方方块模型"
	}
	s.needsFrame = true
}
func (s *State) StartVersionFetch() {
	if s == nil || s.Versions == nil || s.versionFetching {
		return
	}
	m, ch := s.Versions, s.versionEvents
	do(func() { s.versionFetching = true }, func() { s.versionStatus = "正在获取版本列表…" }, func() { s.needsFrame = true })
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		versions, source, err := m.Manifest(ctx)
		ch <- versionEvent{kind: "manifest", versions: versions, source: source, err: err}
	}()
}
func releaseOptions(versions []gamedata.VersionInfo) []field.SelectOption {
	opts := make([]field.SelectOption, 0, len(versions))
	for _, v := range versions {
		when(v.Type == "release", func() { opts = append(opts, field.SelectOption{Value: v.ID, Label: v.ID}) })
	}
	if len(opts) == 0 {
		for _, v := range versions {
			when(strings.TrimSpace(v.ID) != "", func() { opts = append(opts, field.SelectOption{Value: v.ID, Label: v.ID}) })
		}
	}
	return opts
}
func firstRelease(versions []gamedata.VersionInfo) string {
	for _, v := range versions {
		if v.Type == "release" {
			return v.ID
		}
	}
	if len(versions) > 0 {
		return versions[0].ID
	}
	return ""
}
func (s *State) startVersionInstall(version string, source gamedata.Source) {
	if s.versionBusy || s.Versions == nil {
		return
	}
	version = strings.TrimSpace(version)
	if version == "" {
		do(func() { s.versionStatus = "请先选择要下载的 Minecraft 版本" }, func() { s.needsFrame = true })
		return
	}
	m, ch := s.Versions, s.versionEvents
	do(func() { s.versionBusy = true }, func() { s.versionStatus = "准备下载 " + version }, func() { s.needsFrame = true })
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		progress := func(p gamedata.Progress) {
			select {
			case ch <- versionEvent{kind: "progress", version: version, progress: p}:
			default:
			}
		}
		err := m.Install(ctx, version, source, progress)
		if err != nil && ctx.Err() == nil {
			other := gamedata.SourceMirror
			when(source == gamedata.SourceMirror, func() { other = gamedata.SourceOfficial })
			if altErr := m.Install(ctx, version, other, progress); altErr == nil {
				ch <- versionEvent{kind: "install", version: version, source: other}
				return
			}
			err = fmt.Errorf("%s失败：%v；%s也失败", source.Label(), err, other.Label())
		}
		ch <- versionEvent{kind: "install", version: version, source: source, err: err}
	}()
}
func (s *State) drainVersionEvents() {
	for s.versionEvents != nil {
		select {
		case ev := <-s.versionEvents:
			s.handleVersionEvent(ev)
		default:
			return
		}
	}
}
func (s *State) handleVersionEvent(ev versionEvent) {
	switch ev.kind {
	case "manifest":
		s.versionFetching = false
		if ev.err != nil {
			s.versionStatus = "在线版本列表获取失败：" + ev.err.Error()
		} else {
			s.versionManifest = ev.versions
			if s.versionPick == "" {
				s.versionPick = choose(firstRelease(ev.versions) != "", firstRelease(ev.versions), "")
			}
			s.versionStatus = ""
		}
	case "progress":
		if !s.versionBusy {
			return
		}
		p := ev.progress
		if p.Total > 0 {
			s.versionStatus = fmt.Sprintf("%s %s · %d%%", p.Phase, ev.version, p.Percent())
		} else {
			s.versionStatus = p.Phase + " " + ev.version
		}
	case "install":
		s.versionBusy = false
		if ev.err != nil {
			do(func() { s.versionStatus = "下载失败：" + ev.err.Error() }, func() { s.toast("下载版本失败", ev.err.Error(), feedback.ToastError) })
		} else {
			when(s.Versions != nil, func() { s.versionInstalled = s.Versions.Installed() })
			if err := s.activateVersion(ev.version); err != nil {
				do(func() { s.versionStatus = "版本已下载但载入失败：" + err.Error() }, func() { s.toast("载入版本失败", err.Error(), feedback.ToastError) })
			} else {
				s.versionStatus = fmt.Sprintf("已下载并切换到 %s", ev.version)
				s.toast("版本资源已就绪", ev.version+" · 已载入官方方块", feedback.ToastSuccess)
			}
		}
	}
	s.needsFrame = true
}

func (s *State) versionControls(c *ui.Context, tk *theme.Tokens) {
	if s.Versions == nil {
		return
	}
	cur := choose(s.Version != "", s.Version, "未加载方块模型")
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		mount(ui.Text(c, "当前："+cur).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine(), ui.Spacer(c).Grow(1), when(s.versionBusy, func() { pill(c, "下载中", brandSoft(tk), brandColor(tk)) }))
	})
	installed := map[string]bool{}
	opts := make([]field.SelectOption, 0, len(s.versionInstalled)+len(s.versionManifest))
	for _, v := range s.versionInstalled {
		do(func() { installed[v] = true }, func() { opts = append(opts, field.SelectOption{Value: v, Label: v}) })
	}
	seenOpt := map[string]bool{}
	for _, v := range s.versionInstalled {
		seenOpt[v] = true
	}
	for _, opt := range releaseOptions(s.versionManifest) {
		when(!seenOpt[opt.Value], func() { seenOpt[opt.Value] = true; opts = append(opts, opt) })
	}
	if s.versionPick != "" && !seenOpt[s.versionPick] {
		opts = append(opts, field.SelectOption{Value: s.versionPick, Label: s.versionPick})
	}
	ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
		triggerLabel := choose(strings.TrimSpace(s.versionPick) != "", s.versionPick, "选择 Minecraft 版本")
		trigger := ui.ButtonBase(c).Label(triggerLabel).Key("version-picker").Row().Grow(1).Basis(0).MinHeight(26).Padding(0, 8).Gap(6).Radius(tk.BorderRadiusSM).AlignItems(ui.Center).Background(subtleFill(tk)).Border(1, cardBorder(tk)).Cursor(ui.CursorPointer)
		trigger.Children(func() {
			mount(ui.Text(c, triggerLabel).FontSize(12).Grow(1).Basis(0).MinWidth(0).TextColor(tk.Text).SingleLine(), ui.Icon(c, lucide.ChevronDown()).FontSize(14).TextColor(tk.TextSecondary).Shrink(0))
		})
		menuWidth := choose(trigger.Bounds().W < 120, 190, trigger.Bounds().W)
		overlay.Popover(c, trigger, &s.versionMenuOpen, overlay.PopoverProps{Placement: overlay.Right}, func() {
			if len(opts) == 0 {
				ui.Text(c, choose(s.versionFetching, "正在获取版本列表…", "暂无可用版本")).FontSize(12).TextColor(tk.TextTertiary).Padding(6, 8)
				return
			}
			rowH := float32(30) * float32(min(len(opts), 7))
			scroll := layout.ScrollArea(c, layout.ScrollAreaProps{Direction: layout.Vertical}, func() {
				ui.Column(c).Gap(2).Children(func() {
					for _, opt := range opts {
						isPick := opt.Value == s.versionPick
						isCurrent := opt.Value == s.Version
						item := ui.ButtonBase(c).Label(opt.Value).Key("version-opt-"+opt.Value).Row().AlignSelf(ui.Stretch).Gap(6).Padding(4, 7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						mount(when(isCurrent, func() { item.Background(brandSoft(tk)) }), when(!isCurrent && item.Hovered(), func() { item.Background(subtleFill(tk)) }))
						item.Children(func() {
							mount(ui.Text(c, opt.Label).FontSize(12.5).FontWeight(choose(isPick, 600, 500)).Grow(1).Basis(0).MinWidth(0).TextColor(choose(isPick, brandColor(tk), tk.Text)).SingleLine(), when(isCurrent, func() { pill(c, "当前", brandSoft(tk), brandColor(tk)) }), when(!isCurrent && installed[opt.Value], func() { pill(c, "已安装", subtleFill(tk), tk.TextTertiary) }))
						})
						when(item.Clicked(), func() { s.versionPick, s.versionMenuOpen = opt.Value, false; s.applyVersionPick(); s.needsFrame = true })
					}
				})
			})
			scroll.Width(menuWidth).Height(rowH)
		})
		actionButton(c, lucide.RefreshCw(), action.ActionIconProps{Size: theme.Small, Title: "刷新版本列表"}, s.versionFetching, s.StartVersionFetch)
	})
	srcOpts := []field.SelectOption{{Value: string(gamedata.SourceMirror), Label: "镜像源 bangbang93"}, {Value: string(gamedata.SourceOfficial), Label: "官方源 Mojang"}}
	s.versionSource = choose(s.versionSource == string(gamedata.SourceOfficial), s.versionSource, string(gamedata.SourceMirror))
	ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
		field.Select(c, &s.versionSource, field.SelectProps{Options: srcOpts, Size: theme.Small, Variant: field.InputFilled}).Label("下载源").Grow(1).Basis(0)
		canDownload := !s.versionBusy && s.versionPick != "" && !s.Versions.IsInstalled(s.versionPick)
		btn := iconTextButton(c, lucide.Download(), "下载", action.Primary, theme.Small)
		when(!canDownload, func() { btn = btn.Disabled(true) })
		if btn.Clicked() && canDownload {
			s.startVersionInstall(s.versionPick, choose(s.versionSource == string(gamedata.SourceOfficial), gamedata.SourceOfficial, gamedata.SourceMirror))
		}
	})
	status := s.versionStatus
	mount(when(status == "" && s.versionPick != "" && !s.Versions.IsInstalled(s.versionPick) && s.versionPick != s.Version, func() { status = "点击下载获取 " + s.versionPick + " 官方方块" }), when(status != "", func() { ui.Text(c, truncateRunes(status, 44)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine() }))
}
