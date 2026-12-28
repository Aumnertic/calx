# calx

以 SQLite 为本地事实源的 **24/7 执行流与个人日程服务**（Calx 3.0）。单二进制内嵌 Web 执行面板、REST API、SSE、CLI 与 Streamable HTTP MCP；所有写入先提交本地 SQLite 事务，Google Calendar / Tasks 同步在后台异步执行。

> 项目原名 `aumn-cal`。升级后命令名为 `calx`，现有 Profile 目录、`AUMN_CAL_*` 环境变量与数据库路径保持不变，已有数据库在首次启动时自动平滑迁移至 3.0 schema。

---

## 核心模型（4 实体执行流）

Calx 3.0 不再把日程与待办塞进同一张被动日历表，而是以 4 个正交实体驱动「此刻做什么」：

1. **`FixedEvent`（复用 `calendar_events`）**：不可动摇的时间硬墙（课程、会议、航班、固定预约与硬提醒）。
   - 绝不进入空闲推荐排序；已确认且非全天的跨度日程（`status = 'confirmed'`, `all_day = 0`, `event_kind = 'span'`）用于切割日内空闲窗口 `gap_mins`。
   - 全天日程（如节假日/出差横幅）与零时长点事件（`deadline`/`reminder`）保留展示与提醒，不把日内 `gap_mins` 归零。
   - Agent 提案（`status = 'tentative'`）进入 `pending_proposals.events` 供一键确认/忽略，确认前不切割空档。
2. **`ActionItem`（演进 `todos`）**：统一一次性任务与重复习惯，兼容既有 `goals`、`tracked_items` 与 Google Tasks 同步。
   - **4 个客观属性**：`important`（bool）、`urgent`（bool）、`size`（`short` | `medium` | `long`，**仅代表体量，绝不是倒计时**）、`difficulty`（`easy` | `hard`）。
   - **临期自动提权（仅排序期）**：已逾期或 24h 内到期的任务在打分时自动提升 `effective_urgent`，不改写落库的 `urgent` 字段。
   - **反内疚重复习惯**：设置 `repeat_rule`（`daily` / `weekdays` / `weekends` / `workdays` / `offdays` / 自定义 ISO 周几数组如 `"[1,3,5]"`）即成为重复习惯；使用 `daily-done`（保持 `status = 'todo'` 且仍可继续正计时）或 `daily-skip` 处理当日打卡与跳过，不设连击惩罚。
   - **原始 Markdown 正文（`notes`）**：原样存储 UTF-8 Markdown，支持可点击 `- [ ] ` / `- [x] ` 复选框。
3. **`FocusSession`（`focus_sessions`）**：24/7 连续时间账本，数据库层唯一索引保证任意时刻至多存在一条打开记录（`ended_at_ms IS NULL`）。
   - `working`：**纯正计时**（无倒计时压迫、无响铃），可选关联 `todo_id` 或 `event_id`（二者互斥）。
   - `resting`：默认 300s 倒计时（允许 `60..=7200`），归零后静默变色转为 `+MM:SS` 超时正计时，零刺耳闹铃。
   - `free`：自由/未分配时间。每次切换在单事务内原子关旧开新，并推送 SSE `change` 事件。
4. **`TimeProfile`（`time_profiles`）**：可配置的日内时间窗口权重集（按 `workday` 与 `off_day` 分别维护，自动联动 `[workdays]` 国务院放假/调休表），未覆盖时段自动回退到内置「自由时间」配置。
   - **仅作软边界**：跨入新时段绝不响铃、不打断正在进行的 `working` 会话，仅在 `GET /v1/flow` 返回 `soft_nudge` 温和提示。

**推荐排序**：引擎结合当前 `TimeProfile` 权重、距下一 `FixedEvent` 的 `gap_mins`（`<30m` 强抑制 `long`、`<75m` 适度降权 `long`）、临期加权与今日未启动习惯加权进行确定性排序（平局顺序：临期/逾期 > 今日未启动习惯 > 更早创建时间 > `id`），返回 `top3`（每项附 1–2 个中文理由标签）与完整排序的 `rest`。

---

## 单二进制构建与运行

`calx` 没有隐式全局默认路径或默认端口：所有命令都须通过 `--profile <name>`（`AUMN_CAL_PROFILE`）或 `--config <path>`（`AUMN_CAL_CONFIG`；纯客户端命令也可直接传 `--socket` / `--url`）显式指定目标。每个 Profile 是位于 `~/.aumn/cal/profiles/<name>/`（可用 `--profiles-dir` / `AUMN_CAL_PROFILES_DIR` 覆盖）下的自包含目录，包含 `cal.toml`、`secrets.env`、`cal.db`、`cald.sock` 与 `google_oauth.json`。

前端位于 `web/`（React 19 + TypeScript + Vite），产物 `web/dist/` 会被直接编进 Rust 二进制，因此编译 Rust 之前先构建前端：

```bash
(cd web && npm ci && npm run build)
cargo build --locked --release

# 初始化自包含 Profile（生成 cal.toml 与 0600 权限的 secrets.env，含 4 组独立随机 Token）
target/release/calx --profile dev init --listen 127.0.0.1:18082

# 本机回环免密开发启动（打开 http://127.0.0.1:18082/）
AUMN_CAL_LOCAL_DEV=1 target/release/calx --profile dev serve
```

- **登录与开发代理**：线上通过 Cloudflare Access OIDC 校验授权邮箱并签发 30 天持久化 `HttpOnly` 会话 Cookie；前端开发可运行 `cd web && npm run dev`（Vite 将 `/v1`、`/auth`、`/s` 等代理到 `127.0.0.1:18082`）。
- **执行面板与写作层**：默认视图为 **此刻（Flow）**——只读为主的 Hero 计时区、软时段提示条、Top 3 推荐卡片与可展开列表、24/7 今日时间轴与硬日程墙、待确认提案一键确认条，并保留 `Calendar` / `Goals` / `Tracking` 次级视图。按 `N` / `E` 呼出 Markdown Sheet（原始 Markdown 实时排版、滑动光标、空行 `/` 中英斜杠菜单、选区浮动条与单行属性条）；执行面快捷键：`N` 新建、`E` 编辑、`R` 休息 5m、`F` 自由时间、`1` / `2` / `3` 立即开始对应 Top 3。
- **CLI 示例**（设置 `export AUMN_CAL_PROFILE=dev` 后自动使用该 Profile 的 `cald.sock` 与 `secrets.env`）：

```bash
export AUMN_CAL_PROFILE=dev
calx agenda --today --json
calx add-event --title "组会" --start "2026-12-28 15:00" --end "2026-12-28 16:00" --remind-mins 15 --json
calx add-todo --title "整理周报" --due "2026-12-28" --json
calx propose --kind todo --title "核对课表" --source-ref "aumn-hub:1024" --json
calx confirm <id> --version 1 --json
calx complete <todo-id> --version 2 --json
calx reminders --within-mins 20 --json
calx import-ics ~/infra/calendar/renewals.ics --source infra_renewal
```

---

## 只读共享链接（Read-Only Share）

在 Profile 的 `secrets.env`（或进程环境变量）中配置 `AUMN_CAL_SHARE_TOKEN`（`calx init` 会自动生成 64 位十六进制随机串；不得包含 `/`，且须与 `HUMAN` / `AGENT` / `ICS` Token 互异），即可开启只读共享视图：

| 路由 | 权限与行为 |
| :--- | :--- |
| `GET /v1/share-link` | 仅 Human 凭据可调用（Agent 返回 `403`），返回 `{"enabled": true, "path": "/s/<token>"}`（未配置时 `enabled: false, path: null`）。 |
| `GET /s/{token}` | 返回只读 Web 页面（`Cache-Control: no-store`, `Referrer-Policy: no-referrer`），无需 OIDC 登录，前端完全隐藏所有写入控件与快捷键。 |
| `GET /v1/public/{token}/flow` | 返回脱敏只读流快照（`read_only: true`；清空 `pending_proposals`；任务 `notes` / `source_ref` / `external_id` 与日程 `description` / `source_ref` / `external_id` 均清空）。可选 `?date=YYYY-MM-DD`。 |
| `GET /v1/public/{token}/stream` | 只读 SSE 实时推送流（`event: change`，仅包含 `{"cursor_ms": ...}`）。 |

**安全边界**：
- Token 未启用或不匹配时统一返回 `404 Not Found`（不泄露是否开启共享）。
- 公开路由仅注册 `GET`，任何 `POST` / `PUT` / `PATCH` / `DELETE` 请求均被服务端直接拒绝（`405` / `404`）。
- 将 `AUMN_CAL_SHARE_TOKEN` 作为 `Authorization: Bearer` 访问 `/v1/*` 或 `/mcp` 会返回 `403 Forbidden`。

---

## HTTP API、SSE 与 MCP 概览

所有 `/v1/*` 接口接受 `Authorization: Bearer <AUMN_CAL_HUMAN_TOKEN | AUMN_CAL_AGENT_TOKEN>` 或网页 OIDC 会话 Cookie（浏览器写请求须带 `X-Cal-Request: 1`）。所有时间戳为 UTC epoch ms，本地日期为 `YYYY-MM-DD`，时间区间左闭右开，编辑与状态变更采用 `version` 乐观锁（过期返回 `409 Conflict`）。

### 核心 HTTP 端点

- **执行流与计时**：
  - `GET /v1/flow?date=YYYY-MM-DD`：只读返回完整执行态快照（当前 `FocusSession`、生效 `TimeProfile` + `soft_nudge`、`active_event` / `next_fixed_event` / `gap_mins`、`top3` + `rest`、`completed_today`、`skipped_today`、`today_events`、`today_sessions`、`pending_proposals`、`share_enabled`）。
  - `POST /v1/flow/start` / `POST /v1/flow/rest` / `POST /v1/flow/free`：原子切换 `working` / `resting` / `free` 会话并广播 SSE。
- **ActionItem 与重复习惯**：
  - `GET|POST /v1/todos`、`POST /v1/todos/proposals`、`GET|PATCH /v1/todos/{id}`、`POST /v1/todos/{id}/{action}`
  - `POST /v1/todos/{id}/daily-done` 与 `POST /v1/todos/{id}/daily-skip`：处理重复习惯当日打卡/跳过（一次性任务调用返回 `409`）。
- **时段配置**：
  - `GET /v1/time-profiles` 与 `PUT /v1/time-profiles`：按 `workday` / `off_day` 读取与原子替换非重叠时间窗权重配置。
- **日程、空档、提醒、目标与跟踪**：
  - `GET /v1/agenda`、`GET /v1/free-slots`、`GET /v1/reminders/due`
  - `GET|POST /v1/events`、`POST /v1/events/proposals`、`GET|PATCH /v1/events/{id}`、`POST /v1/events/{id}/{action}`
  - `/v1/goals*`、`/v1/tracking*`、`/v1/workdays`、`POST /v1/import/ics`、`/ics/{token}/calendar.ics`、`/healthz`
- **增量同步与 SSE**：
  - `GET /v1/sync?updated_since_ms=<cursor>`：增量拉取日程、待办、目标、跟踪项、`focus_sessions` 与 `time_profiles` 及最新 `cursor_ms`；`POST /v1/sync` 触发立即同步（仅 Human）。
  - `GET /v1/sync/stream`：SSE `event: change` 实时游标流（支持 `Last-Event-ID` 或 `updated_since_ms` 续传）。

### MCP (`POST /mcp`)

`POST /mcp` 提供带 Bearer 鉴权的 Streamable HTTP JSON-RPC 2.0 服务（发送 `Origin` 时须命中 `cal.toml` 中的 `mcp_origins`）。可通过 `tools/list` 获取完整 Schema：

- **执行流与时段（3.0 新增）**：`flow`、`flow_switch`、`time_profiles`、`set_time_profiles`
- **ActionItem（3.0 扩展）**：`todos`、`add_todo`、`propose_todo`、`todo_action`（支持 4 属性、`repeat_rule` 以及 `daily_done` / `daily_skip`）
- **日程、目标与跟踪**：`agenda`、`free_slots`、`reminders`、`events`、`add_event`、`propose_event`、`event_action`、`goals`、`get_goal`、`add_goal`、`goal_action`、`tracking`、`get_tracking`、`add_tracking`、`append_tracking_update`、`tracking_action`

面向外部 Agent 的完整接入规范、属性推断标准与示例见 [docs/AGENT_MCP.md](docs/AGENT_MCP.md)。

---

## Google 镜像、法定节假日与部署

- **Google 双向镜像**：在 `cal.toml` 配置 `[google]`、`google.task_lists`（新建或迁移 `list_slug` 须在映射中声明）与可选只读日历 `google.readonly_calendars`，填入 `AUMN_CAL_GOOGLE_CLIENT_ID` / `AUMN_CAL_GOOGLE_CLIENT_SECRET` 后运行 `calx auth login`。日程与精确截止待办走 Google Calendar，纯日期/无日期待办走 Google Tasks；远端 Tasks 拉回更新时自动保留本地 4 属性与重复习惯字段。
- **法定放假与调休（`[workdays]`）**：启用后每 12 小时按 [holiday-cn](https://github.com/NateScarlet/holiday-cn) 格式拉取当年与次年国务院放假通知（遵循 `HTTPS_PROXY`），驱动 `TimeProfile` 的 `workday` / `off_day` 自动切换、`workdays` / `offdays` 重复习惯判定以及 `GET /v1/workdays` / `calx workdays` 查询。
- **生产部署与备份**：东京多 Profile systemd 隔离部署、Caddy 反代与在线快照备份见 [deploy/README.md](deploy/README.md)。配置模板见 [config/cal.example.toml](config/cal.example.toml) 与 [deploy/secrets.env.example](deploy/secrets.env.example)。

## 许可

本项目采用 [MIT 许可](LICENSE)。
