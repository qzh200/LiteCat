<p align="center">
  <img src="internal/assets/icon.png" width="112" alt="LiteCat 图标" />
</p>

<h1 align="center">LiteCat</h1>

<p align="center">
  <strong>纯 Go 编写的 Minecraft 投影查看 / 编辑桌面工具</strong><br/>
  支持 <code>.litematic</code> · <code>.schem</code> · <code>.schematic</code> · <code>.nbt</code>
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.3+-00ADD8?style=flat-square&amp;logo=go&amp;logoColor=white" />
  <img alt="Platform" src="https://img.shields.io/badge/Platform-Windows-0078D4?style=flat-square&amp;logo=windows&amp;logoColor=white" />
  <img alt="UI" src="https://img.shields.io/badge/UI-Lobe%20MyGo%20%2B%20MyGo-4A6CF7?style=flat-square" />
  <img alt="Minecraft" src="https://img.shields.io/badge/Minecraft-1.13+-62B47A?style=flat-square" />
  <img alt="Formats" src="https://img.shields.io/badge/Formats-litematic%20%7C%20schem%20%7C%20schematic%20%7C%20nbt-orange?style=flat-square" />
  <img alt="License" src="https://img.shields.io/badge/License-GPL--3.0-blue?style=flat-square" />
  <a href="https://github.com/qzh200/LiteCat/releases"><img alt="Release" src="https://img.shields.io/github/v/release/qzh200/LiteCat?style=flat-square" /></a>
  <a href="https://github.com/qzh200/LiteCat/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/qzh200/LiteCat?style=flat-square&amp;logo=github&amp;label=stars" /></a>
  <a href="https://github.com/qzh200/LiteCat/commits/master"><img alt="Last commit" src="https://img.shields.io/github/last-commit/qzh200/LiteCat?style=flat-square" /></a>
</p>

<p align="center">
  <img src="docs/images/ui-light.png" alt="LiteCat 主界面" width="100%" />
</p>

LiteCat 是一款原生桌面端 Minecraft 投影编辑器：**纯 Go 实现**，使用 Lobe MyGo + MyGo GPU 界面，不依赖 Java 或 Minecraft 客户端即可离线查看、编辑和转换投影文件。运行时按所选 Minecraft 版本加载官方方块模型与贴图，并自动合并 `mods/` 中的模组资源。

## 目录

- [功能特性](#功能特性)
- [界面预览](#界面预览)
- [快速开始](#快速开始)
- [操作与快捷键](#操作与快捷键)
- [资源加载与配置](#资源加载与配置)
- [项目架构](#项目架构)
- [已知边界](#已知边界)
- [许可证](#许可证)
- [致谢与声明](#致谢与声明)

## 功能特性

### 格式支持

| 格式 | 读取 | 写入 | 说明 |
| --- | --- | --- | --- |
| `.litematic` | 支持 | v6 | X 最快索引、负尺寸归一化、跨 long 位流、稀疏 BlockStates |
| `.schem` | v1 / v2 / v3 | v2 | Sponge Schematic |
| `.schematic` | 支持 | 支持 | 经典数字 ID + 4 位元数据精确往返；现代属性退化时给出提示 |
| `.nbt` | 支持 | 支持 | 结构文件 |

四种格式都会解析并保留实体（ID、位置与完整 NBT 负载，跨格式转换保持原样）；解析警告会显示在界面中，损坏或截断的输入会明确报错。

### 核心能力

- **3D 视口**：按当前版本的 blockstate / model JSON 解析几何、UV、旋转、`tintindex` 与透明；支持草/树叶/水染色、动画首帧、镂空裁剪、方向明暗与角落 AO、隐藏面剔除。
- **实体可视化**：解析出的实体以橙色标记显示，选中后在视口中高亮包围框并标注名称；左侧“实体库”提供官方与模组实体的贴图缩略图、中文名/ID 搜索。
- **旁观模式**（`V`）：透视自由飞行相机，`W/A/S/D` 飞行、`空格/Shift` 升降、移动鼠标转向、滚轮调速、屏幕中心准星执行当前工具。
- **方块编辑**：选择、替换、放置、填充（六向连通，上限 200 万格）、擦除、吸管、替换同类、删除选中；放置方块后自动选中，可修改方块 ID 与状态属性。
- **实体编辑**：放置、删除、编辑实体 ID、世界坐标与朝向（Yaw / Pitch），与方块编辑共用撤销 / 重做；自定义 NBT 字段原样保留。
- **图层与导出**：图层切片（全部 / 单层 / 以下 / 以上）、导出对话框（四格式对比、多区域合并、旧版 ID 退化提示）。
- **界面体验**：亮 / 暗主题、可滚动版本选择弹层、下载源切换、统计面板、Toast 与错误提示。

### 版本与模组资源

- **Minecraft 版本资源**：在界面左下角选择版本，从 bangbang93 镜像源或 Mojang 官方源下载客户端内的 blockstates、方块模型、方块/实体贴图与语言文件，解压至 `versions/<版本号>/assets/minecraft`。
- **自适应并行下载**：客户端 jar 采用 1 MB Range 分块下载（解析重定向后直连 CDN），默认 8 并发，按实测吞吐在 1–16 间自动增减；遇到限流或错误时退避降并发，服务器不支持 Range 时自动回退单连接流式下载。
- **官方与模组目录**：原版实体目录由 `lang/en_us.json` 中的 `entity.minecraft.*` 生成；启动时扫描 `./mods` 中的 `.jar`、`.zip` 与解压文件夹，解析 `assets/<ns>/lang`、贴图、blockstates 与模型 JSON（variants、multipart、父模型继承、纹理变量、元素旋转、UV）。
- **无内置游戏资源**：仓库不包含任何 Minecraft 模型或贴图；未下载版本时方块/实体列表不显示数据并提示下载，投影以占位形状或纯色渲染。

## 界面预览

| 选中方块与属性编辑 | 暗色主题导出 |
| --- | --- |
| ![选中方块与编辑工具](docs/images/ui-select.png) | ![暗色主题导出对话框](docs/images/ui-dark-export.png) |

| 空状态 | 主界面 |
| --- | --- |
| ![空状态](docs/images/ui-empty.png) | ![浅色主界面](docs/images/ui-light.png) |

## 快速开始

### 下载预编译版本

前往 [Releases](https://github.com/qzh200/LiteCat/releases) 下载 Windows 预编译包（当前版本 `LiteCat-v0.0.1-windows-amd64.zip`），解压后直接运行 `litecat.exe`。

### 从源码构建

**环境要求**：Windows 10/11（x64）、Go 1.27.3+；首次查看原版方块模型时需要联网下载对应版本的客户端资源。

```bash
git clone https://github.com/qzh200/LiteCat.git
cd LiteCat

# 构建（无控制台窗口）
go build -ldflags "-H windowsgui" -o bin/litecat.exe ./cmd/litecat

# 运行示例投影
./bin/litecat.exe samples/cottage.litematic

# 运行测试
go test ./...
```

`samples/` 提供了同一座小屋的四种格式示例：`cottage.litematic`、`cottage.schem`、`cottage.schematic`、`cottage.schem`。本地真实投影与模组 jar 不纳入仓库，对应测试在目录缺失时自动跳过。

## 操作与快捷键

| 操作 | 功能 |
| --- | --- |
| 左键 | 使用当前工具；拖动旋转视角 |
| 右键点击 | 吸取方块 |
| `Shift` / 右键 / 中键拖动 | 平移视角 |
| 滚轮 | 以光标为中心缩放 |
| 触控板双指 | 平移 / 捏合缩放 |
| `V` | 切换旁观模式 |
| 旁观模式 `W/A/S/D` | 前后左右飞行 |
| 旁观模式 `空格` / `Shift` | 上升 / 下降 |
| `Ctrl+O` | 打开文件 |
| `Ctrl+S` | 快速保存（无路径时打开导出对话框） |
| `Ctrl+Z` | 撤销 |
| `Ctrl+Shift+Z` / `Ctrl+Y` | 重做 |

## 资源加载与配置

| 环境变量 | 作用 | 默认值 |
| --- | --- | --- |
| `LITECAT_MODS` | 模组资源扫描目录 | `./mods` |
| `LITECAT_VERSIONS` | Minecraft 版本资源目录 | `./versions` |

- 模组支持：`.jar` / `.zip` / 解压文件夹；左侧信息卡显示模组统计。
- 下载后的 `versions/`、本地 `mods/` 与 `example/` 均被 `.gitignore` 忽略，不会提交到仓库。

## 项目架构

```mermaid
flowchart TD
    cmd["cmd/litecat<br/>原生窗口 · Host · 参数装配"]
    screen["internal/screen<br/>Lobe MyGo 界面与输入状态"]
    editor["internal/editor<br/>工具 · 撤销重做 · Store"]
    formats["internal/formats<br/>litematic · schem · schematic · nbt"]
    render["internal/render<br/>场景 · AO · 光栅 · 拾取 · 材质"]
    gamedata["internal/gamedata<br/>版本清单 · 下载 · 解压"]
    mcnames["internal/mcnames<br/>中文方块/实体名"]
    modres["internal/modres<br/>官方/模组资源解析"]
    assets["internal/assets<br/>嵌入应用图标"]
    model["internal/model<br/>Document · Region · BlockState · Entity"]
    nbt["internal/nbt<br/>NBT 编解码"]

    cmd --> screen
    cmd --> editor
    cmd --> assets
    cmd --> modres
    cmd --> model
    screen --> editor
    screen --> render
    screen --> mcnames
    screen --> gamedata
    screen --> modres
    screen --> assets
    screen --> model
    editor --> formats
    editor --> model
    formats --> model
    formats --> nbt
    render --> model
    render --> modres
    mcnames --> model
    mcnames --> modres
```

依赖保持单向：`screen → editor → formats → model/nbt`、`screen → render → model/modres`、`mcnames → modres`。界面与渲染包可无头测试，外部能力通过 `Host` / `editor.Store` 注入。

## 已知边界

- 方块实体仅保留告示牌文本，箱子内容等其他方块实体 NBT 不写入导出；实体的自定义 NBT 字段（装备、物品、AI 等）原样保留但不提供编辑，可编辑 ID、位置与朝向；生物群系、计划刻不写入导出。
- 官方客户端只提供实体贴图与语言名，不包含可下载的实体几何模型 JSON，因此视口中实体以标记和名称显示（列表使用贴图缩略图），不渲染完整生物模型。
- `.schematic` 只支持经典数字 ID + 4 位元数据，现代属性会退化，无法映射的方块导出为石头并给出警告。
- 放置工具不扩展区域；区域 / 包围盒上限 6400 万格，渲染最多 30 万方块 / 6 万面并给出简化提示。
- 模组资源只解析语言、贴图、blockstate 与模型 JSON，不执行模组代码或自定义渲染器；模组 jar 在启动时扫描。
- 版本资源下载需要网络；只支持包含 `assets/minecraft/blockstates` 与 `models` 的 1.13+ 客户端。

## 许可证

本项目基于 [GNU General Public License v3.0](LICENSE)（GPL-3.0）开源。你可以自由使用、修改和分发本项目，但基于本项目的衍生作品也必须以相同许可证开源。

## 致谢与声明

- 界面与窗口基于 [Lobe MyGo](https://github.com/lobehub/lobe-mygo) 与 [MyGo](https://github.com/egoist/mygo)。
- 版本资源下载支持 bangbang93 镜像源与 Mojang 官方源。
- Minecraft 是 Mojang Studios / Microsoft 的商标；本项目与 Mojang / Microsoft 无关联，也不分发任何游戏资源文件。
