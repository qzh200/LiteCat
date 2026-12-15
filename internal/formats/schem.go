package formats

import (
	"fmt"

	"litecat/internal/model"
	"litecat/internal/nbt"
)

func decodeSchem(root nbt.Value) (*model.Document, error) {
	container := root
	if sub, ok := root.Lookup("Schematic"); ok && sub.Type == nbt.TagCompound {
		if !container.Has("Width") {
			container = sub
		}
	}
	width := readUnsignedShort(container.Get("Width"))
	height := readUnsignedShort(container.Get("Height"))
	length := readUnsignedShort(container.Get("Length"))
	if width <= 0 || height <= 0 || length <= 0 {
		return nil, fmt.Errorf("Sponge 投影缺少有效的 Width/Height/Length")
	}
	volume := int64(width) * int64(height) * int64(length)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("Sponge 投影体积 %d 超过上限 %d", volume, model.MaxVolume)
	}

	var blocksNode nbt.Value
	hasBlocks := false
	if b, ok := container.Lookup("Blocks"); ok && b.Type == nbt.TagCompound {
		blocksNode = b
		hasBlocks = true
	}

	paletteVal := nbt.Value{}
	foundPalette := false
	if hasBlocks {
		if p, ok := firstOf(blocksNode, "Palette", "BlockPalette"); ok {
			paletteVal, foundPalette = p, true
		}
	}
	if !foundPalette {
		if p, ok := firstOf(container, "Palette", "BlockPalette"); ok {
			paletteVal, foundPalette = p, true
		}
	}
	if !foundPalette {
		return nil, fmt.Errorf("Sponge 投影缺少 Palette")
	}

	doc := model.NewDocument(model.FormatSchem)
	doc.FormatVersion = int32Or(container.Get("Version"), 1)
	if doc.FormatVersion == 0 {
		doc.FormatVersion = 1
	}
	if dv := int32Or(container.Get("DataVersion"), 0); dv > 0 {
		doc.DataVersion = dv
	}
	if meta, ok := container.Lookup("Metadata"); ok && meta.Type == nbt.TagCompound {
		doc.Name = stringOr(meta.Get("Name"), "")
		doc.Author = stringOr(meta.Get("Author"), "")
	} else if meta, ok := root.Lookup("Metadata"); ok && meta.Type == nbt.TagCompound {
		doc.Name = stringOr(meta.Get("Name"), "")
		doc.Author = stringOr(meta.Get("Author"), "")
	}

	palette, issues := decodeSchemPalette(paletteVal)
	doc.Issues = append(doc.Issues, issues...)

	var dataVal nbt.Value
	foundData := false
	if hasBlocks {
		if d, ok := firstOf(blocksNode, "Data", "BlockData"); ok {
			dataVal, foundData = d, true
		}
	}
	if !foundData {
		if d, ok := firstOf(container, "BlockData", "Data"); ok {
			dataVal, foundData = d, true
		}
	}
	if !foundData {
		if d, ok := firstOf(root, "BlockData", "Data"); ok {
			dataVal, foundData = d, true
		}
	}

	indices := make([]uint32, int(volume))
	missing := 0
	switch dataVal.Type {
	case nbt.TagByteArray:
		var err error
		indices, missing, err = decodeVarintIndices(dataVal.Bytes, int(volume))
		if err != nil {
			return nil, fmt.Errorf("Sponge BlockData: %w", err)
		}
	case nbt.TagIntArray:
		for i := range indices {
			if i < len(dataVal.Ints) && dataVal.Ints[i] >= 0 {
				indices[i] = uint32(dataVal.Ints[i])
			} else if i >= len(dataVal.Ints) {
				missing++
			}
		}
	default:
		return nil, fmt.Errorf("Sponge 投影缺少 BlockData/Data")
	}
	if missing > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("BlockData 提前结束，缺失的 %d 个方块按 palette[0] 填充", missing))
	}
	invalid := 0
	for i, idx := range indices {
		if int(idx) >= len(palette) {
			invalid++
			indices[i] = 0
		}
	}
	if invalid > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("有 %d 个方块索引超出调色板，已按 palette[0] 处理", invalid))
	}

	origin := model.Vec3{}
	if off, ok := readVec3List(container.Get("Offset")); ok {
		origin = off
	}
	region, err := model.NewRegion("Schematic", origin, model.Vec3{X: width, Y: height, Z: length}, palette, indices)
	if err != nil {
		return nil, err
	}
	if doc.Name == "" {
		doc.Name = "Schematic"
	}
	doc.AddRegion(region)
	return doc, nil
}

func readUnsignedShort(v nbt.Value) int {
	if v.Type == nbt.TagShort {
		return int(uint16(int16(v.Int)))
	}
	if n, ok := v.AsInt(); ok {
		return n
	}
	return 0
}

func firstOf(node nbt.Value, keys ...string) (nbt.Value, bool) {
	for _, k := range keys {
		if v, ok := node.Lookup(k); ok {
			return v, true
		}
	}
	return nbt.Value{}, false
}

func decodeSchemPalette(v nbt.Value) ([]model.BlockState, []string) {
	entries, ok := v.AsCompound()
	if !ok || len(entries) == 0 {
		return []model.BlockState{model.AirState()}, []string{"Palette 为空，按单一空气处理"}
	}
	byIndex := map[int]model.BlockState{}
	maxIndex := -1
	var issues []string
	badStates := 0
	for _, e := range entries {
		idx, ok := e.Value.AsInt()
		if !ok || idx < 0 || idx > 1<<20 {
			issues = append(issues, fmt.Sprintf("Palette 条目 %q 的索引无效，已忽略", e.Name))
			continue
		}
		st, err := model.ParseState(e.Name)
		if err != nil {
			badStates++
			st = model.AirState()
		}
		byIndex[idx] = st
		if idx > maxIndex {
			maxIndex = idx
		}
	}
	if badStates > 0 {
		issues = append(issues, fmt.Sprintf("Palette 中有 %d 个方块状态无法解析，已用空气占位", badStates))
	}
	if maxIndex < 0 {
		return []model.BlockState{model.AirState()}, append(issues, "Palette 没有有效条目，按单一空气处理")
	}
	palette := make([]model.BlockState, maxIndex+1)
	for i := range palette {
		if st, ok := byIndex[i]; ok {
			palette[i] = st
		} else {
			palette[i] = model.AirState()
		}
	}
	return palette, issues
}

// decodeVarintIndices decodes Sponge's varint[] block array. A truncated array
// leaves the remaining cells at palette[0]; missing reports how many.
func decodeVarintIndices(data []byte, volume int) (indices []uint32, missing int, err error) {
	indices = make([]uint32, volume)
	pos := 0
	for i := range volume {
		if pos >= len(data) {
			missing = volume - i
			break
		}
		var value uint64
		var shift uint
		for {
			if pos >= len(data) {
				return nil, 0, fmt.Errorf("varint 在第 %d 字节处截断", pos)
			}
			b := data[pos]
			pos++
			value |= uint64(b&0x7f) << shift
			if b&0x80 == 0 {
				break
			}
			shift += 7
			if shift >= 35 {
				return nil, 0, fmt.Errorf("varint 超过 5 字节")
			}
		}
		if value > 0xffffffff {
			return nil, 0, fmt.Errorf("varint 超出 32 位")
		}
		indices[i] = uint32(value)
	}
	return indices, missing, nil
}

func encodeVarints(indices []uint32) []byte {
	out := make([]byte, 0, len(indices))
	for _, raw := range indices {
		v := raw
		for v >= 0x80 {
			out = append(out, byte(v&0x7f)|0x80)
			v >>= 7
		}
		out = append(out, byte(v))
	}
	return out
}

func encodeSchem(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}
	if flat.Size.X > 65535 || flat.Size.Y > 65535 || flat.Size.Z > 65535 {
		return EncodeResult{}, fmt.Errorf("尺寸 %dx%dx%d 超出 Sponge 投影的 unsigned short 范围", flat.Size.X, flat.Size.Y, flat.Size.Z)
	}

	// Sponge palette keys are strings; legacy variants that map to one modern
	// state collapse here.
	keys := make([]string, 0, len(flat.Palette))
	keyIndex := make(map[string]int, len(flat.Palette))
	remap := make([]uint32, len(flat.Palette))
	paletteEntries := make([]nbt.Entry, 0, len(flat.Palette))
	warnings := legacyExportWarnings(doc.Regions)
	collapsed := 0
	for i, st := range flat.Palette {
		if st.Name == "" {
			st.Name = "minecraft:air"
		}
		key := st.String()
		idx, ok := keyIndex[key]
		if !ok {
			idx = len(keys)
			keyIndex[key] = idx
			keys = append(keys, key)
			paletteEntries = append(paletteEntries, nbt.Entry{Name: key, Value: nbt.NewInt(int32(idx))})
		} else if st.Legacy != nil {
			collapsed++
		}
		remap[i] = uint32(idx)
	}
	if collapsed > 0 {
		warnings = append(warnings, fmt.Sprintf("%d 个旧版方块状态在 .schem 中合并为同一现代状态", collapsed))
	}
	indices := make([]uint32, len(flat.Blocks))
	for i, idx := range flat.Blocks {
		if int(idx) < len(remap) {
			indices[i] = remap[idx]
		}
	}

	metadata := nbt.NewCompound(
		nbt.Entry{Name: "Name", Value: nbt.NewString(nameOr(doc.Name, "LiteCat Schematic"))},
		nbt.Entry{Name: "Author", Value: nbt.NewString(doc.Author)},
	)
	blocks := nbt.NewCompound(
		nbt.Entry{Name: "Palette", Value: nbt.NewCompound(paletteEntries...)},
		nbt.Entry{Name: "Data", Value: nbt.NewByteArray(encodeVarints(indices))},
		nbt.Entry{Name: "BlockEntities", Value: nbt.NewList(nbt.TagCompound, nil)},
	)
	root := nbt.NewCompound(
		nbt.Entry{Name: "Version", Value: nbt.NewInt(2)},
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(dataVersionOr(doc))},
		nbt.Entry{Name: "Metadata", Value: metadata},
		nbt.Entry{Name: "Width", Value: nbt.NewShort(int16(uint16(flat.Size.X)))},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(int16(uint16(flat.Size.Y)))},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(int16(uint16(flat.Size.Z)))},
		nbt.Entry{Name: "Offset", Value: writeVec3List(flat.Origin)},
		nbt.Entry{Name: "PaletteMax", Value: nbt.NewInt(int32(len(keys)))},
		nbt.Entry{Name: "Blocks", Value: blocks},
	)
	data, err := nbt.EncodeAny("Schematic", root, nbt.GZip)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Data: data, Warnings: warnings}, nil
}

func nameOr(name, fallback string) string {
	if name != "" {
		return name
	}
	return fallback
}
