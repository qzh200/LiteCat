package editor

import "fmt"
import "litecat/internal/formats"
import "litecat/internal/model"

type Tool int

const ToolSelect, ToolPaint, ToolPlace, ToolFill, ToolErase, ToolEyedropper, ToolPlaceEntity Tool = 0, 1, 2, 3, 4, 5, 6

type Change struct {
	Region, Index int
	Old, New      uint32
}
type EntityChange struct {
	Region, Index int
	Old, New      *model.Entity // Old nil: added; New nil: deleted
}
type Batch struct {
	Label         string
	Changes       []Change
	EntityChanges []EntityChange
}
type Selection struct {
	Region       int
	Local, World model.Vec3
	Pidx         uint32
	State        model.BlockState
}
type SaveResult struct {
	Path     string
	Format   model.Format
	Warnings []string
}

const maxFillChanges = 2_000_000

type App struct {
	Doc         *model.Document
	Path        string
	Dirty       bool
	Tool        Tool
	ActiveBlock model.BlockState
	Selected    *Selection
	undo, redo  []Batch
}

func New(d *model.Document, p string) *App { return &App{d, p, false, 0, first(d), nil, nil, nil} }
func first(doc *model.Document) model.BlockState {
	if doc != nil {
		if u := doc.PaletteUsage(); len(u) > 0 {
			return u[0].State.Clone()
		}
	}
	return model.BlockState{Name: "minecraft:stone"}
}
func (a *App) region(i int) (*model.Region, bool) {
	if a.Doc == nil || i < 0 || i >= len(a.Doc.Regions) {
		return nil, false
	}
	return a.Doc.Regions[i], true
}
func (a *App) cell(i, x, y, z int) (*model.Region, bool) {
	r, ok := a.region(i)
	if !ok || !r.InBounds(x, y, z) {
		return nil, false
	}
	return r, true
}
func (a *App) LoadBytes(data []byte, path string) error {
	doc, err := formats.Decode(data, model.FormatFromPath(path))
	if err != nil {
		return err
	}
	a.Doc, a.Path, a.Dirty, a.Selected, a.ActiveBlock, a.Tool, a.undo, a.redo = doc, path, false, nil, first(doc), ToolSelect, nil, nil
	return nil
}
func (a *App) Open(store Store, path string) error {
	data, err := store.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取文件失败: %w", err)
	}
	return a.LoadBytes(data, path)
}
func (a *App) SaveTo(store Store, path string, format model.Format) (SaveResult, error) {
	res, err := formats.Encode(a.Doc, format)
	if err != nil {
		return SaveResult{}, err
	}
	if err := store.WriteFile(path, res.Data); err != nil {
		return SaveResult{}, fmt.Errorf("写入文件失败: %w", err)
	}
	a.Path, a.Doc.Format, a.Dirty = path, format, false
	return SaveResult{path, format, append([]string(nil), res.Warnings...)}, nil
}
func (a *App) SetActiveBlock(state model.BlockState) { a.ActiveBlock = state.Clone() }
func (a *App) RegionState(regionIdx, x, y, z int) (model.BlockState, bool) {
	r, ok := a.cell(regionIdx, x, y, z)
	if !ok {
		return model.BlockState{}, false
	}
	return r.StateAt(x, y, z), true
}
func (a *App) SelectAt(regionIdx, x, y, z int) (Selection, bool) {
	r, ok := a.cell(regionIdx, x, y, z)
	if !ok {
		return Selection{}, false
	}
	sel := Selection{Region: regionIdx, Local: model.Vec3{X: x, Y: y, Z: z}, World: r.Origin.Add(model.Vec3{X: x, Y: y, Z: z}), Pidx: r.StateIndexAt(x, y, z), State: r.StateAt(x, y, z)}
	a.Selected = &sel
	return sel, true
}
func (a *App) ClearSelection() { a.Selected = nil }
func (a *App) PickActiveAt(regionIdx, x, y, z int) bool {
	if st, ok := a.RegionState(regionIdx, x, y, z); ok {
		a.ActiveBlock = st.Clone()
		return true
	}
	return false
}
func (a *App) PaintAt(r, x, y, z int) int { return a.apply(r, x, y, z, a.ActiveBlock, "绘制") }
func (a *App) EraseAt(r, x, y, z int) int { return a.apply(r, x, y, z, model.AirState(), "擦除") }
func (a *App) PlaceAt(regionIdx, x, y, z int, face model.Vec3) (int, error) {
	tx, ty, tz := x+face.X, y+face.Y, z+face.Z
	r, ok := a.region(regionIdx)
	switch {
	case !ok:
		return 0, fmt.Errorf("无效的区域")
	case face != (model.Vec3{X: 1}) && face != (model.Vec3{X: -1}) && face != (model.Vec3{Y: 1}) && face != (model.Vec3{Y: -1}) && face != (model.Vec3{Z: 1}) && face != (model.Vec3{Z: -1}):
		return 0, fmt.Errorf("无效的放置方向")
	case !r.InBounds(x, y, z):
		return 0, fmt.Errorf("坐标超出区域")
	case !r.InBounds(tx, ty, tz):
		return 0, fmt.Errorf("目标位置超出区域范围")
	}
	if st := r.StateAt(tx, ty, tz); !st.IsAir() {
		return 0, fmt.Errorf("目标位置已被 %s 占用", st.String())
	}
	if a.ActiveBlock.IsAir() {
		return 0, nil
	}
	return a.apply(regionIdx, tx, ty, tz, a.ActiveBlock, "放置"), nil
}
func (a *App) apply(regionIdx, x, y, z int, state model.BlockState, label string) int {
	r, ok := a.cell(regionIdx, x, y, z)
	if !ok {
		return 0
	}
	newIdx, idx := r.Intern(state), r.Index(x, y, z)
	if oldIdx := r.Blocks[idx]; oldIdx != newIdx {
		a.push(Batch{Label: label, Changes: []Change{{regionIdx, idx, oldIdx, newIdx}}})
		r.Blocks[idx] = newIdx
		a.afterEdit()
		return 1
	}
	return 0
}
func (a *App) FillAt(regionIdx, x, y, z int) (int, error) {
	r, ok := a.region(regionIdx)
	switch {
	case !ok:
		return 0, fmt.Errorf("无效的区域")
	case !r.InBounds(x, y, z):
		return 0, fmt.Errorf("坐标超出区域")
	}
	start, newIdx := r.Index(x, y, z), r.Intern(a.ActiveBlock)
	target := r.Blocks[start]
	if target == newIdx {
		return 0, nil
	}
	if int(target) >= len(r.Palette) {
		target = 0
	}
	match := func(v uint32) bool { return v == target || (target == 0 && int(v) >= len(r.Palette)) }
	visited := map[int]struct{}{start: {}}
	queue, changes := []int{start}, []Change(nil)
	for head := 0; head < len(queue); head++ {
		idx := queue[head]
		if match(r.Blocks[idx]) {
			changes = append(changes, Change{regionIdx, idx, r.Blocks[idx], newIdx})
			r.Blocks[idx] = newIdx
			if len(changes) > maxFillChanges {
				a.applyBatch(Batch{Changes: changes}, true)
				return 0, fmt.Errorf("连通方块超过 %d 个，已取消填充", maxFillChanges)
			}
		}
		cx, cy, cz := idx%r.Size.X, idx/(r.Size.X*r.Size.Z), idx/r.Size.X%r.Size.Z
		for _, d := range [6][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			nx, ny, nz := cx+d[0], cy+d[1], cz+d[2]
			if nx < 0 || ny < 0 || nz < 0 || nx >= r.Size.X || ny >= r.Size.Y || nz >= r.Size.Z {
				continue
			}
			nidx := r.Index(nx, ny, nz)
			if _, seen := visited[nidx]; !seen && match(r.Blocks[nidx]) {
				visited[nidx] = struct{}{}
				queue = append(queue, nidx)
			}
		}
	}
	if len(changes) > 0 {
		a.push(Batch{Label: "填充", Changes: changes})
		a.afterEdit()
	}
	return len(changes), nil
}
func (a *App) ReplaceAll(from, to model.BlockState) int {
	if a.Doc == nil {
		return 0
	}
	fromKey, to, batch := from.String(), to.Clone(), Batch{Label: "替换全部"}
	for ri, r := range a.Doc.Regions {
		remap := make([]uint32, len(r.Palette))
		touched := false
		for pi, st := range r.Palette {
			remap[pi] = uint32(pi)
			if st.String() == fromKey {
				remap[pi], touched = r.Intern(to), true
			}
		}
		if touched {
			for i, oldIdx := range r.Blocks {
				src := oldIdx
				if int(src) >= len(remap) {
					src = 0
				}
				if newIdx := remap[src]; newIdx != oldIdx {
					batch.Changes = append(batch.Changes, Change{ri, i, oldIdx, newIdx})
					r.Blocks[i] = newIdx
				}
			}
		}
	}
	if len(batch.Changes) > 0 {
		a.push(batch)
		a.afterEdit()
	}
	return len(batch.Changes)
}
func (a *App) ReplaceSelectedWithActive() int {
	if a.Selected == nil {
		return 0
	}
	return a.ReplaceAll(a.Selected.State, a.ActiveBlock)
}
func (a *App) SetSelectedState(state model.BlockState) int {
	if a.Selected == nil {
		return 0
	}
	sel := a.Selected
	return a.apply(sel.Region, sel.Local.X, sel.Local.Y, sel.Local.Z, state, "编辑方块")
}
func entityLocalPos(r *model.Region, world [3]float64) [3]float64 {
	return [3]float64{world[0] - float64(r.Origin.X), world[1] - float64(r.Origin.Y), world[2] - float64(r.Origin.Z)}
}
func (a *App) AddEntity(regionIdx int, id string, worldPos [3]float64, yaw, pitch float32) (int, bool) {
	r, ok := a.region(regionIdx)
	id = model.CanonicalEntityID(id)
	if !ok || id == "" {
		return 0, false
	}
	e := &model.Entity{ID: id, Pos: entityLocalPos(r, worldPos), Rotation: [2]float32{yaw, pitch}, RotationSet: true}
	idx := len(r.Entities)
	r.Entities = append(r.Entities, e)
	a.push(Batch{Label: "添加实体", EntityChanges: []EntityChange{{Region: regionIdx, Index: idx, New: e.Clone()}}})
	a.afterEdit()
	return idx, true
}
func (a *App) DeleteEntity(regionIdx, index int) bool {
	r, ok := a.region(regionIdx)
	if !ok || index < 0 || index >= len(r.Entities) || r.Entities[index] == nil {
		return false
	}
	old := r.Entities[index]
	r.Entities = append(r.Entities[:index], r.Entities[index+1:]...)
	a.push(Batch{Label: "删除实体", EntityChanges: []EntityChange{{Region: regionIdx, Index: index, Old: old}}})
	a.afterEdit()
	return true
}
func (a *App) UpdateEntity(regionIdx, index int, id string, worldPos [3]float64, yaw, pitch float32) bool {
	r, ok := a.region(regionIdx)
	id = model.CanonicalEntityID(id)
	if !ok || id == "" || index < 0 || index >= len(r.Entities) || r.Entities[index] == nil {
		return false
	}
	old := r.Entities[index]
	next := old.Clone()
	next.ID, next.Pos, next.Rotation, next.RotationSet = id, entityLocalPos(r, worldPos), [2]float32{yaw, pitch}, true
	if old.ID == next.ID && old.Pos == next.Pos && old.Rotation == next.Rotation && old.RotationSet == next.RotationSet {
		return true
	}
	r.Entities[index] = next
	a.push(Batch{Label: "编辑实体", EntityChanges: []EntityChange{{Region: regionIdx, Index: index, Old: old.Clone(), New: next.Clone()}}})
	a.afterEdit()
	return true
}
func (a *App) push(b Batch) {
	if len(b.Changes) > 0 || len(b.EntityChanges) > 0 {
		a.undo = append(a.undo, b)
		a.redo = nil
	}
}
func (a *App) afterEdit() { a.Dirty = true; a.refreshSelection() }
func (a *App) refreshSelection() {
	if a.Selected == nil || a.Doc == nil {
		return
	}
	l := a.Selected.Local
	r, ok := a.cell(a.Selected.Region, l.X, l.Y, l.Z)
	if !ok {
		a.Selected = nil
		return
	}
	a.Selected.Pidx, a.Selected.State = r.StateIndexAt(l.X, l.Y, l.Z), r.StateAt(l.X, l.Y, l.Z)
}
func (a *App) CanUndo() bool { return len(a.undo) > 0 }
func (a *App) CanRedo() bool { return len(a.redo) > 0 }
func (a *App) applyBatch(b Batch, inverse bool) {
	for i := len(b.Changes) - 1; i >= 0; i-- {
		ch := b.Changes[i]
		r, ok := a.region(ch.Region)
		if !ok || ch.Index < 0 || ch.Index >= len(r.Blocks) {
			continue
		}
		r.Blocks[ch.Index] = ch.New
		if inverse {
			r.Blocks[ch.Index] = ch.Old
		}
	}
	for i := len(b.EntityChanges) - 1; i >= 0; i-- {
		a.applyEntityChange(b.EntityChanges[i], inverse)
	}
}
func (a *App) applyEntityChange(ec EntityChange, inverse bool) {
	r, ok := a.region(ec.Region)
	if !ok {
		return
	}
	remove := func() {
		if ec.Index >= 0 && ec.Index < len(r.Entities) {
			r.Entities = append(r.Entities[:ec.Index], r.Entities[ec.Index+1:]...)
		}
	}
	insert := func(e *model.Entity) {
		idx := ec.Index
		if idx < 0 || idx > len(r.Entities) {
			idx = len(r.Entities)
		}
		r.Entities = append(r.Entities, nil)
		copy(r.Entities[idx+1:], r.Entities[idx:])
		r.Entities[idx] = e.Clone()
	}
	switch {
	case ec.Old == nil:
		if inverse {
			remove()
		} else {
			insert(ec.New)
		}
	case ec.New == nil:
		if inverse {
			insert(ec.Old)
		} else {
			remove()
		}
	default:
		if ec.Index >= 0 && ec.Index < len(r.Entities) {
			if inverse {
				r.Entities[ec.Index] = ec.Old.Clone()
			} else {
				r.Entities[ec.Index] = ec.New.Clone()
			}
		}
	}
}
func (a *App) move(from, to *[]Batch, inverse bool) bool {
	if len(*from) == 0 {
		return false
	}
	b := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	a.applyBatch(b, inverse)
	*to = append(*to, b)
	a.Dirty = true
	a.refreshSelection()
	return true
}
func (a *App) Undo() bool     { return a.move(&a.undo, &a.redo, true) }
func (a *App) Redo() bool     { return a.move(&a.redo, &a.undo, false) }
func (a *App) UndoDepth() int { return len(a.undo) }
func (a *App) RedoDepth() int { return len(a.redo) }
