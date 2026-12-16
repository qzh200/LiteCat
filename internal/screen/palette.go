package screen

import (
	"sort"
	"strings"
	"sync"

	"litecat/internal/assets"
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/modres"
)

type paletteBlock struct {
	ID    string
	Label string
	State model.BlockState
}

var embeddedCatalog = sync.OnceValue(func() *modres.Store {
	return modres.LoadModelFS(assets.MCModels, "mcmodels", "minecraft")
})

func splitPaletteID(id string) (ns, block string) {
	if a, b, ok := strings.Cut(id, ":"); ok {
		return a, b
	}
	return "minecraft", id
}

// refreshPalette rebuilds the block catalog from the active runtime vanilla
// version (or the embedded fallback) plus all loaded mods, keyed by block ID
// only so state variants never duplicate a row.
func (s *State) refreshPalette() []paletteBlock {
	key := uint64String(modres.Generation()) + ":" + uint64String(modres.VanillaGeneration())
	if s.paletteBlocks != nil && s.paletteKey == key {
		return s.paletteBlocks
	}
	official := modres.VanillaStore()
	if official == nil {
		official = embeddedCatalog()
	}
	mods := modres.Active()
	seen := map[string]struct{}{}
	blocks := make([]paletteBlock, 0, 1200)
	addStore := func(st *modres.Store) {
		if st == nil {
			return
		}
		for _, id := range st.BlockIDs() {
			if _, dup := seen[id]; dup || model.IsAirName(id) {
				continue
			}
			seen[id] = struct{}{}
			ns, block := splitPaletteID(id)
			blocks = append(blocks, paletteBlock{
				ID:    id,
				Label: mcnames.BlockNameByID(id),
				State: model.BlockState{Name: id, Props: st.DefaultProps(ns, block)},
			})
		}
	}
	addStore(official)
	addStore(mods)
	sort.SliceStable(blocks, func(i, j int) bool {
		mi := strings.HasPrefix(blocks[i].ID, "minecraft:")
		mj := strings.HasPrefix(blocks[j].ID, "minecraft:")
		if mi != mj {
			return mi
		}
		return blocks[i].ID < blocks[j].ID
	})
	s.paletteBlocks, s.paletteKey = blocks, key
	return blocks
}

func uint64String(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
