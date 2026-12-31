# Calx 3.0 外部 Agent 接入与执行规范（MCP & REST）

本指南面向通过 `POST /mcp`（Streamable HTTP JSON-RPC 2.0）或 REST API（HTTP / UDS）接入 Calx 3.0 的外部 Agent。目标是用清晰的标准而非死板脚本，保证任务分类客观、提案克制、不打断用户心流。

---

## 1. 传输、鉴权与并发约束

- **MCP 端点**：`POST /mcp`
  - 协议：JSON-RPC 2.0，支持 `MCP-Protocol-Version`: `2025-11-25`、`2025-06-18`、`2025-03-26`。
  - 方法：`initialize`、`ping`、`tools/list`、`tools/call`。建议启动时调用 `tools/list` 获取精确 Schema。
  - 若客户端携带 `Origin` 请求头，其值必须命中 `cal.toml` 中的 `mcp_origins`（否则返回 `403`）。
- **REST 端点**：同主机 HTTP（`listen`）或本机 UDS（`cald.sock`），路径前缀 `/v1/*`。
- **Token 边界**（统一使用 `Authorization: Bearer <token>`）：
  - `AUMN_CAL_AGENT_TOKEN`：外部 Agent 默认凭据（`actor = agent`，写入来源记为 `source = "agent"`）。无权调用仅限 Human 的端点（如 `GET /v1/share-link`、`POST /v1/sync`，返回 `403`）。
  - `AUMN_CAL_HUMAN_TOKEN`：本人凭据（`actor = me`）。
  - `AUMN_CAL_ICS_TOKEN` 与 `AUMN_CAL_SHARE_TOKEN`：**严禁**作为 Bearer 凭据调用 `/v1/*` 或 `/mcp`（统一返回 `403`）。
- **时间与乐观锁**：
  - 时间戳统一使用 UTC epoch ms（`i64`）；日期使用服务端 `config.timezone`（默认 `Asia/Shanghai`）下的 `YYYY-MM-DD`。
  - 所有 `edit` 与状态变更需携带当前 `version`；版本过期返回 `409 Conflict` 及 `current_version`，应重新读取最新状态再重试，不可盲覆盖。

---

## 2. 实体分流与 4 项客观属性推断标准

写入前先做一次根本分流：

- **时间锁死的事件或硬提醒**（课程、会议、航班、面试、固定点提醒）→ **`FixedEvent`**（`propose_event` / `add_event`）。绝不写入 `todos`。
- **在空闲空档内可执行的行动项与重复习惯** → **`ActionItem`**（`propose_todo` / `add_todo`）。

为 `ActionItem` 推断 4 个客观属性时，遵循以下准则（不要编造主观权重分，排序交给 Calx 的确定性打分引擎）：

| 属性 | 取值（默认） | 客观判定标准 | 常见误区 |
| :--- | :--- | :--- | :--- |
| `important` | `bool`（`false`） | 是否影响长期目标、核心交付、健康、财务或关键考试/节点。 | 不要把「很快到期的小杂事」混为 `important: true`。 |
| `urgent` | `bool`（`false`） | 是否**显式加急**或正在阻塞他人/外部流程。 | **不要仅因存在 `due_date`/`due_at_ms` 就标 `urgent: true`**。打分引擎会根据 `flow_settings` 中的动态提前量（默认：`short`/`medium` 为 24h，`long` 为 48h/2 天）在排序期自动置 `effective_urgent = true`，且不污染落库的 `urgent`。 |
| `size` | `"short"` \| `"medium"` \| `"long"`（`"short"`） | 预估耗时的时间量级（与重要性正交，非倒计时）：<br>- `short`：分钟级（如回邮件、填表、随手处理）<br>- `medium`：小时级（如写一节文档、修一个明确 Bug、备一次汇报）<br>- `long`：天级（如写论文、大重构、跨天持续推进的项目） | **`size` 只是时间量级标签，不代表「不重要」也绝不是倒计时**；不要把分钟级任务标成 `medium` 或 `long`，否则在短空档/低耗时段会被抑制。 |
| `difficulty` | `"easy"` \| `"hard"`（`"easy"`） | 执行与起手阻力（不限于脑力，也涵盖体力或心理抗拒）：`easy` 表示步骤清晰、低精力也能顺手开始；`hard` 表示投入门槛高、费劲或起手阻力大。 | 耗时长不一定费劲（如机械整理可以是 `long` + `easy`）；短任务也可能高阻力（如打维权电话、构思关键邮件可以是 `short` + `hard`）。 |

### 模型推断来源标记（`inferred_fields`）

当用户未明确指定 `important`、`urgent`、`size`、`difficulty` 或 `repeat_rule` 时，Agent 应根据标题、正文与上下文主动推断合理值，而不是放任落回默认空值，并将所有由模型推断的字段名填入 `inferred_fields`：

- **合法取值**：数组元素仅允许 `"important"`、`"urgent"`、`"size"`、`"difficulty"`、`"repeat_rule"`（写入时自动去重并按字典序规范化；未知字段名返回 `400`）。
- **存量补齐**：对已有待办缺失或需补齐属性时，可通过 `todo_action(action="edit", patch={...})` 补写属性并同步写入对应的 `inferred_fields`。
- **人类覆写自清理**：当人类（`actor = me`）通过编辑/确认补丁修改上述任意字段且未显式传入 `inferred_fields` 时，服务端会自动把被修改的字段从 `inferred_fields` 中移除；若显式传入 `inferred_fields`，则按传入列表校验并直接应用。
- **隐私边界**：只读公开分享快照（`/v1/public/{token}/flow`）会自动清空 `inferred_fields`，不暴露内部助手推断痕迹。

### 重复习惯（`repeat_rule`）与反内疚生命周期

- **何时设为习惯**：需要按日/按周反复执行而非做完即销的事项，设置 `repeat_rule`；一次性任务省略该字段或传 `null`。
- **合法 `repeat_rule` 值**：
  - `"daily"`（每日）
  - `"weekdays"`（周一至周五，ISO `1..=5`）
  - `"weekends"`（周六至周日，ISO `6..=7`）
  - `"workdays"`（法定工作日，遵循 `workdays` 表调休上班）
  - `"offdays"`（法定休息日，遵循 `workdays` 表节假日）
  - 自定义 ISO 星期 JSON 数组字符串，如 `"[1,3,5]"`（`1`=周一 … `7`=周日，写入自动规范化为去重升序紧凑 JSON）。
- **操作区分**：
  - 习惯今日打卡：`todo_action` 传 `action: "daily_done"`（可选 `done: true/false`, `date: "YYYY-MM-DD"`），或 REST `POST /v1/todos/{id}/daily-done`。会保留 `status = "todo"` 且**不中断**当前 `working` 计时。
  - 习惯今日跳过：`todo_action` 传 `action: "daily_skip"`（可选 `skip: true/false`, `date: "YYYY-MM-DD"`），或 REST `POST /v1/todos/{id}/daily-skip`。
  - 一次性任务完成：`todo_action` 传 `action: "complete"` 或 REST `POST /v1/todos/{id}/complete`（对一次性任务调 `daily-done`/`daily-skip` 返回 `409`；对习惯调 `complete` 表示永久退役）。
- **Markdown 正文与截止字段**：
  - `notes` 仅放精炼的原始 UTF-8 Markdown（推荐用 `- [ ] ` 列出可勾选步骤）；不要写入 HTML 或把属性重复抄进正文。
  - `due_date`（`YYYY-MM-DD`）与 `due_at_ms`（UTC epoch ms）按精度二选一；`list_slug` 须为 `google.task_lists` 已配置列表（默认 `"inbox"`）。

---

## 3. 提案优先策略（Tentative Proposals）

外部 Agent 从聊天、邮件、通知、代码库或周期巡检中提取出的日程和待办，**默认应创建为提案**而非直接落为已确认条目：

- **工具 / 端点**：
  - 日程提案：MCP `propose_event` ⇄ `POST /v1/events/proposals`
  - 任务提案：MCP `propose_todo` ⇄ `POST /v1/todos/proposals`
- **幂等与溯源**：始终提供稳定的 `external_id` 与可读 `source_ref`（REST 亦可加 `Idempotency-Key`）。同一 `(source, external_id)` 重试自动去重，避免重复刷屏。
- **为什么优先提案**：
  - 提案统一出现在 `GET /v1/flow` 的 `pending_proposals.{events,todos}`，用户在 Web 端可单点「确认」或「忽略」。
  - `tentative` 日程在确认前不会切割 `gap_mins`，避免误报日程干扰当日推荐。
- **何时直接写入**（`add_event` / `add_todo`）：仅在用户于当前对话中明确指令直接创建，或执行用户已批准的操作时使用。

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "method": "tools/call",
  "params": {
    "name": "propose_todo",
    "arguments": {
      "title": "审阅 Calx 3.0 推荐打分边界用例",
      "notes": "- [ ] 检查 <30m 空档抑制 long\n- [ ] 检查 24h 内截止自动提权",
      "important": true,
      "urgent": false,
      "size": "medium",
      "difficulty": "hard",
      "inferred_fields": ["size", "difficulty"],
      "due_date": "2026-12-29",
      "external_id": "pr-42-review-scoring",
      "source_ref": "github:Aumnertic/calx#42"
    }
  }
}
```

---

## 4. 读取执行态：`GET /v1/flow` 与 MCP `flow`

在做「现在该做什么」、日程简报、是否适合打扰、或检查未确认提案之前，优先单次读取 `GET /v1/flow`（可选 `?date=YYYY-MM-DD`）或调用 MCP `flow`（可选 `{"date": "YYYY-MM-DD"}`）。该接口严格只读。

### 关键返回字段与解读标准

| 字段 | 含义 | Agent 决策依据 |
| :--- | :--- | :--- |
| `day_status` | `{ date, is_off_day, source, holiday_name }` | 判断当日是工作日还是休息日（区分官方通知 `official_notice` 与默认周序 `weekday_default`）。 |
| `current_session` | 当前打开的 `FocusSessionView` 或 `null`（冷启动空闲） | `kind == "working"` 时尊重专注，不主动推送非紧急打断；`kind == "resting"` 时结合 `remaining_secs` / `overtime_secs` 温和引导衔接下一任务。 |
| `active_profile` | 当前命中的 `TimeProfile`（或 `is_fallback: true` 的「自由时间」） | 理解当前窗口偏好（例如深度专注偏 `important` + `long` + `hard`，低耗清扫偏 `short` + `easy`）。 |
| `soft_nudge` | `{ window_changed_since_session_start, previous_profile_name, current_profile_name, message, next_window }` | 若 `window_changed_since_session_start` 为 `true`，仅作温和背景参考，绝不强制催促停止当前工作。 |
| `active_event` / `next_fixed_event` / `gap_mins` | 当前进行中的硬日程墙、下一硬日程及距其开始分钟数（`null` 表示今日剩余无硬日程） | `gap_mins == 0` 表示正处于硬日程中；`<30` 适合短平快收尾；`>=75` 或 `null` 适合整块推进。 |
| `top3` & `rest` | 确定性排序后的推荐项，含 `score`, `effective_urgent`, `due_escalated`, `is_overdue`, `due_within_24h`, `is_unstarted_today_habit`, `reasons`, `reason` | 向用户建议时直接复用 `top3` 与 `reason`，保持与 Web 面板一致，避免另起一套冲突排序。 |
| `completed_today` / `skipped_today` | 今日已打卡 / 已跳过的重复习惯 | `completed_today` 中的习惯仍处于 `status = "todo"`，用户若想加练仍可启动 `working` 会话。 |
| `today_events` / `today_sessions` / `today_sleep` | 当日展开日程、24/7 会话流水与重叠当日的睡眠记录 | 用于复盘时间分布、作息与确认已投入时长。 |
| `settings` | 当前自动化设置 `FlowSettings`（公开分享快照会隐藏） | 了解临近截止自动加急阈值与移动端自动睡眠配置。 |
| `pending_proposals` | `{ events: [...], todos: [...] }` | 适时汇总提醒用户确认或忽略，避免重复提交已有提案。 |

> 需要跨多天查询空档排期时，继续使用 `GET /v1/free-slots` / MCP `free_slots`（注意 `free_slots` 将全天事件计为忙碌，而 `/v1/flow` 的日内 `gap_mins` 不被全天事件归零）。

---

## 5. 切换专注状态：`flow_switch` 与 `/v1/flow/{start,rest,free}`

所有切换均在单事务内原子关闭上一条打开会话并开启新会话，响应统一返回 `{ "session": FocusSessionView, "closed_session": FocusSessionView | null }` 并立即触发 SSE `event: change`。

| 目标状态 | REST 端点与请求体 | MCP `flow_switch` 参数 | 约束 |
| :--- | :--- | :--- | :--- |
| 开始专注（纯正计时） | `POST /v1/flow/start`<br>`{"todo_id"?, "event_id"?, "label"?}` | `{"mode": "working", "todo_id"?, "event_id"?, "label"?}` | `todo_id` 与 `event_id` 互斥；`todo_id` 须为 `status="todo"`；`event_id` 须为 `status="confirmed"`；无倒计时参数。`label` 缺省回退至目标标题或 `"专注"`。 |
| 开始休息（倒计时→超时正计时） | `POST /v1/flow/rest`<br>`{"duration_secs"?: 300, "label"?: "休息"}` | `{"mode": "resting", "duration_secs"?: 300, "label"?: "休息"}` | `duration_secs` 默认 `300`，合法范围 `60..=7200`；不可带 `todo_id`/`event_id`。 |
| 切回自由时间 | `POST /v1/flow/free`<br>`{"label"?: "自由时间"}` | `{"mode": "free", "label"?: "自由时间"}` | 不可带 `todo_id`/`event_id`。 |

**克制原则**：
- 仅在用户明确表示要开始某项、休息一下或结束当前专注时才调用切换接口。
- 禁止后台自动化任务或定时巡检擅自切走用户正在进行的 `working` 会话。
- 完成或取消与当前 `working` 会话关联的一次性任务时，服务端会自动关闭该会话并切回 `free`，无需再手动补发 `/v1/flow/free`。

---

## 6. 配置时间窗口权重：`TimeProfile`

`TimeProfile` 决定不同时间段对 4 项属性的偏好权重，按 `workday`（工作日）与 `off_day`（休息日）独立配置：

- **读取**：`GET /v1/time-profiles` ⇄ MCP `time_profiles`（参数 `{}`），返回 `{ "workday": [...], "off_day": [...], "fallback": ... }`。
- **更新**：`PUT /v1/time-profiles` ⇄ MCP `set_time_profiles`，**按 `day_type` 原子整组替换**。

### 校验规则与调参标准

1. **先读后写**：修改单个窗口前务必先调用 `time_profiles` 读取该 `day_type` 的完整列表，仅变更目标窗口后整体回写，避免误删其他时段。
2. **硬校验约束**：
   - `day_type` 只能是 `"workday"` 或 `"off_day"`。
   - 单类最多 `24` 个窗口；`name` 去除首尾空白后非空且 `<= 64` 字符。
   - `0 <= start_min < end_min <= 1440`（分钟计数，例如 `09:00` = `540`，`12:00` = `720`）。
   - 同一 `day_type` 内窗口严禁重叠（按 `start_min` 排序后须满足 `prev.end_min <= curr.start_min`）。未覆盖分钟自动回退到内置 `fallback-free`（「自由时间」），无需铺满全天。
   - 7 项权重（`w_important`, `w_urgent`, `w_size_short`, `w_size_medium`, `w_size_long`, `w_diff_easy`, `w_diff_hard`）须为有限数值且在 `-10.0..=10.0` 范围内。
   - `id` 可选：保留已有 `id` 便于追踪，新增窗口可省略由服务端生成 UUIDv7。
3. **合理权重量级**：推荐保持在 `-2.0` 到 `+2.5` 区间，与系统内置常量协同工作（逾期微调 `+0.3`、逾期与 24h 内截止自动提权 `effective_urgent`、`<30m` 空档对 `long` `-4.0`、今日未启动习惯 `+0.4`）。设置过大的极端权重（如 `±10`）会淹没临期与空档约束。

**默认种子参考**：

| `day_type` | 窗口 | `start_min`–`end_min` | `imp` | `urg` | `short` | `med` | `long` | `easy` | `hard` |
| :--- | :--- | :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `workday` | 深度专注 (`wd-deep-focus`) | 540–720 (09:00–12:00) | 2.2 | 1.6 | -0.3 | 0.5 | 1.4 | -0.2 | 1.3 |
| `workday` | 核心推进 (`wd-core-exec`) | 840–1080 (14:00–18:00) | 1.8 | 2.0 | 0.1 | 1.0 | 0.6 | 0.2 | 0.6 |
| `workday` | 低耗清扫 (`wd-light-sweep`) | 1140–1260 (19:00–21:00) | 0.9 | 2.0 | 1.5 | 0.2 | -1.2 | 1.4 | -1.2 |
| `off_day` | 晨间整块 (`off-morning`) | 600–750 (10:00–12:30) | 1.9 | 1.5 | 0.0 | 0.7 | 1.0 | 0.1 | 0.8 |
| `off_day` | 轻松推进 (`off-easy-flow`) | 900–1080 (15:00–18:00) | 1.4 | 1.7 | 0.8 | 0.9 | -0.3 | 0.9 | -0.4 |
| *(内置回退)* | 自由时间 (`fallback-free`) | 未覆盖时段 | 1.0 | 1.4 | 0.4 | 0.1 | -0.2 | 0.4 | -0.3 |

```json
{
  "jsonrpc": "2.0",
  "id": 2,
  "method": "tools/call",
  "params": {
    "name": "set_time_profiles",
    "arguments": {
      "day_type": "workday",
      "profiles": [
        {
          "id": "wd-deep-focus",
          "name": "深度专注",
          "start_min": 540,
          "end_min": 720,
          "w_important": 2.2,
          "w_urgent": 1.6,
          "w_size_short": -0.3,
          "w_size_medium": 0.5,
          "w_size_long": 1.4,
          "w_diff_easy": -0.2,
          "w_diff_hard": 1.3
        },
        {
          "id": "wd-core-exec",
          "name": "核心推进",
          "start_min": 840,
          "end_min": 1080,
          "w_important": 1.8,
          "w_urgent": 2.0,
          "w_size_short": 0.1,
          "w_size_medium": 1.0,
          "w_size_long": 0.6,
          "w_diff_easy": 0.2,
          "w_diff_hard": 0.6
        },
        {
          "id": "wd-light-sweep",
          "name": "低耗清扫",
          "start_min": 1140,
          "end_min": 1260,
          "w_important": 0.9,
          "w_urgent": 2.0,
          "w_size_short": 1.5,
          "w_size_medium": 0.2,
          "w_size_long": -1.2,
          "w_diff_easy": 1.4,
          "w_diff_hard": -1.2
        }
      ]
    }
  }
}
```

---

## 7. 自动化设置与睡眠记录（`settings` / `update_settings` / `record_sleep`）

- **自动化设置**：
  - REST：`GET /v1/settings`、`PUT /v1/settings`（支持部分更新与全量回写，更新即推进 `change_clock` 触发 SSE）。
  - MCP：`settings`（无参读取）、`update_settings`（部分或全量更新）。
  - 字段约束：
    - `auto_urgent_enabled`（默认 `true`）：开启后，打分期按任务 `size` 对应提前量（`auto_urgent_short_mins` 默认 `1440`、`auto_urgent_medium_mins` 默认 `1440`、`auto_urgent_long_mins` 默认 `2880`，范围 `60..=43200`）自动将临期或已逾期任务置为 `effective_urgent = true`（不改写落库的 `urgent`）；关闭后不再自动提权。
    - `auto_sleep_enabled`（默认 `true`）、`expected_bedtime_min`（`0..=1439`，默认 `1380` 即 `23:00`）、`lie_in_bed_mins`（`0..=120`，默认 `15`）、`min_sleep_screen_off_mins`（`15..=720`，默认 `60`）、`alarm_snooze_filter_mins`（`0..=120`，默认 `20`）。
- **睡眠记录**：
  - REST：`POST /v1/sleep`（按 `external_id` 幂等 upsert，更新并推进 `change_clock`）、`GET /v1/sleep?from_ms=...&to_ms=...`（返回重叠区间的 `{"sessions": [...]}`）、`DELETE /v1/sleep/{id}`。
  - MCP：`record_sleep`（必填 `screen_off_at_ms`、`wake_at_ms`，可选 `sleep_start_ms`、`lie_in_bed_mins`、`dismissed_alarm_count`、`source`、`external_id`）。
  - 隐私边界：只读公开分享快照（`/v1/public/{token}/flow`）会保留 `today_sleep` 并清除 `external_id`，且不包含私有 `settings`。

---

## 8. MCP 工具速查表

| 分类 | 工具名 | 说明 |
| :--- | :--- | :--- |
| **执行流与时段（3.0）** | `flow` | 读取完整 `FlowSnapshot`（可选 `date`）。 |
| | `flow_switch` | 原子切换 `working` / `resting` / `free` 会话。 |
| | `time_profiles` | 读取 `workday`、`off_day` 与内置 `fallback` 时段配置。 |
| | `set_time_profiles` | 原子替换指定 `day_type` 的非重叠时段配置。 |
| | `settings` / `update_settings` | 读取或更新临近截止自动加急与自动睡眠检测配置。 |
| | `record_sleep` | 写入或按 `external_id` 幂等更新睡眠会话。 |
| **ActionItem（3.0 扩展）** | `todos` | 按状态、列表、父任务、目标、跟踪项或来源查询任务（含 4 属性与习惯字段）。 |
| | `add_todo` / `propose_todo` | 创建已确认任务或 `tentative` 提案（支持 `important`, `urgent`, `size`, `difficulty`, `repeat_rule`, `inferred_fields`）。 |
| | `todo_action` | 带 `version` 校验的状态与编辑操作：`edit`, `confirm`, `complete`, `reopen`, `cancel`, `dismiss`, `daily_done`, `daily_skip`。 |
| **FixedEvent & 视角** | `agenda` / `free_slots` / `reminders` | 读日程汇总、多日连续空档与临期硬提醒。 |
| | `events` / `add_event` / `propose_event` / `event_action` | 查询、创建、提案与操作硬日程（`edit`, `confirm`, `dismiss`, `cancel`, `restore`）。 |
| **长期目标与跟踪** | `goals` / `get_goal` / `add_goal` / `goal_action` | 管理目标与里程碑进度汇总。 |
| | `tracking` / `get_tracking` / `add_tracking` / `append_tracking_update` / `tracking_action` | 维护跨会话开放事项与时间线进展。 |
