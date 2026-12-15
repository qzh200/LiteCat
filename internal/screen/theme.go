package screen

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"litecat/internal/assets"
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/render"
)

var blockIconCache = map[*render.Texture]*ui.Bitmap{}

func blockBitmap(tex *render.Texture) *ui.Bitmap {
	if bm, ok := blockIconCache[tex]; ok {
		return bm
	}
	bm := ui.NewBitmap(tex.Image())
	blockIconCache[tex] = bm
	return bm
}

// textureSwatch shows the block's procedural texture as an icon.
func textureSwatch(c *ui.Context, tk *theme.Tokens, st model.BlockState, size float32) ui.Element {
	if st.IsAir() {
		return ui.Box(c).Size(size, size).Radius(4).Background(tk.FillTertiary).Shrink(0)
	}
	bm := blockBitmap(render.TextureForIcon(st))
	box := ui.Box(c).Size(size, size).Shrink(0).Radius(4).Clip()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(bm, r, ui.FillBox)
		p.Stroke(r, tk.BorderSecondary, 4, 1)
	})
	return box
}

// blockLabel is the concise Chinese display name.
func blockLabel(st model.BlockState) string {
	if st.IsAir() || st.Name == "" {
		return "空气"
	}
	return mcnames.BlockName(st)
}

func statBar(c *ui.Context, tk *theme.Tokens, label, value string, ratio float64) ui.Element {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	col := brandColor(tk)
	return ui.Column(c).Gap(3).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(tk.TextTertiary).SingleLine()
			ui.Spacer(c).Grow(1)
			ui.Text(c, value).FontSize(11.5).FontWeight(600).TextColor(tk.Text).SingleLine()
		})
		ui.Box(c).Height(4).Radius(2).Background(subtleFill(tk)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, subtleFill(tk), 2)
			if ratio > 0 {
				w := r.W * float32(ratio)
				if w < 2 {
					w = 2
				}
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: w, H: r.H}, col, 2)
			}
		})
	})
}

// Visual language: Lobe tokens for controls/text, a slightly cleaner custom
// surface palette for app/card backgrounds and a blue-violet brand accent for
// selection and viewport overlays.

func appBg(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#0c0d11")
	}
	return ui.Hex("#f1f3f7")
}

func cardBg(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#15171d")
	}
	return ui.Hex("#ffffff")
}

func cardBorder(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#262a35")
	}
	return ui.Hex("#e4e8f0")
}

func subtleFill(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.RGBA(255, 255, 255, 0.055)
	}
	return ui.RGBA(15, 23, 42, 0.045)
}

func brandColor(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#8aa8ff")
	}
	return ui.Hex("#4f63e8")
}

func brandSoft(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.RGBA(122, 152, 255, 0.16)
	}
	return ui.RGBA(79, 99, 232, 0.10)
}

func viewportTop(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#151a26")
	}
	return ui.Hex("#f3f6fc")
}

func viewportBottom(tk *theme.Tokens) ui.Color {
	if tk.Dark {
		return ui.Hex("#0b0e15")
	}
	return ui.Hex("#e5ebf5")
}

var (
	iconOnce   sync.Once
	iconSource ui.ImageSource
)

func iconImage(c *ui.Context) ui.Element {
	iconOnce.Do(func() {
		if src, err := ui.DecodeImage(assets.IconPNG); err == nil {
			iconSource = src
		}
	})
	if iconSource == nil {
		return ui.Box(c).Size(28, 28).Radius(8).Background(brandColor(theme.TokensOf(c)))
	}
	return ui.Image(c, iconSource).Size(30, 30).Shrink(0).Fit(ui.Contain)
}

func card(c *ui.Context, tk *theme.Tokens, title string, icon *ui.SVG, content func()) ui.Element {
	col := ui.Column(c).Padding(14).Gap(10).Radius(13).
		Background(cardBg(tk)).Border(1, cardBorder(tk))
	if title != "" {
		col.Children(func() {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
				if icon != nil {
					ui.Icon(c, icon).FontSize(15).TextColor(tk.TextSecondary).Shrink(0)
				}
				ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(tk.Text).SingleLine()
			})
		})
	}
	if content != nil {
		col.Children(content)
	}
	return col
}

func pill(c *ui.Context, text string, bg, fg ui.Color) ui.Element {
	return ui.Row(c).Padding(3, 8).Radius(999).Background(bg).AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
		})
}

func formatPill(c *ui.Context, tk *theme.Tokens, f model.Format) ui.Element {
	return pill(c, f.Ext(), brandSoft(tk), brandColor(tk))
}

func colorSwatch(c *ui.Context, tk *theme.Tokens, col render.RGBA, size float32) ui.Element {
	if col.A == 0 {
		col = render.StateColor(model.BlockState{Name: "minecraft:stone"})
	}
	radius := size * 0.26
	if radius > 7 {
		radius = 7
	}
	return ui.Box(c).Size(size, size).Radius(radius).Shrink(0).
		Background(ui.RGBA(col.R, col.G, col.B, 1)).
		Border(1, tk.BorderSecondary)
}

func iconTextButton(c *ui.Context, svg *ui.SVG, label string, variant action.ButtonVariant, size theme.Size) ui.Element {
	b := action.StyleButton(c, ui.ButtonBase(c), "", action.ButtonProps{Variant: variant, Size: size})
	b.Label(label).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if svg != nil {
				ui.Icon(c, svg).FontSize(14)
			}
			ui.Text(c, label).FontSize(13).FontWeight(500)
		})
	})
	return b
}

func miniStat(c *ui.Context, tk *theme.Tokens, value, label string) ui.Element {
	return ui.Column(c).Grow(1).Basis(0).Gap(2).Padding(8, 9).Radius(9).
		Background(subtleFill(tk)).Children(func() {
		ui.Text(c, value).FontSize(15).FontWeight(650).TextColor(tk.Text).SingleLine()
		ui.Text(c, label).FontSize(10.5).TextColor(tk.TextTertiary).SingleLine()
	})
}

func dividerLine(c *ui.Context, tk *theme.Tokens) ui.Element {
	return ui.Box(c).Height(1).Background(cardBorder(tk)).Shrink(0)
}

func verticalDivider(c *ui.Context, tk *theme.Tokens) ui.Element {
	return ui.Box(c).Width(1).Height(20).Background(cardBorder(tk)).Margin(2, 4).Shrink(0)
}

// shortBlockPath strips the default minecraft namespace for display.
func shortBlockPath(name string) string {
	if name == "" {
		return "unknown"
	}
	return strings.TrimPrefix(name, "minecraft:")
}

func shortState(st model.BlockState) string {
	base := shortBlockPath(st.Name)
	if len(st.Props) == 0 {
		return base
	}
	keys := model.SortedKeys(st.Props)
	var sb strings.Builder
	sb.WriteString(base)
	sb.WriteByte('[')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(st.Props[k])
	}
	sb.WriteByte(']')
	return sb.String()
}

func propsText(st model.BlockState) string {
	if len(st.Props) == 0 {
		return ""
	}
	keys := model.SortedKeys(st.Props)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+st.Props[k])
	}
	return strings.Join(parts, ", ")
}

func formatCount(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var sb strings.Builder
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			sb.WriteByte(',')
		}
		sb.WriteRune(ch)
	}
	if neg {
		return "-" + sb.String()
	}
	return sb.String()
}

func truncateRunes(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	if limit <= 1 {
		return string(r[:limit])
	}
	return string(r[:limit-1]) + "…"
}

func mcVersionForDataVersion(dv int32) string {
	versions := map[int32]string{
		1343: "1.12.2",
		1631: "1.13.2",
		1976: "1.14.4",
		2230: "1.15.2",
		2586: "1.16.5",
		2730: "1.17.1",
		3120: "1.18.2",
		3465: "1.20.1",
		3700: "1.20.4",
		3955: "1.21.1",
		4189: "1.21.4",
		4788: "26.1.1",
		4790: "26.1.2",
		4903: "26.2",
	}
	if v, ok := versions[dv]; ok {
		return v
	}
	if dv >= 4903 {
		return fmt.Sprintf("%d (新版本)", dv)
	}
	return fmt.Sprintf("%d", dv)
}
