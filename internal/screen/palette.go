package screen

import (
	"sort"
	"strings"

	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/modres"
)

type paletteBlock struct {
	ID    string
	Label string
	State model.BlockState
}
type paletteEntity struct {
	ID    string
	Label string
}

func splitPaletteID(id string) (ns, block string) {
	if a, b, ok := strings.Cut(id, ":"); ok {
		return a, b
	}
	return "minecraft", id
}

// refreshPalette rebuilds the block catalog from the active runtime vanilla
// version plus all loaded mods, keyed by block ID only so state variants never
// duplicate a row. Without a loaded version model there is no catalogue.
func (s *State) refreshPalette() []paletteBlock {
	key := uint64String(modres.Generation()) + ":" + uint64String(modres.VanillaGeneration())
	if s.paletteBlocks != nil && s.paletteKey == key {
		return s.paletteBlocks
	}
	official := modres.VanillaStore()
	if official == nil {
		s.paletteBlocks, s.paletteKey = []paletteBlock{}, key
		return nil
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
	// Mod blocks without blockstates are skipped above; keep only entries that
	// actually resolved from a catalog store.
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

// refreshEntityPalette rebuilds the entity catalog from the active runtime
// official version plus loaded mods, keyed by entity ID. Official clients ship
// entity names in lang/en_us.json and textures under textures/entity/; mods
// contribute the same keys through their own assets.
func (s *State) refreshEntityPalette() []paletteEntity {
	key := uint64String(modres.Generation()) + ":" + uint64String(modres.VanillaGeneration())
	if s.paletteEntities != nil && s.paletteEntityKey == key {
		return s.paletteEntities
	}
	official := modres.VanillaStore()
	if official == nil {
		s.paletteEntities, s.paletteEntityKey = []paletteEntity{}, key
		return nil
	}
	mods := modres.Active()
	seen := map[string]struct{}{}
	entities := make([]paletteEntity, 0, 200)
	addStore := func(st *modres.Store) {
		if st == nil {
			return
		}
		for _, id := range st.EntityIDs() {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			entities = append(entities, paletteEntity{ID: id, Label: mcnames.EntityNameByID(id)})
		}
	}
	addStore(official)
	addStore(mods)
	sort.SliceStable(entities, func(i, j int) bool {
		mi := strings.HasPrefix(entities[i].ID, "minecraft:")
		mj := strings.HasPrefix(entities[j].ID, "minecraft:")
		if mi != mj {
			return mi
		}
		return entities[i].ID < entities[j].ID
	})
	s.paletteEntities, s.paletteEntityKey = entities, key
	return entities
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
