package nbt

import "bytes"
import "cmp"
import "compress/gzip"
import "compress/zlib"
import "encoding/binary"
import "errors"
import "fmt"
import "io"
import "math"
import "slices"
import "strings"

type Type byte

const TagEnd, TagByte, TagShort, TagInt, TagLong, TagFloat, TagDouble, TagByteArray, TagString, TagList, TagCompound, TagIntArray, TagLongArray Type = 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12

type Entry struct {
	Name  string
	Value Value
}
type Value struct {
	Type     Type
	Int      int64
	Float    float64
	Str      string
	Bytes    []byte
	Ints     []int32
	Longs    []int64
	ListType Type
	List     []Value
	Entries  []Entry
}

func NewByte(v int8) Value                { return Value{Type: TagByte, Int: int64(v)} }
func NewShort(v int16) Value              { return Value{Type: TagShort, Int: int64(v)} }
func NewInt(v int32) Value                { return Value{Type: TagInt, Int: int64(v)} }
func NewLong(v int64) Value               { return Value{Type: TagLong, Int: v} }
func NewFloat(v float32) Value            { return Value{Type: TagFloat, Float: float64(v)} }
func NewDouble(v float64) Value           { return Value{Type: TagDouble, Float: v} }
func NewString(v string) Value            { return Value{Type: TagString, Str: v} }
func NewByteArray(v []byte) Value         { return Value{Type: TagByteArray, Bytes: v} }
func NewIntArray(v []int32) Value         { return Value{Type: TagIntArray, Ints: v} }
func NewLongArray(v []int64) Value        { return Value{Type: TagLongArray, Longs: v} }
func NewList(e Type, items []Value) Value { return Value{Type: TagList, ListType: e, List: items} }
func NewCompound(entries ...Entry) Value  { return Value{Type: TagCompound, Entries: entries} }
func (v Value) find(name string) int {
	return slices.IndexFunc(v.Entries, func(e Entry) bool { return e.Name == name })
}
func (v *Value) Set(name string, child Value) {
	if i := v.find(name); i >= 0 {
		v.Entries[i].Value = child
		return
	}
	v.Entries = append(v.Entries, Entry{name, child})
}
func (v *Value) Delete(name string) {
	if i := v.find(name); i >= 0 {
		v.Entries = append(v.Entries[:i], v.Entries[i+1:]...)
	}
}
func (v Value) Lookup(name string) (Value, bool) {
	if i := v.find(name); v.Type == TagCompound && i >= 0 {
		return v.Entries[i].Value, true
	}
	return Value{}, false
}
func (v Value) Get(name string) Value { c, _ := v.Lookup(name); return c }
func (v Value) Has(name string) bool  { _, ok := v.Lookup(name); return ok }
func (v Value) AsInt64() (int64, bool) {
	if v.Type < TagByte || v.Type > TagLong {
		return 0, false
	}
	b := 8 << (v.Type - TagByte)
	return v.Int << (64 - b) >> (64 - b), true
}
func (v Value) AsInt32() (int32, bool) { n, ok := v.AsInt64(); return int32(n), ok }
func (v Value) AsInt() (int, bool)     { n, ok := v.AsInt64(); return int(n), ok }
func typed[T any](ok bool, val T) (T, bool) {
	if !ok {
		var z T
		return z, false
	}
	return val, true
}
func (v Value) AsFloat64() (float64, bool) {
	return typed(v.Type == TagFloat || v.Type == TagDouble, v.Float)
}
func (v Value) AsString() (string, bool)    { return typed(v.Type == TagString, v.Str) }
func (v Value) AsList() ([]Value, bool)     { return typed(v.Type == TagList, v.List) }
func (v Value) AsCompound() ([]Entry, bool) { return typed(v.Type == TagCompound, v.Entries) }
func cloneSlice[T any](s []T) []T           { return append([]T(nil), s...) }
func (v Value) Clone() Value {
	out := v
	out.Bytes, out.Ints, out.Longs = cloneSlice(v.Bytes), cloneSlice(v.Ints), cloneSlice(v.Longs)
	out.List = slices.Clone(v.List)
	for i := range out.List {
		out.List[i] = out.List[i].Clone()
	}
	out.Entries = slices.Clone(v.Entries)
	for i := range out.Entries {
		out.Entries[i].Value = out.Entries[i].Value.Clone()
	}
	return out
}

var debugPrim = map[Type]func(Value) string{TagByte: func(v Value) string { return fmt.Sprintf("%d", v.Int) }, TagShort: func(v Value) string { return fmt.Sprintf("%d", v.Int) }, TagInt: func(v Value) string { return fmt.Sprintf("%d", v.Int) }, TagLong: func(v Value) string { return fmt.Sprintf("%d", v.Int) }, TagFloat: func(v Value) string { return fmt.Sprintf("%g", v.Float) }, TagDouble: func(v Value) string { return fmt.Sprintf("%g", v.Float) }, TagString: func(v Value) string { return fmt.Sprintf("%q", v.Str) }, TagByteArray: func(v Value) string { return fmt.Sprintf("bytes%v", v.Bytes) }, TagIntArray: func(v Value) string { return fmt.Sprintf("ints%v", v.Ints) }, TagLongArray: func(v Value) string { return fmt.Sprintf("longs%v", v.Longs) }, TagEnd: func(v Value) string { return "end" }}

func (v Value) DebugString() string {
	if f := debugPrim[v.Type]; f != nil {
		return f(v)
	}
	switch v.Type {
	case TagList:
		parts := make([]string, len(v.List))
		for i, x := range v.List {
			parts[i] = x.DebugString()
		}
		return "[" + strings.Join(parts, ",") + "]"
	case TagCompound:
		parts := make([]string, len(v.Entries))
		for i, e := range v.Entries {
			parts[i] = e.Name + ":" + e.Value.DebugString()
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	return ""
}

type Compression uint8

const Raw, GZip, ZLib Compression = 0, 1, 2

var compNames = map[Compression]string{Raw: "raw", GZip: "gzip", ZLib: "zlib"}

func (c Compression) String() string { return cmp.Or(compNames[c], "raw") }

const MaxDecompressed, maxDepth, maxCollection = 512 << 20, 512, 1 << 28

var ErrEmpty, ErrTruncated, ErrBadTag, ErrTooLarge, ErrBadListType = errors.New("nbt: empty payload"), errors.New("nbt: truncated payload"), errors.New("nbt: unknown tag type"), errors.New("nbt: payload exceeds limit"), errors.New("nbt: list element type mismatch")

func Sniff(data []byte) Compression {
	switch {
	case len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b:
		return GZip
	case len(data) >= 2 && data[0]&0x0f == 0x08 && (int(data[0])<<8|int(data[1]))%31 == 0:
		return ZLib
	}
	return Raw
}
func DecodeContainer(data []byte) ([]byte, Compression, error) {
	if len(data) == 0 {
		return nil, Raw, ErrEmpty
	}
	comp := Sniff(data)
	if comp == Raw {
		if len(data) > MaxDecompressed {
			return nil, comp, ErrTooLarge
		}
		return data, comp, nil
	}
	open := func(r io.Reader) (io.ReadCloser, error) { return zlib.NewReader(r) }
	if comp == GZip {
		open = func(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) }
	}
	zr, err := open(bytes.NewReader(data))
	if err != nil {
		return nil, comp, fmt.Errorf("nbt: %s container: %w", comp, err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	n, err := buf.ReadFrom(io.LimitReader(zr, MaxDecompressed+1))
	if err != nil {
		return nil, comp, fmt.Errorf("nbt: %s container: %w", comp, err)
	}
	if n > MaxDecompressed {
		return nil, comp, ErrTooLarge
	}
	return buf.Bytes(), comp, nil
}
func EncodeContainer(payload []byte, comp Compression) ([]byte, error) {
	if comp == Raw {
		return payload, nil
	}
	if comp != GZip && comp != ZLib {
		return nil, ErrBadTag
	}
	var buf bytes.Buffer
	var w io.WriteCloser = gzip.NewWriter(&buf)
	if comp == ZLib {
		w = zlib.NewWriter(&buf)
	}
	_, err := w.Write(payload)
	if err = cmp.Or(err, w.Close()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func Decode(data []byte) (val Value, name string, err error) {
	r := &reader{data: data}
	typ := r.u8()
	if len(data) == 0 || Type(typ) == TagEnd {
		return Value{}, "", ErrEmpty
	}
	name, val = r.str(), r.value(Type(typ), 0)
	if r.err != nil {
		return Value{}, name, r.err
	}
	return
}
func DecodeAny(data []byte) (root Value, name string, comp Compression, err error) {
	var payload []byte
	if payload, comp, err = DecodeContainer(data); err == nil {
		root, name, err = Decode(payload)
	}
	return
}

type reader struct {
	data []byte
	pos  int
	err  error
}

func (r *reader) fail(err error)       { r.err = cmp.Or(r.err, err) }
func (r *reader) zero(err error) Value { r.fail(err); return Value{} }
func (r *reader) remaining() int       { return len(r.data) - r.pos }
func (r *reader) take(n int) []byte {
	if r.err != nil || n < 0 || n > len(r.data)-r.pos {
		r.fail(ErrTruncated)
		return nil
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b
}
func (r *reader) u8() byte { return r.bytes(1)[0] }
func (r *reader) bytes(n int) []byte {
	if b := r.take(n); len(b) == n {
		return b
	}
	return make([]byte, max(n, 0))
}
func (r *reader) i16() int16   { return int16(binary.BigEndian.Uint16(r.bytes(2))) }
func (r *reader) i32() int32   { return int32(binary.BigEndian.Uint32(r.bytes(4))) }
func (r *reader) i64() int64   { return int64(binary.BigEndian.Uint64(r.bytes(8))) }
func (r *reader) f32() float32 { return math.Float32frombits(binary.BigEndian.Uint32(r.bytes(4))) }
func (r *reader) f64() float64 { return math.Float64frombits(binary.BigEndian.Uint64(r.bytes(8))) }
func (r *reader) str() string  { return string(r.bytes(int(r.i16()))) }
func readArray[T any](n int, read func() T) []T {
	arr := make([]T, n)
	for i := range arr {
		arr[i] = read()
	}
	return arr
}

var scalarReaders = map[Type]func(*reader) Value{TagByte: func(r *reader) Value { return NewByte(int8(r.u8())) }, TagShort: func(r *reader) Value { return NewShort(r.i16()) }, TagInt: func(r *reader) Value { return NewInt(r.i32()) }, TagLong: func(r *reader) Value { return NewLong(r.i64()) }, TagFloat: func(r *reader) Value { return NewFloat(r.f32()) }, TagDouble: func(r *reader) Value { return NewDouble(r.f64()) }, TagByteArray: func(r *reader) Value { return NewByteArray(append([]byte(nil), r.take(int(r.i32()))...)) }, TagString: func(r *reader) Value { return NewString(r.str()) }}

func (r *reader) value(t Type, depth int) Value {
	if depth > maxDepth {
		return r.zero(ErrTooLarge)
	}
	if rd := scalarReaders[t]; rd != nil {
		return rd(r)
	}
	switch t {
	case TagList:
		elem, n := Type(r.u8()), r.i32()
		switch {
		case n < 0:
			return r.zero(ErrTruncated)
		case int(n) > maxCollection:
			return r.zero(ErrTooLarge)
		case elem == TagEnd && n > 0:
			return r.zero(ErrBadTag)
		}
		items := make([]Value, 0, min(int(n), 1<<16))
		for range n {
			items = append(items, r.value(elem, depth+1))
			if r.err != nil {
				return Value{}
			}
		}
		return NewList(elem, items)
	case TagCompound:
		var entries []Entry
		for ct := r.u8(); r.err == nil && Type(ct) != TagEnd; ct = r.u8() {
			name, val := r.str(), r.value(Type(ct), depth+1)
			entries = append(entries, Entry{name, val})
			if len(entries) > maxCollection {
				return r.zero(ErrTooLarge)
			}
		}
		if r.err != nil {
			return Value{}
		}
		return NewCompound(entries...)
	case TagIntArray, TagLongArray:
		n, width := r.i32(), 4<<(t-TagIntArray)
		if n < 0 || int64(n)*int64(width) > int64(r.remaining()) {
			return r.zero(ErrTruncated)
		}
		if t == TagLongArray {
			return NewLongArray(readArray(int(n), r.i64))
		}
		return NewIntArray(readArray(int(n), r.i32))
	}
	return r.zero(fmt.Errorf("%w: %d", ErrBadTag, t))
}

type writer struct {
	buf bytes.Buffer
	err error
}

func (w *writer) fail(err error) { w.err = cmp.Or(w.err, err) }
func (w *writer) u8(b byte)      { w.buf.WriteByte(b) }
func (w *writer) num(v uint64, n int) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v<<uint(64-8*n))
	w.buf.Write(b[:n])
}
func (w *writer) str(s string) {
	n := min(len(s), math.MaxUint16)
	w.num(uint64(n), 2)
	w.buf.WriteString(s[:n])
}

var scalarEncoders = map[Type]func(*writer, Value){TagByte: func(w *writer, v Value) { w.num(uint64(v.Int), 1) }, TagShort: func(w *writer, v Value) { w.num(uint64(v.Int), 2) }, TagInt: func(w *writer, v Value) { w.num(uint64(v.Int), 4) }, TagLong: func(w *writer, v Value) { w.num(uint64(v.Int), 8) }, TagFloat: func(w *writer, v Value) { w.num(uint64(math.Float32bits(float32(v.Float))), 4) }, TagDouble: func(w *writer, v Value) { w.num(math.Float64bits(v.Float), 8) }, TagString: func(w *writer, v Value) { w.str(v.Str) }}

func Encode(rootName string, root Value) ([]byte, error) {
	if root.Type == TagEnd {
		return nil, ErrEmpty
	}
	w := &writer{}
	w.u8(byte(root.Type))
	w.str(rootName)
	writeValue(w, root, 0)
	if w.err != nil {
		return nil, w.err
	}
	return w.buf.Bytes(), nil
}
func EncodeAny(rootName string, root Value, comp Compression) (out []byte, err error) {
	var raw []byte
	if raw, err = Encode(rootName, root); err == nil {
		out, err = EncodeContainer(raw, comp)
	}
	return
}
func writeValue(w *writer, v Value, depth int) {
	if depth > maxDepth {
		w.fail(ErrTooLarge)
		return
	}
	if enc := scalarEncoders[v.Type]; enc != nil {
		enc(w, v)
		return
	}
	switch v.Type {
	case TagByteArray:
		w.num(uint64(uint32(len(v.Bytes))), 4)
		w.buf.Write(v.Bytes)
	case TagList:
		elem := v.ListType
		if elem == TagEnd && len(v.List) > 0 {
			elem = v.List[0].Type
		}
		w.u8(byte(elem))
		w.num(uint64(uint32(len(v.List))), 4)
		for i, item := range v.List {
			if item.Type != elem {
				w.fail(fmt.Errorf("%w: item %d is %d, list type is %d", ErrBadListType, i, item.Type, elem))
				return
			}
			writeValue(w, item, depth+1)
		}
	case TagCompound:
		for _, e := range v.Entries {
			if e.Value.Type == TagEnd {
				continue
			}
			w.u8(byte(e.Value.Type))
			w.str(e.Name)
			writeValue(w, e.Value, depth+1)
		}
		w.u8(byte(TagEnd))
	case TagIntArray:
		w.num(uint64(uint32(len(v.Ints))), 4)
		_ = binary.Write(&w.buf, binary.BigEndian, v.Ints)
	case TagLongArray:
		w.num(uint64(uint32(len(v.Longs))), 4)
		_ = binary.Write(&w.buf, binary.BigEndian, v.Longs)
	default:
		w.fail(fmt.Errorf("%w: %d", ErrBadTag, v.Type))
	}
}
