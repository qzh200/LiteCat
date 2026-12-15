package screen

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"litecat/internal/editor"
)

type toolInfo struct {
	Label string
	Icon  func() *ui.SVG
	Hint  string
}

var toolOrder = []editor.Tool{
	editor.ToolSelect,
	editor.ToolPaint,
	editor.ToolPlace,
	editor.ToolFill,
	editor.ToolErase,
	editor.ToolEyedropper,
}

var toolMeta = map[editor.Tool]toolInfo{
	editor.ToolSelect: {
		Label: "选择",
		Icon:  lucide.MousePointer2,
		Hint:  "左键选择方块并查看属性；拖动旋转视角，滚轮缩放。",
	},
	editor.ToolPaint: {
		Label: "替换",
		Icon:  lucide.Paintbrush,
		Hint:  "左键把点击的方块替换为当前画笔方块。",
	},
	editor.ToolPlace: {
		Label: "放置",
		Icon:  lucide.PlusSquare,
		Hint:  "左键在点击面的相邻空格放置当前画笔方块。",
	},
	editor.ToolFill: {
		Label: "填充",
		Icon:  lucide.PaintBucket,
		Hint:  "左键填充与点击方块连通的同类区域（六方向连通）。",
	},
	editor.ToolErase: {
		Label: "擦除",
		Icon:  lucide.Eraser,
		Hint:  "左键把点击的方块设为空气。",
	},
	editor.ToolEyedropper: {
		Label: "吸管",
		Icon:  lucide.Pipette,
		Hint:  "左键吸取点击方块为当前画笔；右键在任意工具下也能快速吸取。",
	},
}
