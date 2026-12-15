// Package nbt implements the subset of the Named Binary Tag format needed by
// Minecraft schematics: decoding, encoding, ordered compounds and transparent
// gzip/zlib/raw container sniffing.
package nbt

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
)

// Type is an NBT tag id.
type Type byte

const (
	TagEnd       Type = 0
	TagByte      Type = 1
	TagShort     Type = 2
	TagInt       Type = 3
	TagLong      Type = 4
	TagFloat     Type = 5
	TagDouble    Type = 6
	TagByteArray Type = 7
	TagString    Type = 8
	TagList      Type = 9
	TagCompound  Type = 10
	TagIntArray  Type = 11
	TagLongArray Type = 12
)

// Entry is one named child of a compound. Order is preserved on encode.
type Entry struct {
	Name  string
	Value Value
}

// Value is a self-describing NBT payload.
type Value struct {
	Type Type

	// Int holds Byte, Short, Int and Long payloads.
	Int int64
	// Float holds Float and Double payloads.
	Float float64
	// Str holds String payloads.
	Str string
	// Bytes, Ints and Longs hold the three array payloads.
	Bytes []byte
	Ints  []int32
	Longs []int64
	// ListType is the element type of List (0 when empty).
	ListType Type
	List     []Value
	// Entries holds Compound children in order.
	Entries []Entry
}

// Constructors.

func NewByte(v int8) Value      { return Value{Type: TagByte, Int: int64(v)} }
func NewShort(v int16) Value    { return Value{Type: TagShort, Int: int64(v)} }
func NewInt(v int32) Value      { return Value{Type: TagInt, Int: int64(v)} }
func NewLong(v int64) Value     { return Value{Type: TagLong, Int: v} }
func NewFloat(v float32) Value  { return Value{Type: TagFloat, Float: float64(v)} }
func NewDouble(v float64) Value { return Value{Type: TagDouble, Float: v} }
func NewString(v string) Value  { return Value{Type: TagString, Str: v} }
func NewByteArray(v []byte) Value {
	return Value{Type: TagByteArray, Bytes: v}
}
func NewIntArray(v []int32) Value  { return Value{Type: TagIntArray, Ints: v} }
func NewLongArray(v []int64) Value { return Value{Type: TagLongArray, Longs: v} }
func NewList(elem Type, items []Value) Value {
	return Value{Type: TagList, ListType: elem, List: items}
}
func NewCompound(entries ...Entry) Value {
	return Value{Type: TagCompound, Entries: entries}
}

// Setters and lookups.

// Set inserts or replaces a named child while preserving its position.
func (v *Value) Set(name string, child Value) {
	for i := range v.Entries {
		if v.Entries[i].Name == name {
			v.Entries[i].Value = child
			return
		}
	}
	v.Entries = append(v.Entries, Entry{Name: name, Value: child})
}

// Delete removes a named child, if present.
func (v *Value) Delete(name string) {
	for i := range v.Entries {
		if v.Entries[i].Name == name {
			v.Entries = append(v.Entries[:i], v.Entries[i+1:]...)
			return
		}
	}
}

// Lookup returns a named compound child.
func (v Value) Lookup(name string) (Value, bool) {
	if v.Type != TagCompound {
		return Value{}, false
	}
	for i := range v.Entries {
		if v.Entries[i].Name == name {
			return v.Entries[i].Value, true
		}
	}
	return Value{}, false
}

// Get returns a named compound child or the zero Value.
func (v Value) Get(name string) Value {
	child, _ := v.Lookup(name)
	return child
}

// Has reports whether a compound contains name.
func (v Value) Has(name string) bool {
	_, ok := v.Lookup(name)
	return ok
}

// AsInt64 returns numeric payloads as int64.
func (v Value) AsInt64() (int64, bool) {
	switch v.Type {
	case TagByte:
		return int64(int8(v.Int)), true
	case TagShort:
		return int64(int16(v.Int)), true
	case TagInt:
		return int64(int32(v.Int)), true
	case TagLong:
		return v.Int, true
	}
	return 0, false
}

// AsInt32 returns numeric payloads narrowed to int32.
func (v Value) AsInt32() (int32, bool) {
	n, ok := v.AsInt64()
	if !ok {
		return 0, false
	}
	return int32(n), true
}

// AsInt returns numeric payloads as int (schematics are small enough).
func (v Value) AsInt() (int, bool) {
	n, ok := v.AsInt64()
	if !ok {
		return 0, false
	}
	return int(n), true
}

// AsFloat64 returns Float and Double payloads.
func (v Value) AsFloat64() (float64, bool) {
	switch v.Type {
	case TagFloat, TagDouble:
		return v.Float, true
	}
	return 0, false
}

// AsString returns a String payload.
func (v Value) AsString() (string, bool) {
	if v.Type != TagString {
		return "", false
	}
	return v.Str, true
}

// AsList returns a List payload.
func (v Value) AsList() ([]Value, bool) {
	if v.Type != TagList {
		return nil, false
	}
	return v.List, true
}

// AsCompound returns the children of a Compound payload.
func (v Value) AsCompound() ([]Entry, bool) {
	if v.Type != TagCompound {
		return nil, false
	}
	return v.Entries, true
}

// Clone makes a deep copy of a value.
func (v Value) Clone() Value {
	out := v
	if v.Bytes != nil {
		out.Bytes = append([]byte(nil), v.Bytes...)
	}
	if v.Ints != nil {
		out.Ints = append([]int32(nil), v.Ints...)
	}
	if v.Longs != nil {
		out.Longs = append([]int64(nil), v.Longs...)
	}
	if v.List != nil {
		out.List = make([]Value, len(v.List))
		for i := range v.List {
			out.List[i] = v.List[i].Clone()
		}
	}
	if v.Entries != nil {
		out.Entries = make([]Entry, len(v.Entries))
		for i := range v.Entries {
			out.Entries[i] = Entry{Name: v.Entries[i].Name, Value: v.Entries[i].Value.Clone()}
		}
	}
	return out
}

// Container compression kinds.
// DebugString renders a compact structural summary for tests and diagnostics.
func (v Value) DebugString() string {
	var write func(sb *strings.Builder, val Value)
	write = func(sb *strings.Builder, val Value) {
		switch val.Type {
		case TagByte, TagShort, TagInt, TagLong:
			fmt.Fprintf(sb, "%d", val.Int)
		case TagFloat, TagDouble:
			fmt.Fprintf(sb, "%g", val.Float)
		case TagString:
			fmt.Fprintf(sb, "%q", val.Str)
		case TagByteArray:
			fmt.Fprintf(sb, "bytes%v", val.Bytes)
		case TagIntArray:
			fmt.Fprintf(sb, "ints%v", val.Ints)
		case TagLongArray:
			fmt.Fprintf(sb, "longs%v", val.Longs)
		case TagList:
			sb.WriteByte('[')
			for i, item := range val.List {
				if i > 0 {
					sb.WriteByte(',')
				}
				write(sb, item)
			}
			sb.WriteByte(']')
		case TagCompound:
			sb.WriteByte('{')
			for i, e := range val.Entries {
				if i > 0 {
					sb.WriteByte(',')
				}
				sb.WriteString(e.Name)
				sb.WriteByte(':')
				write(sb, e.Value)
			}
			sb.WriteByte('}')
		case TagEnd:
			sb.WriteString("end")
		}
	}
	var sb strings.Builder
	write(&sb, v)
	return sb.String()
}

// Container compression kinds.
type Compression uint8

const (
	Raw Compression = iota
	GZip
	ZLib
)

func (c Compression) String() string {
	switch c {
	case GZip:
		return "gzip"
	case ZLib:
		return "zlib"
	default:
		return "raw"
	}
}

// Limits guard against corrupted headers and decompression bombs.
const (
	MaxDecompressed = 512 << 20
	maxDepth        = 512
	maxCollection   = 1 << 28
)

var (
	ErrEmpty       = errors.New("nbt: empty payload")
	ErrTruncated   = errors.New("nbt: truncated payload")
	ErrBadTag      = errors.New("nbt: unknown tag type")
	ErrTooLarge    = errors.New("nbt: payload exceeds limit")
	ErrBadListType = errors.New("nbt: list element type mismatch")
)

// Sniff identifies the container compression from its first bytes.
//
// Zlib is detected generically (deflate method + header checksum modulo 31)
// instead of matching only 78 01 / 78 9C / 78 DA, since window sizes and
// compression levels produce other valid headers.
func Sniff(data []byte) Compression {
	if len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		return GZip
	}
	if len(data) >= 2 && data[0]&0x0f == 0x08 && ((int(data[0])<<8)|int(data[1]))%31 == 0 {
		return ZLib
	}
	return Raw
}

// DecodeContainer decompresses a container (gzip, zlib or raw) with a size cap.
func DecodeContainer(data []byte) (payload []byte, comp Compression, err error) {
	if len(data) == 0 {
		return nil, Raw, ErrEmpty
	}
	comp = Sniff(data)
	switch comp {
	case Raw:
		if len(data) > MaxDecompressed {
			return nil, comp, ErrTooLarge
		}
		return data, comp, nil
	case GZip:
		return decompress(data, comp, func(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) })
	case ZLib:
		return decompress(data, comp, func(r io.Reader) (io.ReadCloser, error) { return zlib.NewReader(r) })
	}
	return nil, comp, ErrBadTag
}

func decompress(data []byte, comp Compression, open func(io.Reader) (io.ReadCloser, error)) ([]byte, Compression, error) {
	zr, err := open(bytes.NewReader(data))
	if err != nil {
		return nil, comp, fmt.Errorf("nbt: %s container: %w", comp, err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	// Read one extra byte to detect payloads over the cap without buffering them.
	n, err := buf.ReadFrom(io.LimitReader(zr, MaxDecompressed+1))
	if err != nil {
		return nil, comp, fmt.Errorf("nbt: %s container: %w", comp, err)
	}
	if n > MaxDecompressed {
		return nil, comp, ErrTooLarge
	}
	return buf.Bytes(), comp, nil
}

// EncodeContainer compresses a raw NBT payload.
func EncodeContainer(payload []byte, comp Compression) ([]byte, error) {
	switch comp {
	case Raw:
		return payload, nil
	case GZip:
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(payload); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	case ZLib:
		var buf bytes.Buffer
		zw := zlib.NewWriter(&buf)
		if _, err := zw.Write(payload); err != nil {
			return nil, err
		}
		if err := zw.Close(); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, ErrBadTag
}

// Decode parses a raw (uncompressed) NBT document whose root is expected to be
// a compound. It returns the root compound and its tag name.
func DecodeCloned(data []byte) (Value, string, error) {
	root, name, err := Decode(append([]byte(nil), data...))
	return root, name, err
}

// Decode parses a raw NBT document. The input slice is not retained.
func Decode(data []byte) (Value, string, error) {
	if len(data) == 0 {
		return Value{}, "", ErrEmpty
	}
	r := reader{data: data}
	typ, err := r.u8()
	if err != nil {
		return Value{}, "", err
	}
	if Type(typ) == TagEnd {
		return Value{}, "", ErrEmpty
	}
	name, err := r.str()
	if err != nil {
		return Value{}, "", err
	}
	val, err := r.value(Type(typ), 0)
	if err != nil {
		return Value{}, name, err
	}
	return val, name, nil
}

// DecodeAny decodes a container and its root NBT document.
func DecodeAny(data []byte) (root Value, rootName string, comp Compression, err error) {
	payload, comp, err := DecodeContainer(data)
	if err != nil {
		return Value{}, "", comp, err
	}
	root, rootName, err = Decode(payload)
	return root, rootName, comp, err
}

type reader struct {
	data []byte
	pos  int
}

func (r *reader) remaining() int { return len(r.data) - r.pos }

func (r *reader) u8() (byte, error) {
	if r.pos >= len(r.data) {
		return 0, ErrTruncated
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *reader) take(n int) ([]byte, error) {
	if n < 0 || n > r.remaining() {
		return nil, ErrTruncated
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *reader) i16() (int16, error) {
	b, err := r.take(2)
	if err != nil {
		return 0, err
	}
	return int16(binary.BigEndian.Uint16(b)), nil
}

func (r *reader) i32() (int32, error) {
	b, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return int32(binary.BigEndian.Uint32(b)), nil
}

func (r *reader) i64() (int64, error) {
	b, err := r.take(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(b)), nil
}

func (r *reader) f32() (float32, error) {
	n, err := r.i32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(uint32(n)), nil
}

func (r *reader) f64() (float64, error) {
	n, err := r.i64()
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(uint64(n)), nil
}

func (r *reader) str() (string, error) {
	n, err := r.i16()
	if err != nil {
		return "", err
	}
	if n < 0 {
		return "", ErrTruncated
	}
	b, err := r.take(int(n))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (r *reader) value(t Type, depth int) (Value, error) {
	if depth > maxDepth {
		return Value{}, ErrTooLarge
	}
	switch t {
	case TagByte:
		b, err := r.u8()
		if err != nil {
			return Value{}, err
		}
		return NewByte(int8(b)), nil
	case TagShort:
		n, err := r.i16()
		if err != nil {
			return Value{}, err
		}
		return NewShort(n), nil
	case TagInt:
		n, err := r.i32()
		if err != nil {
			return Value{}, err
		}
		return NewInt(n), nil
	case TagLong:
		n, err := r.i64()
		if err != nil {
			return Value{}, err
		}
		return NewLong(n), nil
	case TagFloat:
		f, err := r.f32()
		if err != nil {
			return Value{}, err
		}
		return NewFloat(f), nil
	case TagDouble:
		f, err := r.f64()
		if err != nil {
			return Value{}, err
		}
		return NewDouble(f), nil
	case TagByteArray:
		n, err := r.i32()
		if err != nil {
			return Value{}, err
		}
		if n < 0 || int64(n) > int64(r.remaining()) {
			return Value{}, ErrTruncated
		}
		b, err := r.take(int(n))
		if err != nil {
			return Value{}, err
		}
		// Copy? Decode keeps no reference to the caller's buffer after return,
		// but Decode's caller owns data and may mutate it; copy arrays.
		return NewByteArray(append([]byte(nil), b...)), nil
	case TagString:
		s, err := r.str()
		if err != nil {
			return Value{}, err
		}
		return NewString(s), nil
	case TagList:
		elem, err := r.u8()
		if err != nil {
			return Value{}, err
		}
		n, err := r.i32()
		if err != nil {
			return Value{}, err
		}
		if n < 0 {
			return Value{}, ErrTruncated
		}
		if int(n) > maxCollection {
			return Value{}, ErrTooLarge
		}
		// A list of End tags is only valid when empty; guard against loops.
		if Type(elem) == TagEnd && n > 0 {
			return Value{}, ErrBadTag
		}
		items := make([]Value, 0, min(int(n), 1<<16))
		for i := int32(0); i < n; i++ {
			if len(items) == cap(items) && len(items) < int(n) {
				// Grow gradually so corrupt counts do not allocate upfront.
				next := min(int(n), max(len(items)*2, 64))
				grown := make([]Value, len(items), next)
				copy(grown, items)
				items = grown
			}
			item, err := r.value(Type(elem), depth+1)
			if err != nil {
				return Value{}, err
			}
			items = append(items, item)
		}
		return NewList(Type(elem), items), nil
	case TagCompound:
		var entries []Entry
		for {
			childType, err := r.u8()
			if err != nil {
				return Value{}, err
			}
			if Type(childType) == TagEnd {
				break
			}
			name, err := r.str()
			if err != nil {
				return Value{}, err
			}
			val, err := r.value(Type(childType), depth+1)
			if err != nil {
				return Value{}, err
			}
			entries = append(entries, Entry{Name: name, Value: val})
			if len(entries) > maxCollection {
				return Value{}, ErrTooLarge
			}
		}
		return NewCompound(entries...), nil
	case TagIntArray:
		n, err := r.i32()
		if err != nil {
			return Value{}, err
		}
		if n < 0 || int64(n)*4 > int64(r.remaining()) {
			return Value{}, ErrTruncated
		}
		arr := make([]int32, n)
		for i := range arr {
			v, err := r.i32()
			if err != nil {
				return Value{}, err
			}
			arr[i] = v
		}
		return NewIntArray(arr), nil
	case TagLongArray:
		n, err := r.i32()
		if err != nil {
			return Value{}, err
		}
		if n < 0 || int64(n)*8 > int64(r.remaining()) {
			return Value{}, ErrTruncated
		}
		arr := make([]int64, n)
		for i := range arr {
			v, err := r.i64()
			if err != nil {
				return Value{}, err
			}
			arr[i] = v
		}
		return NewLongArray(arr), nil
	}
	return Value{}, fmt.Errorf("%w: %d", ErrBadTag, t)
}

// Encode serializes a root value with its tag name (raw, uncompressed).
func Encode(rootName string, root Value) ([]byte, error) {
	if root.Type == TagEnd {
		return nil, ErrEmpty
	}
	var buf bytes.Buffer
	buf.WriteByte(byte(root.Type))
	writeString(&buf, rootName)
	if err := writeValue(&buf, root, 0); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EncodeAny serializes and compresses a root value.
func EncodeAny(rootName string, root Value, comp Compression) ([]byte, error) {
	raw, err := Encode(rootName, root)
	if err != nil {
		return nil, err
	}
	return EncodeContainer(raw, comp)
}

func writeString(buf *bytes.Buffer, s string) {
	n := len(s)
	if n > math.MaxUint16 {
		n = math.MaxUint16
	}
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(n))
	buf.Write(hdr[:])
	buf.WriteString(s[:n])
}

func writeInt32(buf *bytes.Buffer, v int32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(v))
	buf.Write(b[:])
}

func writeInt64(buf *bytes.Buffer, v int64) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(v))
	buf.Write(b[:])
}

func writeValue(buf *bytes.Buffer, v Value, depth int) error {
	if depth > maxDepth {
		return ErrTooLarge
	}
	switch v.Type {
	case TagByte:
		buf.WriteByte(byte(int8(v.Int)))
	case TagShort:
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(int16(v.Int)))
		buf.Write(b[:])
	case TagInt:
		writeInt32(buf, int32(v.Int))
	case TagLong:
		writeInt64(buf, v.Int)
	case TagFloat:
		writeInt32(buf, int32(math.Float32bits(float32(v.Float))))
	case TagDouble:
		writeInt64(buf, int64(math.Float64bits(v.Float)))
	case TagByteArray:
		writeInt32(buf, int32(len(v.Bytes)))
		buf.Write(v.Bytes)
	case TagString:
		writeString(buf, v.Str)
	case TagList:
		elem := v.ListType
		if elem == TagEnd && len(v.List) > 0 {
			elem = v.List[0].Type
		}
		buf.WriteByte(byte(elem))
		writeInt32(buf, int32(len(v.List)))
		for i := range v.List {
			item := v.List[i]
			if item.Type != elem {
				return fmt.Errorf("%w: item %d is %d, list type is %d", ErrBadListType, i, item.Type, elem)
			}
			if err := writeValue(buf, item, depth+1); err != nil {
				return err
			}
		}
	case TagCompound:
		for _, e := range v.Entries {
			if e.Value.Type == TagEnd {
				continue
			}
			buf.WriteByte(byte(e.Value.Type))
			writeString(buf, e.Name)
			if err := writeValue(buf, e.Value, depth+1); err != nil {
				return err
			}
		}
		buf.WriteByte(byte(TagEnd))
	case TagIntArray:
		writeInt32(buf, int32(len(v.Ints)))
		for _, n := range v.Ints {
			writeInt32(buf, n)
		}
	case TagLongArray:
		writeInt32(buf, int32(len(v.Longs)))
		for _, n := range v.Longs {
			writeInt64(buf, n)
		}
	default:
		return fmt.Errorf("%w: %d", ErrBadTag, v.Type)
	}
	return nil
}
