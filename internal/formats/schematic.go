package formats

import (
	"fmt"
	"strings"

	"litecat/internal/model"
	"litecat/internal/nbt"
)

func decodeSchematic(root nbt.Value) (*model.Document, error) {
	container := root
	if sub, ok := root.Lookup("Schematic"); ok && sub.Type == nbt.TagCompound {
		if _, hasBlocks := container.Lookup("Blocks"); !hasBlocks {
			container = sub
		}
	}
	width := readUnsignedShort(container.Get("Width"))
	height := readUnsignedShort(container.Get("Height"))
	length := readUnsignedShort(container.Get("Length"))
	if width <= 0 || height <= 0 || length <= 0 {
		return nil, fmt.Errorf("MCEdit 投影缺少有效的 Width/Height/Length")
	}
	volume := int64(width) * int64(height) * int64(length)
	if volume > model.MaxVolume {
		return nil, fmt.Errorf("MCEdit 投影体积 %d 超过上限 %d", volume, model.MaxVolume)
	}
	blocksVal, ok := container.Lookup("Blocks")
	if !ok || blocksVal.Type != nbt.TagByteArray {
		return nil, fmt.Errorf("MCEdit 投影缺少 Blocks 字节数组")
	}
	blocks := blocksVal.Bytes
	var meta []byte
	if dataVal, ok := container.Lookup("Data"); ok && dataVal.Type == nbt.TagByteArray {
		meta = dataVal.Bytes
	}
	var add []byte
	if addVal, ok := container.Lookup("AddBlocks"); ok && addVal.Type == nbt.TagByteArray {
		add = addVal.Bytes
	}

	doc := model.NewDocument(model.FormatSchematic)
	doc.FormatVersion = 0
	doc.Software = "LiteCat"
	doc.DataVersion = model.DefaultDataVersion

	palette := make([]model.BlockState, 0, 32)
	lookup := map[uint32]uint32{}
	indices := make([]uint32, int(volume))
	missingBlocks := 0
	missingMeta := 0
	for i := range indices {
		if i >= len(blocks) {
			missingBlocks = int(volume) - i
			break
		}
		id := uint16(blocks[i])
		if add != nil && i/2 < len(add) {
			nib := add[i/2]
			if i&1 == 0 {
				id |= uint16(nib&0x0f) << 8
			} else {
				id |= uint16((nib>>4)&0x0f) << 8
			}
		}
		m := uint8(0)
		if i < len(meta) {
			m = meta[i] & 0x0f
		} else if meta != nil {
			missingMeta++
		}
		key := uint32(id)<<4 | uint32(m)
		pidx, ok := lookup[key]
		if !ok {
			pidx = uint32(len(palette))
			lookup[key] = pidx
			palette = append(palette, legacyToState(id, m))
		}
		indices[i] = pidx
	}
	if missingBlocks > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("Blocks 数组短于体积，缺失的 %d 个方块按空气处理", missingBlocks))
	}
	if missingMeta > 0 {
		doc.Issues = append(doc.Issues, fmt.Sprintf("Data 数组短于体积，%d 个方块的元数据按 0 处理", missingMeta))
	}
	region, err := model.NewRegion("Schematic", model.Vec3{}, model.Vec3{X: width, Y: height, Z: length}, palette, indices)
	if err != nil {
		return nil, err
	}
	doc.AddRegion(region)
	return doc, nil
}

func encodeSchematic(doc *model.Document) (EncodeResult, error) {
	flat, err := doc.Flatten()
	if err != nil {
		return EncodeResult{}, err
	}
	if flat.Size.X > 32767 || flat.Size.Y > 32767 || flat.Size.Z > 32767 {
		return EncodeResult{}, fmt.Errorf("尺寸 %dx%dx%d 超出 MCEdit .schematic 的 short 范围（最大 32767）", flat.Size.X, flat.Size.Y, flat.Size.Z)
	}
	volume := len(flat.Blocks)
	blocks := make([]byte, volume)
	meta := make([]byte, volume)
	var add []byte
	warnings := legacyExportWarnings(doc.Regions)

	unmapped := map[string]bool{}
	fallbackCount := 0
	for i, pidx := range flat.Blocks {
		st := flat.StateOf(pidx)
		lk, ok := stateToLegacy(st)
		if !ok {
			if !unmapped[st.String()] {
				unmapped[st.String()] = true
			}
			fallbackCount++
			lk = legacyKey{id: 1}
		}
		if lk.add != 0 || lk.id > 0x0fff {
			if !unmapped[st.String()] {
				unmapped[st.String()] = true
			}
			fallbackCount++
			lk = legacyKey{id: 1}
		}
		blocks[i] = byte(lk.id & 0xff)
		meta[i] = lk.meta & 0x0f
		if high := byte((lk.id >> 8) & 0x0f); high != 0 {
			if add == nil {
				add = make([]byte, (volume+1)/2)
			}
			if i&1 == 0 {
				add[i/2] |= high & 0x0f
			} else {
				add[i/2] |= (high & 0x0f) << 4
			}
		}
	}
	if fallbackCount > 0 {
		names := make([]string, 0, len(unmapped))
		for name := range unmapped {
			names = append(names, name)
		}
		sortStrings(names)
		shown := names
		if len(shown) > 5 {
			shown = append(shown[:5], fmt.Sprintf("… 共 %d 种", len(names)))
		}
		warnings = append(warnings, fmt.Sprintf("%d 个方块无法映射到旧版数字 ID（%s），已用石头占位", fallbackCount, strings.Join(shown, ", ")))
	}

	root := nbt.NewCompound(
		nbt.Entry{Name: "Materials", Value: nbt.NewString("Alpha")},
		nbt.Entry{Name: "Width", Value: nbt.NewShort(int16(flat.Size.X))},
		nbt.Entry{Name: "Height", Value: nbt.NewShort(int16(flat.Size.Y))},
		nbt.Entry{Name: "Length", Value: nbt.NewShort(int16(flat.Size.Z))},
		nbt.Entry{Name: "Blocks", Value: nbt.NewByteArray(blocks)},
		nbt.Entry{Name: "Data", Value: nbt.NewByteArray(meta)},
		nbt.Entry{Name: "Entities", Value: nbt.NewList(nbt.TagCompound, nil)},
		nbt.Entry{Name: "TileEntities", Value: nbt.NewList(nbt.TagCompound, nil)},
	)
	if add != nil {
		root.Set("AddBlocks", nbt.NewByteArray(add))
	}
	data, err := nbt.EncodeAny("Schematic", root, nbt.GZip)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{Data: data, Warnings: warnings}, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
