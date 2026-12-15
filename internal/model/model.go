package model

import (
	"fmt"
	"sort"
	"strings"
)

// MaxVolume caps a single region or flattened export at 64M cells so a corrupt
// header cannot exhaust memory.
const MaxVolume = 64 << 20

// Vec3 is an integer block coordinate or size.
type Vec3 struct {
	X, Y, Z int
}

func (v Vec3) Add(o Vec3) Vec3 { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v Vec3) Abs() Vec3 {
	return Vec3{abs(v.X), abs(v.Y), abs(v.Z)}
}
func (v Vec3) Min(o Vec3) Vec3 {
	return Vec3{min(v.X, o.X), min(v.Y, o.Y), min(v.Z, o.Z)}
}
func (v Vec3) Max(o Vec3) Vec3 {
	return Vec3{max(v.X, o.X), max(v.Y, o.Y), max(v.Z, o.Z)}
}
func (v Vec3) String() string { return fmt.Sprintf("%d, %d, %d", v.X, v.Y, v.Z) }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Legacy identifies an MCEdit classic numeric block id.
type Legacy struct {
	ID   uint16
	Meta uint8
	Add  int16
}

// BlockState is a namespaced block name plus string properties. Legacy is only
// populated for states read from .schematic so a later .schematic export can
// round-trip numeric ids, including states that collapse onto one modern name.
type BlockState struct {
	Name   string
	Props  map[string]string
	Legacy *Legacy
}

// AirState is the canonical air state.
// SortedKeys returns the keys of a property map in canonical order.
func SortedKeys(props map[string]string) []string {
	if len(props) == 0 {
		return nil
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// AirState is the canonical air state.
func AirState() BlockState { return BlockState{Name: "minecraft:air"} }

var airNames = map[string]bool{
	"minecraft:air":      true,
	"minecraft:cave_air": true,
	"minecraft:void_air": true,
}

// IsAir reports whether the block is any of the three air variants.
func (b BlockState) IsAir() bool { return airNames[b.Name] }

// IsAirName reports whether name is an air variant.
func IsAirName(name string) bool { return airNames[name] }

// Canonical renders name followed by properties sorted by key.
func (b BlockState) String() string {
	name := b.Name
	if name == "" {
		name = "minecraft:air"
	}
	if len(b.Props) == 0 {
		return name
	}
	keys := make([]string, 0, len(b.Props))
	for k := range b.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteString(name)
	sb.WriteByte('[')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(b.Props[k])
	}
	sb.WriteByte(']')
	return sb.String()
}

// Key is the palette identity. Legacy differs from String so classic numeric
// ids that map to one modern name stay separate.
func (b BlockState) Key() string {
	key := b.String()
	if b.Legacy != nil {
		key += fmt.Sprintf("\x00legacy:%d:%d:%d", b.Legacy.ID, b.Legacy.Meta, b.Legacy.Add)
	}
	return key
}

// Equal compares palette identity.
func (b BlockState) Equal(o BlockState) bool { return b.Key() == o.Key() }

// Clone deep-copies properties.
func (b BlockState) Clone() BlockState {
	out := b
	if b.Props != nil {
		out.Props = make(map[string]string, len(b.Props))
		for k, v := range b.Props {
			out.Props[k] = v
		}
	}
	if b.Legacy != nil {
		l := *b.Legacy
		out.Legacy = &l
	}
	return out
}

// Property returns a property value.
func (b BlockState) Property(key string) string { return b.Props[key] }

// WithLegacy returns a copy tagged with an MCEdit id.
func (b BlockState) WithLegacy(id uint16, meta uint8) BlockState {
	out := b.Clone()
	out.Legacy = &Legacy{ID: id, Meta: meta}
	return out
}

// ParseState parses a Sponge block-state key such as
// "minecraft:oak_stairs[facing=north,half=bottom]". Properties may appear in
// any order; values cannot contain commas or brackets.
func ParseState(text string) (BlockState, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return BlockState{}, fmt.Errorf("empty block state")
	}
	name := s
	props := map[string]string(nil)
	if open := strings.IndexByte(s, '['); open >= 0 {
		if !strings.HasSuffix(s, "]") {
			return BlockState{}, fmt.Errorf("block state %q: missing closing ]", text)
		}
		name = strings.TrimSpace(s[:open])
		body := strings.TrimSpace(s[open+1 : len(s)-1])
		if body != "" {
			props = make(map[string]string)
			for _, pair := range strings.Split(body, ",") {
				pair = strings.TrimSpace(pair)
				if pair == "" {
					continue
				}
				eq := strings.IndexByte(pair, '=')
				if eq <= 0 {
					return BlockState{}, fmt.Errorf("block state %q: bad property %q", text, pair)
				}
				k := strings.TrimSpace(pair[:eq])
				v := strings.TrimSpace(pair[eq+1:])
				if k == "" || v == "" {
					return BlockState{}, fmt.Errorf("block state %q: bad property %q", text, pair)
				}
				props[k] = v
			}
		}
	}
	if name == "" {
		return BlockState{}, fmt.Errorf("block state %q: empty name", text)
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	return BlockState{Name: name, Props: props}, nil
}

// DefaultDataVersion is Minecraft 1.20.1, a safe modern target for exported
// block state names.
const DefaultDataVersion int32 = 3465

// Format names a supported schematic container.
type Format string

const (
	FormatLitematic Format = "litematic"
	FormatSchem     Format = "schem"
	FormatSchematic Format = "schematic"
	FormatNBT       Format = "nbt"
)

// AllFormats lists export targets in display order.
var AllFormats = []Format{FormatLitematic, FormatSchem, FormatSchematic, FormatNBT}

// FormatFromPath infers a format from a file extension, or "" if unknown.
func FormatFromPath(path string) Format {
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".litematic"):
		return FormatLitematic
	case strings.HasSuffix(lower, ".schem"):
		return FormatSchem
	case strings.HasSuffix(lower, ".schematic"):
		return FormatSchematic
	case strings.HasSuffix(lower, ".nbt"):
		return FormatNBT
	}
	return ""
}

func (f Format) Ext() string {
	switch f {
	case FormatLitematic:
		return ".litematic"
	case FormatSchem:
		return ".schem"
	case FormatSchematic:
		return ".schematic"
	case FormatNBT:
		return ".nbt"
	}
	return ""
}

func (f Format) Label() string {
	switch f {
	case FormatLitematic:
		return "Litematica 投影"
	case FormatSchem:
		return "Sponge .schem"
	case FormatSchematic:
		return "MCEdit .schematic"
	case FormatNBT:
		return "原版结构 .nbt"
	}
	return string(f)
}

// Region is one rectangular voxel grid. Blocks are indexed x fastest, then z,
// then y: (y*Size.Z + z)*Size.X + x. Size is always normalized positive and
// Origin is the minimum corner.
type Region struct {
	Name    string
	Origin  Vec3
	Size    Vec3
	Palette []BlockState
	Blocks  []uint32
}

// NewRegion validates and takes ownership of the slices.
func NewRegion(name string, origin, size Vec3, palette []BlockState, blocks []uint32) (*Region, error) {
	if size.X <= 0 || size.Y <= 0 || size.Z <= 0 {
		return nil, fmt.Errorf("region %q: invalid size %v", name, size)
	}
	vol := int64(size.X) * int64(size.Y) * int64(size.Z)
	if vol > MaxVolume {
		return nil, fmt.Errorf("region %q: volume %d exceeds limit %d", name, vol, MaxVolume)
	}
	if len(blocks) != int(vol) {
		return nil, fmt.Errorf("region %q: %d blocks for volume %d", name, len(blocks), vol)
	}
	if len(palette) == 0 {
		palette = []BlockState{AirState()}
	}
	return &Region{Name: name, Origin: origin, Size: size, Palette: palette, Blocks: blocks}, nil
}

// EmptyRegion allocates a single-air region.
func EmptyRegion(name string, origin, size Vec3) *Region {
	r := &Region{Name: name, Origin: origin, Size: size, Palette: []BlockState{AirState()}}
	vol := r.Volume()
	if vol > 0 && vol <= MaxVolume {
		r.Blocks = make([]uint32, int(vol))
	}
	return r
}

// Volume returns the cell count (0 for an invalid size).
func (r *Region) Volume() int64 {
	if r.Size.X <= 0 || r.Size.Y <= 0 || r.Size.Z <= 0 {
		return 0
	}
	return int64(r.Size.X) * int64(r.Size.Y) * int64(r.Size.Z)
}

// Index maps local coordinates to the block slice.
func (r *Region) Index(x, y, z int) int {
	return (y*r.Size.Z+z)*r.Size.X + x
}

// LocalOfWorld maps world coordinates into local coordinates.
func (r *Region) LocalOfWorld(w Vec3) (Vec3, bool) {
	l := Vec3{w.X - r.Origin.X, w.Y - r.Origin.Y, w.Z - r.Origin.Z}
	if l.X < 0 || l.Y < 0 || l.Z < 0 || l.X >= r.Size.X || l.Y >= r.Size.Y || l.Z >= r.Size.Z {
		return Vec3{}, false
	}
	return l, true
}

// ContainsWorld reports whether w lies in the region.
func (r *Region) ContainsWorld(w Vec3) bool {
	_, ok := r.LocalOfWorld(w)
	return ok
}

// InBounds reports whether local coordinates lie in the region.
func (r *Region) InBounds(x, y, z int) bool {
	return x >= 0 && y >= 0 && z >= 0 && x < r.Size.X && y < r.Size.Y && z < r.Size.Z
}

// StateIndexAt returns the raw palette index at a local cell, or 0 out of
// bounds. An index beyond the palette is returned unchanged so callers can
// detect it.
func (r *Region) StateIndexAt(x, y, z int) uint32 {
	if !r.InBounds(x, y, z) {
		return 0
	}
	idx := r.Index(x, y, z)
	if idx < 0 || idx >= len(r.Blocks) {
		return 0
	}
	return r.Blocks[idx]
}

// StateAt returns the block at local coordinates. Like the reference parser it
// falls back to palette[0] for out-of-range palette indices.
func (r *Region) StateAt(x, y, z int) BlockState {
	return r.StateOf(r.StateIndexAt(x, y, z))
}

// StateOf resolves a palette index with palette[0] fallback.
func (r *Region) StateOf(pidx uint32) BlockState {
	if len(r.Palette) == 0 {
		return AirState()
	}
	if int(pidx) < len(r.Palette) {
		return r.Palette[pidx]
	}
	return r.Palette[0]
}

// StateAtWorld returns the block at world coordinates.
func (r *Region) StateAtWorld(w Vec3) (BlockState, bool) {
	l, ok := r.LocalOfWorld(w)
	if !ok {
		return BlockState{}, false
	}
	return r.StateAt(l.X, l.Y, l.Z), true
}

// SetLocal writes a raw palette index at local coordinates.
func (r *Region) SetLocal(x, y, z int, pidx uint32) bool {
	if !r.InBounds(x, y, z) {
		return false
	}
	idx := r.Index(x, y, z)
	if idx < 0 || idx >= len(r.Blocks) {
		return false
	}
	r.Blocks[idx] = pidx
	return true
}

// Intern returns the palette index of state, appending it if absent.
func (r *Region) Intern(state BlockState) uint32 {
	key := state.Key()
	for i := range r.Palette {
		if r.Palette[i].Key() == key {
			return uint32(i)
		}
	}
	if len(r.Palette) == 0 {
		r.Palette = append(r.Palette, AirState())
		if key == AirState().Key() {
			return 0
		}
	}
	r.Palette = append(r.Palette, state.Clone())
	return uint32(len(r.Palette) - 1)
}

// NonAirCount counts blocks whose state is not one of the air variants.
func (r *Region) NonAirCount() int64 {
	if len(r.Palette) == 0 {
		return 0
	}
	air := make([]bool, len(r.Palette))
	for i, st := range r.Palette {
		air[i] = st.IsAir()
	}
	var count int64
	for _, pidx := range r.Blocks {
		if int(pidx) >= len(air) {
			// Out-of-palette indices resolve to palette[0] in StateOf.
			if len(air) > 0 && !air[0] {
				count++
			}
			continue
		}
		if !air[pidx] {
			count++
		}
	}
	return count
}

// Bounds returns the inclusive world bounds.
func (r *Region) Bounds() Bounds {
	if r.Volume() == 0 {
		return Bounds{}
	}
	return Bounds{
		Valid: true,
		Min:   r.Origin,
		Max:   Vec3{r.Origin.X + r.Size.X - 1, r.Origin.Y + r.Size.Y - 1, r.Origin.Z + r.Size.Z - 1},
	}
}

// Clone deep-copies a region.
func (r *Region) Clone() *Region {
	out := &Region{Name: r.Name, Origin: r.Origin, Size: r.Size}
	out.Palette = make([]BlockState, len(r.Palette))
	for i := range r.Palette {
		out.Palette[i] = r.Palette[i].Clone()
	}
	out.Blocks = append([]uint32(nil), r.Blocks...)
	return out
}

// Bounds is an inclusive axis-aligned block box.
type Bounds struct {
	Valid    bool
	Min, Max Vec3
}

// Size returns the positive dimensions, or zero when invalid.
func (b Bounds) Size() Vec3 {
	if !b.Valid {
		return Vec3{}
	}
	return Vec3{b.Max.X - b.Min.X + 1, b.Max.Y - b.Min.Y + 1, b.Max.Z - b.Min.Z + 1}
}

// Volume returns the cell count of the box.
func (b Bounds) Volume() int64 {
	s := b.Size()
	if s.X <= 0 || s.Y <= 0 || s.Z <= 0 {
		return 0
	}
	return int64(s.X) * int64(s.Y) * int64(s.Z)
}

// Union encloses both bounds.
func (b Bounds) Union(o Bounds) Bounds {
	if !b.Valid {
		return o
	}
	if !o.Valid {
		return b
	}
	return Bounds{Valid: true, Min: b.Min.Min(o.Min), Max: b.Max.Max(o.Max)}
}

// Contains reports whether p lies inside the inclusive box.
func (b Bounds) Contains(p Vec3) bool {
	if !b.Valid {
		return false
	}
	return p.X >= b.Min.X && p.X <= b.Max.X &&
		p.Y >= b.Min.Y && p.Y <= b.Max.Y &&
		p.Z >= b.Min.Z && p.Z <= b.Max.Z
}

// Document is the format-neutral editable schematic.
type Document struct {
	Format           Format
	Name             string
	Author           string
	Description      string
	Software         string
	DataVersion      int32
	FormatVersion    int32
	LitematicVersion int32
	SubVersion       int32
	Regions          []*Region
	Issues           []string
}

// NewDocument returns an empty document of the given format.
func NewDocument(format Format) *Document {
	return &Document{Format: format, DataVersion: DefaultDataVersion, LitematicVersion: 6}
}

// Bounds encloses every non-empty region.
func (d *Document) Bounds() Bounds {
	var out Bounds
	for _, r := range d.Regions {
		out = out.Union(r.Bounds())
	}
	return out
}

// TotalVolume is the volume of the enclosing box.
func (d *Document) TotalVolume() int64 { return d.Bounds().Volume() }

// NonAirCount counts all non-air blocks across regions.
func (d *Document) NonAirCount() int64 {
	var n int64
	for _, r := range d.Regions {
		n += r.NonAirCount()
	}
	return n
}

// BlockCount is one row of the aggregated block list.
type BlockCount struct {
	State BlockState
	Count int64
}

// PaletteUsage aggregates non-air block states across regions, ordered by count
// descending then canonical name.
func (d *Document) PaletteUsage() []BlockCount {
	type agg struct {
		state BlockState
		count int64
	}
	byName := make(map[string]*agg)
	for _, r := range d.Regions {
		stateCount := make([]int64, len(r.Palette))
		for _, pidx := range r.Blocks {
			if int(pidx) < len(stateCount) {
				stateCount[pidx]++
			} else if len(stateCount) > 0 {
				stateCount[0]++
			}
		}
		for i, st := range r.Palette {
			if st.IsAir() || stateCount[i] == 0 {
				continue
			}
			key := st.String()
			row, ok := byName[key]
			if !ok {
				row = &agg{state: st}
				byName[key] = row
			}
			row.count += stateCount[i]
		}
	}
	out := make([]BlockCount, 0, len(byName))
	for _, row := range byName {
		out = append(out, BlockCount{State: row.state, Count: row.count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].State.String() < out[j].State.String()
	})
	return out
}

// RegionAt returns the first region containing a world cell.
func (d *Document) RegionAt(w Vec3) (*Region, int, bool) {
	for i, r := range d.Regions {
		if r.ContainsWorld(w) {
			return r, i, true
		}
	}
	return nil, -1, false
}

// AddRegion appends a region.
func (d *Document) AddRegion(r *Region) { d.Regions = append(d.Regions, r) }

// Clone deep-copies the document.
func (d *Document) Clone() *Document {
	out := *d
	out.Issues = append([]string(nil), d.Issues...)
	out.Regions = make([]*Region, len(d.Regions))
	for i, r := range d.Regions {
		out.Regions[i] = r.Clone()
	}
	return &out
}

// Flatten copies every region into one bounding-box region, filling gaps with
// air. Used by formats that describe a single cuboid (.schem, .schematic,
// .nbt).
func (d *Document) Flatten() (*Region, error) {
	b := d.Bounds()
	if !b.Valid {
		return nil, fmt.Errorf("schematic has no blocks")
	}
	size := b.Size()
	vol := b.Volume()
	if vol > MaxVolume {
		return nil, fmt.Errorf("bounding box volume %d exceeds limit %d", vol, MaxVolume)
	}
	out := EmptyRegion(d.Name, b.Min, size)
	for _, r := range d.Regions {
		if r.Volume() == 0 {
			continue
		}
		remap := make([]uint32, len(r.Palette))
		for i, st := range r.Palette {
			remap[i] = out.Intern(st)
		}
		for y := 0; y < r.Size.Y; y++ {
			for z := 0; z < r.Size.Z; z++ {
				for x := 0; x < r.Size.X; x++ {
					pidx := r.StateIndexAt(x, y, z)
					if int(pidx) >= len(remap) {
						pidx = 0
					}
					wl := Vec3{x + r.Origin.X - b.Min.X, y + r.Origin.Y - b.Min.Y, z + r.Origin.Z - b.Min.Z}
					out.Blocks[out.Index(wl.X, wl.Y, wl.Z)] = remap[pidx]
				}
			}
		}
	}
	return out, nil
}
