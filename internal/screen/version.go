package screen

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/gamedata"
	"litecat/internal/modres"
	"litecat/internal/render"
)

type versionEvent struct {
	kind     string
	versions []gamedata.VersionInfo
	source   gamedata.Source
	version  string
	progress gamedata.Progress
	err      error
}

// UseVersionManager swaps in the version manager, restores the persisted
// selection and reloads the block catalog.
func (s *State) UseVersionManager(m *gamedata.Manager) {
	s.Versions = m
	if s.versionEvents == nil {
		s.versionEvents = make(chan versionEvent, 128)
	}
	s.versionInstalled = nil
	s.versionManifest = nil
	s.versionPick, s.versionStatus = "", ""
	s.versionBusy, s.versionFetching = false, false
	s.versionSource = string(gamedata.SourceMirror)
	s.Version = ""
	s.paletteBlocks, s.paletteKey = nil, ""
	if modres.VanillaStore() != nil {
		modres.SetVanillaStore(nil)
	}
	s.invalidateScene()
	if m == nil {
		return
	}
	s.versionInstalled = m.Installed()
	if cur := m.Current(); cur != "" {
		if err := s.selectVersion(cur); err != nil {
			s.versionStatus = "载入版本失败：" + err.Error()
		}
	}
	if s.Version == "" {
		s.versionPick = ""
	}
}

// selectVersion switches the active vanilla asset folder (empty = embedded).
func (s *State) selectVersion(version string) error {
	if version == "" {
		if modres.VanillaStore() != nil {
			modres.SetVanillaStore(nil)
		}
		if s.Versions != nil {
			_ = s.Versions.SetCurrent("")
			s.versionInstalled = s.Versions.Installed()
		}
		s.Version = ""
	} else {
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
		modres.SetVanillaStore(store)
		_ = s.Versions.SetCurrent(version)
		s.versionInstalled = s.Versions.Installed()
		s.Version = version
	}
	s.versionPick = version
	s.paletteBlocks, s.paletteKey = nil, ""
	blockIconCache = map[*render.Texture]*ui.Bitmap{}
	s.invalidateScene()
	s.needsFrame = true
	return nil
}

func (s *State) applyVersionPick() {
	pick := strings.TrimSpace(s.versionPick)
	switch {
	case pick == "":
		if err := s.selectVersion(""); err != nil {
			s.versionStatus = "切换失败：" + err.Error()
			s.versionPick = s.Version
		}
	case s.Versions != nil && s.Versions.IsInstalled(pick):
		if pick != s.Version {
			if err := s.selectVersion(pick); err != nil {
				s.versionStatus = "切换失败：" + err.Error()
				s.toast("版本载入失败", err.Error(), feedback.ToastError)
				s.versionPick = s.Version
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
	s.versionFetching = true
	s.versionStatus = "正在获取版本列表…"
	s.needsFrame = true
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
		if v.Type == "release" {
			opts = append(opts, field.SelectOption{Value: v.ID, Label: v.ID})
		}
	}
	if len(opts) == 0 {
		for _, v := range versions {
			if strings.TrimSpace(v.ID) != "" {
				opts = append(opts, field.SelectOption{Value: v.ID, Label: v.ID})
			}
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
		s.versionStatus = "请先选择要下载的 Minecraft 版本"
		s.needsFrame = true
		return
	}
	m, ch := s.Versions, s.versionEvents
	s.versionBusy = true
	s.versionStatus = "准备下载 " + version
	s.needsFrame = true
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
			if source == gamedata.SourceMirror {
				other = gamedata.SourceOfficial
			}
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
				s.versionPick = firstRelease(ev.versions)
			}
			s.versionStatus = fmt.Sprintf("已获取 %d 个版本", len(ev.versions))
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
			s.versionStatus = "下载失败：" + ev.err.Error()
			s.toast("下载版本失败", ev.err.Error(), feedback.ToastError)
		} else {
			if s.Versions != nil {
				s.versionInstalled = s.Versions.Installed()
			}
			if err := s.selectVersion(ev.version); err != nil {
				s.versionStatus = "版本已下载但载入失败：" + err.Error()
				s.toast("载入版本失败", err.Error(), feedback.ToastError)
			} else {
				s.versionStatus = fmt.Sprintf("已下载并切换到 %s", ev.version)
				s.toast("版本资源已就绪", ev.version+" · 已载入官方方块", feedback.ToastSuccess)
			}
		}
	}
	s.needsFrame = true
}

// versionControls renders the runtime version picker, download source and
// download action inside the bottom-left block list card.
func (s *State) versionControls(c *ui.Context, tk *theme.Tokens) {
	if s.Versions == nil {
		return
	}
	cur := choose(s.Version != "", s.Version, "内置资源")
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "当前："+cur).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
		ui.Spacer(c).Grow(1)
		when(s.versionBusy, func() { pill(c, "下载中", brandSoft(tk), brandColor(tk)) })
	})
	installed := map[string]bool{}
	opts := []field.SelectOption{{Value: "", Label: "内置资源（默认）"}}
	for _, v := range s.versionInstalled {
		installed[v] = true
		opts = append(opts, field.SelectOption{Value: v, Label: v + "（已安装）"})
	}
	for _, opt := range releaseOptions(s.versionManifest) {
		if !installed[opt.Value] {
			opts = append(opts, opt)
		}
	}
	if s.versionPick != "" && !installed[s.versionPick] {
		foundPick := false
		for _, opt := range opts {
			if opt.Value == s.versionPick {
				foundPick = true
				break
			}
		}
		if !foundPick {
			opts = append(opts, field.SelectOption{Value: s.versionPick, Label: s.versionPick})
		}
	}
	prevPick := s.versionPick
	ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
		field.Select(c, &s.versionPick, field.SelectProps{Options: opts, Size: theme.Small, Variant: field.InputFilled}).Label("Minecraft 版本").Grow(1).Basis(0)
		actionButton(c, lucide.RefreshCw(), action.ActionIconProps{Size: theme.Small, Title: "刷新版本列表"}, s.versionFetching, s.StartVersionFetch)
	})
	if s.versionPick != prevPick {
		s.applyVersionPick()
	}
	srcOpts := []field.SelectOption{
		{Value: string(gamedata.SourceMirror), Label: "镜像源 bangbang93"},
		{Value: string(gamedata.SourceOfficial), Label: "官方源 Mojang"},
	}
	if s.versionSource != string(gamedata.SourceOfficial) {
		s.versionSource = string(gamedata.SourceMirror)
	}
	ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
		field.Select(c, &s.versionSource, field.SelectProps{Options: srcOpts, Size: theme.Small, Variant: field.InputFilled}).Label("下载源").Grow(1).Basis(0)
		canDownload := !s.versionBusy && s.versionPick != "" && !s.Versions.IsInstalled(s.versionPick)
		btn := iconTextButton(c, lucide.Download(), "下载", action.Primary, theme.Small)
		when(!canDownload, func() { btn = btn.Disabled(true) })
		if btn.Clicked() && canDownload {
			src := gamedata.SourceOfficial
			if s.versionSource != string(gamedata.SourceOfficial) {
				src = gamedata.SourceMirror
			}
			s.startVersionInstall(s.versionPick, src)
		}
	})
	status := s.versionStatus
	if status == "" && s.versionPick != "" && !s.Versions.IsInstalled(s.versionPick) && s.versionPick != s.Version {
		status = "点击下载获取 " + s.versionPick + " 官方方块"
	}
	when(status != "", func() {
		ui.Text(c, truncateRunes(status, 44)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
	})
}
