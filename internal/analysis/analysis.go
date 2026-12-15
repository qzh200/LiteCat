// Package analysis derives viewer statistics from a schematic document
// (density, redstone/fluid share, dominant material) without UI dependencies.
package analysis

import (
	"strings"

	"litecat/internal/model"
)

// Stats summarizes a document for the information panel.
type Stats struct {
	Volume         int64
	Blocks         int64
	Kinds          int
	Density        float64 // percent of bounding volume that is non-air
	RedstoneBlocks int64
	RedstoneShare  float64 // percent of non-air blocks
	FluidBlocks    int64
	FluidShare     float64 // percent of non-air blocks
	Category       string
	TopBlock       model.BlockState
	TopCount       int64
}

// Analyze computes statistics from the aggregated palette usage.
func Analyze(doc *model.Document) Stats {
	if doc == nil {
		return Stats{Category: "空白"}
	}
	b := doc.Bounds()
	st := Stats{Volume: b.Volume(), Blocks: doc.NonAirCount()}
	usage := doc.PaletteUsage()
	st.Kinds = len(usage)
	if st.Volume > 0 {
		st.Density = float64(st.Blocks) / float64(st.Volume) * 100
		if st.Density > 100 {
			st.Density = 100
		}
	}
	for i, row := range usage {
		if i == 0 {
			st.TopBlock = row.State
			st.TopCount = row.Count
		}
		path := row.State.Name
		if j := strings.IndexByte(path, ':'); j >= 0 {
			path = path[j+1:]
		}
		if isRedstone(path) {
			st.RedstoneBlocks += row.Count
		}
		if isFluid(row.State, path) {
			st.FluidBlocks += row.Count
		}
	}
	if st.Blocks > 0 {
		st.RedstoneShare = float64(st.RedstoneBlocks) / float64(st.Blocks) * 100
		st.FluidShare = float64(st.FluidBlocks) / float64(st.Blocks) * 100
	}
	st.Category = classify(st)
	return st
}

func isRedstone(path string) bool {
	if strings.Contains(path, "redstone") || strings.Contains(path, "sculk_sensor") ||
		strings.Contains(path, "copper_bulb") || strings.Contains(path, "lightning_rod") ||
		strings.Contains(path, "command_block") || strings.Contains(path, "structure_block") {
		return true
	}
	switch path {
	case "repeater", "comparator", "observer", "piston", "sticky_piston", "piston_head",
		"dispenser", "dropper", "hopper", "crafter", "target", "tripwire_hook", "tripwire",
		"daylight_detector", "note_block", "lever", "rail", "powered_rail", "detector_rail",
		"activator_rail", "trapped_chest":
		return true
	}
	return strings.HasSuffix(path, "_button") || strings.HasSuffix(path, "_pressure_plate")
}

func isFluid(state model.BlockState, path string) bool {
	if path == "water" || path == "lava" || path == "bubble_column" {
		return true
	}
	return state.Props["waterlogged"] == "true"
}

func classify(st Stats) string {
	if st.Blocks == 0 {
		return "空白"
	}
	if st.RedstoneShare >= 5 {
		return "红石机器"
	}
	if st.FluidShare >= 30 {
		return "流体装置"
	}
	if st.Blocks >= 5000 || st.Kinds >= 40 {
		return "大型结构"
	}
	return "建筑结构"
}
