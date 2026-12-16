# LiteCat · Minecraft 投影编辑器

纯 Go（Lobe MyGo + MyGo GPU 界面）编写的 Minecraft 投影查看/编辑桌面工具。支持 `.litematic`、`.schem`、`.schematic`、`.nbt` 导入导出、3D 轨道/旁观视角、分层切片、方块检索与编辑。

![浅色主界面](docs/images/ui-light.png)

## 功能

- **格式**：`.litematic`（v6 写出，X 最快索引、负尺寸归一化、跨 long 位流、稀疏 BlockStates）、`.schem`（v1/v2/v3 读取，v2 写出）、`.schematic`（旧版 ID/元数据映射与精确往返）、`.nbt` 结构文件；四种格式均解析并保留实体（ID、位置与完整 NBT 负载，跨格式转换保持原样）；解析警告在界面中展示；损坏/截断输入报错。
- **MC 版本资源**：运行时可在左下角版本选择器中选择 Minecraft 版本，从 bangbang93 镜像源或 Mojang 官方源下载该版本客户端中的 blockstates、方块模型、方块/实体贴图与语言文件，解压到 `versions/<版本号>/assets/minecraft` 并从该文件夹读取官方方块、实体目录（由官方 `lang/en_us.json` 中的 `entity.minecraft.*` 生成）与实体贴图缩略图；客户端 jar 使用 1MB Range 分块多线程下载（解析重定向后直连 CDN，默认 8 并发，按实测吞吐在 1-16 间自动增减并发，遇到限流/错误退避降并发，服务器不支持 Range 时回退单连接流式下载）；默认先走镜像源，失败自动切换官方源；不内置任何 Minecraft 模型或贴图，未下载版本时方块/实体列表不显示数据并提示下载，投影以占位形状/纯色渲染。
- **3D 视口**：按当前版本的 blockstate/model JSON 解析几何、UV、旋转、`tintindex` 与透明；草/树叶/水染色、动画首帧、镂空裁剪、方向明暗与角落 AO、隐藏面剔除；解析出的实体以橙色标记显示，选中后在视口中高亮包围框并标注名称；左上工具栏含俯视/重置/视角/旁观模式。
- **旁观模式**（`V`）：透视自由飞行相机，`W/A/S/D` 飞行、`空格/Shift` 升降、移动鼠标转向、滚轮调速、屏幕中心准星执行当前工具。
- **模组资源**：启动扫描 `./mods`（或 `LITECAT_MODS`）中的 `.jar`/`.zip`/解压文件夹，读取 `assets/<ns>/lang`（方块与实体名）、贴图、blockstates、方块模型（variants/multipart/父模型继承/纹理变量/元素旋转/UV）；模组的 `entity.<ns>.<id>` 语言条目与 `textures/entity/` 贴图会补充到实体列表与缩略图；左侧信息卡显示模组统计。
- **交互**：左键按当前工具执行；左键拖动旋转；Shift/右键/中键拖动平移；滚轮以光标为中心缩放；触控板双指平移/捏合缩放；右键点击吸取方块。放置方块后自动选中，可在右侧“选中方块”卡片中查看坐标并打开“详细编辑方块信息”修改方块 ID 与状态属性。
- **编辑工具**：选择、替换、放置、填充（六向连通，上限 200 万格）、擦除、吸管、替换同类、删除选中、放置实体；实体支持添加、删除与编辑 ID/世界坐标/朝向（Yaw、Pitch），与方块编辑共用撤销/重做。
- **界面**：左下角列表卡片提供“方块库/实体库”切换：方块按 ID 去重汇总官方与模组方块，实体汇总官方与模组实体并提供贴图缩略图、中文名/ID 搜索与点击设为实体画笔；未加载版本模型时隐藏数量与列表数据；同卡片内提供可滚动版本选择弹层、下载源选择与下载按钮；右侧选中方块信息与详细属性编辑、图层切片（全部/单层/以下/以上）、实体列表（中文名/ID/世界坐标/朝向，点击在视口中高亮，可编辑或删除）、统计（含实体数量）、导出对话框（四格式对比、多区域合并、旧版 ID 退化提示）、亮暗主题、Toast 与错误提示；快捷键 `Ctrl+O/S/Z/Shift+Z/Y`。

![选中方块与编辑工具](docs/images/ui-select.png)

![暗色主题导出对话框](docs/images/ui-dark-export.png)

![空状态](docs/images/ui-empty.png)

## 架构

```
cmd/litecat       原生窗口 + 文件对话框/系统主题 Host
internal/assets   嵌入应用图标（不含 Minecraft 资源）
internal/model    格式无关的 Document / Region / BlockState / BlockEntity / Entity
internal/nbt      有序 Compound NBT 编解码（gzip/zlib/raw，512 MiB 上限）
internal/formats  .litematic / .schem / .schematic / .nbt 编解码
internal/editor   工具、撤销重做、Store（OSStore / MemoryStore）
internal/modres   运行时 mods 扫描 + 版本官方资源/模型 JSON/实体目录与贴图解析（无 UI/render 依赖）
internal/gamedata 版本清单、镜像/官方源下载与版本文件夹解压管理
internal/render   场景/AO/投影四边形/软件光栅器/拾取/贴图与方块模型
internal/screen   Lobe MyGo 界面与输入状态（Host/Store 注入，可无头测试）
internal/mcnames  中文方块名；internal/analysis 统计；internal/sample 示例
tools/            示例生成、文档截图
```

依赖单向：`screen → editor → formats → model/nbt`，`screen → render → model/modres`，`mcnames → modres`。

## 构建与测试

```bash
go build -ldflags "-H windowsgui" -o bin/litecat.exe ./cmd/litecat
./bin/litecat.exe samples/cottage.litematic
go test ./...
go run ./tools/genfixtures      # 重新生成 samples/*
go run ./tools/genscreenshots   # 重新生成 docs/images/*
```

示例：`samples/cottage.*`（四种格式小屋）。本地 `example/` 真实投影与 `mods/` 模组 jar 不纳入 Git；对应测试在目录缺失时自动跳过。

## 已知边界

- 方块实体仅保留告示牌文本，箱子内容等其他方块实体 NBT 不写入导出；实体的自定义 NBT 字段（装备、物品、AI 等）原样保留但不提供编辑，可编辑 ID、位置与朝向；生物群系、计划刻不写入导出。
- 官方客户端只提供实体贴图与语言名，不包含可下载的实体几何模型 JSON，因此视口中实体以标记+名称显示（列表使用贴图缩略图），不渲染完整生物模型。
- `.schematic` 只支持经典数字 ID + 4 位元数据，现代属性会退化，无法映射的方块导出为石头并警告。
- 放置工具不扩展区域；区域/包围盒上限 6400 万格，渲染最多 30 万方块/6 万面并提示简化。
- 模组资源只解析语言、贴图、blockstate 与模型 JSON，不执行模组代码或自定义渲染器；模组 jar 在启动时扫描。
- 版本资源下载需要网络；只支持包含 `assets/minecraft/blockstates` 与 `block/models` 的 1.13+ 客户端。下载后的 `versions/` 目录不入库，可用 `LITECAT_VERSIONS` 指定位置。
