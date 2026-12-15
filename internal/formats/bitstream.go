package formats

// BitsPerBlock is Litematica's compact palette width: 0 for a single-state
// palette (no BlockStates array at all), otherwise at least 2 bits.
func BitsPerBlock(paletteSize int) int {
	if paletteSize <= 1 {
		return 0
	}
	bits := 1
	for (1 << bits) < paletteSize {
		bits++
	}
	if bits < 2 {
		bits = 2
	}
	return bits
}

// PackedLongCount is the number of 64-bit words a compact bitstream needs.
func PackedLongCount(volume, paletteSize int) int {
	bits := BitsPerBlock(paletteSize)
	if bits == 0 || volume <= 0 {
		return 0
	}
	return int((int64(volume)*int64(bits) + 63) / 64)
}

// UnpackBlockStates reads a continuous bitstream where block i occupies bits
// [i*bits, i*bits+bits) and may straddle a long boundary. It returns the
// indices plus how many trailing blocks were missing from a short array (those
// stay 0, i.e. palette[0], as the reference viewer does).
func UnpackBlockStates(data []int64, volume, paletteSize int) (indices []uint32, missingTail int) {
	indices = make([]uint32, volume)
	bits := BitsPerBlock(paletteSize)
	if bits == 0 || volume <= 0 {
		return indices, 0
	}
	mask := (uint64(1) << uint(bits)) - 1
	for i := range volume {
		bitIndex := int64(i) * int64(bits)
		startLong := int(bitIndex >> 6)
		startBit := uint(bitIndex & 63)
		if startLong >= len(data) {
			missingTail = volume - i
			break
		}
		low := uint64(data[startLong]) >> startBit
		if startBit+uint(bits) <= 64 || startLong+1 >= len(data) {
			indices[i] = uint32(low & mask)
			continue
		}
		high := uint64(data[startLong+1]) << (64 - startBit)
		indices[i] = uint32((low | high) & mask)
	}
	return indices, missingTail
}

// PackBlockStates is the inverse of UnpackBlockStates.
func PackBlockStates(indices []uint32, paletteSize int) []int64 {
	bits := BitsPerBlock(paletteSize)
	if bits == 0 || len(indices) == 0 {
		return nil
	}
	data := make([]int64, PackedLongCount(len(indices), paletteSize))
	mask := (uint64(1) << uint(bits)) - 1
	for i, raw := range indices {
		value := uint64(raw) & mask
		bitIndex := int64(i) * int64(bits)
		startLong := int(bitIndex >> 6)
		startBit := uint(bitIndex & 63)
		data[startLong] |= int64(value << startBit)
		if startBit+uint(bits) > 64 {
			data[startLong+1] |= int64(value >> (64 - startBit))
		}
	}
	return data
}
