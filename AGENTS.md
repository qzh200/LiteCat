# LiteCat 开发规范

本文件是仓库级强制规范，适用于所有在本仓库工作的开发者与自动化代理。

## 1. 代码解耦

分层依赖必须单向，禁止反向或跨层引用：

```
screen -> editor -> formats -> model/nbt
screen -> render -> model/modres
screen -> mcnames -> model/modres
assets <- formats/render/screen（只读）
```

- `internal/model`：与格式、UI、渲染无关的领域模型（`Document`/`Region`/`BlockState`/`BlockEntity`），不导入其他内部包。
- `internal/nbt`：纯 NBT 编解码，不导入业务包。
- `internal/formats`：格式与 `model` 之间转换，不导入 `editor`/`render`/`screen`。
- `internal/editor`：编辑工具、撤销重做、`Store` 抽象，不依赖 `render`/`screen`/MyGo。
- `internal/modres`：运行时 `mods/` 扫描与 blockstates/模型 JSON 解析，无 UI/render 依赖。
- `internal/render`：场景、投影、拾取、材质与方块模型，不导入 `screen`/MyGo。
- `internal/screen`：Lobe MyGo 界面与输入状态，外部依赖通过 `Host`/`editor.Store` 注入。
- `cmd/litecat`：仅做装配（窗口、宿主实现、参数解析），业务逻辑下沉到 `internal/`。

约束：

- 边界用接口/数据契约划分，实现细节不跨包泄漏；新能力优先扩展既有分层职责，不另起并行约定。
- 共享状态通过显式参数或注入依赖传递，禁止包级可变全局状态。
- 修改导出符号前检查全部调用方并一并迁移，不留只服务旧路径的兼容层。
- 性能敏感路径复用缓存与暂存切片，避免不必要的分配、复制与重复计算。

## 2. Git 提交

- 每完成一个可独立说明的逻辑改动即提交，不把多个不相关主题塞进同一提交。
- 使用 Conventional Commits（`feat(scope): ...`、`fix(scope): ...`、`refactor(scope): ...`、`docs: ...`、`test(scope): ...`），正文写用户可见变化或关键不变式，不写工作日志。
- 提交前确保 `gofmt` 已格式化、相关 `go test` 通过；`.scratch*`、临时导出图片等一次性产物不得入库。
- 一次提交只包含本主题文件；仓库可能被并发修改，使用选择性提交，不夹带或覆盖无关改动。
- 不提交 `bin/`、`example/`、`mods/`、`*.exe` 等被忽略产物。

## 3. 禁止保留回退代码

- 替换或重命名实现时执行干净切换：迁移全部调用方后删除旧实现、旧分支、旧导出符号与旧注释，禁止保留“以防万一”的旧路径、并存的新旧两套逻辑或注释掉的代码块。
- 禁止兼容性垫片、别名重导出、`TODO: remove`、临时开关及事实废弃的代码；对外部旧数据格式的兼容（如旧版 `.schematic`/NBT 结构）属于正式功能代码并有测试覆盖，不受此限。
- 禁止用吞错误、特判输入、默认兜底掩盖缺陷；修复根因并同步更新受影响的调用方与测试断言。
- 不得保留无调用方的死代码、未使用的辅助函数、调试打印与临时脚手架；验证完成后删除临时脚本与产物。
