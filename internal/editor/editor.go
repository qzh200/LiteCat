// Package editor owns the editable schematic state, tool operations, undo/redo
// history and file import/export. It has no UI or rendering dependencies.
package editor

import (
	"fmt"

	"litecat/internal/formats"
	"litecat/internal/model"
)

// Tool selects what a viewport click does.
type Tool int

const (
	ToolSelect Tool = iota
	ToolPaint
	ToolPlace
	ToolFill
	ToolErase
	ToolEyedropper
)

// Change is one cell write in an undoable batch.
type Change struct {
	Region int
	Index  int
	Old    uint32
	New    uint32
}

// Batch groups the cell writes of one user action.
type Batch struct {
	Label   string
	Changes []Change
}

// Selection identifies the block the user last clicked.
type Selection struct {
	Region int
	Local  model.Vec3
	World  model.Vec3
	Pidx   uint32
	State  model.BlockState
}

// SaveResult reports where and how an export was written.
type SaveResult struct {
	Path     string
	Format   model.Format
	Warnings []string
}

const maxFillChanges = 2_000_000

// App is the editable document plus tool state.
type App struct {
	Doc         *model.Document
	Path        string
	Dirty       bool
	Tool        Tool
	ActiveBlock model.BlockState
	Selected    *Selection

	undo []Batch
	redo []Batch
}

// New wraps a decoded document.
func New(doc *model.Document, path string) *App {
	a := &App{Doc: doc, Path: path, Tool: ToolSelect, ActiveBlock: defaultActiveBlock(doc)}
	return a
}

func defaultActiveBlock(doc *model.Document) model.BlockState {
	if doc != nil {
		for _, row := range doc.PaletteUsage() {
			if !row.State.IsAir() {
				return row.State.Clone()
			}
		}
	}
	return model.BlockState{Name: "minecraft:stone"}
}

// LoadBytes replaces the current document from raw file bytes. Extension or
// content detection selects the codec. On error the previous state is kept.
func (a *App) LoadBytes(data []byte, path string) error {
	format := model.FormatFromPath(path)
	doc, err := formats.Decode(data, format)
	if err != nil {
		return err
	}
	a.Doc = doc
	a.Path = path
	a.Dirty = false
	a.Selected = nil
	a.ActiveBlock = defaultActiveBlock(doc)
	a.Tool = ToolSelect
	a.undo = nil
	a.redo = nil
	return nil
}

// Open reads path through store and loads it.
func (a *App) Open(store Store, path string) error {
	data, err := store.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取文件失败: %w", err)
	}
	return a.LoadBytes(data, path)
}

// SaveTo encodes the document in format and writes it to path. On success the
// current path and format follow the saved file and Dirty clears.
func (a *App) SaveTo(store Store, path string, format model.Format) (SaveResult, error) {
	res, err := formats.Encode(a.Doc, format)
	if err != nil {
		return SaveResult{}, err
	}
	if err := store.WriteFile(path, res.Data); err != nil {
		return SaveResult{}, fmt.Errorf("写入文件失败: %w", err)
	}
	a.Path = path
	a.Doc.Format = format
	a.Dirty = false
	return SaveResult{Path: path, Format: format, Warnings: append([]string(nil), res.Warnings...)}, nil
}

// SetActiveBlock updates the brush block.
func (a *App) SetActiveBlock(state model.BlockState) {
	a.ActiveBlock = state.Clone()
}

// RegionState resolves a block cell.
func (a *App) RegionState(regionIdx, x, y, z int) (model.BlockState, bool) {
	if a.Doc == nil || regionIdx < 0 || regionIdx >= len(a.Doc.Regions) {
		return model.BlockState{}, false
	}
	r := a.Doc.Regions[regionIdx]
	if !r.InBounds(x, y, z) {
		return model.BlockState{}, false
	}
	return r.StateAt(x, y, z), true
}

// SelectAt marks a block as selected and returns its info.
func (a *App) SelectAt(regionIdx, x, y, z int) (Selection, bool) {
	if a.Doc == nil || regionIdx < 0 || regionIdx >= len(a.Doc.Regions) {
		return Selection{}, false
	}
	r := a.Doc.Regions[regionIdx]
	if !r.InBounds(x, y, z) {
		return Selection{}, false
	}
	sel := Selection{
		Region: regionIdx,
		Local:  model.Vec3{X: x, Y: y, Z: z},
		World:  model.Vec3{X: r.Origin.X + x, Y: r.Origin.Y + y, Z: r.Origin.Z + z},
		Pidx:   r.StateIndexAt(x, y, z),
		State:  r.StateAt(x, y, z),
	}
	a.Selected = &sel
	return sel, true
}

// ClearSelection drops the selected block.
func (a *App) ClearSelection() { a.Selected = nil }

// PickActiveAt makes the block at the cell the active brush block.
func (a *App) PickActiveAt(regionIdx, x, y, z int) bool {
	st, ok := a.RegionState(regionIdx, x, y, z)
	if !ok {
		return false
	}
	a.ActiveBlock = st.Clone()
	return true
}

// PaintAt replaces one cell with the active block. It returns how many cells
// changed (0 or 1).
func (a *App) PaintAt(regionIdx, x, y, z int) int {
	return a.applyCell(regionIdx, x, y, z, a.ActiveBlock, "绘制")
}

// EraseAt replaces one cell with air.
func (a *App) EraseAt(regionIdx, x, y, z int) int {
	return a.applyCell(regionIdx, x, y, z, model.AirState(), "擦除")
}

// PlaceAt puts the active block into the empty cell adjacent to the clicked
// face. It refuses targets outside the region bounds or already occupied.
func (a *App) PlaceAt(regionIdx, x, y, z int, face model.Vec3) (int, error) {
	if a.Doc == nil || regionIdx < 0 || regionIdx >= len(a.Doc.Regions) {
		return 0, fmt.Errorf("无效的区域")
	}
	if absInt(face.X)+absInt(face.Y)+absInt(face.Z) != 1 {
		return 0, fmt.Errorf("无效的放置方向")
	}
	r := a.Doc.Regions[regionIdx]
	if !r.InBounds(x, y, z) {
		return 0, fmt.Errorf("坐标超出区域")
	}
	tx, ty, tz := x+face.X, y+face.Y, z+face.Z
	if !r.InBounds(tx, ty, tz) {
		return 0, fmt.Errorf("目标位置超出区域范围")
	}
	if st := r.StateAt(tx, ty, tz); !st.IsAir() {
		return 0, fmt.Errorf("目标位置已被 %s 占用", st.String())
	}
	if a.ActiveBlock.IsAir() {
		return 0, nil
	}
	n := a.applyCell(regionIdx, tx, ty, tz, a.ActiveBlock, "放置")
	return n, nil
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// applyCell writes state into a cell as one undoable action.
func (a *App) applyCell(regionIdx, x, y, z int, state model.BlockState, label string) int {
	if a.Doc == nil || regionIdx < 0 || regionIdx >= len(a.Doc.Regions) {
		return 0
	}
	r := a.Doc.Regions[regionIdx]
	if !r.InBounds(x, y, z) {
		return 0
	}
	newIdx := r.Intern(state)
	idx := r.Index(x, y, z)
	oldIdx := r.Blocks[idx]
	if oldIdx == newIdx {
		return 0
	}
	a.push(Batch{Label: label, Changes: []Change{{Region: regionIdx, Index: idx, Old: oldIdx, New: newIdx}}})
	r.Blocks[idx] = newIdx
	a.afterEdit()
	return 1
}

// FillAt flood-fills the 6-connected component of the clicked block with the
// active block. If the fill would exceed maxFillChanges it is rolled back and
// an error is returned.
func (a *App) FillAt(regionIdx, x, y, z int) (int, error) {
	if a.Doc == nil || regionIdx < 0 || regionIdx >= len(a.Doc.Regions) {
		return 0, fmt.Errorf("无效的区域")
	}
	r := a.Doc.Regions[regionIdx]
	if !r.InBounds(x, y, z) {
		return 0, fmt.Errorf("坐标超出区域")
	}
	start := r.Index(x, y, z)
	target := r.Blocks[start]
	newIdx := r.Intern(a.ActiveBlock)
	if target == newIdx {
		return 0, nil
	}
	// If the target raw index is out of palette, StateOf would treat it like
	// palette[0]; include all cells sharing the same rendered state is more
	// intuitive, so match rendered palette index for out-of-range targets.
	if int(target) >= len(r.Palette) {
		target = 0
	}

	size := r.Size
	visited := make(map[int]struct{})
	queue := []int{start}
	visited[start] = struct{}{}
	var changes []Change
	overflow := false
	neighbors := [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

	for head := 0; head < len(queue); head++ {
		idx := queue[head]
		if r.Blocks[idx] == target || (int(target) == 0 && int(r.Blocks[idx]) >= len(r.Palette)) {
			changes = append(changes, Change{Region: regionIdx, Index: idx, Old: r.Blocks[idx], New: newIdx})
			r.Blocks[idx] = newIdx
			if len(changes) > maxFillChanges {
				overflow = true
				break
			}
		}
		cx := idx % size.X
		rest := idx / size.X
		cz := rest % size.Z
		cy := rest / size.Z
		for _, d := range neighbors {
			nx, ny, nz := cx+d[0], cy+d[1], cz+d[2]
			if nx < 0 || ny < 0 || nz < 0 || nx >= size.X || ny >= size.Y || nz >= size.Z {
				continue
			}
			nidx := r.Index(nx, ny, nz)
			if _, seen := visited[nidx]; seen {
				continue
			}
			v := r.Blocks[nidx]
			if v == target || (int(target) == 0 && int(v) >= len(r.Palette)) {
				visited[nidx] = struct{}{}
				queue = append(queue, nidx)
			}
		}
	}
	if overflow {
		for i := len(changes) - 1; i >= 0; i-- {
			ch := changes[i]
			r.Blocks[ch.Index] = ch.Old
		}
		return 0, fmt.Errorf("连通方块超过 %d 个，已取消填充", maxFillChanges)
	}
	if len(changes) == 0 {
		return 0, nil
	}
	a.push(Batch{Label: "填充", Changes: changes})
	a.afterEdit()
	return len(changes), nil
}

// ReplaceAll replaces every occurrence of from (matched by rendered state
// name and properties) with to across all regions.
func (a *App) ReplaceAll(from, to model.BlockState) int {
	if a.Doc == nil {
		return 0
	}
	fromKey := from.String()
	to = to.Clone()
	var batch Batch
	batch.Label = "替换全部"
	for ri, r := range a.Doc.Regions {
		remap := make([]uint32, len(r.Palette))
		touched := false
		for pi, st := range r.Palette {
			if st.String() == fromKey {
				remap[pi] = r.Intern(to)
				touched = true
			} else {
				remap[pi] = uint32(pi)
			}
		}
		if !touched {
			continue
		}
		for i, oldIdx := range r.Blocks {
			var src uint32 = oldIdx
			if int(src) >= len(remap) {
				src = 0
			}
			newIdx := remap[src]
			if newIdx == oldIdx {
				continue
			}
			batch.Changes = append(batch.Changes, Change{Region: ri, Index: i, Old: oldIdx, New: newIdx})
			r.Blocks[i] = newIdx
		}
	}
	if len(batch.Changes) == 0 {
		return 0
	}
	a.push(batch)
	a.afterEdit()
	return len(batch.Changes)
}

// ReplaceSelectedWithActive maps every block matching the current selection's
// state to the active block.
func (a *App) ReplaceSelectedWithActive() int {
	if a.Selected == nil {
		return 0
	}
	return a.ReplaceAll(a.Selected.State, a.ActiveBlock)
}

func (a *App) push(b Batch) {
	if len(b.Changes) == 0 {
		return
	}
	a.undo = append(a.undo, b)
	a.redo = nil
}

func (a *App) afterEdit() {
	a.Dirty = true
	a.refreshSelection()
}

func (a *App) refreshSelection() {
	if a.Selected == nil || a.Doc == nil {
		return
	}
	ri := a.Selected.Region
	if ri < 0 || ri >= len(a.Doc.Regions) {
		a.Selected = nil
		return
	}
	r := a.Doc.Regions[ri]
	l := a.Selected.Local
	if !r.InBounds(l.X, l.Y, l.Z) {
		a.Selected = nil
		return
	}
	a.Selected.Pidx = r.StateIndexAt(l.X, l.Y, l.Z)
	a.Selected.State = r.StateAt(l.X, l.Y, l.Z)
}

// CanUndo reports whether an action can be undone.
func (a *App) CanUndo() bool { return len(a.undo) > 0 }

// CanRedo reports whether an undone action can be reapplied.
func (a *App) CanRedo() bool { return len(a.redo) > 0 }

// Undo reverts the most recent batch.
func (a *App) Undo() bool {
	if len(a.undo) == 0 {
		return false
	}
	b := a.undo[len(a.undo)-1]
	a.undo = a.undo[:len(a.undo)-1]
	a.applyInverse(b)
	a.redo = append(a.redo, b)
	a.Dirty = true
	a.refreshSelection()
	return true
}

// Redo reapplies the last undone batch.
func (a *App) Redo() bool {
	if len(a.redo) == 0 {
		return false
	}
	b := a.redo[len(a.redo)-1]
	a.redo = a.redo[:len(a.redo)-1]
	for i := len(b.Changes) - 1; i >= 0; i-- {
		ch := b.Changes[i]
		if ch.Region >= 0 && ch.Region < len(a.Doc.Regions) {
			r := a.Doc.Regions[ch.Region]
			if ch.Index >= 0 && ch.Index < len(r.Blocks) {
				r.Blocks[ch.Index] = ch.New
			}
		}
	}
	a.undo = append(a.undo, b)
	a.Dirty = true
	a.refreshSelection()
	return true
}

func (a *App) applyInverse(b Batch) {
	for i := len(b.Changes) - 1; i >= 0; i-- {
		ch := b.Changes[i]
		if ch.Region >= 0 && ch.Region < len(a.Doc.Regions) {
			r := a.Doc.Regions[ch.Region]
			if ch.Index >= 0 && ch.Index < len(r.Blocks) {
				r.Blocks[ch.Index] = ch.Old
			}
		}
	}
}

// UndoDepth returns the number of undoable actions (for UI hints/tests).
func (a *App) UndoDepth() int { return len(a.undo) }

// RedoDepth returns the number of redoable actions.
func (a *App) RedoDepth() int { return len(a.redo) }
