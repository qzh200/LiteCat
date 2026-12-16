package screen

import (
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"litecat/internal/editor"
)

type toolInfo struct {
	Label, Hint string
	Icon        func() *ui.SVG
}

var toolOrder = []editor.Tool{editor.ToolSelect, editor.ToolPaint, editor.ToolPlace, editor.ToolFill, editor.ToolErase, editor.ToolEyedropper, editor.ToolPlaceEntity}
var toolMeta = map[editor.Tool]toolInfo{
	editor.ToolSelect:      {"选择", "左键选择方块并查看属性；拖动旋转视角，滚轮缩放。", lucide.MousePointer2},
	editor.ToolPaint:       {"替换", "左键把点击的方块替换为当前画笔方块。", lucide.Paintbrush},
	editor.ToolPlace:       {"放置", "左键在点击面的相邻空格放置当前画笔方块。", lucide.PlusSquare},
	editor.ToolFill:        {"填充", "左键填充与点击方块连通的同类区域（六方向连通）。", lucide.PaintBucket},
	editor.ToolErase:       {"擦除", "左键把点击的方块设为空气。", lucide.Eraser},
	editor.ToolEyedropper:  {"吸管", "左键吸取点击方块为当前画笔；右键在任意工具下也能快速吸取。", lucide.Pipette},
	editor.ToolPlaceEntity: {"放置实体", "左键在点击面相邻格中心放置当前实体画笔，可在右侧实体列表编辑或删除。", lucide.Bot},
}
