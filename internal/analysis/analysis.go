package analysis

import "strings"
import "litecat/internal/model"

type Stats struct {
	Volume         int64
	Blocks         int64
	Kinds          int
	Density        float64
	RedstoneBlocks int64
	RedstoneShare  float64
	FluidBlocks    int64
	FluidShare     float64
	Category       string
	TopBlock       model.BlockState
	TopCount       int64
}

func Analyze(doc *model.Document) Stats {
	if doc == nil {
		return Stats{Category: "空白"}
	}
	b := doc.Bounds()
	st := Stats{Volume: b.Volume(), Blocks: doc.NonAirCount()}
	usage := doc.PaletteUsage()
	st.Kinds = len(usage)
	if st.Volume > 0 {
		st.Density = min(100, float64(st.Blocks)/float64(st.Volume)*100)
	}
	for i, row := range usage {
		if i == 0 {
			st.TopBlock, st.TopCount = row.State, row.Count
		}
		path := row.State.Name
		if _, p, ok := strings.Cut(path, ":"); ok {
			path = p
		}
		if isRedstone(path) {
			st.RedstoneBlocks += row.Count
		}
		if path == "water" || path == "lava" || path == "bubble_column" || row.State.Props["waterlogged"] == "true" {
			st.FluidBlocks += row.Count
		}
	}
	if st.Blocks > 0 {
		st.RedstoneShare = float64(st.RedstoneBlocks) / float64(st.Blocks) * 100
		st.FluidShare = float64(st.FluidBlocks) / float64(st.Blocks) * 100
	}
	st.Category = "建筑结构"
	if st.Blocks == 0 {
		st.Category = "空白"
	} else if st.RedstoneShare >= 5 {
		st.Category = "红石机器"
	} else if st.FluidShare >= 30 {
		st.Category = "流体装置"
	} else if st.Blocks >= 5000 || st.Kinds >= 40 {
		st.Category = "大型结构"
	}
	return st
}
func isRedstone(path string) bool {
	for _, k := range strings.Fields("redstone sculk_sensor copper_bulb lightning_rod command_block structure_block") {
		if strings.Contains(path, k) {
			return true
		}
	}
	switch path {
	case "repeater", "comparator", "observer", "piston", "sticky_piston", "piston_head", "dispenser", "dropper", "hopper", "crafter", "target", "tripwire_hook", "tripwire", "daylight_detector", "note_block", "lever", "rail", "powered_rail", "detector_rail", "activator_rail", "trapped_chest":
		return true
	}
	return strings.HasSuffix(path, "_button") || strings.HasSuffix(path, "_pressure_plate")
}
