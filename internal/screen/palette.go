package screen

import (
	"litecat/internal/mcnames"
	"litecat/internal/model"
	"litecat/internal/modres"
	"sort"
	"strconv"
	"strings"
)

type paletteItem struct {
	ID, Label string
	State     model.BlockState
}

func (s *State) refreshPalette() []paletteItem {
	gen, vanilla := modres.Generation(), modres.VanillaGeneration()
	key := s.paletteTab + ":" + strconv.FormatUint(gen, 10) + ":" + strconv.FormatUint(vanilla, 10)
	if s.paletteItems != nil && s.paletteKey == key {
		return s.paletteItems
	}
	official := modres.VanillaStore()
	if official == nil {
		s.paletteItems, s.paletteKey = []paletteItem{}, key
		return nil
	}
	entity, seen := s.paletteTab == "entity", map[string]bool{}
	items := make([]paletteItem, 0, 1200)
	for _, st := range []*modres.Store{official, modres.Active()} {
		if st == nil {
			continue
		}
		if entity {
			for _, id := range st.EntityIDs() {
				if !seen[id] {
					do(func() { seen[id] = true }, func() { items = append(items, paletteItem{ID: id, Label: mcnames.EntityNameByID(id)}) })
				}
			}
		} else {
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
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].ID, items[j].ID
		pa, pb := strings.HasPrefix(a, "minecraft:"), strings.HasPrefix(b, "minecraft:")
		return pa != pb && pa || pa == pb && a < b
	})
	s.paletteItems, s.paletteKey = items, key
	return items
}
