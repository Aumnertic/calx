//! Calx 3.0 execution flow engine: FocusSession 24/7 stream, TimeProfile windows,
//! FixedEvent intraday gap awareness, deterministic milli-point ranking, and sanitized
//! public flow snapshots.

use crate::{
    db::{self, Db},
    error::{Error, Result},
    events::{self, Event, EventQuery, Occurrence},
    goals::clean_optional_id,
    settings::{self, FlowSettings},
    sleep::{self, SleepSession},
    time,
    todos::{self, Todo, TodoQuery},
    workdays::{self, DayStatus},
};
use jiff::{civil::Date, tz::TimeZone};
use rusqlite::{Connection, OptionalExtension, Row, Transaction, named_params, params};
use serde::{Deserialize, Serialize};
use std::{
    cmp::Reverse,
    collections::{HashSet},
};

pub const DEFAULT_REST_SECS: i64 = 300;
const MIN_REST_SECS: i64 = 60;
const MAX_REST_SECS: i64 = 7200;
const DAY_MS: i64 = 86_400_000;

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct FocusSession {
    pub id: String,
    pub kind: String,
    pub todo_id: Option<String>,
    pub event_id: Option<String>,
    pub label: String,
    pub rest_target_secs: Option<i64>,
    pub started_at_ms: i64,
    pub ended_at_ms: Option<i64>,
    pub created_at_ms: i64,
    pub updated_at_ms: i64,
}

impl FocusSession {
    pub fn row(row: &Row<'_>) -> rusqlite::Result<Self> {
        Ok(Self {
            id: row.get("id")?,
            kind: row.get("kind")?,
            todo_id: row.get("todo_id")?,
            event_id: row.get("event_id")?,
            label: row.get("label")?,
            rest_target_secs: row.get("rest_target_secs")?,
            started_at_ms: row.get("started_at_ms")?,
            ended_at_ms: row.get("ended_at_ms")?,
            created_at_ms: row.get("created_at_ms")?,
            updated_at_ms: row.get("updated_at_ms")?,
        })
    }

    pub fn view(&self, now_ms: i64) -> FocusSessionView {
        let elapsed_secs = ((self.ended_at_ms.unwrap_or(now_ms) - self.started_at_ms) / 1000).max(0);
        let (remaining_secs, overtime_secs) = if self.kind == "resting" {
            let target = self.rest_target_secs.unwrap_or(DEFAULT_REST_SECS);
            (
                Some((target - elapsed_secs).max(0)),
                Some((elapsed_secs - target).max(0)),
            )
        } else {
            (None, None)
        };
        FocusSessionView {
            id: self.id.clone(),
            kind: self.kind.clone(),
            todo_id: self.todo_id.clone(),
            event_id: self.event_id.clone(),
            label: self.label.clone(),
            rest_target_secs: self.rest_target_secs,
            started_at_ms: self.started_at_ms,
            ended_at_ms: self.ended_at_ms,
            elapsed_secs,
            remaining_secs,
            overtime_secs,
        }
    }
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct FocusSessionView {
    pub id: String,
    pub kind: String,
    pub todo_id: Option<String>,
    pub event_id: Option<String>,
    pub label: String,
    pub rest_target_secs: Option<i64>,
    pub started_at_ms: i64,
    pub ended_at_ms: Option<i64>,
    pub elapsed_secs: i64,
    pub remaining_secs: Option<i64>,
    pub overtime_secs: Option<i64>,
}

#[derive(Clone, Debug, Serialize)]
pub struct FlowSwitchResponse {
    pub session: FocusSessionView,
    pub closed_session: Option<FocusSessionView>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct StartFlowRequest {
    pub todo_id: Option<String>,
    pub event_id: Option<String>,
    pub label: Option<String>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct RestFlowRequest {
    pub duration_secs: Option<i64>,
    pub label: Option<String>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct FreeFlowRequest {
    pub label: Option<String>,
}

#[derive(Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct EditSessionRequest {
    pub started_at_ms: Option<i64>,
    pub ended_at_ms: Option<i64>,
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct TimeProfile {
    pub id: String,
    pub day_type: String,
    pub name: String,
    pub start_min: i32,
    pub end_min: i32,
    pub w_important: f64,
    pub w_urgent: f64,
    pub w_size_short: f64,
    pub w_size_medium: f64,
    pub w_size_long: f64,
    pub w_diff_easy: f64,
    pub w_diff_hard: f64,
    pub sort_order: i32,
    pub updated_at_ms: i64,
}

impl TimeProfile {
    pub fn row(row: &Row<'_>) -> rusqlite::Result<Self> {
        Ok(Self {
            id: row.get("id")?,
            day_type: row.get("day_type")?,
            name: row.get("name")?,
            start_min: row.get("start_min")?,
            end_min: row.get("end_min")?,
            w_important: row.get("w_important")?,
            w_urgent: row.get("w_urgent")?,
            w_size_short: row.get("w_size_short")?,
            w_size_medium: row.get("w_size_medium")?,
            w_size_long: row.get("w_size_long")?,
            w_diff_easy: row.get("w_diff_easy")?,
            w_diff_hard: row.get("w_diff_hard")?,
            sort_order: row.get("sort_order")?,
            updated_at_ms: row.get("updated_at_ms")?,
        })
    }

    pub fn to_active(&self) -> ActiveTimeProfile {
        ActiveTimeProfile {
            id: self.id.clone(),
            day_type: self.day_type.clone(),
            name: self.name.clone(),
            start_min: self.start_min,
            end_min: self.end_min,
            w_important: self.w_important,
            w_urgent: self.w_urgent,
            w_size_short: self.w_size_short,
            w_size_medium: self.w_size_medium,
            w_size_long: self.w_size_long,
            w_diff_easy: self.w_diff_easy,
            w_diff_hard: self.w_diff_hard,
            is_fallback: false,
        }
    }
}

#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
pub struct ActiveTimeProfile {
    pub id: String,
    pub day_type: String,
    pub name: String,
    pub start_min: i32,
    pub end_min: i32,
    pub w_important: f64,
    pub w_urgent: f64,
    pub w_size_short: f64,
    pub w_size_medium: f64,
    pub w_size_long: f64,
    pub w_diff_easy: f64,
    pub w_diff_hard: f64,
    pub is_fallback: bool,
}

pub fn fallback_profile(day_type: &str, start_min: i32, end_min: i32) -> ActiveTimeProfile {
    ActiveTimeProfile {
        id: "fallback-free".into(),
        day_type: day_type.into(),
        name: "自由时间".into(),
        start_min,
        end_min,
        w_important: 1.0,
        w_urgent: 1.4,
        w_size_short: 0.4,
        w_size_medium: 0.1,
        w_size_long: -0.2,
        w_diff_easy: 0.4,
        w_diff_hard: -0.3,
        is_fallback: true,
    }
}

#[derive(Clone, Debug, Serialize)]
pub struct TimeProfilesResponse {
    pub workday: Vec<TimeProfile>,
    pub off_day: Vec<TimeProfile>,
    pub fallback: ActiveTimeProfile,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct PutTimeProfilesRequest {
    pub day_type: String,
    pub profiles: Vec<TimeProfileInput>,
}

#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct TimeProfileInput {
    #[serde(default)]
    pub id: Option<String>,
    pub name: String,
    pub start_min: i32,
    pub end_min: i32,
    pub w_important: f64,
    pub w_urgent: f64,
    pub w_size_short: f64,
    pub w_size_medium: f64,
    pub w_size_long: f64,
    pub w_diff_easy: f64,
    pub w_diff_hard: f64,
}

#[derive(Clone, Debug, Serialize)]
pub struct NextTimeWindow {
    pub id: String,
    pub name: String,
    pub start_min: i32,
    pub end_min: i32,
    pub starts_in_mins: i32,
}

#[derive(Clone, Debug, Serialize)]
pub struct SoftNudge {
    pub window_changed_since_session_start: bool,
    pub previous_profile_name: Option<String>,
    pub current_profile_name: String,
    pub message: Option<String>,
    pub next_window: Option<NextTimeWindow>,
}

#[derive(Clone, Debug, Serialize)]
pub struct NextFixedEvent {
    pub occurrence: Occurrence,
    pub starts_in_mins: i64,
}

#[derive(Clone, Debug, Serialize)]
pub struct RankedTodo {
    pub todo: Todo,
    pub score: f64,
    pub effective_urgent: bool,
    pub due_escalated: bool,
    pub is_overdue: bool,
    pub due_within_24h: bool,
    pub is_unstarted_today_habit: bool,
    pub reasons: Vec<String>,
    pub reason: String,
}

#[derive(Clone, Debug, Default, Serialize)]
pub struct PendingProposals {
    pub events: Vec<Event>,
    pub todos: Vec<Todo>,
}

#[derive(Clone, Debug, Serialize)]
pub struct FlowSnapshot {
    pub now_ms: i64,
    pub date: String,
    pub timezone: String,
    pub day_status: DayStatus,
    pub current_session: Option<FocusSessionView>,
    pub active_profile: ActiveTimeProfile,
    pub soft_nudge: SoftNudge,
    pub active_event: Option<Occurrence>,
    pub next_fixed_event: Option<NextFixedEvent>,
    pub gap_mins: Option<i64>,
    pub top3: Vec<RankedTodo>,
    pub rest: Vec<RankedTodo>,
    pub completed_today: Vec<Todo>,
    pub skipped_today: Vec<Todo>,
    pub deferred: Vec<Todo>,
    pub today_events: Vec<Occurrence>,
    pub today_sessions: Vec<FocusSessionView>,
    pub today_sleep: Vec<SleepSession>,
    pub settings: FlowSettings,
    pub pending_proposals: PendingProposals,
    pub share_enabled: bool,
}

#[derive(Clone, Debug, Serialize)]
pub struct PublicFlowSnapshot {
    pub read_only: bool,
    pub now_ms: i64,
    pub date: String,
    pub timezone: String,
    pub day_status: DayStatus,
    pub current_session: Option<FocusSessionView>,
    pub active_profile: ActiveTimeProfile,
    pub soft_nudge: SoftNudge,
    pub active_event: Option<Occurrence>,
    pub next_fixed_event: Option<NextFixedEvent>,
    pub gap_mins: Option<i64>,
    pub top3: Vec<RankedTodo>,
    pub rest: Vec<RankedTodo>,
    pub completed_today: Vec<Todo>,
    pub skipped_today: Vec<Todo>,
    pub deferred: Vec<Todo>,
    pub today_events: Vec<Occurrence>,
    pub today_sessions: Vec<FocusSessionView>,
    pub today_sleep: Vec<SleepSession>,
    pub pending_proposals: PendingProposals,
}

impl PublicFlowSnapshot {
    pub fn from_flow(snapshot: FlowSnapshot) -> Self {
        let sanitize_todo = |mut todo: Todo| -> Todo {
            todo.fields.notes.clear();
            todo.fields.inferred_fields.clear();
            todo.source_ref = None;
            todo.external_id = None;
            todo
        };
        let sanitize_ranked = |mut item: RankedTodo| -> RankedTodo {
            item.todo = sanitize_todo(item.todo);
            item
        };
        let sanitize_occurrence = |mut occ: Occurrence| -> Occurrence {
            occ.event.fields.description.clear();
            occ.event.source_ref = None;
            occ.event.external_id = None;
            occ
        };
        let sanitize_sleep = |mut session: SleepSession| -> SleepSession {
            session.external_id = None;
            session
        };
        Self {
            read_only: true,
            now_ms: snapshot.now_ms,
            date: snapshot.date,
            timezone: snapshot.timezone,
            day_status: snapshot.day_status,
            current_session: snapshot.current_session,
            active_profile: snapshot.active_profile,
            soft_nudge: snapshot.soft_nudge,
            active_event: snapshot.active_event.map(sanitize_occurrence),
            next_fixed_event: snapshot.next_fixed_event.map(|mut next| {
                next.occurrence = sanitize_occurrence(next.occurrence);
                next
            }),
            gap_mins: snapshot.gap_mins,
            top3: snapshot.top3.into_iter().map(sanitize_ranked).collect(),
            rest: snapshot.rest.into_iter().map(sanitize_ranked).collect(),
            completed_today: snapshot
                .completed_today
                .into_iter()
                .map(sanitize_todo)
                .collect(),
            skipped_today: snapshot
                .skipped_today
                .into_iter()
                .map(sanitize_todo)
                .collect(),
            deferred: snapshot
                .deferred
                .into_iter()
                .map(sanitize_todo)
                .collect(),
            today_events: snapshot
                .today_events
                .into_iter()
                .map(sanitize_occurrence)
                .collect(),
            today_sessions: snapshot.today_sessions,
            today_sleep: snapshot
                .today_sleep
                .into_iter()
                .map(sanitize_sleep)
                .collect(),
            pending_proposals: PendingProposals::default(),
        }
    }
}

pub fn changed_sessions_since(conn: &Connection, since: i64) -> Result<Vec<FocusSession>> {
    Ok(conn
        .prepare_cached(
            "SELECT * FROM focus_sessions WHERE updated_at_ms > ?1 ORDER BY updated_at_ms, id",
        )?
        .query_map([since], FocusSession::row)?
        .collect::<rusqlite::Result<_>>()?)
}

pub fn changed_profiles_since(conn: &Connection, since: i64) -> Result<Vec<TimeProfile>> {
    Ok(conn
        .prepare_cached(
            "SELECT * FROM time_profiles WHERE updated_at_ms > ?1 ORDER BY updated_at_ms, id",
        )?
        .query_map([since], TimeProfile::row)?
        .collect::<rusqlite::Result<_>>()?)
}

fn load_open_session(conn: &Connection) -> Result<Option<FocusSession>> {
    Ok(conn
        .prepare_cached("SELECT * FROM focus_sessions WHERE ended_at_ms IS NULL")?
        .query_row([], FocusSession::row)
        .optional()?)
}

fn load_sessions_in_window(
    conn: &Connection,
    from_ms: i64,
    to_ms: i64,
) -> Result<Vec<FocusSession>> {
    Ok(conn
        .prepare_cached(
            "SELECT * FROM focus_sessions
             WHERE started_at_ms < ?2
               AND (ended_at_ms IS NULL OR ended_at_ms > ?1 OR (started_at_ms >= ?1 AND ended_at_ms >= ?1))
             ORDER BY started_at_ms ASC, id ASC",
        )?
        .query_map(params![from_ms, to_ms], FocusSession::row)?
        .collect::<rusqlite::Result<_>>()?)
}

fn insert_session_tx(tx: &Transaction<'_>, session: &FocusSession) -> Result<()> {
    tx.prepare_cached(
        "INSERT INTO focus_sessions(
            id, kind, todo_id, event_id, label, rest_target_secs,
            started_at_ms, ended_at_ms, created_at_ms, updated_at_ms
         ) VALUES (
            :id, :kind, :todo_id, :event_id, :label, :rest_target_secs,
            :started_at_ms, :ended_at_ms, :created_at_ms, :updated_at_ms
         )",
    )?
    .execute(named_params! {
        ":id": session.id,
        ":kind": session.kind,
        ":todo_id": session.todo_id,
        ":event_id": session.event_id,
        ":label": session.label,
        ":rest_target_secs": session.rest_target_secs,
        ":started_at_ms": session.started_at_ms,
        ":ended_at_ms": session.ended_at_ms,
        ":created_at_ms": session.created_at_ms,
        ":updated_at_ms": session.updated_at_ms,
    })?;
    Ok(())
}

fn switch_tx(
    tx: &Transaction<'_>,
    kind: &str,
    todo_id: Option<String>,
    event_id: Option<String>,
    label: String,
    rest_target_secs: Option<i64>,
) -> Result<FlowSwitchResponse> {
    let now = db::change_time(tx)?;
    let (closed_session, started_at_ms) = if let Some(mut open) = load_open_session(tx)? {
        let ended = open.started_at_ms.max(now);
        tx.prepare_cached(
            "UPDATE focus_sessions SET ended_at_ms = ?1, updated_at_ms = ?2 WHERE id = ?3",
        )?
        .execute(params![ended, now, open.id])?;
        open.ended_at_ms = Some(ended);
        open.updated_at_ms = now;
        (Some(open.view(now)), ended)
    } else {
        (None, now)
    };

    let session = FocusSession {
        id: db::new_id(),
        kind: kind.into(),
        todo_id,
        event_id,
        label,
        rest_target_secs,
        started_at_ms,
        ended_at_ms: None,
        created_at_ms: now,
        updated_at_ms: now,
    };
    insert_session_tx(tx, &session)?;
    Ok(FlowSwitchResponse {
        session: session.view(now),
        closed_session,
    })
}

fn close_open_to_free_tx(tx: &Transaction<'_>, open: &FocusSession, now: i64) -> Result<()> {
    let ended = open.started_at_ms.max(now);
    tx.prepare_cached(
        "UPDATE focus_sessions SET ended_at_ms = ?1, updated_at_ms = ?2 WHERE id = ?3",
    )?
    .execute(params![ended, now, open.id])?;

    let free_session = FocusSession {
        id: db::new_id(),
        kind: "free".into(),
        todo_id: None,
        event_id: None,
        label: "自由时间".into(),
        rest_target_secs: None,
        started_at_ms: ended,
        ended_at_ms: None,
        created_at_ms: now,
        updated_at_ms: now,
    };
    insert_session_tx(tx, &free_session)?;
    Ok(())
}

/// If an open `working` FocusSession references `todo_id`, close it at `now`
/// and immediately open a `free` session inside the caller's transaction.
pub fn close_working_for_todo_tx(tx: &Transaction<'_>, todo_id: &str, now: i64) -> Result<()> {
    let Some(open) = load_open_session(tx)? else {
        return Ok(());
    };
    if open.kind != "working" || open.todo_id.as_deref() != Some(todo_id) {
        return Ok(());
    }
    close_open_to_free_tx(tx, &open, now)
}

/// If an open `working` FocusSession references `event_id`, close it at `now`
/// and immediately open a `free` session inside the caller's transaction.
pub fn close_working_for_event_tx(tx: &Transaction<'_>, event_id: &str, now: i64) -> Result<()> {
    let Some(open) = load_open_session(tx)? else {
        return Ok(());
    };
    if open.kind != "working" || open.event_id.as_deref() != Some(event_id) {
        return Ok(());
    }
    close_open_to_free_tx(tx, &open, now)
}

/// If an open `working` FocusSession references `todo_id` and its label still matches `old_title`,
/// keep the label synchronized with `new_title` inside the caller's transaction.
pub fn sync_working_label_for_todo_tx(
    tx: &Transaction<'_>,
    todo_id: &str,
    old_title: &str,
    new_title: &str,
    now: i64,
) -> Result<()> {
    if old_title == new_title {
        return Ok(());
    }
    let Some(open) = load_open_session(tx)? else {
        return Ok(());
    };
    if open.kind != "working" || open.todo_id.as_deref() != Some(todo_id) || open.label != old_title
    {
        return Ok(());
    }
    tx.prepare_cached("UPDATE focus_sessions SET label = ?1, updated_at_ms = ?2 WHERE id = ?3")?
        .execute(params![new_title, now, open.id])?;
    Ok(())
}

/// If an open `working` FocusSession references `event_id` and its label still matches `old_title`,
/// keep the label synchronized with `new_title` inside the caller's transaction.
pub fn sync_working_label_for_event_tx(
    tx: &Transaction<'_>,
    event_id: &str,
    old_title: &str,
    new_title: &str,
    now: i64,
) -> Result<()> {
    if old_title == new_title {
        return Ok(());
    }
    let Some(open) = load_open_session(tx)? else {
        return Ok(());
    };
    if open.kind != "working"
        || open.event_id.as_deref() != Some(event_id)
        || open.label != old_title
    {
        return Ok(());
    }
    tx.prepare_cached("UPDATE focus_sessions SET label = ?1, updated_at_ms = ?2 WHERE id = ?3")?
        .execute(params![new_title, now, open.id])?;
    Ok(())
}

pub fn start(db: &Db, request: StartFlowRequest) -> Result<FlowSwitchResponse> {
    let todo_id = clean_optional_id(request.todo_id);
    let event_id = clean_optional_id(request.event_id);
    if todo_id.is_some() && event_id.is_some() {
        return Err(Error::invalid(
            "todo_id and event_id are mutually exclusive",
        ));
    }
    let explicit_label = request
        .label
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned);

    db.write(|tx| {
        let mut fallback_label = None::<String>;
        if let Some(tid) = todo_id.as_deref() {
            let mut todo = Todo::get(tx, tid)?;
            if todo.status != "todo" {
                return Err(Error::conflict(format!(
                    "cannot start focus on a {} todo",
                    todo.status
                )));
            }
            fallback_label = Some(todo.fields.title.clone());
            // Starting focus on a deferred item pulls it back to active immediately.
            if todo.fields.deferred_until_ms.is_some() {
                todo.fields.deferred_until_ms = None;
                todo.advance(tx)?;
                todo.save(tx)?;
            }
        }
        if let Some(eid) = event_id.as_deref() {
            let event = Event::get(tx, eid)?;
            if event.status != "confirmed" {
                return Err(Error::conflict(format!(
                    "cannot start focus on a {} event",
                    event.status
                )));
            }
            fallback_label = Some(event.fields.title);
        }
        let label = explicit_label
            .or(fallback_label)
            .unwrap_or_else(|| "专注".into());
        switch_tx(tx, "working", todo_id, event_id, label, None)
    })
}

pub fn rest(db: &Db, request: RestFlowRequest) -> Result<FlowSwitchResponse> {
    let duration = request.duration_secs.unwrap_or(DEFAULT_REST_SECS);
    if !(MIN_REST_SECS..=MAX_REST_SECS).contains(&duration) {
        return Err(Error::invalid(format!(
            "duration_secs must be between {MIN_REST_SECS} and {MAX_REST_SECS}"
        )));
    }
    let label = request
        .label
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or("休息")
        .to_owned();
    db.write(|tx| switch_tx(tx, "resting", None, None, label, Some(duration)))
}

pub fn free(db: &Db, request: FreeFlowRequest) -> Result<FlowSwitchResponse> {
    let label = request
        .label
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or("自由时间")
        .to_owned();
    db.write(|tx| switch_tx(tx, "free", None, None, label, None))
}

/// Edit the start/end bounds of a FocusSession while strictly preserving the 24/7
/// contiguous Reality stream invariant in a single transaction.
pub fn edit_session_bounds(
    db: &Db,
    id: &str,
    request: EditSessionRequest,
) -> Result<FocusSessionView> {
    let id = id.trim();
    if id.is_empty() {
        return Err(Error::NotFound("focus_session"));
    }
    if request.started_at_ms.is_none() && request.ended_at_ms.is_none() {
        return Err(Error::invalid("started_at_ms or ended_at_ms is required"));
    }
    if let Some(ts) = request.started_at_ms {
        time::timestamp(ts)?;
    }
    if let Some(ts) = request.ended_at_ms {
        time::timestamp(ts)?;
    }

    db.write(|tx| {
        let now = db::change_time(tx)?;
        let mut s = tx
            .prepare_cached("SELECT * FROM focus_sessions WHERE id = ?1")?
            .query_row([id], FocusSession::row)
            .optional()?
            .ok_or(Error::NotFound("focus_session"))?;

        let (new_start, new_end_opt) = match s.ended_at_ms {
            None => {
                if request.ended_at_ms.is_some() {
                    return Err(Error::invalid("cannot set ended_at_ms on an open session"));
                }
                let start = request.started_at_ms.unwrap_or(s.started_at_ms);
                if start > now {
                    return Err(Error::invalid("开始时间不能晚于当前时间"));
                }
                (start, None)
            }
            Some(old_end) => {
                let start = request.started_at_ms.unwrap_or(s.started_at_ms);
                let end = request.ended_at_ms.unwrap_or(old_end);
                if start >= end {
                    return Err(Error::invalid("开始时间必须早于结束时间"));
                }
                if end > now {
                    return Err(Error::invalid("结束时间不能晚于当前时间"));
                }
                (start, Some(end))
            }
        };

        let prev = tx
            .prepare_cached(
                "SELECT * FROM focus_sessions
                 WHERE id <> ?1
                   AND ended_at_ms IS NOT NULL
                   AND ended_at_ms <= ?2
                   AND started_at_ms <= ?2
                   AND NOT (started_at_ms = ?2 AND ended_at_ms = ?2 AND id >= ?1)
                 ORDER BY ended_at_ms DESC, started_at_ms DESC, id DESC
                 LIMIT 1",
            )?
            .query_row(params![&s.id, s.started_at_ms], FocusSession::row)
            .optional()?;

        let next = if let Some(old_end) = s.ended_at_ms {
            tx.prepare_cached(
                "SELECT * FROM focus_sessions
                 WHERE id <> ?1
                   AND started_at_ms >= ?2
                   AND (ended_at_ms IS NULL OR ended_at_ms >= ?2)
                   AND NOT (started_at_ms = ?2 AND ended_at_ms = ?2 AND id <= ?1)
                 ORDER BY started_at_ms ASC,
                          CASE WHEN ended_at_ms IS NULL THEN 1 ELSE 0 END ASC,
                          ended_at_ms ASC,
                          id ASC
                 LIMIT 1",
            )?
            .query_row(params![&s.id, old_end], FocusSession::row)
            .optional()?
        } else {
            None
        };

        // Adjust immediately preceding session boundary when start moves.
        if new_start != s.started_at_ms
            && let Some(prev) = prev
        {
            if new_start < s.started_at_ms {
                if new_start < prev.started_at_ms {
                    return Err(Error::invalid("开始时间不能早于上一段记录的开始时间"));
                }
                if new_start == prev.started_at_ms {
                    if prev.kind == "free" {
                        tx.prepare_cached("DELETE FROM focus_sessions WHERE id = ?1")?
                            .execute([&prev.id])?;
                    } else {
                        return Err(Error::invalid("开始时间不能覆盖上一段专注或休息记录"));
                    }
                } else if prev.ended_at_ms.is_some_and(|e| e > new_start) {
                    tx.prepare_cached(
                        "UPDATE focus_sessions
                         SET ended_at_ms = ?1, updated_at_ms = ?2
                         WHERE id = ?3",
                    )?
                    .execute(params![new_start, now, prev.id])?;
                }
            } else if prev.kind == "free" {
                tx.prepare_cached(
                    "UPDATE focus_sessions
                     SET ended_at_ms = ?1, updated_at_ms = ?2
                     WHERE id = ?3",
                )?
                .execute(params![new_start, now, prev.id])?;
            } else {
                let filler = FocusSession {
                    id: db::new_id(),
                    kind: "free".into(),
                    todo_id: None,
                    event_id: None,
                    label: "自由时间".into(),
                    rest_target_secs: None,
                    started_at_ms: s.started_at_ms,
                    ended_at_ms: Some(new_start),
                    created_at_ms: now,
                    updated_at_ms: now,
                };
                insert_session_tx(tx, &filler)?;
            }
        }

        // Adjust immediately following session boundary when closed end moves.
        if let (Some(old_end), Some(new_end)) = (s.ended_at_ms, new_end_opt)
            && new_end != old_end
            && let Some(next) = next
        {
            if new_end > old_end {
                let next_limit = next.ended_at_ms.unwrap_or(now);
                if new_end > next_limit {
                    return Err(Error::invalid("结束时间不能晚于下一段记录的结束时间"));
                }
                if new_end == next_limit {
                    if next.kind == "free" && next.ended_at_ms.is_some() {
                        tx.prepare_cached("DELETE FROM focus_sessions WHERE id = ?1")?
                            .execute([&next.id])?;
                    } else {
                        return Err(Error::invalid("结束时间不能覆盖下一段记录"));
                    }
                } else if next.started_at_ms < new_end {
                    tx.prepare_cached(
                        "UPDATE focus_sessions
                         SET started_at_ms = ?1, updated_at_ms = ?2
                         WHERE id = ?3",
                    )?
                    .execute(params![new_end, now, next.id])?;
                }
            } else if next.kind == "free" {
                tx.prepare_cached(
                    "UPDATE focus_sessions
                     SET started_at_ms = ?1, updated_at_ms = ?2
                     WHERE id = ?3",
                )?
                .execute(params![new_end, now, next.id])?;
            } else {
                let filler = FocusSession {
                    id: db::new_id(),
                    kind: "free".into(),
                    todo_id: None,
                    event_id: None,
                    label: "自由时间".into(),
                    rest_target_secs: None,
                    started_at_ms: new_end,
                    ended_at_ms: Some(old_end),
                    created_at_ms: now,
                    updated_at_ms: now,
                };
                insert_session_tx(tx, &filler)?;
            }
        }

        tx.prepare_cached(
            "UPDATE focus_sessions
             SET started_at_ms = ?1, ended_at_ms = ?2, updated_at_ms = ?3
             WHERE id = ?4",
        )?
        .execute(params![new_start, new_end_opt, now, s.id])?;

        s.started_at_ms = new_start;
        s.ended_at_ms = new_end_opt;
        s.updated_at_ms = now;
        Ok(s.view(now))
    })
}

/// Idempotently ensure the 24/7 FocusSession stream has an open session.
/// If no open row (`ended_at_ms IS NULL`) exists, inserts an open `free` session
/// starting contiguously from the latest closed session's `ended_at_ms` (or `now` if empty).
pub fn ensure_open_session(db: &Db) -> Result<FocusSession> {
    db.write(|tx| {
        if let Some(open) = load_open_session(tx)? {
            return Ok(open);
        }
        let now = db::change_time(tx)?;
        let last_end: Option<i64> = tx.query_row(
            "SELECT MAX(ended_at_ms) FROM focus_sessions WHERE ended_at_ms IS NOT NULL",
            [],
            |r| r.get(0),
        )?;
        let started_at_ms = last_end.unwrap_or(now);
        let session = FocusSession {
            id: db::new_id(),
            kind: "free".into(),
            todo_id: None,
            event_id: None,
            label: "自由时间".into(),
            rest_target_secs: None,
            started_at_ms,
            ended_at_ms: None,
            created_at_ms: now,
            updated_at_ms: now,
        };
        insert_session_tx(tx, &session)?;
        Ok(session)
    })
}

fn load_profiles_by_day_type(conn: &Connection, day_type: &str) -> Result<Vec<TimeProfile>> {
    Ok(conn
        .prepare_cached(
            "SELECT * FROM time_profiles WHERE day_type = ?1 ORDER BY start_min ASC, id ASC",
        )?
        .query_map([day_type], TimeProfile::row)?
        .collect::<rusqlite::Result<_>>()?)
}

pub fn time_profiles(conn: &Connection) -> Result<TimeProfilesResponse> {
    Ok(TimeProfilesResponse {
        workday: load_profiles_by_day_type(conn, "workday")?,
        off_day: load_profiles_by_day_type(conn, "off_day")?,
        fallback: fallback_profile("workday", 0, 1440),
    })
}

pub fn put_time_profiles(
    db: &Db,
    request: PutTimeProfilesRequest,
) -> Result<TimeProfilesResponse> {
    if !matches!(request.day_type.as_str(), "workday" | "off_day") {
        return Err(Error::invalid("day_type must be workday or off_day"));
    }
    if request.profiles.len() > 24 {
        return Err(Error::invalid("at most 24 time profiles are allowed"));
    }

    struct CleanProfile {
        id: String,
        name: String,
        start_min: i32,
        end_min: i32,
        w_important: f64,
        w_urgent: f64,
        w_size_short: f64,
        w_size_medium: f64,
        w_size_long: f64,
        w_diff_easy: f64,
        w_diff_hard: f64,
    }

    let mut seen_ids = HashSet::new();
    let mut cleaned = Vec::with_capacity(request.profiles.len());
    for item in request.profiles {
        let name = item.name.trim().to_owned();
        if name.is_empty() || name.chars().count() > 64 {
            return Err(Error::invalid(
                "time profile name must be 1..=64 characters",
            ));
        }
        if item.start_min < 0 || item.end_min > 1440 || item.start_min >= item.end_min {
            return Err(Error::invalid(
                "time profile requires 0 <= start_min < end_min <= 1440",
            ));
        }
        let weights = [
            item.w_important,
            item.w_urgent,
            item.w_size_short,
            item.w_size_medium,
            item.w_size_long,
            item.w_diff_easy,
            item.w_diff_hard,
        ];
        if !weights
            .iter()
            .all(|w| w.is_finite() && (-10.0..=10.0).contains(w))
        {
            return Err(Error::invalid(
                "time profile weights must be finite numbers in -10.0..=10.0",
            ));
        }
        let id = clean_optional_id(item.id).unwrap_or_else(db::new_id);
        if !seen_ids.insert(id.clone()) {
            return Err(Error::invalid("duplicate time profile id"));
        }
        cleaned.push(CleanProfile {
            id,
            name,
            start_min: item.start_min,
            end_min: item.end_min,
            w_important: item.w_important,
            w_urgent: item.w_urgent,
            w_size_short: item.w_size_short,
            w_size_medium: item.w_size_medium,
            w_size_long: item.w_size_long,
            w_diff_easy: item.w_diff_easy,
            w_diff_hard: item.w_diff_hard,
        });
    }

    cleaned.sort_by(|a, b| (a.start_min, a.end_min, &a.id).cmp(&(b.start_min, b.end_min, &b.id)));
    for pair in cleaned.windows(2) {
        if pair[0].end_min > pair[1].start_min {
            return Err(Error::invalid("time profile windows must not overlap"));
        }
    }

    let day_type = request.day_type;
    db.write(|tx| {
        let now = db::change_time(tx)?;
        for p in &cleaned {
            let clash: bool = tx.query_row(
                "SELECT EXISTS(SELECT 1 FROM time_profiles WHERE id = ?1 AND day_type <> ?2)",
                params![p.id, day_type],
                |row| row.get(0),
            )?;
            if clash {
                return Err(Error::invalid(format!(
                    "time profile id {:?} already belongs to the other day_type",
                    p.id
                )));
            }
        }
        tx.execute("DELETE FROM time_profiles WHERE day_type = ?1", [&day_type])?;
        let mut insert = tx.prepare_cached(
            "INSERT INTO time_profiles (
                id, day_type, name, start_min, end_min,
                w_important, w_urgent, w_size_short, w_size_medium, w_size_long,
                w_diff_easy, w_diff_hard, sort_order, updated_at_ms
             ) VALUES (
                :id, :day_type, :name, :start_min, :end_min,
                :w_important, :w_urgent, :w_size_short, :w_size_medium, :w_size_long,
                :w_diff_easy, :w_diff_hard, :sort_order, :updated_at_ms
             )",
        )?;
        for (idx, p) in cleaned.iter().enumerate() {
            insert.execute(named_params! {
                ":id": p.id,
                ":day_type": day_type,
                ":name": p.name,
                ":start_min": p.start_min,
                ":end_min": p.end_min,
                ":w_important": p.w_important,
                ":w_urgent": p.w_urgent,
                ":w_size_short": p.w_size_short,
                ":w_size_medium": p.w_size_medium,
                ":w_size_long": p.w_size_long,
                ":w_diff_easy": p.w_diff_easy,
                ":w_diff_hard": p.w_diff_hard,
                ":sort_order": (idx + 1) as i32,
                ":updated_at_ms": now,
            })?;
        }
        time_profiles(tx)
    })
}

pub fn resolve_profile(
    profiles: &[TimeProfile],
    day_type: &str,
    local_min: i32,
) -> ActiveTimeProfile {
    if let Some(found) = profiles
        .iter()
        .find(|p| p.start_min <= local_min && local_min < p.end_min)
    {
        return found.to_active();
    }
    let gap_start = profiles
        .iter()
        .filter(|p| p.end_min <= local_min)
        .map(|p| p.end_min)
        .max()
        .unwrap_or(0);
    let gap_end = profiles
        .iter()
        .filter(|p| p.start_min > local_min)
        .map(|p| p.start_min)
        .min()
        .unwrap_or(1440);
    fallback_profile(day_type, gap_start, gap_end)
}

pub fn repeat_matches_date(rule: &str, date: Date, is_off_day: bool) -> bool {
    let iso_day = date.weekday().to_monday_one_offset();
    match rule {
        "daily" => true,
        "weekdays" => (1..=5).contains(&iso_day),
        "weekends" => (6..=7).contains(&iso_day),
        "workdays" => !is_off_day,
        "offdays" => is_off_day,
        other => serde_json::from_str::<Vec<i8>>(other)
            .map(|days| days.contains(&iso_day))
            .unwrap_or(false),
    }
}

pub fn snapshot(
    db: &Db,
    date: Option<&str>,
    timezone: &str,
    share_enabled: bool,
) -> Result<FlowSnapshot> {
    snapshot_at(db, db::now_ms(), date, timezone, share_enabled)
}

pub fn snapshot_at(
    db: &Db,
    now_ms: i64,
    date: Option<&str>,
    timezone: &str,
    share_enabled: bool,
) -> Result<FlowSnapshot> {
    let zone = time::zone(timezone)?;
    let local_now = time::timestamp(now_ms)?.to_zoned(zone.clone());
    let target_date = match date {
        Some(raw) => time::date(raw)?,
        None => local_now.date(),
    };
    let date_str = target_date.to_string();
    let local_min = i32::from(local_now.hour()) * 60 + i32::from(local_now.minute());

    let day_start_ms = time::midnight(target_date, &zone)?;
    let day_end_ms = time::midnight(target_date.tomorrow().map_err(Error::invalid)?, &zone)?;

    // Expand confirmed events for the target civil day.
    let today_events = events::range(db, &EventQuery::default(), day_start_ms, day_end_ms)?;

    let (
        day_status,
        current_session_raw,
        today_sessions_raw,
        today_sleep,
        flow_settings,
        active_profile,
        soft_nudge,
        active_todos,
        completed_oneoffs,
        pending_proposals,
    ) = db.read(|conn| {
        let day_status = workdays::day_status(conn, &date_str)?;
        let active_day_type = if day_status.is_off_day {
            "off_day"
        } else {
            "workday"
        };
        let day_profiles = load_profiles_by_day_type(conn, active_day_type)?;
        let active_profile = resolve_profile(&day_profiles, active_day_type, local_min);

        let next_window = day_profiles
            .iter()
            .find(|p| p.start_min > local_min)
            .map(|p| NextTimeWindow {
                id: p.id.clone(),
                name: p.name.clone(),
                start_min: p.start_min,
                end_min: p.end_min,
                starts_in_mins: p.start_min - local_min,
            });

        let current_session_raw = load_open_session(conn)?;
        let soft_nudge = compute_soft_nudge(
            conn,
            current_session_raw.as_ref(),
            &date_str,
            &active_profile,
            next_window,
            &zone,
        )?;

        let today_sessions_raw = load_sessions_in_window(conn, day_start_ms, day_end_ms)?;
        let today_sleep = sleep::list_in_window(conn, day_start_ms, day_end_ms)?;
        let flow_settings = settings::get(conn)?;

        let active_todos = conn
            .prepare_cached("SELECT * FROM todos WHERE status = 'todo'")?
            .query_map([], Todo::row)?
            .collect::<rusqlite::Result<Vec<Todo>>>()?;

        let completed_oneoffs = conn
            .prepare_cached(
                "SELECT * FROM todos
                 WHERE status = 'done'
                   AND repeat_rule IS NULL
                   AND completed_at_ms >= ?1
                   AND completed_at_ms < ?2",
            )?
            .query_map(params![day_start_ms, day_end_ms], Todo::row)?
            .collect::<rusqlite::Result<Vec<Todo>>>()?;

        let pending_events = events::list(
            conn,
            &EventQuery {
                status: Some("tentative".into()),
                ..EventQuery::default()
            },
        )?;
        let pending_todos = todos::list(
            conn,
            &TodoQuery {
                status: Some("tentative".into()),
                ..TodoQuery::default()
            },
        )?;

        Ok((
            day_status,
            current_session_raw,
            today_sessions_raw,
            today_sleep,
            flow_settings,
            active_profile,
            soft_nudge,
            active_todos,
            completed_oneoffs,
            PendingProposals {
                events: pending_events,
                todos: pending_todos,
            },
        ))
    })?;

    let current_session = current_session_raw.as_ref().map(|s| s.view(now_ms));
    let today_sessions: Vec<FocusSessionView> =
        today_sessions_raw.iter().map(|s| s.view(now_ms)).collect();

    // Intraday walls: confirmed non-all-day span events with end > start.
    let mut walls: Vec<&Occurrence> = today_events
        .iter()
        .filter(|occ| {
            let f = &occ.event.fields;
            !f.all_day && f.event_kind == "span" && f.end() > f.start()
        })
        .collect();
    walls.sort_by(|a, b| {
        (a.event.fields.start(), &a.occurrence_id)
            .cmp(&(b.event.fields.start(), &b.occurrence_id))
    });

    let active_event = walls
        .iter()
        .find(|occ| occ.event.fields.start() <= now_ms && occ.event.fields.end() > now_ms)
        .map(|occ| (*occ).clone());
    let next_fixed_event = walls
        .iter()
        .find(|occ| occ.event.fields.start() > now_ms)
        .map(|occ| NextFixedEvent {
            starts_in_mins: ((occ.event.fields.start() - now_ms) / time::MINUTE_MS).max(0),
            occurrence: (*occ).clone(),
        });

    let gap_mins = if active_event.is_some() {
        Some(0)
    } else {
        next_fixed_event.as_ref().map(|next| next.starts_in_mins)
    };

    let worked_today_todo_ids: HashSet<String> = today_sessions_raw
        .iter()
        .filter(|s| s.kind == "working")
        .filter_map(|s| s.todo_id.clone())
        .collect();

    let (top3, rest, mut completed_today, skipped_today, deferred) = rank_todos(
        active_todos,
        target_date,
        &date_str,
        day_status.is_off_day,
        now_ms,
        &zone,
        &active_profile,
        &flow_settings,
        gap_mins,
        &worked_today_todo_ids,
    )?;
    completed_today.extend(completed_oneoffs);
    sort_completed_today(&mut completed_today);

    Ok(FlowSnapshot {
        now_ms,
        date: date_str,
        timezone: timezone.into(),
        day_status,
        current_session,
        active_profile,
        soft_nudge,
        active_event,
        next_fixed_event,
        gap_mins,
        top3,
        rest,
        completed_today,
        skipped_today,
        deferred,
        today_events,
        today_sessions,
        today_sleep,
        settings: flow_settings,
        pending_proposals,
        share_enabled,
    })
}

fn sort_completed_today(items: &mut [Todo]) {
    items.sort_by(|a, b| {
        let a_ts = a.completed_at_ms.unwrap_or(a.updated_at_ms);
        let b_ts = b.completed_at_ms.unwrap_or(b.updated_at_ms);
        (Reverse(a_ts), Reverse(a.updated_at_ms), &a.id).cmp(&(
            Reverse(b_ts),
            Reverse(b.updated_at_ms),
            &b.id,
        ))
    });
}

fn compute_soft_nudge(
    conn: &Connection,
    current_session: Option<&FocusSession>,
    current_date: &str,
    active_profile: &ActiveTimeProfile,
    next_window: Option<NextTimeWindow>,
    zone: &TimeZone,
) -> Result<SoftNudge> {
    if let Some(session) = current_session
        && session.kind == "working"
    {
        let started_local = time::timestamp(session.started_at_ms)?.to_zoned(zone.clone());
        let started_date = started_local.date().to_string();
        let started_min = i32::from(started_local.hour()) * 60 + i32::from(started_local.minute());
        let started_day_status = workdays::day_status(conn, &started_date)?;
        let started_day_type = if started_day_status.is_off_day {
            "off_day"
        } else {
            "workday"
        };
        let started_profiles = load_profiles_by_day_type(conn, started_day_type)?;
        let previous_profile = resolve_profile(&started_profiles, started_day_type, started_min);

        let previous_window = (
            started_date.as_str(),
            previous_profile.id.as_str(),
            previous_profile.start_min,
            previous_profile.end_min,
        );
        let current_window = (
            current_date,
            active_profile.id.as_str(),
            active_profile.start_min,
            active_profile.end_min,
        );
        if previous_window != current_window {
            return Ok(SoftNudge {
                window_changed_since_session_start: true,
                previous_profile_name: Some(previous_profile.name),
                current_profile_name: active_profile.name.clone(),
                message: Some(format!(
                    "已进入「{}」时段，当前专注不会被中断，完成后可顺势切换",
                    active_profile.name
                )),
                next_window,
            });
        }
    }

    Ok(SoftNudge {
        window_changed_since_session_start: false,
        previous_profile_name: None,
        current_profile_name: active_profile.name.clone(),
        message: None,
        next_window,
    })
}

fn is_due_date_within_lead(
    due_date_str: &str,
    target_date: Date,
    now_ms: i64,
    zone: &TimeZone,
    lead_mins: i64,
) -> Result<bool> {
    let due = time::date(due_date_str)?;
    if due < target_date {
        return Ok(false);
    }
    if lead_mins == 1440 {
        return Ok(due == target_date);
    }
    if lead_mins < 1440 {
        if due != target_date {
            return Ok(false);
        }
        let end_of_due = time::midnight(due.tomorrow().map_err(Error::invalid)?, zone)?;
        return Ok(end_of_due <= now_ms.saturating_add(lead_mins * time::MINUTE_MS));
    }
    let lead_days = lead_mins / 1440;
    let days_away = i64::from(target_date.until(due).map_err(Error::invalid)?.get_days());
    Ok(days_away >= 0 && days_away <= lead_days)
}

#[allow(clippy::too_many_arguments)]
pub fn rank_todos(
    todos: Vec<Todo>,
    target_date: Date,
    today_date: &str,
    is_off_day: bool,
    now_ms: i64,
    zone: &TimeZone,
    profile: &ActiveTimeProfile,
    settings: &FlowSettings,
    gap_mins: Option<i64>,
    worked_today_todo_ids: &HashSet<String>,
) -> Result<(
    Vec<RankedTodo>,
    Vec<RankedTodo>,
    Vec<Todo>,
    Vec<Todo>,
    Vec<Todo>,
)> {
    let mut eligible = Vec::new();
    let mut completed_today = Vec::new();
    let mut skipped_today = Vec::new();
    let mut deferred = Vec::new();

    for todo in todos {
        if let Some(rule) = todo.fields.repeat_rule.as_deref() {
            if !repeat_matches_date(rule, target_date, is_off_day) {
                continue;
            }
            if todo.fields.daily_done_date.as_deref() == Some(today_date) {
                completed_today.push(todo);
                continue;
            }
            if todo.fields.daily_skipped_date.as_deref() == Some(today_date) {
                skipped_today.push(todo);
                continue;
            }
        }
        if todo.fields.deferred_until_ms.is_some_and(|ts| ts > now_ms) {
            deferred.push(todo);
            continue;
        }
        eligible.push(todo);
    }

    sort_completed_today(&mut completed_today);
    skipped_today.sort_by(|a, b| (Reverse(a.updated_at_ms), &a.id).cmp(&(Reverse(b.updated_at_ms), &b.id)));
    deferred.sort_by(|a, b| {
        (
            a.fields.deferred_until_ms.unwrap_or(i64::MAX),
            &a.id,
        )
            .cmp(&(
                b.fields.deferred_until_ms.unwrap_or(i64::MAX),
                &b.id,
            ))
    });

    struct Scored {
        ranked: RankedTodo,
        score_milli: i64,
        due_tier: u8,
        effective_due_ms: i64,
    }

    let mut scored = Vec::with_capacity(eligible.len());
    for todo in eligible {
        let f = &todo.fields;
        let is_overdue = f.due_at_ms.is_some_and(|ts| ts < now_ms)
            || f.due_date.as_deref().is_some_and(|d| d < today_date);
        let due_within_24h = f
            .due_at_ms
            .is_some_and(|ts| ts >= now_ms && ts <= now_ms + DAY_MS)
            || f.due_date.as_deref().is_some_and(|d| d == today_date);
        let lead_mins = settings.lead_mins_for_size(&f.size);
        let lead_ms = lead_mins * time::MINUTE_MS;
        let due_within_lead = if let Some(ts) = f.due_at_ms {
            ts >= now_ms && ts <= now_ms.saturating_add(lead_ms)
        } else if let Some(d) = f.due_date.as_deref() {
            is_due_date_within_lead(d, target_date, now_ms, zone, lead_mins)?
        } else {
            false
        };
        let due_escalated = if settings.auto_urgent_enabled {
            is_overdue || due_within_lead
        } else {
            false
        };
        let effective_urgent = f.urgent || due_escalated;

        // Light overdue tie-lift only; due proximity escalates `effective_urgent`
        // so TimeProfile weights genuinely govern priority across windows.
        let due_bonus = if is_overdue { 0.3 } else { 0.0 };

        let size_weight = match f.size.as_str() {
            "short" => profile.w_size_short,
            "medium" => profile.w_size_medium,
            "long" => profile.w_size_long,
            _ => 0.0,
        };
        let diff_weight = match f.difficulty.as_str() {
            "easy" => profile.w_diff_easy,
            "hard" => profile.w_diff_hard,
            _ => 0.0,
        };
        let attr_score = (if f.important { 1.0 } else { 0.0 }) * profile.w_important
            + (if effective_urgent { 1.0 } else { 0.0 }) * profile.w_urgent
            + size_weight
            + diff_weight;

        let gap_adj = match gap_mins {
            Some(g) if g < 30 => match f.size.as_str() {
                "short" => 1.2,
                "medium" => -1.2,
                "long" => -4.0,
                _ => 0.0,
            },
            Some(g) if g < 75 => match f.size.as_str() {
                "short" => 0.3,
                "medium" => 0.4,
                "long" => -1.5,
                _ => 0.0,
            },
            _ => 0.0,
        };

        let is_unstarted_today_habit =
            f.repeat_rule.is_some() && !worked_today_todo_ids.contains(&todo.id);
        let habit_bonus = if is_unstarted_today_habit { 0.4 } else { 0.0 };

        let raw_score = attr_score + due_bonus + gap_adj + habit_bonus;
        let score_milli = (raw_score * 1000.0).round() as i64;
        let score = (score_milli as f64) / 1000.0;

        let due_tier = if is_overdue {
            0
        } else if due_within_24h || (settings.auto_urgent_enabled && due_within_lead) {
            1
        } else if f.due_at_ms.is_some() || f.due_date.is_some() {
            2
        } else {
            3
        };
        let effective_due_ms = if let Some(ts) = f.due_at_ms {
            ts
        } else if let Some(date_s) = f.due_date.as_deref() {
            let d = time::date(date_s)?;
            time::midnight(d.tomorrow().map_err(Error::invalid)?, zone)?
        } else {
            i64::MAX
        };

        let reasons = build_reasons(
            f,
            profile,
            gap_mins,
            is_overdue,
            due_within_24h,
            due_escalated,
            effective_urgent,
        );
        let reason = reasons.join(" · ");

        scored.push(Scored {
            ranked: RankedTodo {
                todo,
                score,
                effective_urgent,
                due_escalated,
                is_overdue,
                due_within_24h,
                is_unstarted_today_habit,
                reasons,
                reason,
            },
            score_milli,
            due_tier,
            effective_due_ms,
        });
    }

    scored.sort_by(|a, b| {
        (
            Reverse(a.score_milli),
            a.due_tier,
            a.effective_due_ms,
            Reverse(a.ranked.is_unstarted_today_habit),
            a.ranked.todo.created_at_ms,
            &a.ranked.todo.id,
        )
            .cmp(&(
                Reverse(b.score_milli),
                b.due_tier,
                b.effective_due_ms,
                Reverse(b.ranked.is_unstarted_today_habit),
                b.ranked.todo.created_at_ms,
                &b.ranked.todo.id,
            ))
    });

    let mut ranked: Vec<RankedTodo> = scored.into_iter().map(|s| s.ranked).collect();
    let rest = if ranked.len() > 3 {
        ranked.split_off(3)
    } else {
        Vec::new()
    };
    Ok((ranked, rest, completed_today, skipped_today, deferred))
}

fn build_reasons(
    f: &todos::TodoFields,
    p: &ActiveTimeProfile,
    gap_mins: Option<i64>,
    is_overdue: bool,
    due_within_24h: bool,
    due_escalated: bool,
    effective_urgent: bool,
) -> Vec<String> {
    let mut reasons = Vec::with_capacity(2);
    let mut push = |label: &str| {
        if reasons.len() < 2 && !reasons.iter().any(|existing| existing == label) {
            reasons.push(label.to_owned());
        }
    };

    if is_overdue {
        push("已逾期");
    }
    if !is_overdue && due_within_24h {
        push("24h内截止");
    }
    if !is_overdue && due_escalated && !due_within_24h {
        push("临近截止");
    }
    if f.important && effective_urgent {
        push("重要紧急");
    }
    if gap_mins.is_some_and(|g| g < 30) && f.size == "short" {
        push("空档正好");
    }
    if f.size == "long" && p.w_size_long >= 1.0 && gap_mins.is_none_or(|g| g >= 75) {
        push("适合整块专注");
    }
    if f.difficulty == "hard" && p.w_diff_hard >= 0.8 {
        push("高能窗口匹配");
    }
    if (f.size == "short" || f.difficulty == "easy")
        && (p.w_size_short >= 1.0 || p.w_diff_easy >= 1.0)
    {
        push("轻快易起手");
    }
    if f.repeat_rule.is_some() {
        push("今日习惯");
    }
    if f.important {
        push("重要事项");
    }
    if effective_urgent {
        push("紧急推进");
    }
    drop(push);
    if reasons.is_empty() {
        reasons.push("随时可开始".to_owned());
    }
    reasons
}
