package formats

import (
	"fmt"

	"litecat/internal/model"
	"litecat/internal/nbt"
)

const (
	// LitematicaSchematicVersion is the schema version Litematica 1.20.1 reads.
	litematicSchemaVersion    = 6
	litematicSchemaSubVersion = 0
)

func decodeLitematic(root nbt.Value) (*model.Document, error) {
	regionsVal, ok := root.Lookup("Regions")
	if !ok || regionsVal.Type != nbt.TagCompound {
		return nil, fmt.Errorf("缺少 Regions 复合标签，不是有效的 .litematic 文件")
	}
	doc := model.NewDocument(model.FormatLitematic)
	doc.Software = "LiteCat"
	doc.DataVersion = model.DefaultDataVersion

	doc.LitematicVersion = int32Or(root.Get("Version"), 0)
	doc.SubVersion = int32Or(root.Get("SubVersion"), 0)
	doc.FormatVersion = doc.LitematicVersion
	if dv := int32Or(root.Get("MinecraftDataVersion"), 0); dv > 0 {
		doc.DataVersion = dv
	}
	if meta, ok := root.Lookup("Metadata"); ok && meta.Type == nbt.TagCompound {
		doc.Name = stringOr(meta.Get("Name"), "")
		doc.Author = stringOr(meta.Get("Author"), "")
		doc.Description = stringOr(meta.Get("Description"), "")
		doc.Software = stringOr(meta.Get("Software"), "")
	}
	declaredRegions := 0
	if meta, ok := root.Lookup("Metadata"); ok && meta.Type == nbt.TagCompound {
		declaredRegions = int(int32Or(meta.Get("RegionCount"), 0))
	}

	for _, pair := range regionsVal.Entries {
		if pair.Value.Type != nbt.TagCompound {
			doc.Issues = append(doc.Issues, fmt.Sprintf("区域 %q 不是 Compound，已跳过", pair.Name))
			continue
		}
		region, issues := decodeLitematicRegion(pair.Name, pair.Value)
		doc.Issues = append(doc.Issues, issues...)
		if region != nil {
			doc.AddRegion(region)
		}
	}
	if declaredRegions > 0 && declaredRegions != len(doc.Regions) {
		doc.Issues = append(doc.Issues, fmt.Sprintf("Metadata.RegionCount=%d，实际读取到 %d 个区域", declaredRegions, len(doc.Regions)))
	}
	if len(doc.Regions) == 0 {
		doc.Issues = append(doc.Issues, "文件中没有可用的区域")
	}
	return doc, nil
}

func decodeLitematicRegion(name string, node nbt.Value) (*model.Region, []string) {
	var issues []string
	pos, okPos := readVec3Compound(node.Get("Position"))
	size, okSize := readVec3Compound(node.Get("Size"))
	if !okPos || !okSize {
		return nil, []string{fmt.Sprintf("区域 %q 缺少 Position/Size，已跳过", name)}
	}
	if size.X == 0 || size.Y == 0 || size.Z == 0 {
		return nil, []string{fmt.Sprintf("区域 %q 尺寸为零，已跳过", name)}
	}
	// Size is the difference between two corners and may be negative; the
	// reference viewer normalizes to min corner + absolute size.
	far := pos.Add(size)
	minCorner := pos.Min(far)
	absSize := size.Abs()
	vol := int64(absSize.X) * int64(absSize.Y) * int64(absSize.Z)
	if vol > model.MaxVolume {
		return nil, []string{fmt.Sprintf("区域 %q 体积 %d 超过上限 %d，已跳过", name, vol, model.MaxVolume)}
	}

	palette, palIssues := decodeLitematicPalette(node)
	issues = append(issues, palIssues...)

	packed := readLongArray(node.Get("BlockStates"))
	bits := BitsPerBlock(len(palette))
	required := PackedLongCount(int(vol), len(palette))
	if len(packed) < required {
		issues = append(issues, fmt.Sprintf("区域 %q 的 BlockStates 只有 %d 个 long，需要 %d 个（%d 位/方块）；缺失部分按 palette[0] 处理",
			name, len(packed), required, bits))
	}
	indices, _ := UnpackBlockStates(packed, int(vol), len(palette))
	outOfPalette := 0
	for i, idx := range indices {
		if int(idx) >= len(palette) {
			outOfPalette++
			indices[i] = 0
		}
	}
	if outOfPalette > 0 {
		issues = append(issues, fmt.Sprintf("区域 %q 有 %d 个方块指向调色板之外，已按 palette[0] 处理", name, outOfPalette))
	}

	region, err := model.NewRegion(name, minCorner, absSize, palette, indices)
	if err != nil {
		return nil, append(issues, err.Error())
	}
	return region, issues
}

func decodeLitematicPalette(node nbt.Value) ([]model.BlockState, []string) {
	list, ok := node.Get("BlockStatePalette").AsList()
	if !ok || len(list) == 0 {
		return []model.BlockState{model.AirState()}, []string{"区域缺少 BlockStatePalette，按单一空气处理"}
	}
	palette := make([]model.BlockState, 0, len(list))
	bad := 0
	for _, item := range list {
		if item.Type != nbt.TagCompound {
			// Keep index alignment: a skipped entry would shift every block.
			palette = append(palette, model.AirState())
			bad++
			continue
		}
		name := stringOr(item.Get("Name"), "minecraft:air")
		if name == "" {
			name = "minecraft:air"
		}
		props := readProps(item.Get("Properties"))
		palette = append(palette, model.BlockState{Name: name, Props: props})
	}
	var issues []string
	if bad > 0 {
		issues = append(issues, fmt.Sprintf("BlockStatePalette 中有 %d 个非法条目，已用空气占位", bad))
	}
	return palette, issues
}

func readLongArray(v nbt.Value) []int64 {
	switch v.Type {
	case nbt.TagLongArray:
		return v.Longs
	case nbt.TagList:
		out := make([]int64, 0, len(v.List))
		for _, item := range v.List {
			n, ok := item.AsInt64()
			if !ok {
				return nil
			}
			out = append(out, n)
		}
		return out
	}
	return nil
}

func int32Or(v nbt.Value, fallback int32) int32 {
	if n, ok := v.AsInt64(); ok {
		return int32(n)
	}
	return fallback
}

func stringOr(v nbt.Value, fallback string) string {
	if s, ok := v.AsString(); ok {
		return s
	}
	return fallback
}

func encodeLitematic(doc *model.Document) (EncodeResult, error) {
	if len(doc.Regions) == 0 {
		return EncodeResult{}, fmt.Errorf("没有可导出的区域")
	}

	bounds := doc.Bounds()
	enclosing := bounds.Size()
	metadata := nbt.NewCompound(
		nbt.Entry{Name: "Name", Value: nbt.NewString(doc.Name)},
		nbt.Entry{Name: "Author", Value: nbt.NewString(doc.Author)},
		nbt.Entry{Name: "Description", Value: nbt.NewString(doc.Description)},
		nbt.Entry{Name: "Software", Value: nbt.NewString("LiteCat")},
		nbt.Entry{Name: "RegionCount", Value: nbt.NewInt(int32(len(doc.Regions)))},
		nbt.Entry{Name: "TotalBlocks", Value: nbt.NewLong(doc.NonAirCount())},
		nbt.Entry{Name: "TotalVolume", Value: nbt.NewLong(bounds.Volume())},
		nbt.Entry{Name: "EnclosingSize", Value: writeVec3Compound(enclosing)},
		nbt.Entry{Name: "TimeCreated", Value: nbt.NewLong(0)},
		nbt.Entry{Name: "TimeModified", Value: nbt.NewLong(0)},
	)

	usedNames := map[string]int{}
	var regionEntries []nbt.Entry
	for i, r := range doc.Regions {
		if r.Volume() <= 0 {
			continue
		}
		name := r.Name
		if name == "" {
			name = fmt.Sprintf("Region_%d", i)
		}
		base := name
		for usedNames[name] > 0 {
			usedNames[base]++
			name = fmt.Sprintf("%s_%d", base, usedNames[base])
		}
		usedNames[name]++

		palette := r.Palette
		if len(palette) == 0 {
			palette = []model.BlockState{model.AirState()}
		}
		items := make([]nbt.Value, 0, len(palette))
		for _, st := range palette {
			entry := nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString(st.Name)})
			if len(st.Props) > 0 {
				entry.Set("Properties", propsToNBT(st.Props))
			}
			items = append(items, entry)
		}
		paletteTag := nbt.NewList(nbt.TagCompound, items)

		clean := make([]uint32, len(r.Blocks))
		for i, idx := range r.Blocks {
			if int(idx) >= len(palette) {
				idx = 0
			}
			clean[i] = idx
		}

		region := nbt.NewCompound(
			nbt.Entry{Name: "Position", Value: writeVec3Compound(r.Origin)},
			nbt.Entry{Name: "Size", Value: writeVec3Compound(r.Size)},
			nbt.Entry{Name: "BlockStatePalette", Value: paletteTag},
		)
		if bits := BitsPerBlock(len(palette)); bits > 0 {
			region.Set("BlockStates", nbt.NewLongArray(PackBlockStates(clean, len(palette))))
		}
		regionEntries = append(regionEntries, nbt.Entry{Name: name, Value: region})
	}
	if len(regionEntries) == 0 {
		return EncodeResult{}, fmt.Errorf("没有可导出的区域")
	}

	root := nbt.NewCompound(
		nbt.Entry{Name: "Version", Value: nbt.NewInt(litematicSchemaVersion)},
		nbt.Entry{Name: "SubVersion", Value: nbt.NewInt(litematicSchemaSubVersion)},
		nbt.Entry{Name: "MinecraftDataVersion", Value: nbt.NewInt(dataVersionOr(doc))},
		nbt.Entry{Name: "Metadata", Value: metadata},
		nbt.Entry{Name: "Regions", Value: nbt.NewCompound(regionEntries...)},
	)
	data, err := nbt.EncodeAny("", root, nbt.GZip)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Data: data, Warnings: legacyExportWarnings(doc.Regions)}, nil
}

func dataVersionOr(doc *model.Document) int32 {
	if doc.DataVersion > 0 {
		return doc.DataVersion
	}
	return model.DefaultDataVersion
}
