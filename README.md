# LiteCat · Minecraft 投影编辑器

使用 **Lobe MyGo + MyGo**（纯 Go、GPU 绘制的原生桌面 UI）构建的 Minecraft 投影查看与编辑器。
支持 `.litematic`、`.schem`、`.schematic`、`.nbt` 的导入导出，3D 视口查看、分层切片、方块检索与直接编辑。

![浅色主界面](docs/images/ui-light.png)

## 功能

- **格式导入/导出**：`.litematic`、`.schem`（Sponge v1/v2/v3 读取，v2 写出）、`.schematic`（MCEdit 经典数字 ID）、`.nbt`（原版结构方块）。
- **3D 视口**：正交轨道相机、自动适配、拖动旋转、Shift/中键/右键拖动平移、滚轮以光标为中心缩放、俯视图与重置视角；**旁观模式**（`V` 或工具栏眼镜按钮）切换为透视自由飞行相机，无碰撞穿行方块、屏幕中心准星直接编辑，适合进入建筑内部探索与修改；使用随项目内置的原版 16×16 方块材质（`internal/assets/mctex/block`，编译时通过 `go:embed` 打入程序，不依赖本机 Minecraft 安装），并按游戏规则处理草/树叶/水/红石粉的生物群系与着色器染色、动画贴图首帧、透明裁剪与树叶实心化；模组或未知方块回退到程序化材质。支持台阶、楼梯、栅栏、墙、玻璃板、活板门、火把、地面植物、拉杆、漏斗等 40+ 类非完整方块几何，并带逐面明暗与角落环境光遮蔽。
- **标签与拾取**：
  - 悬停高亮方块面并显示坐标/名称；
  - 左键选择方块，右侧面板展示命名空间、属性、世界/局部坐标；
  - 右键在任意工具下快速吸取方块为画笔。
- **编辑工具**（撤销/重做，单步批量记录）：
  - **选择**：查看方块；
  - **替换**：把点击的方块替换为画笔；
  - **放置**：在点击面的相邻空格放置画笔方块（限制在所属区域包围盒内）；
  - **填充**：六方向连通的同类区域填充（上限 200 万格，超限自动回滚）；
  - **擦除**：设为空气；
  - **吸管**：吸取点击方块为画笔；
  - **替换同类**：把选中状态的所有方块替换为当前画笔（跨区域）；
  - **删除选中**。
- **分层切片**：支持「全部 / 单层 / 以下 / 以上」四种显示范围 + 层高滑块，切片同时作用于渲染、环境光遮蔽与拾取；打开文件时默认定位到最高非空层。
- **调色板面板**：按数量排序、搜索过滤、纹理缩略图、属性预览；点击设为画笔。
- **导出对话框**：四种格式卡片对比、包围盒/方块统计、多区域合并与旧版 ID 退化提示；导出后显示警告 Toast。
- **界面**：Lobe UI 风格卡片与控件，亮/暗主题切换，窗口与标题栏品牌图标，导出/打开/错误 Toast。
- **格式诊断**：解析警告（截断的 BlockStates、越界索引、缺失调色板等）在左侧信息卡与右侧提示卡中展示。

![选中方块与编辑工具](docs/images/ui-select.png)

![暗色主题导出对话框](docs/images/ui-dark-export.png)

![空状态](docs/images/ui-empty.png)

## 文件格式与处理逻辑

解析逻辑对齐参考实现 [shy-ro/LitematicaViewer](https://github.com/shy-ro/LitematicaViewer) 的核心不变量：

- **容器压缩嗅探**：GZip（`1f 8b`）、Zlib（deflate 方法 + 头部 `% 31` 校验）或原始 NBT；解压上限 512 MiB。
- **`.litematic`**：
  - 根节点名称不可靠，以 `Regions` 复合标签判定格式；
  - `Region.Size` 是两个角之差，可为负：归一化为最小角 + 绝对值尺寸；
  - 方块索引顺序 **X 最快，然后 Z，然后 Y**：`(y*Size.Z + z)*Size.X + x`；
  - 位宽 `palette<=1 → 0`（不写 `BlockStates`），否则 **至少 2 位**；紧凑位流允许单个方块跨 64 位 long 边界，而不是「每个 long 塞 64/bits 个」；
  - `BlockStates` 支持 `TAG_Long_Array` 与 `TAG_List<TAG_Long>`；长度不足时尾部按 `palette[0]` 处理并给出警告；
  - 越界调色板下标回退 `palette[0]`；空气包含 `air` / `cave_air` / `void_air`；
  - 属性值支持字符串及 Byte/Short/Int/Long 等标量，统一转为字符串；
  - 多区域保留，写出为 v6 结构（Litematica 1.20.1 可读）。
- **`.schem`**：解析根级 `Palette`/`BlockData`（v1）、`Blocks{Palette,Data}`（v2）以及根 → `Schematic` → `Blocks{BlockPalette,Data}`（v3）结构；方块数据为无符号 LEB128 varint，顺序 `x + z*Width + y*Width*Length`；导出为 Sponge v2（根标签名 `Schematic`）。
- **`.schematic`**：经典 `Blocks`/`Data`/`AddBlocks`（高 4 位扩展 ID，最高 4095），索引顺序 `x + z*Width + y*Width*Length`；内置旧版数字 ID + 元数据到现代方块名映射（羊毛/染色玻璃/陶瓦/混凝土/木板/原木/树叶/台阶/墙等）。原始 `Legacy{ID,Meta}` 记录在方块状态上，`.schematic → .schematic` 可精确往返；转现代格式丢失朝向等属性，导出 `.schematic` 时无法映射的方块以石头占位并给出警告。
- **`.nbt`**：原版结构文件 `size`/`palette`/`blocks`（`pos`+`state`）；读取时缺失位置按空气处理（即使调色板第 0 项不是空气），导出时仅写非空气方块。
- **拾取**：Amanatides & Woo 逐格 DDA 射线步进，进入包围盒时微小偏移避免轴对齐射线落在边界上；正交射线起点放在模型前方，保证进入面法线可用于放置工具。
- **渲染**：隐藏面剔除（封闭方块不进入场景；透明方块不遮挡邻面）、体素角落环境光遮蔽（AO）预计算；每帧把可见方块面投影为屏幕空间带纹理四边形，通过 MyGo 的 GPU 变换图像组件（`Painter.Transform` + `ImageRegion`）直接绘制，按背面剔除 + 体素/子方块深度排序保证透明与遮挡正确；不再在 CPU 上逐像素光栅化或上传整帧位图，旋转/平移时只重新投影与排序，交互流畅且由 GPU 垂直同步呈现。内置官方材质 + 程序化材质回退、逐面方向光；可选地板网格；可见方块上限 30 万并提示简化显示。
- **材质资源**：原版方块贴图位于 `internal/assets/mctex/block/*.png`（1112 张，约 300 KB），由 `internal/assets/mctex.go` 嵌入；程序运行时不访问任何外部 Minecraft 目录或 jar。

## 交互

| 操作 | 效果 |
| --- | --- |
| 左键点击 | 按当前工具执行（选择/替换/放置/填充/擦除/吸管） |
| 左键拖动 | 旋转视角（不会触发编辑） |
| Shift + 左键拖动 / 右键拖动 / 中键拖动 | 平移视角 |
| 滚轮 / Ctrl+滚轮 / 触控板捏合 | 以光标位置为锚点缩放 |
| 触控板双指滑动 | 平移视角（不改变缩放） |
| 右键点击 | 快速吸取方块为画笔 |
| `V` / 工具栏眼镜按钮 | 进入或退出旁观模式（透视自由飞行，可穿过方块） |
| 旁观模式下 `W`/`A`/`S`/`D` | 向视线方向 / 左右平移飞行（无碰撞） |
| 旁观模式下 `空格` / `Shift` | 上升 / 下降（`Shift+W` 沿视线下降） |
| 旁观模式下移动鼠标 | 转动视线（无需按住鼠标键；悬停在视口内即可） |
| 旁观模式下点击（不拖动） | 在屏幕中心准星处执行当前工具；右键吸取方块 |
| 旁观模式下滚轮 | 调整飞行速度（1–64 格/秒） |
| `Ctrl+O` | 打开文件 |
| `Ctrl+S` | 保存到当前路径；无路径时打开导出对话框 |
| `Ctrl+Z` / `Ctrl+Shift+Z` 或 `Ctrl+Y` | 撤销 / 重做 |

## 架构（分层解耦）

```
cmd/litecat            原生窗口 + 文件对话框/确认框/系统主题 Host
internal/assets        嵌入的应用图标
internal/model         格式无关的 Document / Region / BlockState / 统计
internal/nbt           NBT 编解码、有序 Compound、gzip/zlib/raw 嗅探
internal/formats       .litematic / .schem / .schematic / .nbt 编解码 + 旧版映射
internal/editor        编辑操作、撤销/重做、Store 抽象（OSStore / MemoryStore）
internal/render        方块配色、轨道相机与投影、场景剔除、投影四边形、软件光栅器（无头/测试）、DDA 拾取
internal/screen        Lobe MyGo 界面与状态（Host 注入对话框/主题，无窗口可测）
internal/sample        示例小屋场景生成器（测试与工具共用）
tools/genfixtures      生成 samples/*（四种格式）
tools/genscreenshots   无头渲染 docs/images/*.png
```

依赖方向单向：`screen → editor → formats → model/nbt`，`screen → render → model`；`editor` 与 `render` 互不依赖，也不依赖 UI 包。
所有外部交互通过 `screen.Host` 与 `editor.Store` 接口注入，因此界面可用 MyGo 的 `ui.NewTester` 完全无头驱动测试。

## 构建、运行、测试

```bash
# 构建（离线环境可加 GOPROXY=off）；-H windowsgui 隐藏控制台窗口
go build -ldflags "-H windowsgui" -o bin/litecat.exe ./cmd/litecat

# 运行并直接打开示例
./bin/litecat.exe samples/cottage.litematic

# 全部测试（本地存在 example/ 真实投影文件时会自动纳入测试）
go test ./...

# 重新生成示例、应用图标资源与文档截图
go run ./tools/genfixtures
go run ./tools/genicon
go run ./tools/genscreenshots
```

示例文件：`samples/cottage.{litematic,schem,schematic,nbt}`（12×10×12 小屋，423 个非空气方块，覆盖玻璃/水等透明方块与方块属性）。

真实测试数据：`example/` 是本地的历史投影文件（`.litematic` / `.nbt` 等），已写入 `.gitignore`，不纳入 Git。
`go test ./...` 会自动运行 `internal/formats/example_test.go`（逐个解码、原格式往返、四格式互转并校验尺寸/空气分布/方块状态）与 `internal/screen/example_test.go`（逐个打开、构建场景并执行软件渲染）；目录不存在时这些用例自动跳过。

## 已知边界

- 仅编辑方块层；方块实体（箱子内容、告示牌文本等）、实体、生物群系、计划刻列表不会保留到导出文件。
- `.schematic` 的现代方块属性无法完整表达（经典格式只存数字 ID + 4 位元数据），转换时属性会退化。
- 「放置」工具只能写入所属区域的既有包围盒内；不会自动扩展区域尺寸。
- 单个区域/导出包围盒上限 6400 万格；视口可见方块超过 30 万时只渲染前 30 万个并给出提示。
- 交互渲染仅对可见方块面做投影与深度排序（单帧最多 6 万个面，超出时提示简化显示），不再逐像素软件光栅化；无需光栅化的软件渲染器仍保留用于无头测试与截图验证。
