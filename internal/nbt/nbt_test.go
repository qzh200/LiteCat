package nbt

import (
	"bytes"
	"errors"
	"testing"
)

func sampleRoot() Value {
	return NewCompound(
		Entry{"byte", NewByte(-7)},
		Entry{"short", NewShort(1234)},
		Entry{"int", NewInt(-123456)},
		Entry{"long", NewLong(0x0123456789abcdef)},
		Entry{"float", NewFloat(1.5)},
		Entry{"double", NewDouble(3.25)},
		Entry{"bytes", NewByteArray([]byte{1, 2, 3, 255})},
		Entry{"string", NewString("你好, minecraft")},
		Entry{"ints", NewIntArray([]int32{1, -2, 3})},
		Entry{"longs", NewLongArray([]int64{4, -5, 6})},
		Entry{"list", NewList(TagInt, []Value{NewInt(10), NewInt(20)})},
		Entry{"emptyList", NewList(TagEnd, nil)},
		Entry{"nested", NewCompound(Entry{"flag", NewByte(1)})},
	)
}

func TestRoundTripRawAndCompressed(t *testing.T) {
	root := sampleRoot()
	for _, comp := range []Compression{Raw, GZip, ZLib} {
		data, err := EncodeAny("", root, comp)
		if err != nil {
			t.Fatalf("%v encode: %v", comp, err)
		}
		got, name, gotComp, err := DecodeAny(data)
		if err != nil {
			t.Fatalf("%v decode: %v", comp, err)
		}
		if gotComp != comp {
			t.Fatalf("%v: sniffed %v", comp, gotComp)
		}
		if name != "" {
			t.Fatalf("%v: root name %q", comp, name)
		}
		if got.DebugString() != root.DebugString() {
			t.Fatalf("%v: roundtrip mismatch\nwant %s\ngot  %s", comp, root.DebugString(), got.DebugString())
		}
	}
}

func TestDecodeKnownWireFormat(t *testing.T) {
	// Root compound named "Schematic" with Width short 2 and Name string "hi".
	var buf bytes.Buffer
	buf.WriteByte(byte(TagCompound))
	buf.Write([]byte{0, 9, 'S', 'c', 'h', 'e', 'm', 'a', 't', 'i', 'c'})
	buf.WriteByte(byte(TagShort))
	buf.Write([]byte{0, 5, 'W', 'i', 'd', 't', 'h'})
	buf.Write([]byte{0, 2})
	buf.WriteByte(byte(TagEnd))

	root, name, err := Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if name != "Schematic" {
		t.Fatalf("name = %q", name)
	}
	if !root.Has("Width") {
		t.Fatal("missing Width")
	}
	width, ok := root.Get("Width").AsInt32()
	if !ok || width != 2 {
		t.Fatalf("Width = %d, %v", width, ok)
	}
}

func TestSniffCompression(t *testing.T) {
	gz, _ := EncodeContainer([]byte("x"), GZip)
	zl, _ := EncodeContainer([]byte("x"), ZLib)
	if Sniff(gz) != GZip {
		t.Fatalf("gzip sniff = %v", Sniff(gz))
	}
	if Sniff(zl) != ZLib {
		t.Fatalf("zlib sniff = %v", Sniff(zl))
	}
	if Sniff([]byte{0x0a, 0x00, 0x00}) != Raw {
		t.Fatal("raw sniff")
	}
}

func TestDecodeRejectsTruncatedAndHugeLengths(t *testing.T) {
	root := sampleRoot()
	raw, err := Encode("", root)
	if err != nil {
		t.Fatal(err)
	}
	for cut := 1; cut < len(raw); cut += 7 {
		if _, _, err := Decode(raw[:cut]); err == nil {
			t.Fatalf("truncated at %d accepted", cut)
		}
	}
	// Compound with a ByteArray claiming 2^31-1 bytes.
	bad := []byte{byte(TagCompound), 0, 0, byte(TagByteArray), 0, 3, 'a', 'r', 'r', 0x7f, 0xff, 0xff, 0xff, 1, 2}
	if _, _, err := Decode(bad); err == nil || !errors.Is(err, ErrTruncated) {
		t.Fatalf("huge array err = %v", err)
	}
}

func TestCompoundOrderAndSet(t *testing.T) {
	v := NewCompound(Entry{"b", NewInt(2)}, Entry{"a", NewInt(1)})
	v.Set("b", NewInt(3))
	v.Set("c", NewInt(4))
	keys := []string{}
	for _, e := range v.Entries {
		keys = append(keys, e.Name)
	}
	if len(keys) != 3 || keys[0] != "b" || keys[1] != "a" || keys[2] != "c" {
		t.Fatalf("order = %v", keys)
	}
	if n, _ := v.Get("b").AsInt32(); n != 3 {
		t.Fatalf("b = %d", n)
	}
	v.Delete("a")
	if v.Has("a") || len(v.Entries) != 2 {
		t.Fatalf("delete failed: %v", v.Entries)
	}
}

func TestEncodeRejectsMixedList(t *testing.T) {
	bad := NewCompound(Entry{"list", NewList(TagInt, []Value{NewInt(1), NewString("x")})})
	if _, err := Encode("", bad); !errors.Is(err, ErrBadListType) {
		t.Fatalf("err = %v", err)
	}
}
