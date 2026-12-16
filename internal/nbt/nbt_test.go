package nbt

import (
	"errors"
	"testing"
)

func ck(t *testing.T, ok bool, f string, a ...any) {
	if !ok {
		t.Fatalf(f, a...)
	}
}
func sampleRoot() Value {
	return NewCompound(Entry{"byte", NewByte(-7)}, Entry{"short", NewShort(1234)}, Entry{"int", NewInt(-123456)}, Entry{"long", NewLong(0x0123456789abcdef)}, Entry{"float", NewFloat(1.5)}, Entry{"double", NewDouble(3.25)}, Entry{"bytes", NewByteArray([]byte{1, 2, 3, 255})}, Entry{"string", NewString("你好, minecraft")}, Entry{"ints", NewIntArray([]int32{1, -2, 3})}, Entry{"longs", NewLongArray([]int64{4, -5, 6})}, Entry{"list", NewList(TagInt, []Value{NewInt(10), NewInt(20)})}, Entry{"emptyList", NewList(TagEnd, nil)}, Entry{"nested", NewCompound(Entry{"flag", NewByte(1)})})
}
func TestNBT(t *testing.T) {
	root := sampleRoot()
	for _, comp := range []Compression{Raw, GZip, ZLib} {
		data, err := EncodeAny("", root, comp)
		ck(t, err == nil, "%v encode: %v", comp, err)
		got, name, gotComp, err := DecodeAny(data)
		ck(t, err == nil, "%v decode: %v", comp, err)
		ck(t, gotComp == comp && name == "" && got.DebugString() == root.DebugString(), "%v: comp=%v name=%q want %s got %s", comp, gotComp, name, root.DebugString(), got.DebugString())
	}
	root, name, err := Decode([]byte{byte(TagCompound), 0, 9, 'S', 'c', 'h', 'e', 'm', 'a', 't', 'i', 'c', byte(TagShort), 0, 5, 'W', 'i', 'd', 't', 'h', 0, 2, byte(TagEnd)})
	ck(t, err == nil, "%v", err)
	ck(t, name == "Schematic" && root.Has("Width"), "name=%q hasWidth=%v", name, root.Has("Width"))
	width, ok := root.Get("Width").AsInt32()
	ck(t, ok && width == 2, "Width = %d, %v", width, ok)
	gz, _ := EncodeContainer([]byte("x"), GZip)
	zl, _ := EncodeContainer([]byte("x"), ZLib)
	ck(t, Sniff(gz) == GZip && Sniff(zl) == ZLib && Sniff([]byte{0x0a, 0x00, 0x00}) == Raw, "sniff gz=%v zl=%v raw=%v", Sniff(gz), Sniff(zl), Sniff([]byte{0x0a, 0, 0}))
	raw, err := Encode("", sampleRoot())
	ck(t, err == nil, "%v", err)
	for cut := 1; cut < len(raw); cut += 7 {
		_, _, err := Decode(raw[:cut])
		ck(t, err != nil, "truncated at %d accepted", cut)
	}
	_, _, err = Decode([]byte{byte(TagCompound), 0, 0, byte(TagByteArray), 0, 3, 'a', 'r', 'r', 0x7f, 0xff, 0xff, 0xff, 1, 2})
	ck(t, err != nil && errors.Is(err, ErrTruncated), "huge array err = %v", err)
	v := NewCompound(Entry{"b", NewInt(2)}, Entry{"a", NewInt(1)})
	v.Set("b", NewInt(3))
	v.Set("c", NewInt(4))
	ck(t, len(v.Entries) == 3 && v.Entries[0].Name == "b" && v.Entries[1].Name == "a" && v.Entries[2].Name == "c", "order = %v", v.Entries)
	n, _ := v.Get("b").AsInt32()
	ck(t, n == 3, "b = %d", n)
	v.Delete("a")
	ck(t, !v.Has("a") && len(v.Entries) == 2, "delete failed: %v", v.Entries)
	_, err = Encode("", NewCompound(Entry{"list", NewList(TagInt, []Value{NewInt(1), NewString("x")})}))
	ck(t, errors.Is(err, ErrBadListType), "err = %v", err)
}
