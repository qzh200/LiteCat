package screen

import (
	"sort"
	"strconv"
	"strings"

	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/modres"
)

type paletteItem struct {
	ID    string
	Label string
	State model.BlockState
}

func (s *State) refreshPalette() []paletteItem {
	key := s.paletteTab + ":" + strconv.FormatUint(modres.Generation(), 10) + ":" + strconv.FormatUint(modres.VanillaGeneration(), 10)
	if s.paletteItems != nil && s.paletteKey == key {
		return s.paletteItems
	}
	official := modres.VanillaStore()
	if official == nil {
		s.paletteItems, s.paletteKey = []paletteItem{}, key
		return nil
	}
	entity := s.paletteTab == "entity"
	seen := map[string]bool{}
	items := make([]paletteItem, 0, 1200)
	for _, st := range []*modres.Store{official, modres.Active()} {
		if st == nil {
			continue
		}
		if entity {
			for _, id := range st.EntityIDs() {
				if !seen[id] {
					seen[id] = true
					items = append(items, paletteItem{ID: id, Label: mcnames.EntityNameByID(id)})
				}
			}
			continue
		}
		for _, id := range st.BlockIDs() {
			if seen[id] || model.IsAirName(id) {
				continue
			}
			seen[id] = true
			ns, block := "minecraft", id
			if a, b, ok := strings.Cut(id, ":"); ok {
				ns, block = a, b
			}
			items = append(items, paletteItem{ID: id, Label: mcnames.BlockNameByID(id), State: model.BlockState{Name: id, Props: st.DefaultProps(ns, block)}})
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].ID, items[j].ID
		pa, pb := strings.HasPrefix(a, "minecraft:"), strings.HasPrefix(b, "minecraft:")
		return pa != pb && pa || pa == pb && a < b
	})
	s.paletteItems, s.paletteKey = items, key
	return items
}
