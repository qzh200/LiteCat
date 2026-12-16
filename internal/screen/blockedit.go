package screen

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/theme"
	"litecat/internal/model"
	"slices"
	"strings"
)

type blockEditProp struct{ Key, Value string }

func (s *State) openBlockEditor() {
	if s.App == nil || s.App.Selected == nil {
		return
	}
	st := s.App.Selected.State
	props := make([]*blockEditProp, 0, len(st.Props))
	for _, k := range model.SortedKeys(st.Props) {
		props = append(props, &blockEditProp{Key: k, Value: st.Props[k]})
	}
	do(func() { s.blockEditName, s.blockEditProps = st.Name, props }, func() { s.blockEditNewKey, s.blockEditNewValue, s.blockEditErr = "", "", "" }, func() { s.BlockEditOpen, s.needsFrame = true, true })
}
func validBlockToken(v string) bool { return v != "" && !strings.ContainsAny(v, " \t\r\n,=[]") }
func (s *State) hasBlockEditProp(key string) bool {
	return slices.ContainsFunc(s.blockEditProps, func(p *blockEditProp) bool { return p.Key == key })
}

var propValues = map[string][]string{
	"facing": {"north", "south", "east", "west", "up", "down"}, "axis": {"x", "y", "z"},
	"half": {"top", "bottom"}, "hinge": {"left", "right"}, "waterlogged": {"false", "true"},
}

func blockPropertyOptions(base, key, current string) []field.SelectOption {
	values := propValues[key]
	switch {
	case key == "shape" && (base == "rail" || strings.HasSuffix(base, "_rail")):
		values = []string{"north_south", "east_west", "ascending_north", "ascending_south", "ascending_east", "ascending_west", "north_east", "north_west", "south_east", "south_west"}
	case key == "shape" && strings.HasSuffix(base, "_stairs"):
		values = []string{"straight", "inner_left", "inner_right", "outer_left", "outer_right"}
	case key != "shape" && len(values) == 0 && (current == "true" || current == "false"):
		values = []string{"true", "false"}
	}
	if len(values) == 0 {
		return nil
	}
	when(current != "" && !slices.Contains(values, current), func() { values = append([]string{current}, values...) })
	opts := make([]field.SelectOption, len(values))
	for i, v := range values {
		opts[i] = field.SelectOption{Value: v, Label: v}
	}
	return opts
}
func (s *State) applyBlockEditor() {
	if s.App == nil || s.App.Selected == nil {
		s.BlockEditOpen = false
		return
	}
	fail := func(msg string) { s.blockEditErr, s.needsFrame = msg, true }
	name := strings.TrimSpace(s.blockEditName)
	if name == "" || strings.ContainsAny(name, "[]") {
		fail("方块 ID 不能为空或包含 [ ]")
		return
	}
	parsed, err := model.ParseState(name)
	if err != nil {
		fail("方块 ID 无效：" + err.Error())
		return
	}
	props := make(map[string]string, len(s.blockEditProps))
	for _, p := range s.blockEditProps {
		key, value := strings.TrimSpace(p.Key), strings.TrimSpace(p.Value)
		switch {
		case key == "" || !validBlockToken(key):
			fail("属性名不能为空或包含空格与 , = [ ]")
			return
		case value == "" || !validBlockToken(value):
			fail("属性 " + key + " 的值不能为空或包含空格与 , = [ ]")
			return
		}
		if _, dup := props[key]; dup {
			fail("属性 " + key + " 重复")
			return
		}
		props[key] = value
	}
	next := model.BlockState{Name: parsed.Name, Props: props}
	if old := s.App.Selected.State; old.Name == next.Name && old.Legacy != nil {
		legacy := *old.Legacy
		next.Legacy = &legacy
	}
	mount(when(s.App.SetSelectedState(next) > 0, func() { s.invalidateScene(); s.LastAction = "已更新方块信息" }), do(func() { s.BlockEditOpen, s.blockEditErr = false, "" }, func() { s.needsFrame = true }))
}
func (s *State) blockEditorModal(c *ui.Context, tk *theme.Tokens) {
	if !s.hasDoc() || !s.BlockEditOpen {
		return
	}
	base := s.blockEditName
	if _, after, ok := strings.Cut(s.blockEditName, ":"); ok {
		base = after
	}
	ok := feedback.Modal(c, &s.BlockEditOpen, feedback.ModalProps{Title: "编辑方块信息", Width: 560, OkText: "应用", CancelText: "取消"}, func() {
		ui.Column(c).Gap(10).Children(func() {
			ui.Text(c, "修改方块 ID 与状态属性，应用后可撤销。").FontSize(12.5).TextColor(tk.TextSecondary)
			ui.Column(c).Gap(4).Children(func() {
				mount(ui.Text(c, "方块 ID").FontSize(11.5).TextColor(tk.TextTertiary), field.Input(c, &s.blockEditName, field.InputProps{Size: theme.Small, Placeholder: "minecraft:stone"}).Label("方块 ID"))
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				mount(ui.Text(c, "状态属性").FontSize(12).FontWeight(600).TextColor(tk.Text), pill(c, fmt.Sprintf("%d 项", len(s.blockEditProps)), subtleFill(tk), tk.TextTertiary))
			})
			deleteIdx := -1
			if len(s.blockEditProps) == 0 {
				ui.Text(c, "该方块没有状态属性。").FontSize(12).TextColor(tk.TextTertiary)
			} else {
				ui.Column(c).Gap(6).Children(func() {
					for i, p := range s.blockEditProps {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Key("prop-" + p.Key).Children(func() {
							ui.Text(c, p.Key).FontSize(12).TextColor(tk.TextSecondary).Width(116).SingleLine()
							if opts := blockPropertyOptions(base, p.Key, p.Value); len(opts) > 0 {
								value := p.Value
								mount(field.Select(c, &value, field.SelectProps{Options: opts, Size: theme.Small, Variant: field.InputFilled, Placeholder: "值"}).Label(p.Key), when(value != p.Value, func() { p.Value, s.needsFrame = value, true }))
							} else {
								field.Input(c, &p.Value, field.InputProps{Size: theme.Small, Variant: field.InputFilled, Placeholder: "值"}).Label(p.Key)
							}
							when(action.ActionIcon(c, lucide.Trash2(), action.ActionIconProps{Size: theme.Small, Title: "删除属性 " + p.Key, Danger: true}).Clicked(), func() { deleteIdx = i })
						})
					}
				})
				if deleteIdx >= 0 {
					do(func() { s.blockEditProps = slices.Delete(s.blockEditProps, deleteIdx, deleteIdx+1) }, func() { s.blockEditErr, s.needsFrame = "", true })
				}
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				mount(field.Input(c, &s.blockEditNewKey, field.InputProps{Size: theme.Small, Placeholder: "新属性名"}).Label("新属性名").Grow(1).Basis(0), field.Input(c, &s.blockEditNewValue, field.InputProps{Size: theme.Small, Placeholder: "新属性值"}).Label("新属性值").Grow(1).Basis(0))
				if iconTextButton(c, lucide.Plus(), "添加属性", action.Default, theme.Middle).Clicked() {
					key, value := strings.TrimSpace(s.blockEditNewKey), strings.TrimSpace(s.blockEditNewValue)
					switch {
					case key == "" || value == "":
						s.blockEditErr = "属性名和属性值不能为空"
					case !validBlockToken(key) || !validBlockToken(value):
						s.blockEditErr = "属性名和属性值不能包含空格与 , = [ ]"
					case s.hasBlockEditProp(key):
						s.blockEditErr = "属性 " + key + " 已存在"
					default:
						s.blockEditProps = append(s.blockEditProps, &blockEditProp{Key: key, Value: value})
						s.blockEditNewKey, s.blockEditNewValue, s.blockEditErr = "", "", ""
						s.needsFrame = true
					}
				}
			})
			when(s.blockEditErr != "", func() { ui.Text(c, s.blockEditErr).FontSize(12).TextColor(tk.Error) })
		})
	})
	when(ok, func() { s.applyBlockEditor() })
}
