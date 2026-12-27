# calx · 原野 0.5.0

原野是 calx 的 Go 与 MyGo 客户端。打开时先读这一周想做什么，再从七天刻度、最近动态和集合目录进入具体内容。日历负责安排时间，关系画布用来查看上下文。日程和已发生的活动各自记录，写周报时可以挑选证据。

[日历与日程](agenda.md) · [方向与承接](directions.md) · [交互设计和参考](design.md) · [本机草稿箱](draft.md) · [文稿交换](portable.md)

[开发服](http://127.0.0.1:5207/) · [构建预览](http://127.0.0.1:5206/) · [版本历史](versions.md) · [设置](settings.md) · [主题配色](themes.md) · [实体模板](templates.md) · [书桌](writing.md) · [检索语法](query.md) · [归档与恢复](sync.md)

## 编辑文件

选中条目或集合后按 E 打开[实体文件](entity_format.md)。文件头写 YAML，分隔线以下写 Markdown 正文。按 ⌘J 定位或插入字段，点「关联」按标题查找目标，按 ⌘Enter 预览，⌘S 保存。编辑正文时可以从「实体文件」切换到源码。从源码进入写作再回来，未保存的修改仍在同一份草稿中。

按 ⇧⌘O，或在 ⌘K 输入 `>工作区文件`，也可以从设置的「数据」打开文件目录。这里还包括手记、日历、计划、集合规则、实体模板、视图、工作区偏好和主题。macOS 在[本机目录](entity_mirror.md)同步已保存的 Markdown。Chrome 和 macOS 都可[导出整个文件包](file_pack.md)，在其他编辑器里改完再拖回来比较。普通 Markdown 文稿和完整 JSON 备份继续可用。

## 从一行开始

- 点顶栏加号或按 ⌘N。输入标题，按 ↑ ↓ 选类型，回车记下。也可以直接输入 `/目标 写完第一章`。要多写几句就按 Tab。正文页上方可更换类型和模板，按需打开详情、收录位置与关联。
- 从集合里新建会保留来源。点日期记活动会沿用选中的日期。活动只在保存后计入已确认的关联。按 L 时，关系候选紧跟当前条目展开，可直接创建新的关联对象。
- 点目录旁的加号或按 ⇧⌘N，在集合画布内命名。预览里点标题可以展开详情，点减号排除，拖动排序。可以沿用另一个集合的规则再修改，也可以先多选几条，直接按 ⇧⌘N 组成手动集合。修改不会改变原始条目。
- 把多行文字粘进顶栏，或输入命令 `>分行整理`。左边改原文，右边会显示将生成的内容。点类型可更改，遇到同名条目时可选择复用。输入有歧义的日程会停下来等你挑时间。可以直接保留为一篇，或把整批创建作为一次可撤销的修改。

在分行整理页可以试试这几行。缩进会将条目收录到集合，把待办归给主线，把活动记为进展。日程只在你确认整批创建后才会保存。

```text
/集合 阅读与写作
  /主线 数据库索引
    - [ ] 整理 B+ 树笔记
    /活动 画了一张页分裂草图
    /日程 下周三下午三点 分享会
  /想法 给文章加上示意图
```

## 试着安排一次换书活动

1. 点「日历」或按 ⌘1 打开周历。一行是一天，时间从左向右。上方切换年、月、周、日、日程列表。按 Backspace 依次退回更大的时间范围。打开日历偏好可以选择启动页。
2. 在「项目与写作」打开「社区换书市集」的条目菜单，点「在日历中安排」。翻到想做这件事的一周，点「先放这周」。选 210 分钟、下午和周一至五，保存周计划。计划会显示在本周待安排列表中，先不占日历。
3. 按 P 看周计划，点项目名，在候选时段中挑一个。也可以从周历空白处拖出一段时间。日程编辑页能对照本周已有的安排，点刻度改开始时刻，时长会保留。保存以后，原计划和新日程的变化可以一起撤销。
4. 需要精确日期时按 Q，输入「下周三下午三点到五点 换书」。检查预览，按 Enter 继续编辑，按 ⌘S 保存。在月历上拖选连续日期可建全天日程。已有的日程可以拖动改期，也可以直接拉长或缩短时间段。
5. 在日视图里点计划，选择「记录这次活动」。保留实际发生的时间和内容，保存后会出现在活动一侧，关联回日程。点「查看关系」可跳进画布，返回时保留日期、筛选和选择。
6. 临近周末点「回顾本周」。可以对照进展、待回看和日程，选几条放进手记，决定哪些事留给下周。月历、年历也能从右侧进入对应周期回顾。

## 从集合进入画布

1. 点「整理读书笔记和活动清单」。右边能看见这次活动推进的目标，下方同时呈现这个目标关联的想法、另一条活动和换书会目标。点「办好第一次换书会」旁的关联数量，再展开项目，就能看到两项待办。点标题可以切换中心，点路径中的名称回到对应位置。用 `]` 继续展开，用 `[` 收起最深的一层。
2. 点成员右边的侧栏图标可以预览，按 Esc 收起。点击中心条目可以读完整内容。拖动空白处平移，双击空白处复位。按 Backspace 或点左上角的上级名称返回，原位置会保留。
3. 打开「学习主线」，按住 Option 点 Mini-KV 进入聚焦，按 P 固定后再点 Rust 或 LAB 12-345 进行对照。Esc 回到进入聚焦前的位置。固定项只在这次探索中保留。
4. 在首页搜索 `$type:track $in:学习主线`，按 ⇧⌘Enter 存成命名集合。可以在「手动成员」额外加入或排除条目。打开设置，在首页和周期视图分别指定要显示的集合、顺序、字段与排序。
5. 在学习主线的七格中点一天。已有活动时打开对应记录，没有活动时可以补记。从顶栏「周期」按周、月、年查看展望与回顾。写手记时可以带入暂存的条目。

同一条目可以属于多个集合。集合先运行查询，再并入额外成员，最后排除手动移除的条目。删除自建集合会先检查引用，原有条目会保留。活动计数只包含已确认的直接关联，同一活动只计一次。

同一层中的主线有周刻度，活动按日期排列，想法像一段引文，待办可以就地勾选。每组默认最多四条。路径中的条目只显示一次，悬停可辨认同一条目与其他可见条目的关联。未确认的建议需要单独审核。展开、收起和浏览路径只改变视图。

## 用文本新建和修改

在条目上按 ⇧ E 进入[写作](writing.md)。在正文空行输入 `/` 可以插入标题、待办或代码，选中文字会出现格式工具。用 ⇧ ⌘ P 打开双栏实时预览，⇧ ⌘ F 隐藏工具专注写作。

点右上角的加号，展开「更多新建操作」中的「实体模板」，或在命令面板搜索「实体模板」。主线、目标、想法、活动、待办、日程各有一份可编辑的 Markdown 模板。点字段可以插入或定位到它。选中「想法」，试着写入下面的模板。

```markdown
# {{标题}}

准备：{{下一步}}

{{正文}}
## 实验

- [ ] 记录结果
```

点「保存并新建」，直接打标题，按 Tab 写下一步。右侧实时显示排版。用 ⌘S 保存，或点「实体文件」核对 YAML 字段。正文后的提纲仅在新建且正文为空时添加。改模板不会重写旧记录，也不会中途重解读正在编辑的草稿。

选中一条记录后按 E 打开完整文件，按 ⇧E 从右侧展开正文编辑页。点「模板文本」进入结构化源文。编辑器支持中文、选区格式化和按行报错。若要对照几篇笔记，可以按住 ⌘ 多选后按 ⌘Enter，在书桌里并排编辑、预览、看大纲或搜索所有打开的文稿。保存全部会作为一次修改写回工作区。书桌没有单独的笔记本。

## 快捷操作

点左下角的齿轮或按 ⌘, 打开设置。按 ⌘/ 搜索手势和快捷键。实体文件、集合、卡片、手记和设置都能用 ⌘S 保存。其他平台可用 Ctrl 代替 ⌘、Alt 代替 Option。浏览器占用某个组合键时可从界面或命令面板进入。

| 操作 | 按键或手势 |
| --- | --- |
| 打开周、月、日、年、两周日程 | ⌘1、⌘2、⌘3、⌘4、⌘5。日历内 W、M、D、Y、L |
| 日历操作 | N 新建，Q 快速录入，B 找空档，P 待安排，G 跳转，T 今天，⌘F 搜索 |
| 搜索、命令与筛选 | 首页直接输入，或按 /、⌘K。输入 `>` 看命令，`$` 看字段 |
| 浏览与预览 | 方向键或 Tab 定位，Enter 展开，⇧Enter 预览 |
| 前后跳转 | Backspace 或 ⌘[ 返回，⌘] 前进，⌘0 回首页 |
| 临时聚焦 | F 或 ⌥ 单击，P 固定，Esc 退出 |
| 选择 | 空格切换，⌘ 单击多选，Shift 连选 |
| 新建与关联 | ⌘N 新建条目，⇧⌘N 新建集合，L 建立关联 |
| 整理 | T 暂存，拖动条目到集合、书桌或暂存，拖动集合交换位置 |
| 切换布局 | ⌘L 切换画布和列表，默认排序下用 ⌥ 加方向键调整条目顺序 |
| 回看 | 在文件头写 `review`、`reviewEvery` 或 `due`，输入 `>回看` 检索 |
| 修改历史 | ⌘Z 撤销，⇧⌘Z 重做。会话内保留最近 40 次修改，回收站可还原条目和原有关联 |

## 存档与外部数据

- 首次打开使用[虚构的入门示例](personal.go)。可以从「社区换书市集」试着安排待办和日程。已有存档优先，也可以在「操作与备份」里切换到空白工作区。
- macOS 使用 `~/Library/Application Support/Aumn Cal Desk/desk.json` 和同目录的写入锁。Web 使用当前来源的 `localStorage`，键为 `aumn.cal.desk.v1`。两端独立保存，迁移可复制工作区 JSON 到文件，再拖到另一个窗口确认替换。
- 建议每份存档同时只在一个窗口写入。桌面端串行检查并原子替换文件。Web 在写入前核对版本、写入后回读，多个标签页同时写入没有事务保证。收到冲突提示时可先复制草稿再重开。可在「设置 → 数据」主动开启[本机草稿箱](draft.md)。默认关闭。普通关窗和刷新时会尝试提示。浏览器可能限制提示，强制退出和系统关机也可能绕过这层保护。
- 设置中的「数据」可以创建并检查恢复点。macOS 保留最近 12 个有效副本，Web 保留 2 个。清除站点数据会同时移除 Web 存档和恢复点。
- 归档入口支持 Agent 文件、Rust calx 的只读快照或增量及旧版写作导出文件。输入数据、预览、确认合并和审核建议是分开的操作。没有后台轮询或远端写回，原有 Rust 服务和内嵌日历网页保持原样。
- macOS 应用为 Apple Silicon 本地签名构建。画布支持键盘导航，自绘卡片尚未逐一暴露给读屏器。

## 构建与验证

本机开发在本目录运行 `GOTOOLCHAIN=go1.27.5 mygo dev -web -open=false -port 5207`。当前使用 [127.0.0.1:5207](http://127.0.0.1:5207/)。源码更改后会重新生成并刷新浏览器，重要内容请及时保存。Web 存档按来源隔离，切换端口或改用 localhost 也会使用另一份存档。

以下命令用于固定构建预览和回归。使用上层 `field/go.mod`，验证版本为 Go 1.27.5 和 MyGo v1.0.0-beta.13。桌面构建需要 macOS 及 Xcode 命令行工具。

```sh
export GOTOOLCHAIN=go1.27.5
go test -count=1 ../...
go test -race ./...
go vet ../...
mygo vet .
GOOS=js GOARCH=wasm go vet .
./build.sh
go build -o dist/cal-pull ./cmd/cal-pull
python3 -m http.server 5206 --bind 127.0.0.1 --directory dist/web
```

`./build.sh web` 仅构建 Web，`./build.sh darwin/arm64` 仅生成 `dist/darwin-arm64/calx.app`。Web 首次加载一个包含时区数据的 WASM 文件，体积以构建输出为准。使用 Go 构建的原生应用和 WASM 都不依赖额外的写作应用。

Web 测试需要本机 Chrome 和相邻 Board 的 playwright-core。如未安装，在本目录执行 `(cd ../../board && npm ci)`。Web 服务启动后，在另一终端运行以下命令。各脚本都使用隔离的测试数据。

```sh
node test-web.mjs
node test-calendar.mjs
node test-query.mjs
node test-workspace.mjs
node test-trail.mjs
node test-files.mjs
node test-native.mjs
```

`test-web.mjs`、`test-calendar.mjs`、`test-trail.mjs`、`test-files.mjs` 和 `test-workspace.mjs` 支持环境变量 `DESK_URL`。`test-query.mjs` 自行启动临时回环服务。macOS 的 `test-native.mjs` 只对测试构建启用 MyGo 自动化，在临时 HOME 内分八次启动测试窗口。传入已有目录 `DESK_SHOTS` 和 `CAL_QUERY_SHOTS` 可保存截图。运行 `CAL_TEST_BIN="$PWD/../../target/debug/calx" go test -count=1 ./cmd/cal-pull` 会用临时配置和数据库验证真实 Rust 服务。

### 复测日历和编辑器性能

在本机启动 Web 预览后，运行 [Chrome 测量脚本](test-performance.mjs)。它使用隔离的浏览器工作区。第一轮单独看首次打开，其余轮次用于比较重复打开。默认测量 1280 × 800 的窗口和两倍像素密度，记录从输入到第一个动画回调结束的时间、回调耗时及超过 16.67 毫秒的次数。浏览器回调时间不含屏幕呈现延迟。

```sh
CAL_MORE=1 CAL_RESULT=/tmp/cal-ui.json node test-performance.mjs
CAL_COUNT=1000 CAL_RESULT=/tmp/cal-busy.json node test-performance.mjs
go test -run '^$' -bench 'Benchmark(AgendaLoad|PageEntrance|CalendarWeek|CalendarDay)$' -benchmem .
```

用 `DESK_URL` 指定预览地址，或用 `CAL_WEB_ROOT` 指向另存的 Web 构建目录。Go 基准分别测索引、开启动画、网格布局。动画基准用 MyGo 模拟时钟记录工作量。

## 代码入口

| 模块 | 实现 |
| --- | --- |
| 导航与快捷键 | [app.go](app.go) · [navigation.go](navigation.go) · [shortcuts.go](shortcuts.go) |
| 集合与画布 | [collections.go](collections.go) · [branches.go](branches.go) · [horizon.go](horizon.go) · [detail.go](detail.go) |
| 动画与绘制 | [motion.go](motion.go) · [scene_layer.go](scene_layer.go) · [calendar_scene.go](calendar_scene.go) · [picture.go](picture.go) · [branches_test.go](branches_test.go) |
| 文件与同步 | [workspace_files.go](workspace_files.go) · [entity_codec.go](entity_codec.go) · [entity_mirror_native.go](entity_mirror_native.go) · [file_editor.go](file_editor.go) · [file_pack.go](file_pack.go) |
| 设置、编辑与书桌 | [settings.go](settings.go) · [template_model.go](template_model.go) · [template_ui.go](template_ui.go) · [writing.go](writing.go) |
| 检索与周期 | [query_syntax.go](query_syntax.go) · [query_engine.go](query_engine.go) · [period.go](period.go) |
| 本周首页与日历 | [almanac.go](almanac.go) · [calendar_week.go](calendar_week.go) · [agenda_month.go](agenda_month.go) · [calendar_overview.go](calendar_overview.go) · [calendar_plan.go](calendar_plan.go) |
| 日程与手记 | [schedule_edit.go](schedule_edit.go) · [schedule_preview.go](schedule_preview.go) · [journal.go](journal.go) · [review_period.go](review_period.go) |
| 新建与整理 | [capture.go](capture.go) · [capture_lines.go](capture_lines.go) · [collection_canvas.go](collection_canvas.go) · [prose_compose.go](prose_compose.go) · [relation.go](relation.go) |
| 导入与恢复 | [sync_plan.go](sync_plan.go) · [sync_sources.go](sync_sources.go) · [sync_recovery.go](sync_recovery.go) |
