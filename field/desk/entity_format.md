# calx 实体文稿

一个对象对应一份 UTF-8 Markdown。第一行和文件头结束行都是独占一行的 `---`。中间写 YAML，结束行之后直接写正文。标题放在 `title`，正文里可以自由使用 Markdown 标题、代码块、空行和分隔线。calx 保留正文的换行符、空格和末尾换行。若元数据仍与保存时一致，文件视图保留文件头里的注释、引号和字段顺序。通过其他视图改动元数据后，calx 会重新生成文件头。

```markdown
---
kind: activity
id: review-lines
title: 整理读书笔记和活动清单
at: 2026-12-26
links:
  - to: direction
    rel: progress
---
把读书笔记按主题归类，给换书活动列了一份清单。
```

## 保存和清空

- `kind` 和 `id` 确定要编辑的对象，两者必须与打开时一致。可在「工作区文件」中直接创建带有新编号的文件。拖入的单份文件只更新已有对象。
- 条目必须保留 `title`、`at`，集合必须保留 `title`。其他顶层字段省略时，保留当前值。清空文字写 `""`，清空回看间隔写 `reviewEvery: 0`，取消收藏写 `star: false`。正文始终替换原文，留空即清空。
- `links`、`query`、`schedule` 各自是完整的一组数据。写出该字段时，整组按文稿内容替换。写 `links: []` 清除已确认的出向关联，`query: {}` 恢复默认筛选，`schedule: null` 清空可编辑的日历信息。日历导入身份与同步基线始终保留。
- 字段名区分大小写。布尔值写 `true` 或 `false`，整数写十进制。含 `#`、冒号加空格、首尾空白等内容的文字建议加引号。多行文字可用 `|-`，内容缩进两个空格。
- 文件头最多 4 MiB，文稿总计最多 8 MiB。不能使用 NUL 字符、重复字段、未知字段、YAML 锚点、别名、合并键或显式类型标签。发生错误时按文稿行号提示，首行分隔线算第一行。校验失败不会改动工作区。

## 在 calx 内编辑

- 已选中的条目、集合用 E 打开。用 ⇧ E 进入专注写作，写作页右上角的代码图标可查看统一文件。编辑文件时点击「写作」只操作标题和正文。手记、日历详情和集合编辑也有直接的文件入口。
- ⌘ J 打开字段目录。点已有属性选中值，点尚未使用的属性插入一行。点「关联」选动词再选条目，即可插入 `to` 与 `rel`。这些操作只改变编辑缓冲。
- ⌘ Enter 切换预览，双向箭头用于看修改前后的文字。发现无效日期或未知字段时，底栏会说明原因。点箭头可回到问题行。⌘ S 提交所有有效改动。在原野按 ⌘ Z 可撤回整次保存。
- 从文件目录打开后，保存会回到刚才的检索。也可以拖入单个带身份的 Markdown，先比较再保存。普通无身份的笔记走[文稿导入](portable.md)。批量交换用[工作区文稿包](file_pack.md)。

## 条目

| 字段 | 含义 |
| --- | --- |
| `kind` | `track` 主线、`goal` 目标、`idea` 想法、`activity` 活动、`todo` 待办、`event` 日程 |
| `at` | 记录日期或日程开始时间，可写 `2026-12-26`、`2026-12-26T14:30` 或带时区偏移的 RFC 3339 时间 |
| `status` | `""` 进行中、`paused` 暂停、`done` 已完成 |
| `group` | `study` 学习、`oss` 开源、`project` 个人项目，或空字符串 |
| `progress`、`next` | 当前进度、下一步，均为文本 |
| `due`、`review`、`reviewedAt` | 截止日、下次回看日、上次回看日，均为 `YYYY-MM-DD` |
| `reviewEvery` | 回看间隔天数，0 到 3660，0 关闭 |
| `icon`、`tone` | 图标和配色名称 |
| `source`、`ref` | 原始来源及来源引用，只读 |
| `links` | 已确认的出向关联，每项只填 `to` 和 `rel` |
| `schedule` | 日程或待办的日历详情 |

关联目标 `to` 填另一条记录的 ID。`rel` 可写 `progress` 推进、`part` 属于、`supports` 支持、`requires` 依赖、`inspired` 灵感来自、`related` 关联。原关系的作者、所有入向关联及待确认提议保留。新增关系由本地用户署名。禁止重复、自指、同类有向循环、把提议改成既成事实，或新增指向回收站的关系。

## 日历详情

在日程的 YAML 文件头中填写 `schedule`。以下示例假定顶层 `at` 为 `2026-12-21T12:00`。

```yaml
schedule:
  zone: Asia/Shanghai
  end: 2026-12-21T13:30
  location: 会议室
  reminder: 60
  extraReminders: [15, 0]
  rule:
    frequency: weekly
    interval: 2
    weekdays: [1, 3]
    count: 6
  exceptions:
    "2026-12-23":
      canceled: true
    "2027-01-04":
      at: 2027-01-05T09:00
      end: 2027-01-05T10:00
      title: 临时调整
      note: ""
```

`calendar` 填本地日历 ID，默认日历为 `local`。`class` 可填 `PRIVATE`、`CONFIDENTIAL` 或空字符串。`zone` 使用 IANA 时区名，省略时使用本地时区。全天日程起止都写日期，结束日不计入。提醒值为提前分钟数，0 表示准时。主提醒最大，附加提醒不重复，合计最多 32 个，每个在 0 到 43200 之间。

重复频率可用 `daily`、`weekly`、`monthly`、`yearly`。`interval` 默认为 1，最大 999。`count` 最多 10000 次，与含当天的截止日期 `until` 二选一。每周规则的 `weekdays` 用 0 到 6 表示周日到周六，指定时须包含开始当天。每月规则可选 `monthly` 值 `last-day`、`nth-weekday`、`last-weekday`、`last-business-day`。例外的键是原发生日。取消与改期互斥。改期须填写新的 `at`，省略 `note` 继承正文，`note: ""` 清空该次正文。

待办的 `schedule.task` 可保留准确时刻。下面的例子要求顶层 `due` 同为 `2026-12-21`。

```yaml
schedule:
  reminder: 30
  task:
    start: 2026-12-19
    due: 2026-12-21
    dueAlarm: true
    priority: 3
    inProgress: true
    progress: 40
```

`dueAlarm: true` 以截止时间为提醒基准，默认使用开始时间。优先级为 0 到 9，进度为 0 到 100。完成时间 `completed` 使用 UTC 格式，如 `20261221T081552Z`，仅限 `status: done`。待办不使用日程的结束时间、重复和例外字段。日历 UID 和导入基线由 calx 管理。

## 集合

集合没有正文。筛选使用现有搜索语法。按编号引用其他集合，如 `$in:@learn`，后续改名不影响引用。禁止自引用或间接循环。

```yaml
---
kind: collection
id: learn
title: 学习主线
query:
  kind: track
  group: study
  scope: all
  expression: '$type:track -$in:@ideas'
  include: [mini, course]
  exclude: [sketch]
  order: [course, mini]
projection: 进度
sort: 默认顺序
star: true
---
```

`query.kind` 可填六种条目类型、空字符串或仅手动成员的 `manual`。`scope` 可填空字符串、`all`、`weekly`、`recent`、`review`。`match` 是关键词，`expression` 是搜索表达式。`include`、`exclude` 和 `order` 使用条目编号。默认顺序时 `order` 指定靠前的成员。不能同时包含和排除同一条目。

`projection` 可填进度、动态、摘要、本周次数或简洁。`sort` 可填默认顺序、最近优先或名称顺序。集合也支持 `icon` 与 `tone`。各视图的位置和显示覆盖设置保留。

## 手记

`id` 使用工作区的周期键。周以周一为起点，月以每月一日为起点，年以一月一日为起点，如 `week/2026-12-21`、`month/2026-12-01`、`year/2026-01-01`。展望在 `outlook`，回顾写在正文。

```markdown
---
kind: journal
id: week/2026-12-21
outlook: |-
  - 读一节课程
  - 留时间整理笔记
---
## 回顾

这里记下实际发生的事。
```

## 同一目录里的其他文件

用 ⇧⌘O 或 `>工作区文件` 打开目录。下面这些文件也有 `kind` 和 `id`。配置写在文件头的 `data` 下。可以先看内置示例再改值，保存前校验会检查字段和引用。

| kind | 保存的内容 |
| --- | --- |
| `template` | 按条目类型选择基础或命名模板。YAML 指定名称和是否默认，正文是模板原文 |
| `journal-template` | 周、月或年模板。展望在 `data.outlook`，正文是回顾模板 |
| `calendar`、`calendar-search` | 日历名称、颜色和显隐。已保存查询包含搜索文字、范围和类型 |
| `plan` | 某周给某个条目预留的时间，`minutes` 为分钟数，`window` 为时段。`weekdays` 用 1 到 7 表示周一至周日。正文为备注 |
| `directions` | 某个周期关注的目标和主线 ID，按显示顺序排列 |
| `view` | 画布按顺序展示的集合，可在每项单独指定 `projection`、`sort` |
| `shelf` | 暂存和固定的条目 ID |
| `settings` | 启动日历、默认视图、间距、减少动态效果、日期和数量等显示偏好。`data.caretMotion` 接受 `gentle`、`smooth`、`fast` 和 `instant`，默认 `smooth` |
| `theme` | `light`、`dark` 各一份文件。正文直接写[CSS 颜色变量](themes.md) |

工作区文件以 UTF-8 明文保存。外部编辑后的接纳流程见[本地文件](entity_mirror.md)。不导出服务凭据、撤销栈、浏览位置、草稿箱和同步内部状态。文件包不包含回收站原件。
