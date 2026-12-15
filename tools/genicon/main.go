// Command genicon renders the LiteCat app icon at all Windows sizes and writes
// internal/assets/icon.png, internal/assets/icon.ico and the COFF resource
// object cmd/litecat/rsrc_windows_amd64.syso (RT_ICON + RT_GROUP_ICON).
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"

	"golang.org/x/image/vector"
)

const master = 1024

type pt struct{ x, y float32 }

func main() {
	src := render()
	sizes := []int{256, 128, 64, 48, 32, 24, 16}
	imgs := make([]*image.RGBA, len(sizes))
	for i, s := range sizes {
		imgs[i] = resize(src, s, s)
	}

	writePNG(filepath.Join("internal", "assets", "icon.png"), imgs[0], 256)

	var ico bytes.Buffer
	writeICO(&ico, sizes, imgs)
	must(os.WriteFile(filepath.Join("internal", "assets", "icon.ico"), ico.Bytes(), 0o644))

	var pngs [][]byte
	for _, im := range imgs {
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			panic(err)
		}
		pngs = append(pngs, b.Bytes())
	}
	syso := buildSyso(sizes, pngs)
	must(os.WriteFile(filepath.Join("cmd", "litecat", "rsrc_windows_amd64.syso"), syso, 0o644))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func hex(s string) color.RGBA {
	var r, g, b uint8
	if len(s) == 7 && s[0] == '#' {
		for i, dst := range []*uint8{&r, &g, &b} {
			var v uint8
			for _, c := range []byte(s[1+i*2 : 3+i*2]) {
				v *= 16
				switch {
				case c >= '0' && c <= '9':
					v += c - '0'
				case c >= 'a' && c <= 'f':
					v += c - 'a' + 10
				case c >= 'A' && c <= 'F':
					v += c - 'A' + 10
				}
			}
			*dst = v
		}
	}
	return color.RGBA{r, g, b, 255}
}

func withAlpha(c color.RGBA, a uint8) color.RGBA {
	return color.RGBA{c.R, c.G, c.B, a}
}

func mix(a, b color.RGBA, t float32) color.RGBA {
	return color.RGBA{
		uint8(float32(a.R) + (float32(b.R)-float32(a.R))*t),
		uint8(float32(a.G) + (float32(b.G)-float32(a.G))*t),
		uint8(float32(a.B) + (float32(b.B)-float32(a.B))*t),
		255,
	}
}

// newRaster starts a path at the master resolution.
func newRaster() *vector.Rasterizer { return vector.NewRasterizer(master, master) }

func (p pt) scaled(s float32) (float32, float32) { return p.x * s, p.y * s }

func fillPoly(dst *image.RGBA, pts []pt, col color.RGBA) {
	r := newRaster()
	x, y := pts[0].scaled(1)
	r.MoveTo(x, y)
	for _, q := range pts[1:] {
		r.LineTo(q.x, q.y)
	}
	r.ClosePath()
	r.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
}

func fillCircle(dst *image.RGBA, cx, cy, rad float32, col color.RGBA) {
	r := newRaster()
	const n = 48
	for i := range n {
		a := float32(i) / n * 2 * math.Pi
		x, y := cx+rad*float32(math.Cos(float64(a))), cy+rad*float32(math.Sin(float64(a)))
		if i == 0 {
			r.MoveTo(x, y)
		} else {
			r.LineTo(x, y)
		}
	}
	r.ClosePath()
	r.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
}

func fillRoundRect(dst *image.RGBA, x, y, w, h, rad float32, col color.RGBA) {
	r := newRaster()
	pathRoundRect(r, x, y, w, h, rad)
	r.Draw(dst, dst.Bounds(), image.NewUniform(col), image.Point{})
}

func pathRoundRect(r *vector.Rasterizer, x, y, w, h, rad float32) {
	const seg = 16
	corners := [4]struct {
		cx, cy float32
		a0     float64
	}{
		{x + w - rad, y + rad, -math.Pi / 2},
		{x + w - rad, y + h - rad, 0},
		{x + rad, y + h - rad, math.Pi / 2},
		{x + rad, y + rad, math.Pi},
	}
	first := true
	for _, c := range corners {
		for i := range seg + 1 {
			a := c.a0 + float64(i)/seg*math.Pi/2
			px := c.cx + rad*float32(math.Cos(a))
			py := c.cy + rad*float32(math.Sin(a))
			if first {
				r.MoveTo(px, py)
				first = false
			} else {
				r.LineTo(px, py)
			}
		}
	}
	r.ClosePath()
}

func strokePoly(dst *image.RGBA, pts []pt, closed bool, width float32, col color.RGBA) {
	n := len(pts)
	seg := n
	if !closed {
		seg = n - 1
	}
	half := width / 2
	for i := range seg {
		a, b := pts[i], pts[(i+1)%n]
		dx, dy := b.x-a.x, b.y-a.y
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l == 0 {
			continue
		}
		nx, ny := -dy/l*half, dx/l*half
		fillPoly(dst, []pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}, col)
		fillCircle(dst, a.x, a.y, half, col)
	}
	if !closed && n > 0 {
		fillCircle(dst, pts[n-1].x, pts[n-1].y, half, col)
	}
}

func render() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, master, master))

	// Rounded-square blue background with a diagonal gradient and soft glow.
	const inset, radius = 40, 228
	r := newRaster()
	pathRoundRect(r, inset, inset, master-2*inset, master-2*inset, radius)
	r.DrawOp = draw.Src
	mask := image.NewAlpha(img.Bounds())
	r.Draw(mask, mask.Bounds(), image.NewUniform(color.Opaque), image.Point{})
	bgTop, bgBottom := hex("#5b8bff"), hex("#2f55e0")
	for y := range master {
		for x := range master {
			m := mask.AlphaAt(x, y).A
			if m == 0 {
				continue
			}
			t := (float32(x+y) / (2 * (master - 2*inset))) - float32(inset)/(master-2*inset)
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			c := mix(bgTop, bgBottom, t)
			// Soft highlight behind the cube.
			d := float32(math.Hypot(float64(x-390), float64(y-300)))
			if d < 560 {
				k := (1 - d/560) * 0.18
				c.R = uint8(float32(c.R) + (255-float32(c.R))*k)
				c.G = uint8(float32(c.G) + (255-float32(c.G))*k)
				c.B = uint8(float32(c.B) + (255-float32(c.B))*k)
			}
			img.SetRGBA(x, y, color.RGBA{c.R, c.G, c.B, m})
		}
	}

	outline := hex("#2c3042")
	cream := hex("#f8f2e4")
	pink := hex("#f4a3b6")

	// Cat ears (drawn before the cube so their bases tuck behind the top face).
	leftEar := []pt{{300, 420}, {330, 185}, {470, 326}}
	rightEar := []pt{{724, 420}, {694, 185}, {554, 326}}
	for _, ear := range [][]pt{leftEar, rightEar} {
		fillPoly(img, ear, cream)
		strokePoly(img, ear, true, 20, outline)
	}
	fillPoly(img, []pt{{342, 340}, {350, 222}, {410, 308}}, pink)
	fillPoly(img, []pt{{682, 340}, {674, 222}, {614, 308}}, pink)

	// Isometric cube (cat head / block).
	top := []pt{{512, 286}, {792, 441}, {512, 596}, {232, 441}}
	left := []pt{{232, 441}, {512, 596}, {512, 858}, {232, 703}}
	right := []pt{{512, 596}, {792, 441}, {792, 703}, {512, 858}}
	fillPoly(img, left, hex("#e9dabf"))
	fillPoly(img, right, hex("#d6c4a4"))
	fillPoly(img, top, hex("#fbf6ea"))

	// Face on the top face: two dark eyes and a pink nose.
	eye := hex("#2a2e3b")
	fillRoundRect(img, 405, 412, 46, 62, 12, eye)
	fillRoundRect(img, 573, 412, 46, 62, 12, eye)
	fillCircle(img, 417, 425, 7, withAlpha(hex("#ffffff"), 235))
	fillCircle(img, 585, 425, 7, withAlpha(hex("#ffffff"), 235))
	fillPoly(img, []pt{{484, 470}, {540, 470}, {512, 506}}, hex("#f08fa8"))

	// Cube silhouette + inner edges.
	silhouette := []pt{{512, 286}, {792, 441}, {792, 703}, {512, 858}, {232, 703}, {232, 441}}
	strokePoly(img, silhouette, true, 20, outline)
	inner := withAlpha(hex("#b5a17f"), 190)
	strokePoly(img, []pt{{512, 596}, {512, 858}}, false, 10, inner)
	strokePoly(img, []pt{{232, 441}, {512, 596}, {792, 441}}, false, 10, inner)

	return img
}

// resize area-averages src (premultiplied RGBA) into w×h.
func resize(src *image.RGBA, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sw := float64(src.Bounds().Dx())
	sh := float64(src.Bounds().Dy())
	sx, sy := sw/float64(w), sh/float64(h)
	for y := range h {
		y0, y1 := float64(y)*sy, float64(y+1)*sy
		iy0, iy1 := int(math.Floor(y0)), int(math.Ceil(y1))
		for x := range w {
			x0, x1 := float64(x)*sx, float64(x+1)*sx
			ix0, ix1 := int(math.Floor(x0)), int(math.Ceil(x1))
			var r, g, b, a, total float64
			for iy := iy0; iy < iy1; iy++ {
				wy := math.Min(y1, float64(iy+1)) - math.Max(y0, float64(iy))
				if wy <= 0 {
					continue
				}
				for ix := ix0; ix < ix1; ix++ {
					wx := math.Min(x1, float64(ix+1)) - math.Max(x0, float64(ix))
					if wx <= 0 {
						continue
					}
					wt := wx * wy
					c := src.RGBAAt(ix, iy)
					r += float64(c.R) * wt
					g += float64(c.G) * wt
					b += float64(c.B) * wt
					a += float64(c.A) * wt
					total += wt
				}
			}
			if total == 0 {
				continue
			}
			dst.SetRGBA(x, y, color.RGBA{
				uint8(math.Round(r / total)),
				uint8(math.Round(g / total)),
				uint8(math.Round(b / total)),
				uint8(math.Round(a / total)),
			})
		}
	}
	return dst
}

func writePNG(path string, img image.Image, _ int) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	must(os.WriteFile(path, b.Bytes(), 0o644))
}

func writeICO(w *bytes.Buffer, sizes []int, imgs []*image.RGBA) {
	// ICONDIR
	binary.Write(w, binary.LittleEndian, uint16(0))
	binary.Write(w, binary.LittleEndian, uint16(1))
	binary.Write(w, binary.LittleEndian, uint16(len(imgs)))
	offset := 6 + 16*len(imgs)
	var blobs [][]byte
	for _, im := range imgs {
		// PNG for the 256px entry, classic DIB for the rest so every shell
		// (including GDI+) can decode the file.
		if im.Bounds().Dx() == 256 {
			var b bytes.Buffer
			if err := png.Encode(&b, im); err != nil {
				panic(err)
			}
			blobs = append(blobs, b.Bytes())
		} else {
			blobs = append(blobs, dibForICO(im))
		}
	}
	for i, s := range sizes {
		dim := byte(s)
		if s == 256 {
			dim = 0
		}
		w.WriteByte(dim) // width
		w.WriteByte(dim) // height
		w.WriteByte(0)   // colors
		w.WriteByte(0)   // reserved
		binary.Write(w, binary.LittleEndian, uint16(1))
		binary.Write(w, binary.LittleEndian, uint16(32))
		binary.Write(w, binary.LittleEndian, uint32(len(blobs[i])))
		binary.Write(w, binary.LittleEndian, uint32(offset))
		offset += len(blobs[i])
	}
	for _, b := range blobs {
		w.Write(b)
	}
}

// dibForICO encodes img as a 32-bit bottom-up BITMAPINFOHEADER + XOR RGBA +
// 1bpp AND mask, the standard pre-Vista ICO entry format.
func dibForICO(im *image.RGBA) []byte {
	w, h := im.Bounds().Dx(), im.Bounds().Dy()
	andRow := ((w + 31) / 32) * 4
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, uint32(40))             // biSize
	binary.Write(&b, binary.LittleEndian, int32(w))               // biWidth
	binary.Write(&b, binary.LittleEndian, int32(h*2))             // biHeight (XOR + AND)
	binary.Write(&b, binary.LittleEndian, uint16(1))              // biPlanes
	binary.Write(&b, binary.LittleEndian, uint16(32))             // biBitCount
	binary.Write(&b, binary.LittleEndian, uint32(0))              // biCompression
	binary.Write(&b, binary.LittleEndian, uint32(w*h*4+h*andRow)) // biSizeImage
	binary.Write(&b, binary.LittleEndian, int32(0))               // biXPelsPerMeter
	binary.Write(&b, binary.LittleEndian, int32(0))               // biYPelsPerMeter
	binary.Write(&b, binary.LittleEndian, uint32(0))              // biClrUsed
	binary.Write(&b, binary.LittleEndian, uint32(0))              // biClrImportant
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := im.RGBAAt(x, y)
			r, g, bl, a := c.R, c.G, c.B, c.A
			if a > 0 && a < 255 {
				r = uint8(math.Min(255, math.Round(float64(r)*255/float64(a))))
				g = uint8(math.Min(255, math.Round(float64(g)*255/float64(a))))
				bl = uint8(math.Min(255, math.Round(float64(bl)*255/float64(a))))
			}
			b.Write([]byte{bl, g, r, a})
		}
	}
	row := make([]byte, andRow)
	for y := h - 1; y >= 0; y-- {
		clear(row)
		for x := range w {
			if im.RGBAAt(x, y).A == 0 {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		b.Write(row)
	}
	return b.Bytes()
}

// buildSyso builds a COFF object holding one .rsrc section with RT_ICON (3)
// entries 1..N and RT_GROUP_ICON (14) entry 1. Data entries carry an
// IMAGE_REL_AMD64_ADDR32NB relocation against the .rsrc section symbol so the
// Go linker rebases their offsets into the final PE resource directory.
func buildSyso(sizes []int, pngs [][]byte) []byte {
	n := len(pngs)
	// GRPICONDIR
	var grp bytes.Buffer
	binary.Write(&grp, binary.LittleEndian, uint16(0))
	binary.Write(&grp, binary.LittleEndian, uint16(1))
	binary.Write(&grp, binary.LittleEndian, uint16(n))
	for i, s := range sizes {
		dim := byte(s)
		if s == 256 {
			dim = 0
		}
		grp.WriteByte(dim)
		grp.WriteByte(dim)
		grp.WriteByte(0)
		grp.WriteByte(0)
		binary.Write(&grp, binary.LittleEndian, uint16(1))
		binary.Write(&grp, binary.LittleEndian, uint16(32))
		binary.Write(&grp, binary.LittleEndian, uint32(len(pngs[i])))
		binary.Write(&grp, binary.LittleEndian, uint16(i+1))
	}

	// Section layout:
	//  0                                root dir
	//  root+...                         type dir RT_ICON
	//                                   type dir RT_GROUP_ICON
	//                                   name dirs (icon 1..n, group 1)
	//                                   data entries (icon 1..n, group)
	//                                   blobs (4-byte aligned)
	rootSize := 16 + 2*8
	iconTypeDirOff := rootSize
	iconTypeDirSize := 16 + n*8
	groupTypeDirOff := iconTypeDirOff + iconTypeDirSize
	groupTypeDirSize := 16 + 1*8
	nameDirsOff := groupTypeDirOff + groupTypeDirSize
	nameDirSize := 16 + 1*8
	nameDir := func(i int) int { return nameDirsOff + i*nameDirSize } // 0..n-1 icons, n group
	dataEntriesOff := nameDirsOff + (n+1)*nameDirSize
	dataEntriesSize := (n + 1) * 16

	blobOff := make([]int, n+1)
	cur := dataEntriesOff + dataEntriesSize
	blobs := append(append([][]byte{}, pngs...), grp.Bytes())
	for i, b := range blobs {
		cur = (cur + 3) &^ 3
		blobOff[i] = cur
		cur += len(b)
	}
	rsrc := make([]byte, cur)

	dirHeader := func(off, count int) {
		binary.LittleEndian.PutUint16(rsrc[off+12:], 0)
		binary.LittleEndian.PutUint16(rsrc[off+14:], uint16(count))
	}
	dirEntry := func(off int, id uint32, target int, isDir bool) {
		binary.LittleEndian.PutUint32(rsrc[off:], id)
		v := uint32(target)
		if isDir {
			v |= 0x80000000
		}
		binary.LittleEndian.PutUint32(rsrc[off+4:], v)
	}
	// repos of OffsetToData fields that need a relocation
	relocOffs := make([]int, 0, n+1)
	dataEntry := func(idx, blobIdx int) {
		off := dataEntriesOff + idx*16
		binary.LittleEndian.PutUint32(rsrc[off:], uint32(blobOff[blobIdx]))
		binary.LittleEndian.PutUint32(rsrc[off+4:], uint32(len(blobs[blobIdx])))
		binary.LittleEndian.PutUint32(rsrc[off+8:], 0)
		binary.LittleEndian.PutUint32(rsrc[off+12:], 0)
		relocOffs = append(relocOffs, off)
	}

	// Root: RT_ICON=3, RT_GROUP_ICON=14.
	dirHeader(0, 2)
	dirEntry(16, 3, iconTypeDirOff, true)
	dirEntry(24, 14, groupTypeDirOff, true)

	// RT_ICON type dir: ids 1..n.
	dirHeader(iconTypeDirOff, n)
	for i := range n {
		dirEntry(iconTypeDirOff+16+i*8, uint32(i+1), nameDir(i), true)
	}
	// RT_GROUP_ICON type dir: id 1.
	dirHeader(groupTypeDirOff, 1)
	dirEntry(groupTypeDirOff+16, 1, nameDir(n), true)

	// Language dirs (language neutral id 0).
	for i := range n + 1 {
		off := nameDir(i)
		dirHeader(off, 1)
		dirEntry(off+16, 0, dataEntriesOff+i*16, false)
	}
	for i := range n {
		dataEntry(i, i)
	}
	dataEntry(n, n)

	for i, b := range blobs {
		copy(rsrc[blobOff[i]:], b)
	}

	// Relocations: ADDR32NB at each data entry's OffsetToData field.
	relocs := make([]byte, 0, len(relocOffs)*10)
	for _, off := range relocOffs {
		var r [10]byte
		binary.LittleEndian.PutUint32(r[0:], uint32(off))
		binary.LittleEndian.PutUint32(r[4:], 0) // symbol index 0 (.rsrc)
		binary.LittleEndian.PutUint16(r[8:], 3) // IMAGE_REL_AMD64_ADDR32NB
		relocs = append(relocs, r[:]...)
	}

	rawSize := (len(rsrc) + 3) &^ 3
	relocOff := 60 + rawSize
	symOff := relocOff + len(relocs)

	var out bytes.Buffer
	// COFF file header (20 bytes).
	binary.Write(&out, binary.LittleEndian, uint16(0x8664)) // Machine AMD64
	binary.Write(&out, binary.LittleEndian, uint16(1))      // NumberOfSections
	binary.Write(&out, binary.LittleEndian, uint32(0))      // TimeDateStamp
	binary.Write(&out, binary.LittleEndian, uint32(symOff)) // PointerToSymbolTable
	binary.Write(&out, binary.LittleEndian, uint32(2))      // NumberOfSymbols (sym + aux)
	binary.Write(&out, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	binary.Write(&out, binary.LittleEndian, uint16(0))      // Characteristics

	// Section header (40 bytes).
	out.WriteString(".rsrc")
	out.Write([]byte{0, 0, 0})
	binary.Write(&out, binary.LittleEndian, uint32(len(rsrc)))      // VirtualSize
	binary.Write(&out, binary.LittleEndian, uint32(0))              // VirtualAddress
	binary.Write(&out, binary.LittleEndian, uint32(rawSize))        // SizeOfRawData
	binary.Write(&out, binary.LittleEndian, uint32(60))             // PointerToRawData
	binary.Write(&out, binary.LittleEndian, uint32(relocOff))       // PointerToRelocations
	binary.Write(&out, binary.LittleEndian, uint32(0))              // PointerToLinenumbers
	binary.Write(&out, binary.LittleEndian, uint16(len(relocOffs))) // NumberOfRelocations
	binary.Write(&out, binary.LittleEndian, uint16(0))              // NumberOfLinenumbers
	binary.Write(&out, binary.LittleEndian, uint32(0x40000040))     // CNT_INITIALIZED_DATA | MEM_READ

	out.Write(rsrc)
	for i := len(rsrc); i < rawSize; i++ {
		out.WriteByte(0)
	}
	out.Write(relocs)

	// Symbol table: .rsrc section symbol + one aux section definition.
	out.WriteString(".rsrc")
	out.Write([]byte{0, 0, 0})
	binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	binary.Write(&out, binary.LittleEndian, uint16(1)) // SectionNumber
	binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	out.WriteByte(3)                                   // StorageClass = STATIC
	out.WriteByte(1)                                   // NumberOfAuxSymbols
	binary.Write(&out, binary.LittleEndian, uint32(rawSize))
	binary.Write(&out, binary.LittleEndian, uint16(len(relocOffs)))
	binary.Write(&out, binary.LittleEndian, uint16(0)) // NumberOfLinenumbers
	binary.Write(&out, binary.LittleEndian, uint32(0)) // CheckSum
	binary.Write(&out, binary.LittleEndian, uint16(1)) // Number
	out.WriteByte(0)                                   // Selection
	out.Write([]byte{0, 0, 0})
	// Empty string table.
	binary.Write(&out, binary.LittleEndian, uint32(0))

	return out.Bytes()
}
