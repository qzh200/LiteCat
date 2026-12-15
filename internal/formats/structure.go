package formats

import (
	"fmt"

	"litecat/internal/model"
	"litecat/internal/nbt"
)

func decodeStructure(root nbt.Value) (*model.Document, error) {
	// Vanilla structure files keep size/palette/blocks directly at the root,
	// but some tools wrap them; descend if needed.
	container := root
	if !root.Has("size") && !root.Has("blocks") {
		if sub, ok := root.Lookup("Schematic"); ok && sub.Type == nbt.TagCompound {
			container = sub
		}
	}
	sizeVal, ok := container.Lookup("size")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 size 列表")
	}
	size, ok := readVec3List(sizeVal)
	if !ok || size.X <= 0 || size.Y <= 0 || size.Z <= 0 {
		return nil, fmt.Errorf("原版结构文件的 size 无效")
	}
	volume := int64(size.X) * int64(size.Y) * int64(size.Z)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("原版结构体积 %d 超过上限 %d", volume, model.MaxVolume)
	}

	paletteVal, ok := container.Lookup("palette")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 palette")
	}
	paletteList, ok := paletteVal.AsList()
	if !ok {
		return nil, fmt.Errorf("原版结构文件的 palette 不是 List")
	}
	palette := make([]model.BlockState, 0, len(paletteList)+1)
	badStates := 0
	for _, item := range paletteList {
		if item.Type != nbt.TagCompound {
			palette = append(palette, model.AirState())
			badStates++
			continue
		}
		name := stringOr(item.Get("Name"), "minecraft:air")
		if name == "" {
			name = "minecraft:air"
		}
		palette = append(palette, model.BlockState{Name: name, Props: readProps(item.Get("Properties"))})
	}
	if len(palette) == 0 {
		palette = []model.BlockState{model.AirState()}
	}
	airIndex := -1
	for i, st := range palette {
		if st.IsAir() {
			airIndex = i
			break
		}
	}
	if airIndex < 0 {
		airIndex = len(palette)
		palette = append(palette, model.AirState())
	}

	doc := model.NewDocument(model.FormatNBT)
	doc.FormatVersion = int32Or(container.Get("DataVersion"), 0)
	if dv := int32Or(container.Get("DataVersion"), 0); dv > 0 {
		doc.DataVersion = dv
	}
	if author, ok := container.Get("author").AsString(); ok {
		doc.Author = author
	}
	if badStates > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("palette 中有 %d 个非法条目，已用空气占位", badStates))
	}

	indices := make([]uint32, int(volume))
	for i := range indices {
		indices[i] = uint32(airIndex)
	}
	blocksVal, ok := container.Lookup("blocks")
	if !ok {
		return nil, fmt.Errorf("原版结构文件缺少 blocks 列表")
	}
	blockList, ok := blocksVal.AsList()
	if !ok {
		return nil, fmt.Errorf("原版结构文件的 blocks 不是 List")
	}
	skippedPos := 0
	skippedState := 0
	for _, item := range blockList {
		if item.Type != nbt.TagCompound {
			continue
		}
		pos, ok := readVec3List(item.Get("pos"))
		if !ok || pos.X < 0 || pos.Y < 0 || pos.Z < 0 || pos.X >= size.X || pos.Y >= size.Y || pos.Z >= size.Z {
			skippedPos++
			continue
		}
		state, ok := item.Get("state").AsInt()
		if !ok || state < 0 || state >= len(palette) {
			skippedState++
			continue
		}
		indices[(pos.Y*size.Z+pos.Z)*size.X+pos.X] = uint32(state)
	}
	if skippedPos > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("%d 个方块的 pos 越界，已跳过", skippedPos))
	}
	if skippedState > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("%d 个方块的 state 超出调色板，已跳过", skippedState))
	}

	region, err := model.NewRegion("Structure", model.Vec3{}, size, palette, indices)
	if err != nil {
		return nil, err
	}
	doc.AddRegion(region)
	return doc, nil
}

func encodeStructure(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}

	paletteItems := make([]nbt.Value, 0, len(flat.Palette))
	for _, st := range flat.Palette {
		name := st.Name
		if name == "" {
			name = "minecraft:air"
		}
		entry := nbt.NewCompound(nbt.Entry{Name: "Name", Value: nbt.NewString(name)})
		if len(st.Props) > 0 {
			entry.Set("Properties", propsToNBT(st.Props))
		}
		paletteItems = append(paletteItems, entry)
	}

	blocks := make([]nbt.Value, 0, min(len(flat.Blocks), 1<<16))
	for y := range flat.Size.Y {
		for z := range flat.Size.Z {
			for x := range flat.Size.X {
				idx := flat.Index(x, y, z)
				pidx := flat.Blocks[idx]
				st := flat.StateOf(pidx)
				if st.IsAir() {
					continue
				}
				if int(pidx) >= len(flat.Palette) {
					pidx = 0
				}
				blocks = append(blocks, nbt.NewCompound(
					nbt.Entry{Name: "pos", Value: writeVec3List(model.Vec3{X: x, Y: y, Z: z})},
					nbt.Entry{Name: "state", Value: nbt.NewInt(int32(pidx))},
				))
			}
		}
	}

	root := nbt.NewCompound(
		nbt.Entry{Name: "DataVersion", Value: nbt.NewInt(dataVersionOr(doc))},
		nbt.Entry{Name: "size", Value: writeVec3List(flat.Size)},
		nbt.Entry{Name: "palette", Value: nbt.NewList(nbt.TagCompound, paletteItems)},
		nbt.Entry{Name: "blocks", Value: nbt.NewList(nbt.TagCompound, blocks)},
		nbt.Entry{Name: "entities", Value: nbt.NewList(nbt.TagCompound, nil)},
	)
	if doc.Author != "" {
		root.Set("author", nbt.NewString(doc.Author))
	}
	data, err := nbt.EncodeAny("", root, nbt.GZip)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Data: data, Warnings: legacyExportWarnings(doc.Regions)}, nil
}
