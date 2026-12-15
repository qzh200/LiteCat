// Package formats reads and writes Minecraft schematic containers
// (.litematic, Sponge .schem, MCEdit .schematic and vanilla structure .nbt).
package formats

import (
	"fmt"
	"strings"

	"litecat/internal/model"
	"litecat/internal/nbt"
)

// EncodeResult carries encoded bytes plus non-fatal export warnings.
type EncodeResult struct {
	Data     []byte
	Warnings []string
}

// Decode parses bytes in the given format. If format is empty it is detected
// from the container's structure.
func Decode(data []byte, format model.Format) (*model.Document, error) {
	root, rootName, comp, err := nbt.DecodeAny(data)
	if err != nil {
		return nil, fmt.Errorf("读取 NBT 失败: %w", err)
	}
	if root.Type != nbt.TagCompound {
		return nil, fmt.Errorf("NBT 根节点不是 Compound")
	}
	if format == "" {
		format = detectFormat(root)
		if format == "" {
			return nil, fmt.Errorf("无法识别的投影文件格式")
		}
	}
	var doc *model.Document
	switch format {
	case model.FormatLitematic:
		doc, err = decodeLitematic(root)
	case model.FormatSchem:
		doc, err = decodeSchem(root)
	case model.FormatSchematic:
		doc, err = decodeSchematic(root)
	case model.FormatNBT:
		doc, err = decodeStructure(root)
	default:
		return nil, fmt.Errorf("不支持的格式: %s", format)
	}
	if err != nil {
		return nil, err
	}
	doc.Format = format
	_ = rootName
	_ = comp
	return doc, nil
}

// Encode serializes a document into a format.
func Encode(doc *model.Document, format model.Format) (EncodeResult, error) {
	if doc == nil {
		return EncodeResult{}, fmt.Errorf("文档为空")
	}
	switch format {
	case model.FormatLitematic:
		return encodeLitematic(doc)
	case model.FormatSchem:
		return encodeSchem(doc)
	case model.FormatSchematic:
		return encodeSchematic(doc)
	case model.FormatNBT:
		return encodeStructure(doc)
	}
	return EncodeResult{}, fmt.Errorf("不支持的格式: %s", format)
}

// detectFormat classifies a root compound by its structural fields rather than
// its root tag name (real .litematic files use an empty root name).
func detectFormat(root nbt.Value) model.Format {
	if root.Has("Regions") {
		if _, ok := root.Get("Regions").AsCompound(); ok {
			return model.FormatLitematic
		}
	}
	container := root
	if sub, ok := root.Lookup("Schematic"); ok && sub.Type == nbt.TagCompound {
		// Sponge v3 nests everything under a Schematic compound.
		if _, hasWidth := container.Lookup("Width"); !hasWidth {
			container = sub
		}
	}
	if blocks, ok := container.Lookup("Blocks"); ok {
		if blocks.Type == nbt.TagCompound {
			return model.FormatSchem
		}
		if blocks.Type == nbt.TagByteArray {
			return model.FormatSchematic
		}
	}
	if container.Has("BlockData") || container.Has("Palette") || container.Has("BlockPalette") {
		if _, ok := container.Get("Palette").AsCompound(); ok || container.Has("BlockData") {
			return model.FormatSchem
		}
	}
	if container.Has("size") && container.Has("palette") && container.Has("blocks") {
		return model.FormatNBT
	}
	if root.Has("size") && root.Has("palette") && root.Has("blocks") {
		return model.FormatNBT
	}
	return ""
}

// readVec3Compound reads {x,y,z} ints.
func readVec3Compound(v nbt.Value) (model.Vec3, bool) {
	if v.Type != nbt.TagCompound {
		return model.Vec3{}, false
	}
	x, okx := v.Get("x").AsInt()
	y, oky := v.Get("y").AsInt()
	z, okz := v.Get("z").AsInt()
	if !okx || !oky || !okz {
		return model.Vec3{}, false
	}
	return model.Vec3{X: x, Y: y, Z: z}, true
}

func writeVec3Compound(v model.Vec3) nbt.Value {
	return nbt.NewCompound(
		nbt.Entry{Name: "x", Value: nbt.NewInt(int32(v.X))},
		nbt.Entry{Name: "y", Value: nbt.NewInt(int32(v.Y))},
		nbt.Entry{Name: "z", Value: nbt.NewInt(int32(v.Z))},
	)
}

func readVec3List(v nbt.Value) (model.Vec3, bool) {
	if v.Type != nbt.TagIntArray {
		items, ok := v.AsList()
		if !ok || len(items) != 3 {
			return model.Vec3{}, false
		}
		x, okx := items[0].AsInt()
		y, oky := items[1].AsInt()
		z, okz := items[2].AsInt()
		if !okx || !oky || !okz {
			return model.Vec3{}, false
		}
		return model.Vec3{X: x, Y: y, Z: z}, true
	}
	if len(v.Ints) != 3 {
		return model.Vec3{}, false
	}
	return model.Vec3{X: int(v.Ints[0]), Y: int(v.Ints[1]), Z: int(v.Ints[2])}, true
}

func writeVec3List(v model.Vec3) nbt.Value {
	return nbt.NewList(nbt.TagInt, []nbt.Value{
		nbt.NewInt(int32(v.X)), nbt.NewInt(int32(v.Y)), nbt.NewInt(int32(v.Z)),
	})
}

// readProps converts a Properties compound into strings. Non-string scalars
// are stringified because downstream only compares values.
func readProps(v nbt.Value) map[string]string {
	entries, ok := v.AsCompound()
	if !ok || len(entries) == 0 {
		return nil
	}
	props := make(map[string]string, len(entries))
	for _, e := range entries {
		switch e.Value.Type {
		case nbt.TagString:
			props[e.Name] = e.Value.Str
		case nbt.TagByte, nbt.TagShort, nbt.TagInt, nbt.TagLong:
			props[e.Name] = fmt.Sprintf("%d", e.Value.Int)
		case nbt.TagFloat, nbt.TagDouble:
			props[e.Name] = fmt.Sprintf("%g", e.Value.Float)
		default:
			props[e.Name] = ""
		}
	}
	return props
}

func propsToNBT(props map[string]string) nbt.Value {
	keys := model.SortedKeys(props)
	entries := make([]nbt.Entry, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, nbt.Entry{Name: k, Value: nbt.NewString(props[k])})
	}
	return nbt.NewCompound(entries...)
}

// legacyExportWarnings reports pseudo states that cannot be represented as
// real block names in modern formats.
func legacyExportWarnings(regions []*model.Region) []string {
	seen := map[string]bool{}
	var names []string
	for _, r := range regions {
		for _, st := range r.Palette {
			if strings.HasPrefix(st.Name, "legacy:") && !seen[st.Name] {
				seen[st.Name] = true
				names = append(names, st.Name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > 5 {
		names = append(names[:5], fmt.Sprintf("… 共 %d 种", len(seen)))
	}
	return []string{"旧版方块缺少现代映射，已按原样名称导出: " + strings.Join(names, ", ")}
}
