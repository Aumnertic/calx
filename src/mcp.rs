use crate::{
    auth::Actor,
    db,
    error::{Error, Result},
    events::{self, Action, Edit, EventQuery},
    flow::{self, FreeFlowRequest, PutTimeProfilesRequest, RestFlowRequest, StartFlowRequest},
    goals::{self, GoalAction},
    server::App,
    settings::{self, UpdateSettingsRequest},
    sleep::{self, RecordSleepRequest},
    todos::{self, DailyDoneRequest, DailySkipRequest, DeferRequest},
    tracking::{self, DetailQuery, NewTrackedUpdate, TrackingAction},
    views,
};
use axum::{
    Extension, Json,
    body::Bytes,
    extract::State,
    http::{HeaderMap, StatusCode},
    response::{IntoResponse, Response},
};
use serde::Deserialize;
use serde_json::{Value, json};

const PROTOCOLS: &[&str] = &["2025-11-25", "2025-06-18", "2025-03-26"];

pub async fn request(
    State(app): State<App>,
    Extension(actor): Extension<Actor>,
    headers: HeaderMap,
    bytes: Bytes,
) -> Response {
    if let Some(origin) = headers.get("origin")
        && !origin
            .to_str()
            .ok()
            .is_some_and(|origin| app.config.mcp_origins.iter().any(|value| value == origin))
    {
        return Error::Forbidden.into_response();
    }
    if let Some(protocol) = headers.get("mcp-protocol-version")
        && !protocol
            .to_str()
            .ok()
            .is_some_and(|version| PROTOCOLS.contains(&version))
    {
        return (
            StatusCode::BAD_REQUEST,
            Json(failure(
                Value::Null,
                -32600,
                "Unsupported MCP protocol version",
            )),
        )
            .into_response();
    }
    let message: Value = match serde_json::from_slice(&bytes) {
        Ok(message) => message,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(failure(Value::Null, -32700, "Parse error")),
            )
                .into_response();
        }
    };
    let id = message.get("id").cloned();
    if message["jsonrpc"] != "2.0"
        || id
            .as_ref()
            .is_some_and(|id| !(id.is_string() || id.is_i64() || id.is_u64()))
        || (message.get("method").and_then(Value::as_str).is_none()
            && !(message.get("result").is_some() || message.get("error").is_some()))
    {
        return Json(failure(Value::Null, -32600, "Invalid Request")).into_response();
    }
    let (Some(method), Some(id)) = (message.get("method").and_then(Value::as_str), id) else {
        return StatusCode::ACCEPTED.into_response();
    };
    let params = &message["params"];
    let value = match method {
        "initialize" => {
            let version = params["protocolVersion"]
                .as_str()
                .filter(|value| PROTOCOLS.contains(value))
                .unwrap_or(PROTOCOLS[0]);
            json!({"protocolVersion":version,"serverInfo":{"name":env!("CARGO_PKG_NAME"),"version":env!("CARGO_PKG_VERSION")},"capabilities":{"tools":{}}})
        }
        "ping" => json!({}),
        "tools/list" => json!({"tools":tools()}),
        "tools/call" => {
            let Some(name) = params["name"].as_str() else {
                return Json(failure(id, -32602, "Tool name is required")).into_response();
            };
            if !TOOLS.iter().any(|(tool, _)| *tool == name) {
                return Json(failure(id, -32602, "Unknown tool")).into_response();
            }
            let args = params
                .get("arguments")
                .cloned()
                .unwrap_or_else(|| json!({}));
            match invoke(app, actor, name.into(), args).await {
                Ok(value) => {
                    json!({"isError":false,"structuredContent":value,"content":[{"type":"text","text":value.to_string()}]})
                }
                Err(error) => {
                    let message = if let Error::Internal(error) = error {
                        tracing::error!(%error, "MCP tool failed");
                        "internal server error".into()
                    } else {
                        error.to_string()
                    };
                    json!({"isError":true,"content":[{"type":"text","text":message}]})
                }
            }
        }
        _ => return Json(failure(id, -32601, "Method not found")).into_response(),
    };
    Json(json!({"jsonrpc":"2.0","id":id,"result":value})).into_response()
}

fn failure(id: Value, code: i32, message: &str) -> Value {
    json!({"jsonrpc":"2.0","id":id,"error":{"code":code,"message":message}})
}

const TOOLS: &[(&str, &str)] = &[
    (
        "agenda",
        "Read the confirmed agenda and optionally include todos. Defaults to today in the configured time zone.",
    ),
    (
        "free_slots",
        "Read maximal gaps between confirmed calendar events in [from_ms, to_ms), up to 366 days. Includes all-day events as busy; ignores todos and zero-duration events. Calendar coverage only, not guaranteed availability.",
    ),
    (
        "reminders",
        "List reminders whose trigger falls within the next few minutes.",
    ),
    (
        "events",
        "List events, or expand occurrences in a half-open epoch-millisecond window.",
    ),
    ("todos", "List personal todos by status or list."),
    ("add_event", "Add a confirmed calendar event."),
    (
        "propose_event",
        "Create a tentative calendar event awaiting confirmation.",
    ),
    (
        "add_todo",
        "Add a personal ActionItem directly (use when the user explicitly requests creating one; otherwise prefer propose_todo). When the user omits important, urgent, size, difficulty, or repeat_rule, infer sensible values from the task title, notes, and context rather than leaving defaults, and list every inferred field name in inferred_fields.",
    ),
    (
        "propose_todo",
        "Create a tentative ActionItem proposal awaiting user confirmation (default for agent-extracted tasks). When the user omits important, urgent, size, difficulty, or repeat_rule, infer sensible values from the task title, notes, and context rather than leaving defaults, and list every inferred field name in inferred_fields.",
    ),
    (
        "event_action",
        "Apply a version-checked edit, confirm, dismiss, cancel, or restore to an event.",
    ),
    (
        "todo_action",
        "Apply a version-checked edit, confirm, complete, reopen, cancel, dismiss, daily_done, daily_skip, or defer to a todo. Use action=\"edit\" with patch to update fields or backfill missing attributes (important, urgent, size, difficulty, repeat_rule) on existing todos, listing every model-inferred field in inferred_fields.",
    ),
    (
        "flow",
        "Read the current 24/7 execution flow snapshot: active FocusSession, TimeProfile window, FixedEvent gap, and ranked ActionItems.",
    ),
    (
        "flow_switch",
        "Atomically transition the 24/7 FocusSession stream into working, resting, or free mode.",
    ),
    (
        "time_profiles",
        "Read configured workday and off-day TimeProfile windows and the built-in fallback profile.",
    ),
    (
        "set_time_profiles",
        "Replace workday or off-day TimeProfile windows with non-overlapping ranges and scoring weights.",
    ),
    (
        "settings",
        "Read Calx 3.0 automation settings (size-based auto-urgency escalation and mobile auto-sleep detection thresholds).",
    ),
    (
        "update_settings",
        "Update Calx 3.0 automation settings (partial or full update of auto-urgency and auto-sleep thresholds).",
    ),
    (
        "record_sleep",
        "Record or idempotently upsert a sleep session (by external_id if supplied).",
    ),
    (
        "goals",
        "List goals with milestone, todo, and tracking progress rollups.",
    ),
    (
        "get_goal",
        "Read a goal together with its linked todos and tracked items.",
    ),
    ("add_goal", "Create an active long-horizon goal."),
    (
        "goal_action",
        "Apply a version-checked edit, complete, pause, reopen, archive, or toggle_milestone to a goal.",
    ),
    (
        "tracking",
        "List or search cross-session tracked items.",
    ),
    (
        "get_tracking",
        "Read a tracked item and its chronological progress timeline.",
    ),
    (
        "add_tracking",
        "Create a tracked item with its initial timeline entry.",
    ),
    (
        "append_tracking_update",
        "Append a deduplicated progress entry to a tracked item timeline.",
    ),
    (
        "tracking_action",
        "Apply a version-checked edit, complete, pause, reopen, or cancel to a tracked item.",
    ),
];

fn tools() -> Vec<Value> {
    TOOLS.iter().map(|(name, description)| {
        let (properties, required) = match *name {
            "agenda" => (json!({"from_ms":{"type":"integer"},"to_ms":{"type":"integer"},"include_todos":{"type":"boolean"}}), vec![]),
            "free_slots" => (json!({
                "from_ms":{"type":"integer","description":"Inclusive start in epoch milliseconds"},
                "to_ms":{"type":"integer","description":"Exclusive end in epoch milliseconds"},
                "min_mins":{"type":"integer","minimum":1,"maximum":1440,"default":30}
            }), vec!["from_ms", "to_ms"]),
            "reminders" => (json!({"within_mins":{"type":"integer","minimum":0,"maximum":1440}}), vec![]),
            "events" => (json!({"from_ms":{"type":"integer"},"to_ms":{"type":"integer"},"status":{"type":"string"},
                "source":{"type":"string"},"external_id":{"type":"string"}}), vec![]),
            "todos" => (json!({"status":{"type":"string"},"list_slug":{"type":"string"},"parent_id":{"type":"string"},
                "goal_id":{"type":"string"},"tracked_item_id":{"type":"string"},
                "source":{"type":"string"},"external_id":{"type":"string"}}), vec![]),
            "add_event" | "propose_event" => (
                json!({"title":{"type":"string"},"description":{"type":"string"},"location":{"type":"string"},
                  "start_at_ms":{"type":"integer"},"end_at_ms":{"type":"integer"},"all_day":{"type":"boolean"},
                  "start_date":{"type":"string","format":"date"},"end_date":{"type":"string","format":"date"},
                  "category":{"type":"string"},"event_kind":{"enum":["span","deadline","reminder"]},"timezone":{"type":"string"},
                  "rrule":{"type":"string"},"reminders":{"type":"array","items":{"type":"integer","minimum":0}},
                  "source_ref":{"type":"string"},"external_id":{"type":"string"},"priority":{"type":"integer","minimum":0,"maximum":3},
                  "confidence":{"type":"number","minimum":0,"maximum":1}}),
                vec!["title"],
            ),
            "add_todo" | "propose_todo" => (
                json!({"title":{"type":"string"},"notes":{"type":"string"},"due_date":{"type":"string","format":"date"},
                  "due_at_ms":{"type":"integer"},"parent_id":{"type":"string"},"list_slug":{"type":"string"},
                  "scheduled_event_id":{"type":"string"},"goal_id":{"type":"string"},"tracked_item_id":{"type":"string"},
                  "source_ref":{"type":"string"},"external_id":{"type":"string"},
                  "priority":{"type":"integer","minimum":0,"maximum":3},
                  "important":{"type":"boolean","description":"Affects long-term goals, core deliverables, health, finances, or key milestones. Infer from context if omitted and include \"important\" in inferred_fields."},
                  "urgent":{"type":"boolean","description":"Explicitly time-critical or blocking others right now. Do not mark true solely because due_date/due_at_ms is set (ranking auto-escalates overdue and <=24h items). Include \"urgent\" in inferred_fields if inferred."},
                  "size":{"enum":["short","medium","long"],"description":"Order-of-magnitude effort scale (not importance, not a countdown timer): short = minutes-scale (分钟级), medium = hours-scale (小时级), long = days-scale (天级, multi-day work). Infer from scope if omitted and include \"size\" in inferred_fields."},
                  "difficulty":{"enum":["easy","hard"],"description":"Execution / activation resistance (not limited to intellect — may be cognitive, physical, or emotional friction): easy (clear steps, low-energy friendly) vs hard (high effort, heavy friction, or hard to start). Infer from task nature if omitted and include \"difficulty\" in inferred_fields."},
                  "repeat_rule":{"type":"string","description":"Recurrence for repeating habits: daily, weekdays, weekends, workdays, offdays, or ISO weekday JSON array like \"[1,3,5]\". Omit or null for one-off tasks. Include \"repeat_rule\" in inferred_fields if inferred."},
                  "deferred_until_ms":{"type":"integer","description":"Optional UTC epoch ms to postpone/hide this item from active ranking until that time without altering due_date/due_at_ms."},
                  "inferred_fields":{"type":"array","items":{"enum":["important","urgent","size","difficulty","repeat_rule"]},"description":"List every field among important, urgent, size, difficulty, repeat_rule whose value you inferred from context rather than taking explicitly from the user. Human edits automatically clear overridden fields."}}),
                vec!["title"],
            ),
            "event_action" => (
                json!({"id":{"type":"string"},"version":{"type":"integer","minimum":1},
                  "action":{"enum":["edit","confirm","dismiss","cancel","restore"]},"patch":{"type":"object"},"note":{"type":"string"}}),
                vec!["id","version","action"],
            ),
            "todo_action" => (
                json!({"id":{"type":"string"},"version":{"type":"integer","minimum":1},
                  "action":{"enum":["edit","confirm","complete","reopen","cancel","dismiss","daily_done","daily_skip","defer"]},
                  "patch":{"type":"object","description":"Fields to update on action=\"edit\" or \"confirm\" (including important, urgent, size, difficulty, repeat_rule, deferred_until_ms, inferred_fields). Use action=\"edit\" to backfill missing attributes on existing todos and record model-inferred field names in inferred_fields."},
                  "note":{"type":"string"},
                  "done":{"type":"boolean"},"skip":{"type":"boolean"},"date":{"type":"string","format":"date"},
                  "until_ms":{"type":["integer","null"],"description":"UTC epoch ms for action=\"defer\" (null clears postponement and brings the item back immediately)."}}),
                vec!["id","action"],
            ),
            "flow" => (
                json!({"date":{"type":"string","format":"date"}}),
                vec![],
            ),
            "flow_switch" => (
                json!({"mode":{"enum":["working","resting","free"]},
                  "todo_id":{"type":"string"},"event_id":{"type":"string"},"label":{"type":"string"},
                  "duration_secs":{"type":"integer","minimum":60,"maximum":7200}}),
                vec!["mode"],
            ),
            "time_profiles" => (json!({}), vec![]),
            "set_time_profiles" => (
                json!({
                  "day_type":{"enum":["workday","off_day"]},
                  "profiles":{
                    "type":"array",
                    "items":{
                      "type":"object",
                      "properties":{
                        "id":{"type":"string"},
                        "name":{"type":"string"},
                        "start_min":{"type":"integer","minimum":0,"maximum":1439},
                        "end_min":{"type":"integer","minimum":1,"maximum":1440},
                        "w_important":{"type":"number"},
                        "w_urgent":{"type":"number"},
                        "w_size_short":{"type":"number"},
                        "w_size_medium":{"type":"number"},
                        "w_size_long":{"type":"number"},
                        "w_diff_easy":{"type":"number"},
                        "w_diff_hard":{"type":"number"}
                      },
                      "required":[
                        "name","start_min","end_min",
                        "w_important","w_urgent",
                        "w_size_short","w_size_medium","w_size_long",
                        "w_diff_easy","w_diff_hard"
                      ],
                      "additionalProperties":false
                    }
                  }
                }),
                vec!["day_type","profiles"],
            ),
            "settings" => (json!({}), vec![]),
            "update_settings" => (
                json!({
                  "auto_urgent_enabled":{"type":"boolean","description":"Enable dynamic size-aware auto-urgency escalation during ranking."},
                  "auto_urgent_short_mins":{"type":"integer","minimum":60,"maximum":43200,"description":"Lead threshold in minutes for short tasks (default 1440 = 24h)."},
                  "auto_urgent_medium_mins":{"type":"integer","minimum":60,"maximum":43200,"description":"Lead threshold in minutes for medium tasks (default 1440 = 24h)."},
                  "auto_urgent_long_mins":{"type":"integer","minimum":60,"maximum":43200,"description":"Lead threshold in minutes for long tasks (default 2880 = 48h / 2 days)."},
                  "auto_sleep_enabled":{"type":"boolean","description":"Enable Android automatic sleep recording."},
                  "expected_bedtime_min":{"type":"integer","minimum":0,"maximum":1439,"description":"Expected bedtime as local minutes since midnight (default 1380 = 23:00)."},
                  "lie_in_bed_mins":{"type":"integer","minimum":0,"maximum":120,"description":"Estimated minutes lying in bed before falling asleep (default 15)."},
                  "min_sleep_screen_off_mins":{"type":"integer","minimum":15,"maximum":720,"description":"Minimum continuous screen-off minutes required to qualify as sleep (default 60)."},
                  "alarm_snooze_filter_mins":{"type":"integer","minimum":0,"maximum":120,"description":"Post-alarm snooze/back-to-sleep filter window in minutes (default 20)."}
                }),
                vec![],
            ),
            "record_sleep" => (
                json!({
                  "screen_off_at_ms":{"type":"integer","description":"UTC epoch ms when the screen turned off."},
                  "sleep_start_ms":{"type":"integer","description":"UTC epoch ms when sleep started (optional; defaults to screen_off_at_ms + lie_in_bed_mins * 60000)."},
                  "wake_at_ms":{"type":"integer","description":"UTC epoch ms when the user woke up (must be > sleep_start_ms)."},
                  "lie_in_bed_mins":{"type":"integer","minimum":0,"maximum":120,"description":"Minutes spent lying in bed before falling asleep (default 15)."},
                  "dismissed_alarm_count":{"type":"integer","minimum":0,"description":"Number of dismissed/snoozed alarms filtered during sleep (default 0)."},
                  "source":{"type":"string","description":"Origin identifier such as android_auto, manual, or agent."},
                  "external_id":{"type":"string","description":"Optional stable deduplication key for idempotent upsert."}
                }),
                vec!["screen_off_at_ms","wake_at_ms"],
            ),
            "goals" => (
                json!({"status":{"type":"string"},"horizon":{"type":"string"},"category":{"type":"string"},
                  "source":{"type":"string"},"external_id":{"type":"string"}}),
                vec![],
            ),
            "get_goal" => (json!({"id":{"type":"string"}}), vec!["id"]),
            "add_goal" => (
                json!({"id":{"type":"string"},"title":{"type":"string"},"summary":{"type":"string"},
                  "category":{"type":"string"},"horizon":{"enum":["short","quarter","semester","year","long_term"]},
                  "target_date":{"type":"string","format":"date"},
                  "milestones":{"type":"array","items":{"type":"object"}},
                  "progress_pct":{"type":"integer","minimum":0,"maximum":100},
                  "priority":{"type":"integer","minimum":0,"maximum":3},
                  "source_ref":{"type":"string"},"external_id":{"type":"string"}}),
                vec!["title"],
            ),
            "goal_action" => (
                json!({"id":{"type":"string"},"version":{"type":"integer","minimum":1},
                  "action":{"enum":["edit","complete","pause","reopen","resume","archive","toggle_milestone"]},
                  "milestone_id":{"type":"string"},"patch":{"type":"object"},"note":{"type":"string"},"reason":{"type":"string"}}),
                vec!["id","version","action"],
            ),
            "tracking" => (
                json!({"status":{"type":"string"},"goal_id":{"type":"string"},"q":{"type":"string"},
                  "source":{"type":"string"},"external_id":{"type":"string"}}),
                vec![],
            ),
            "get_tracking" => (
                json!({"id":{"type":"string"},"limit":{"type":"integer","minimum":1,"maximum":200},"cursor":{"type":"string"}}),
                vec!["id"],
            ),
            "add_tracking" => (
                json!({"id":{"type":"string"},"title":{"type":"string"},"background":{"type":"string"},
                  "current_state":{"type":"string"},"initial_description":{"type":"string"},
                  "effective_at_ms":{"type":"integer"},"goal_id":{"type":"string"},
                  "event_id":{"type":"string"},"todo_id":{"type":"string"},
                  "refs":{"type":"array","items":{"type":"string"}},
                  "priority":{"type":"integer","minimum":0,"maximum":3},
                  "source_kind":{"type":"string"},"source_event_id":{"type":"string"},
                  "source_ref":{"type":"string"},"external_id":{"type":"string"}}),
                vec!["title"],
            ),
            "append_tracking_update" => (
                json!({"item_id":{"type":"string"},"id":{"type":"string"},"title":{"type":"string"},
                  "current_state":{"type":"string"},"description":{"type":"string"},
                  "effective_at_ms":{"type":"integer"},"source_kind":{"type":"string"},
                  "source_event_id":{"type":"string"},"source_ref":{"type":"string"},"notified":{"type":"boolean"}}),
                vec!["item_id","current_state"],
            ),
            "tracking_action" => (
                json!({"id":{"type":"string"},"version":{"type":"integer","minimum":1},
                  "action":{"enum":["edit","complete","close","pause","reopen","resume","cancel"]},
                  "patch":{"type":"object"},"note":{"type":"string"},"reason":{"type":"string"}}),
                vec!["id","version","action"],
            ),
            _ => unreachable!(),
        };
        json!({"name":name, "description":description,
            "inputSchema":{"type":"object","properties":properties,"required":required,"additionalProperties":false}})
    }).collect()
}

#[derive(Deserialize)]
struct ActionArguments {
    id: String,
    action: String,
    #[serde(flatten)]
    request: Action,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct TodoActionArgs {
    id: String,
    action: String,
    version: Option<i64>,
    note: Option<String>,
    #[serde(default)]
    patch: serde_json::Map<String, Value>,
    done: Option<bool>,
    skip: Option<bool>,
    date: Option<String>,
    until_ms: Option<i64>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct FlowArgs {
    date: Option<String>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct FlowSwitchArgs {
    mode: String,
    todo_id: Option<String>,
    event_id: Option<String>,
    label: Option<String>,
    duration_secs: Option<i64>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct EmptyArgs {}

#[derive(Deserialize)]
struct IdArg {
    id: String,
}

#[derive(Deserialize)]
struct TrackingDetailArgs {
    id: String,
    #[serde(flatten)]
    query: DetailQuery,
}

#[derive(Deserialize)]
struct GoalActionArgs {
    id: String,
    action: String,
    #[serde(flatten)]
    request: GoalAction,
}

#[derive(Deserialize)]
struct TrackingActionArgs {
    id: String,
    action: String,
    #[serde(flatten)]
    request: TrackingAction,
}

#[derive(Deserialize)]
struct AppendUpdateArgs {
    item_id: String,
    #[serde(flatten)]
    update: NewTrackedUpdate,
}

fn decode<T: serde::de::DeserializeOwned>(value: Value) -> Result<T> {
    serde_json::from_value(value).map_err(Error::invalid)
}

fn encode<T: serde::Serialize>(value: T) -> Result<Value> {
    serde_json::to_value(value).map_err(|error| Error::Internal(error.into()))
}

async fn invoke(app: App, actor: Actor, name: String, args: Value) -> Result<Value> {
    if !args.is_object() {
        return Err(Error::invalid("tool arguments must be an object"));
    }
    let mutable = matches!(
        name.as_str(),
        "add_event"
            | "propose_event"
            | "add_todo"
            | "propose_todo"
            | "event_action"
            | "todo_action"
    );
    let data = app
        .db
        .run(move |db| {
            let zone = &app.config.timezone;
            let lists = &app.config.google.task_lists;
            match name.as_str() {
                "agenda" => encode(views::agenda(db, decode(args)?, zone)?),
                "free_slots" => encode(views::free_slots(db, decode(args)?, zone)?),
                "reminders" => Ok(
                    json!({"reminders":views::reminders(db, decode(args)?, zone, db::now_ms())?}),
                ),
                "events" => {
                    let query: EventQuery = decode(args)?;
                    match (query.from_ms, query.to_ms) {
                        (Some(from), Some(to)) => {
                            Ok(json!({"events":events::range(db, &query, from, to)?}))
                        }
                        (None, None) => {
                            db.read(|conn| Ok(json!({"events":events::list(conn, &query)?})))
                        }
                        _ => Err(Error::invalid(
                            "from_ms and to_ms must be supplied together",
                        )),
                    }
                }
                "todos" => db.read(|conn| Ok(json!({"todos":todos::list(conn, &decode(args)?)?}))),
                "add_event" | "propose_event" => encode(events::create(
                    db,
                    decode(args)?,
                    actor,
                    name == "propose_event",
                    zone,
                )?),
                "add_todo" | "propose_todo" => encode(todos::create(
                    db,
                    decode(args)?,
                    actor,
                    name == "propose_todo",
                    lists,
                )?),
                "event_action" => {
                    let ActionArguments {
                        id,
                        action,
                        request,
                    } = decode(args)?;
                    if action == "edit" {
                        let edit = Edit {
                            version: request.version,
                            fields: request.patch,
                        };
                        encode(events::edit(db, &id, edit, actor, zone, None)?)
                    } else {
                        encode(events::action(
                            db, &id, &action, request, actor, zone, None,
                        )?)
                    }
                }
                "todo_action" => {
                    let TodoActionArgs {
                        id,
                        action,
                        version,
                        note,
                        patch,
                        done,
                        skip,
                        date,
                        until_ms,
                    } = decode(args)?;
                    match action.as_str() {
                        "daily_done" => {
                            if skip.is_some()
                                || until_ms.is_some()
                                || !patch.is_empty()
                                || note.is_some()
                            {
                                return Err(Error::invalid(
                                    "daily_done only accepts id, action, version, done, and date",
                                ));
                            }
                            encode(todos::daily_done(
                                db,
                                &id,
                                DailyDoneRequest {
                                    version,
                                    done: done.unwrap_or(true),
                                    date,
                                },
                                zone,
                            )?)
                        }
                        "daily_skip" => {
                            if done.is_some()
                                || until_ms.is_some()
                                || !patch.is_empty()
                                || note.is_some()
                            {
                                return Err(Error::invalid(
                                    "daily_skip only accepts id, action, version, skip, and date",
                                ));
                            }
                            encode(todos::daily_skip(
                                db,
                                &id,
                                DailySkipRequest {
                                    version,
                                    skip: skip.unwrap_or(true),
                                    date,
                                },
                                zone,
                            )?)
                        }
                        "defer" => {
                            if done.is_some()
                                || skip.is_some()
                                || date.is_some()
                                || !patch.is_empty()
                                || note.is_some()
                            {
                                return Err(Error::invalid(
                                    "defer only accepts id, action, version, and until_ms",
                                ));
                            }
                            encode(todos::defer(
                                db,
                                &id,
                                DeferRequest { version, until_ms },
                            )?)
                        }
                        "edit" => {
                            if done.is_some()
                                || skip.is_some()
                                || date.is_some()
                                || until_ms.is_some()
                            {
                                return Err(Error::invalid(
                                    "done, skip, date, and until_ms are only valid for daily_done/daily_skip/defer",
                                ));
                            }
                            let version =
                                version.ok_or_else(|| Error::invalid("version is required"))?;
                            encode(todos::edit(
                                db,
                                &id,
                                Edit {
                                    version,
                                    fields: patch,
                                },
                                actor,
                                lists,
                            )?)
                        }
                        _ => {
                            if done.is_some()
                                || skip.is_some()
                                || date.is_some()
                                || until_ms.is_some()
                            {
                                return Err(Error::invalid(
                                    "done, skip, date, and until_ms are only valid for daily_done/daily_skip/defer",
                                ));
                            }
                            let version =
                                version.ok_or_else(|| Error::invalid("version is required"))?;
                            encode(todos::action(
                                db,
                                &id,
                                &action,
                                Action {
                                    version,
                                    note,
                                    patch,
                                },
                                actor,
                                lists,
                            )?)
                        }
                    }
                }
                "flow" => {
                    let FlowArgs { date } = decode(args)?;
                    let share_enabled = app.config.tokens.share.is_some();
                    encode(flow::snapshot(db, date.as_deref(), zone, share_enabled)?)
                }
                "flow_switch" => {
                    let FlowSwitchArgs {
                        mode,
                        todo_id,
                        event_id,
                        label,
                        duration_secs,
                    } = decode(args)?;
                    match mode.as_str() {
                        "working" => {
                            if duration_secs.is_some() {
                                return Err(Error::invalid(
                                    "duration_secs is only valid for resting mode",
                                ));
                            }
                            encode(flow::start(
                                db,
                                StartFlowRequest {
                                    todo_id,
                                    event_id,
                                    label,
                                },
                            )?)
                        }
                        "resting" => {
                            if todo_id.is_some() || event_id.is_some() {
                                return Err(Error::invalid(
                                    "todo_id and event_id are only valid for working mode",
                                ));
                            }
                            encode(flow::rest(
                                db,
                                RestFlowRequest {
                                    duration_secs,
                                    label,
                                },
                            )?)
                        }
                        "free" => {
                            if todo_id.is_some() || event_id.is_some() || duration_secs.is_some() {
                                return Err(Error::invalid(
                                    "free mode only accepts label",
                                ));
                            }
                            encode(flow::free(db, FreeFlowRequest { label })?)
                        }
                        _ => Err(Error::invalid("mode must be working, resting, or free")),
                    }
                }
                "time_profiles" => {
                    let _: EmptyArgs = decode(args)?;
                    db.read(|conn| encode(flow::time_profiles(conn)?))
                }
                "set_time_profiles" => {
                    let req: PutTimeProfilesRequest = decode(args)?;
                    encode(flow::put_time_profiles(db, req)?)
                }
                "settings" => {
                    let _: EmptyArgs = decode(args)?;
                    db.read(|conn| encode(settings::get(conn)?))
                }
                "update_settings" => {
                    let req: UpdateSettingsRequest = decode(args)?;
                    encode(settings::update(db, req)?)
                }
                "record_sleep" => {
                    let req: RecordSleepRequest = decode(args)?;
                    let default_source = if matches!(actor, Actor::Agent) {
                        "agent"
                    } else {
                        sleep::DEFAULT_SLEEP_SOURCE
                    };
                    let (session, _) = sleep::record(db, req, default_source)?;
                    encode(session)
                }
                "goals" => db.read(|conn| Ok(json!({"goals": goals::list(conn, &decode(args)?)?}))),
                "get_goal" => {
                    let IdArg { id } = decode(args)?;
                    db.read(|conn| encode(goals::detail(conn, &id)?))
                }
                "add_goal" => encode(goals::create(db, decode(args)?, actor)?),
                "goal_action" => {
                    let GoalActionArgs {
                        id,
                        action,
                        request,
                    } = decode(args)?;
                    if action == "edit" {
                        encode(goals::edit(
                            db,
                            &id,
                            Edit {
                                version: request.version,
                                fields: request.patch,
                            },
                        )?)
                    } else {
                        encode(goals::action(db, &id, &action, request)?)
                    }
                }
                "tracking" => {
                    db.read(|conn| Ok(json!({"items": tracking::list(conn, &decode(args)?)?})))
                }
                "get_tracking" => {
                    let TrackingDetailArgs { id, query } = decode(args)?;
                    db.read(|conn| encode(tracking::detail(conn, &id, query)?))
                }
                "add_tracking" => encode(tracking::create(db, decode(args)?, actor)?),
                "append_tracking_update" => {
                    let AppendUpdateArgs { item_id, update } = decode(args)?;
                    let (item, upd, created) = tracking::append_update(db, &item_id, update)?;
                    Ok(json!({"item": item, "update": upd, "deduplicated": !created}))
                }
                "tracking_action" => {
                    let TrackingActionArgs {
                        id,
                        action,
                        request,
                    } = decode(args)?;
                    if action == "edit" {
                        encode(tracking::edit(
                            db,
                            &id,
                            Edit {
                                version: request.version,
                                fields: request.patch,
                            },
                        )?)
                    } else {
                        encode(tracking::action(db, &id, &action, request)?)
                    }
                }
                _ => Err(Error::NotFound("tool")),
            }
        })
        .await?;
    if mutable {
        app.sync.changed();
    }
    Ok(data)
}
