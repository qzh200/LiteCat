package model

import "cmp"
import "fmt"
import "maps"
import "slices"
import "strings"

const MaxVolume = 64 << 20
const DefaultDataVersion int32 = 3465

type Vec3 struct{ X, Y, Z int }

func (v Vec3) Add(o Vec3) Vec3 { return Vec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z} }
func (v Vec3) Sub(o Vec3) Vec3 { return Vec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z} }
func (v Vec3) Abs() Vec3       { return Vec3{max(v.X, -v.X), max(v.Y, -v.Y), max(v.Z, -v.Z)} }
func (v Vec3) Min(o Vec3) Vec3 { return Vec3{min(v.X, o.X), min(v.Y, o.Y), min(v.Z, o.Z)} }
func (v Vec3) Max(o Vec3) Vec3 { return Vec3{max(v.X, o.X), max(v.Y, o.Y), max(v.Z, o.Z)} }
func (v Vec3) String() string  { return fmt.Sprintf("%d, %d, %d", v.X, v.Y, v.Z) }

type Legacy struct {
	ID   uint16
	Meta uint8
	Add  int16
}
type BlockState struct {
	Name   string
	Props  map[string]string
	Legacy *Legacy
}
type SignText struct {
	Lines   [4]string
	Color   string
	Glowing bool
}
type SignData struct {
	Front, Back SignText
	Waxed       bool
}
type BlockEntity struct {
	ID   string
	Sign *SignData
}
type Entity struct {
	ID          string     // canonical namespaced entity id, e.g. minecraft:pig
	Pos         [3]float64 // region-local feet position
	Rotation    [2]float32 // yaw, pitch in degrees
	RotationSet bool       // true when Rotation should be written into the entity NBT
	Data        []byte     // canonical entity NBT compound (unnamed root)
}

// CanonicalEntityID normalizes an entity id to lowercase namespace:path.
func CanonicalEntityID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return ""
	}
	if !strings.ContainsRune(id, ':') {
		id = "minecraft:" + id
	}
	return id
}

type Region struct {
	Name          string
	Origin, Size  Vec3
	Palette       []BlockState
	Blocks        []uint32
	BlockEntities map[Vec3]*BlockEntity
	Entities      []*Entity
}
type Bounds struct {
	Valid    bool
	Min, Max Vec3
}
type Document struct {
	Format                                                   Format
	Name, Author, Description, Software                      string
	DataVersion, FormatVersion, LitematicVersion, SubVersion int32
	Regions                                                  []*Region
	Issues                                                   []string
}
type BlockCount struct {
	State BlockState
	Count int64
}

func SortedKeys(props map[string]string) []string { return slices.Sorted(maps.Keys(props)) }
func AirState() BlockState                        { return BlockState{Name: "minecraft:air"} }

var airNames = map[string]bool{"minecraft:air": true, "minecraft:cave_air": true, "minecraft:void_air": true}

func (b BlockState) IsAir() bool              { return airNames[b.Name] }
func IsAirName(name string) bool              { return airNames[name] }
func (b BlockState) Property(k string) string { return b.Props[k] }
func formatProps(props map[string]string) string {
	if len(props) == 0 {
		return ""
	}
	pairs := make([]string, 0, len(props))
	for _, k := range SortedKeys(props) {
		pairs = append(pairs, k+"="+props[k])
	}
	return "[" + strings.Join(pairs, ",") + "]"
}
func (b BlockState) String() string { return cmp.Or(b.Name, "minecraft:air") + formatProps(b.Props) }
func (b BlockState) Key() string {
	if l := b.Legacy; l != nil {
		return fmt.Sprintf("%s\x00legacy:%d:%d:%d", b.String(), l.ID, l.Meta, l.Add)
	}
	return b.String()
}
func (b BlockState) Equal(o BlockState) bool { return b.Key() == o.Key() }
func (b BlockState) Clone() BlockState {
	out := b
	out.Props = maps.Clone(b.Props)
	if b.Legacy != nil {
		l := *b.Legacy
		out.Legacy = &l
	}
	return out
}
func (b BlockState) WithLegacy(id uint16, meta uint8) BlockState {
	return BlockState{Name: b.Name, Props: maps.Clone(b.Props), Legacy: &Legacy{ID: id, Meta: meta}}
}
func ParseState(text string) (BlockState, error) {
	s := strings.TrimSpace(text)
	if s == "" {
		return BlockState{}, fmt.Errorf("empty block state")
	}
	name, body, hasProps := strings.Cut(s, "[")
	var props map[string]string
	if hasProps {
		if !strings.HasSuffix(body, "]") {
			return BlockState{}, fmt.Errorf("block state %q: missing closing ]", text)
		}
		name = strings.TrimSpace(name)
		if body = strings.TrimSpace(body[:len(body)-1]); body != "" {
			props = map[string]string{}
			for _, pair := range strings.Split(body, ",") {
				if pair = strings.TrimSpace(pair); pair == "" {
					continue
				}
				k, v, ok := strings.Cut(pair, "=")
				k, v = strings.TrimSpace(k), strings.TrimSpace(v)
				if !ok || k == "" || v == "" {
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

type Format string

const FormatLitematic, FormatSchem, FormatSchematic, FormatNBT Format = "litematic", "schem", "schematic", "nbt"

var AllFormats, formatOrder = []Format{FormatLitematic, FormatSchem, FormatSchematic, FormatNBT}, []Format{FormatLitematic, FormatSchem, FormatSchematic, FormatNBT}
var formatExts, formatLabels = map[Format]string{FormatLitematic: ".litematic", FormatSchem: ".schem", FormatSchematic: ".schematic", FormatNBT: ".nbt"}, map[Format]string{FormatLitematic: "Litematica 投影", FormatSchem: "Sponge .schem", FormatSchematic: "MCEdit .schematic", FormatNBT: "原版结构 .nbt"}

func FormatFromPath(path string) Format {
	lower := strings.ToLower(path)
	i := slices.IndexFunc(formatOrder, func(f Format) bool { return strings.HasSuffix(lower, formatExts[f]) })
	if i >= 0 {
		return formatOrder[i]
	}
	return ""
}
func (f Format) Ext() string   { return formatExts[f] }
func (f Format) Label() string { return cmp.Or(formatLabels[f], string(f)) }
func (e *BlockEntity) Clone() *BlockEntity {
	if e == nil {
		return nil
	}
	out := *e
	if e.Sign != nil {
		sign := *e.Sign
		out.Sign = &sign
	}
	return &out
}
func (e *Entity) Clone() *Entity {
	if e == nil {
		return nil
	}
	out := *e
	out.Data = append([]byte(nil), e.Data...)
	return &out
}
func NewRegion(name string, origin, size Vec3, palette []BlockState, blocks []uint32) (*Region, error) {
	vol := int64(size.X) * int64(size.Y) * int64(size.Z)
	switch {
	case size.X <= 0 || size.Y <= 0 || size.Z <= 0:
		return nil, fmt.Errorf("region %q: invalid size %v", name, size)
	case vol > MaxVolume:
		return nil, fmt.Errorf("region %q: volume %d exceeds limit %d", name, vol, MaxVolume)
	case len(blocks) != int(vol):
		return nil, fmt.Errorf("region %q: %d blocks for volume %d", name, len(blocks), vol)
	}
	if len(palette) == 0 {
		palette = []BlockState{AirState()}
	}
	return &Region{Name: name, Origin: origin, Size: size, Palette: palette, Blocks: blocks}, nil
}
func EmptyRegion(name string, origin, size Vec3) *Region {
	r := &Region{Name: name, Origin: origin, Size: size, Palette: []BlockState{AirState()}}
	if vol := r.Volume(); vol > 0 && vol <= MaxVolume {
		r.Blocks = make([]uint32, int(vol))
	}
	return r
}
func volumeOf(s Vec3) int64 {
	if s.X <= 0 || s.Y <= 0 || s.Z <= 0 {
		return 0
	}
	return int64(s.X) * int64(s.Y) * int64(s.Z)
}
func (r *Region) Volume() int64         { return volumeOf(r.Size) }
func (r *Region) Index(x, y, z int) int { return (y*r.Size.Z+z)*r.Size.X + x }
func (r *Region) LocalOfWorld(w Vec3) (Vec3, bool) {
	l := w.Sub(r.Origin)
	if !r.InBounds(l.X, l.Y, l.Z) {
		return Vec3{}, false
	}
	return l, true
}
func (r *Region) ContainsWorld(w Vec3) bool { _, ok := r.LocalOfWorld(w); return ok }
func (r *Region) InBounds(x, y, z int) bool {
	return x >= 0 && y >= 0 && z >= 0 && x < r.Size.X && y < r.Size.Y && z < r.Size.Z
}
func (r *Region) StateIndexAt(x, y, z int) uint32 {
	if idx := r.Index(x, y, z); r.InBounds(x, y, z) && idx < len(r.Blocks) {
		return r.Blocks[idx]
	}
	return 0
}
func (r *Region) StateAt(x, y, z int) BlockState { return r.StateOf(r.StateIndexAt(x, y, z)) }
func (r *Region) StateOf(pidx uint32) BlockState {
	if len(r.Palette) == 0 {
		return AirState()
	}
	if int(pidx) >= len(r.Palette) {
		pidx = 0
	}
	return r.Palette[pidx]
}
func (r *Region) StateAtWorld(w Vec3) (BlockState, bool) {
	l, ok := r.LocalOfWorld(w)
	if !ok {
		return BlockState{}, false
	}
	return r.StateAt(l.X, l.Y, l.Z), true
}
func (r *Region) BlockEntityAt(x, y, z int) *BlockEntity {
	if r == nil {
		return nil
	}
	return r.BlockEntities[Vec3{x, y, z}]
}
func (r *Region) SetBlockEntity(x, y, z int, e *BlockEntity) {
	if r == nil {
		return
	}
	if e == nil {
		delete(r.BlockEntities, Vec3{x, y, z})
		return
	}
	if r.BlockEntities == nil {
		r.BlockEntities = map[Vec3]*BlockEntity{}
	}
	r.BlockEntities[Vec3{x, y, z}] = e
}
func (r *Region) SetLocal(x, y, z int, pidx uint32) bool {
	if idx := r.Index(x, y, z); r.InBounds(x, y, z) && idx < len(r.Blocks) {
		r.Blocks[idx] = pidx
		return true
	}
	return false
}
func (r *Region) Intern(state BlockState) uint32 {
	if len(r.Palette) == 0 {
		r.Palette = append(r.Palette, AirState())
	}
	key := state.Key()
	if i := slices.IndexFunc(r.Palette, func(b BlockState) bool { return b.Key() == key }); i >= 0 {
		return uint32(i)
	}
	r.Palette = append(r.Palette, state.Clone())
	return uint32(len(r.Palette) - 1)
}
func (r *Region) NonAirCount() int64 {
	var n int64
	for _, p := range r.Blocks {
		if !r.StateOf(p).IsAir() {
			n++
		}
	}
	return n
}
func (r *Region) Bounds() Bounds {
	if r.Volume() == 0 {
		return Bounds{}
	}
	return Bounds{true, r.Origin, Vec3{r.Origin.X + r.Size.X - 1, r.Origin.Y + r.Size.Y - 1, r.Origin.Z + r.Size.Z - 1}}
}
func (r *Region) Clone() *Region {
	out := &Region{Name: r.Name, Origin: r.Origin, Size: r.Size}
	out.Palette = make([]BlockState, len(r.Palette))
	for i := range r.Palette {
		out.Palette[i] = r.Palette[i].Clone()
	}
	out.Blocks = append([]uint32(nil), r.Blocks...)
	if len(r.BlockEntities) > 0 {
		out.BlockEntities = make(map[Vec3]*BlockEntity, len(r.BlockEntities))
		for pos, e := range r.BlockEntities {
			out.BlockEntities[pos] = e.Clone()
		}
	}
	if len(r.Entities) > 0 {
		out.Entities = make([]*Entity, 0, len(r.Entities))
		for _, e := range r.Entities {
			out.Entities = append(out.Entities, e.Clone())
		}
	}
	return out
}
func (b Bounds) Size() Vec3 {
	if !b.Valid {
		return Vec3{}
	}
	return Vec3{b.Max.X - b.Min.X + 1, b.Max.Y - b.Min.Y + 1, b.Max.Z - b.Min.Z + 1}
}
func (b Bounds) Volume() int64 { return volumeOf(b.Size()) }
func (b Bounds) Union(o Bounds) Bounds {
	if !b.Valid {
		return o
	}
	if !o.Valid {
		return b
	}
	return Bounds{true, b.Min.Min(o.Min), b.Max.Max(o.Max)}
}
func (b Bounds) Contains(p Vec3) bool {
	return b.Valid && p.X >= b.Min.X && p.X <= b.Max.X && p.Y >= b.Min.Y && p.Y <= b.Max.Y && p.Z >= b.Min.Z && p.Z <= b.Max.Z
}
func NewDocument(format Format) *Document {
	return &Document{Format: format, DataVersion: DefaultDataVersion, LitematicVersion: 6}
}
func (d *Document) Bounds() Bounds {
	var out Bounds
	for _, r := range d.Regions {
		out = out.Union(r.Bounds())
	}
	return out
}
func (d *Document) TotalVolume() int64 { return d.Bounds().Volume() }
func (d *Document) EntityCount() int {
	if d == nil {
		return 0
	}
	n := 0
	for _, r := range d.Regions {
		n += len(r.Entities)
	}
	return n
}
func (d *Document) NonAirCount() int64 {
	var n int64
	for _, r := range d.Regions {
		n += r.NonAirCount()
	}
	return n
}
func (d *Document) PaletteUsage() []BlockCount {
	by := map[string]*BlockCount{}
	for _, r := range d.Regions {
		counts := make([]int64, max(1, len(r.Palette)))
		for _, p := range r.Blocks {
			if int(p) >= len(counts) {
				p = 0
			}
			counts[p]++
		}
		for i, st := range r.Palette {
			if c := counts[i]; c > 0 && !st.IsAir() {
				key := st.String()
				if by[key] == nil {
					by[key] = &BlockCount{State: st}
				}
				by[key].Count += c
			}
		}
	}
	out := make([]BlockCount, 0, len(by))
	for _, row := range by {
		out = append(out, *row)
	}
	slices.SortFunc(out, func(a, b BlockCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.State.String(), b.State.String()))
	})
	return out
}
func (d *Document) RegionAt(w Vec3) (*Region, int, bool) {
	i := slices.IndexFunc(d.Regions, func(r *Region) bool { return r.ContainsWorld(w) })
	if i >= 0 {
		return d.Regions[i], i, true
	}
	return nil, -1, false
}
func (d *Document) AddRegion(r *Region) { d.Regions = append(d.Regions, r) }
func (d *Document) Clone() *Document {
	out := *d
	out.Issues = append([]string(nil), d.Issues...)
	out.Regions = make([]*Region, len(d.Regions))
	for i, r := range d.Regions {
		out.Regions[i] = r.Clone()
	}
	return &out
}
func (d *Document) Flatten() (*Region, error) {
	b := d.Bounds()
	if !b.Valid {
		return nil, fmt.Errorf("schematic has no blocks")
	}
	size, vol := b.Size(), b.Volume()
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
		off := r.Origin.Sub(b.Min)
		for y := range r.Size.Y {
			for z := range r.Size.Z {
				for x := range r.Size.X {
					p := r.StateIndexAt(x, y, z)
					if int(p) >= len(remap) {
						p = 0
					}
					out.Blocks[out.Index(x+off.X, y+off.Y, z+off.Z)] = remap[p]
				}
			}
		}
		for pos, e := range r.BlockEntities {
			if r.InBounds(pos.X, pos.Y, pos.Z) {
				out.SetBlockEntity(pos.X+off.X, pos.Y+off.Y, pos.Z+off.Z, e.Clone())
			}
		}
		for _, e := range r.Entities {
			ce := e.Clone()
			if ce == nil {
				continue
			}
			ce.Pos[0] += float64(off.X)
			ce.Pos[1] += float64(off.Y)
			ce.Pos[2] += float64(off.Z)
			out.Entities = append(out.Entities, ce)
		}
	}
	return out, nil
}
