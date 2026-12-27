# calx Field

calx 的空间交互实验。画布从一周出发，内容有独立身份和位置。可以从某个想法临时展开关联，也可以把原本互不关联的材料放在一起写周报。桌面和 Web 共享 Go 实现，现有 `web/` 与 `board/` 都保持独立。

## 可以试的三件事

1. **追溯想法**　双击「调试线索」。代码审阅、错误归因和 Blog 会移到它周围。点黄色的「待确认」决定是否接受那条示例建议。双击另一张卡可继续追溯。按 Esc 逐层返回，点顶部标题能定位到原卡。
2. **决定什么值得再看**　点左下角「需要回看」，选择 OS101，点「下周看」。真实进展时间不会改变。日期已到、长期没有进展和临近截止分别计算，截止提醒独立于回看时间。
3. **临时整理材料**　把「Mini-KV」和「开放书目」各拖到周卡上。它们留在原位。点「写周报」再点「带入暂存」，即可按自己的想法改写。重复拖入不会产生副本。选中后按 T 可以取出。

| 操作 | 手势或快捷键 |
| --- | --- |
| 平移 | 拖空白处、空格拖动、双指滑动，或 H 切到手形工具 |
| 缩放 | 滚轮、捏合或加减键。F 适应全部，0 回到周卡 |
| 搜索 | / 或 Cmd/Ctrl K，回车打开第一个匹配项 |
| 记录 | 双击空白处或 N，选择想法、活动、主线或待办 |
| 移动 | 选取模式 V 下拖动卡片。聚焦视图里的布局是临时的 |
| 聚焦或编辑 | 双击卡片或选中后 Enter。E 编辑，Esc 返回 |
| 建立关系 | L 后点两张卡片，或用关联工具从一张拖到另一张，选择关系含义 |
| 暂存 | T 或在总画布拖到周卡、暂存按钮。暂存与原始关系互相独立 |
| 撤销与重做 | Cmd/Ctrl Z 与 Cmd/Ctrl Shift Z，当前会话保留最近 40 次修改 |

## 设计与框架

[Incipit 的 Field](https://github.com/caelyreth/incipit/blob/b1d669c63b08a0c5224a5aed0b92caf7974957c2/internal/ui/shell/field_view.go) 围绕查询组织卡片，[Tray](https://github.com/caelyreth/incipit/blob/b1d669c63b08a0c5224a5aed0b92caf7974957c2/internal/ui/shell/tray.go) 负责临时收集。该版本的 [go.mod](https://github.com/caelyreth/incipit/blob/b1d669c63b08a0c5224a5aed0b92caf7974957c2/go.mod) 使用 Etch。本项目只借鉴交互思想，未引入它的代码或美术资源。

选择 [MyGo 的原生 UI](https://github.com/egoist/mygo/blob/v1.0.0-beta.13/docs/ui/browsers.md)，核心判断是画布、输入和空间操作能在桌面与浏览器共用。桌面直接绘制，浏览器通过 Go WASM 和 MyGo 的画布运行。文字输入使用框架的 TextInput 与 TextArea。浏览器构建尚有成本，当前 WASM 约 14.5 MB，gzip 后约 4.2 MB。画布内的卡片采用自绘命中，尚未逐项提供读屏语义。正式替换旧版前仍需评估 Web 首次加载、长文本编辑、输入法与辅助功能。

- `data.go` 保存实体和关联。周期手记按周一日期读写。实体间的依赖、包含关系会检查成环。
- `scene.go` 负责世界坐标、相机、聚焦与分页。低倍率只显示题名，放大后显示正文和下一步。示例的初始构图经过手工安排，导入的数据按回看、当周记录及置顶项组织，其他内容排在外围。总画布只绘制邻近关联和手动连线，聚焦时可查看直接关系。
- `paint.go` 和 `controls.go` 绘制可见卡片和浮动控件。`app.go` 处理手势、位置与会话历史，`dialogs.go` 提供输入、搜索和确认界面。

## 本地数据

首次运行会载入基于上一版体验场景的示例。点击左上角或问号可新建空白画布、复制看板 JSON。把上一版 `board/` 导出的 JSON 文件拖进窗口，确认后替换当前数据。导入的是一份独立副本，最多 5 MB。复制看板 JSON 不含位置和暂存。两端没有自动同步，未连接线上 calx、外部 Agent 或真实日历。

- macOS 存档在 `~/Library/Application Support/Aumn Field/field.json`，采用临时文件和替换写入。
- 浏览器存档在当前来源的 localStorage，键为 `aumn.field.v1`。使用同一个地址打开，避免多标签同时写入。请勿将示例或快照当作实时数据。

## 构建和检查

本机用 Go 1.27.5 与 MyGo CLI 1.0.0-beta.13 验证。

```sh
go test ./...
mygo vet .
./build.sh
python3 -m http.server 5198 --bind 127.0.0.1 --directory dist/web
```

- [Web 本地预览](http://127.0.0.1:5198/) 通过 HTTP 载入 WASM。只构建 Web 可运行 `./build.sh web`。
- macOS Apple Silicon 的应用在 `dist/darwin-arm64/calx Field.app`。为本机签名，未公证或发布。
- `node test-web.mjs` 使用相邻看板的开发依赖和本机 Chrome 做浏览器验证。应用本身不依赖 Node。设置 `FIELD_SHOTS` 为已有目录可以保存测试截图。原生自动化插件仅在 `-tags e2e` 测试构建启用。
- 横景与字标沿用上一版看板，见 [素材记录](../board/ART.md)。矢量图标取自 Lucide，见 [授权说明](artwork/LUCIDE-LICENSE)。应用图标原稿为 `artwork/app.svg`。
