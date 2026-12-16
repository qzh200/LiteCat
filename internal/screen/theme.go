package screen

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/assets"
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/modres"
	"litecat/internal/render"
	"strconv"
	"strings"
)

var blockIconCache = map[*render.Texture]*ui.Bitmap{}
var entityIconCache = map[string]*ui.Bitmap{}

func swatchBox(c *ui.Context, tk *theme.Tokens, bm *ui.Bitmap, size float32) ui.Element {
	box := ui.Box(c).Size(size, size).Shrink(0).Radius(4).Clip().Background(subtleFill(tk))
	box.Draw(func(p *ui.Painter, r ui.Rect) { p.Image(bm, r, ui.FillBox); p.Stroke(r, tk.BorderSecondary, 4, 1) })
	return box
}
func entitySwatch(c *ui.Context, tk *theme.Tokens, id string, size float32) ui.Element {
	img := modres.EntityIcon(id)
	if img == nil {
		ph := ui.Column(c).Size(size, size).Shrink(0).Radius(4).Background(subtleFill(tk)).AlignItems(ui.Center).Justify(ui.Center)
		ph.Children(func() { ui.Icon(c, lucide.Ghost()).FontSize(size * 0.72).TextColor(tk.TextTertiary) })
		return ph
	}
	key := strconv.FormatUint(modres.Generation(), 10) + ":" + strconv.FormatUint(modres.VanillaGeneration(), 10) + ":" + id
	bm := entityIconCache[key]
	when(bm == nil, func() { bm = ui.NewBitmap(img); entityIconCache[key] = bm })
	return swatchBox(c, tk, bm, size)
}
func selectRow(c *ui.Context, tk *theme.Tokens, label, key string, selected bool) ui.Element {
	btn := ui.ButtonBase(c).Label(label).Key(key).Row().AlignSelf(ui.Stretch).Gap(8).Padding(5, 7).Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	mount(when(selected, func() { btn.Background(brandSoft(tk)).Border(1, brandColor(tk).Alpha(0.55)) }), when(!selected && btn.Hovered(), func() { btn.Background(subtleFill(tk)) }))
	return btn
}
func rowLabels(c *ui.Context, tk *theme.Tokens, title, sub string) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(0).Children(func() {
		mount(ui.Text(c, truncateRunes(title, 22)).FontSize(12.5).FontWeight(550).TextColor(tk.Text).SingleLine(), ui.Text(c, truncateRunes(sub, 28)).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine())
	})
}
func actionButton(c *ui.Context, svg *ui.SVG, props action.ActionIconProps, disabled bool, onClick func()) {
	b := action.ActionIcon(c, svg, props)
	mount(when(disabled, func() { b = b.Disabled(true) }), when(b.Clicked(), onClick))
}
func textureSwatch(c *ui.Context, tk *theme.Tokens, st model.BlockState, size float32) ui.Element {
	if st.IsAir() {
		return ui.Box(c).Size(size, size).Radius(4).Background(tk.FillTertiary).Shrink(0)
	}
	tex := render.TextureForIcon(st)
	bm := blockIconCache[tex]
	when(bm == nil, func() { bm = ui.NewBitmap(tex.Image()); blockIconCache[tex] = bm })
	return swatchBox(c, tk, bm, size)
}
func blockLabel(st model.BlockState) string {
	return choose(st.IsAir() || st.Name == "", "空气", mcnames.BlockName(st))
}
func blockDisplayLabel(st model.BlockState) string {
	return blockLabel(st) + choose(propsText(st) != "", " ["+propsText(st)+"]", "")
}
func pick(tk *theme.Tokens, dark, light ui.Color) ui.Color { return choose(tk.Dark, dark, light) }
func appBg(tk *theme.Tokens) ui.Color                      { return pick(tk, ui.Hex("#0c0d11"), ui.Hex("#f1f3f7")) }
func cardBg(tk *theme.Tokens) ui.Color                     { return pick(tk, ui.Hex("#15171d"), ui.Hex("#ffffff")) }
func cardBorder(tk *theme.Tokens) ui.Color                 { return pick(tk, ui.Hex("#262a35"), ui.Hex("#e4e8f0")) }
func brandColor(tk *theme.Tokens) ui.Color                 { return pick(tk, ui.Hex("#8aa8ff"), ui.Hex("#4f63e8")) }
func viewportTop(tk *theme.Tokens) ui.Color                { return pick(tk, ui.Hex("#151a26"), ui.Hex("#f3f6fc")) }
func viewportBottom(tk *theme.Tokens) ui.Color             { return pick(tk, ui.Hex("#0b0e15"), ui.Hex("#e5ebf5")) }
func subtleFill(tk *theme.Tokens) ui.Color {
	return pick(tk, ui.RGBA(255, 255, 255, 0.055), ui.RGBA(15, 23, 42, 0.045))
}
func brandSoft(tk *theme.Tokens) ui.Color {
	return pick(tk, ui.RGBA(122, 152, 255, 0.16), ui.RGBA(79, 99, 232, 0.10))
}

var iconSource, _ = ui.DecodeImage(assets.IconPNG)

func iconImage(c *ui.Context) ui.Element {
	if iconSource == nil {
		return ui.Box(c).Size(28, 28).Radius(8).Background(brandColor(theme.TokensOf(c)))
	}
	return ui.Image(c, iconSource).Size(30, 30).Shrink(0).Fit(ui.Contain)
}
func card(c *ui.Context, tk *theme.Tokens, title string, icon *ui.SVG, content func()) ui.Element {
	col := ui.Column(c).Padding(14).Gap(10).Radius(13).Background(cardBg(tk)).Border(1, cardBorder(tk))
	if title != "" {
		col.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				mount(when(icon != nil, func() { ui.Icon(c, icon).FontSize(15).TextColor(tk.TextSecondary).Shrink(0) }), ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine())
			})
		})
	}
	when(content != nil, func() { col.Children(content) })
	return col
}
func pill(c *ui.Context, text string, bg, fg ui.Color) ui.Element {
	return ui.Row(c).Padding(3, 8).Radius(999).Background(bg).AlignItems(ui.Center).Children(func() { ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg).SingleLine() })
}
func formatPill(c *ui.Context, tk *theme.Tokens, f model.Format) ui.Element {
	return pill(c, f.Ext(), brandSoft(tk), brandColor(tk))
}
func iconTextButton(c *ui.Context, svg *ui.SVG, label string, variant action.ButtonVariant, size theme.Size) ui.Element {
	b := action.StyleButton(c, ui.ButtonBase(c), "", action.ButtonProps{Variant: variant, Size: size})
	b.Label(label).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			mount(when(svg != nil, func() { ui.Icon(c, svg).FontSize(14) }), ui.Text(c, label).FontSize(13).FontWeight(500))
		})
	})
	return b
}
func miniStat(c *ui.Context, tk *theme.Tokens, value, label string) ui.Element {
	return ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(8, 9).Radius(9).Background(subtleFill(tk)).Children(func() {
		mount(ui.Text(c, value).FontSize(15).FontWeight(650).TextColor(tk.Text).SingleLine(), ui.Text(c, label).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine())
	})
}
func dividerLine(c *ui.Context, tk *theme.Tokens) ui.Element {
	return ui.Box(c).Height(1).Background(cardBorder(tk)).Shrink(0)
}
func verticalDivider(c *ui.Context, tk *theme.Tokens) ui.Element {
	return ui.Box(c).Width(1).Height(20).Background(cardBorder(tk)).Margin(2, 4).Shrink(0)
}
func stateProps(st model.BlockState, sep string) string {
	keys := model.SortedKeys(st.Props)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + st.Props[k]
	}
	return strings.Join(parts, sep)
}
func propsText(st model.BlockState) string {
	return choose(len(st.Props) == 0, "", stateProps(st, ", "))
}
func formatCount(n int64) string {
	sign := ""
	when(n < 0, func() { sign, n = "-", -n })
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}
func truncateRunes(s string, limit int) string {
	r := []rune(s)
	res := choose(len(r) <= limit, s, string(r[:min(len(r), max(0, choose(limit > 1, limit-1, limit)))])+choose(limit > 1, "…", ""))
	return choose(limit <= 0, "", res)
}

var mcVersions = map[int32]string{
	1343: "1.12.2", 1631: "1.13.2", 1976: "1.14.4", 2230: "1.15.2", 2586: "1.16.5",
	2730: "1.17.1", 3120: "1.18.2", 3465: "1.20.1", 3700: "1.20.4", 3955: "1.21.1",
	4189: "1.21.4", 4788: "26.1.1", 4790: "26.1.2", 4903: "26.2",
}

func mcVersionForDataVersion(dv int32) string {
	return choose(mcVersions[dv] != "", mcVersions[dv], choose(dv >= 4903, fmt.Sprintf("%d (新版本)", dv), fmt.Sprintf("%d", dv)))
}
