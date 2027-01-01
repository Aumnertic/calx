//! Calx 3.0 sleep session storage and idempotent upsert API.

use crate::{
    db::{self, Db},
    error::{Error, Result},
    settings::{MAX_LIE_IN_BED_MINS, MIN_LIE_IN_BED_MINS},
    time,
};
use rusqlite::{Connection, OptionalExtension, Row, named_params, params};
use serde::{Deserialize, Serialize};

pub const DEFAULT_LIE_IN_BED_MINS: i32 = 15;
pub const DEFAULT_SLEEP_SOURCE: &str = "android_auto";

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct SleepSession {
    pub id: String,
    pub screen_off_at_ms: i64,
    pub sleep_start_ms: i64,
    pub wake_at_ms: i64,
    pub lie_in_bed_mins: i32,
    pub dismissed_alarm_count: i32,
    pub source: String,
    pub external_id: Option<String>,
    pub created_at_ms: i64,
    pub updated_at_ms: i64,
}

impl SleepSession {
    pub fn row(row: &Row<'_>) -> rusqlite::Result<Self> {
        Ok(Self {
            id: row.get("id")?,
            screen_off_at_ms: row.get("screen_off_at_ms")?,
            sleep_start_ms: row.get("sleep_start_ms")?,
            wake_at_ms: row.get("wake_at_ms")?,
            lie_in_bed_mins: row.get("lie_in_bed_mins")?,
            dismissed_alarm_count: row.get("dismissed_alarm_count")?,
            source: row.get("source")?,
            external_id: row.get("external_id")?,
            created_at_ms: row.get("created_at_ms")?,
            updated_at_ms: row.get("updated_at_ms")?,
        })
    }
}

#[derive(Clone, Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RecordSleepRequest {
    pub screen_off_at_ms: i64,
    #[serde(default)]
    pub sleep_start_ms: Option<i64>,
    pub wake_at_ms: i64,
    #[serde(default)]
    pub lie_in_bed_mins: Option<i32>,
    #[serde(default)]
    pub dismissed_alarm_count: Option<i32>,
    #[serde(default)]
    pub source: Option<String>,
    #[serde(default)]
    pub external_id: Option<String>,
}

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct SleepQuery {
    pub from_ms: Option<i64>,
    pub to_ms: Option<i64>,
}

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct EditSleepRequest {
    pub sleep_start_ms: Option<i64>,
    pub wake_at_ms: Option<i64>,
}

/// Insert a new sleep session or idempotently update an existing session with the same `external_id`.
/// Returns `(session, created)`.
pub fn record(
    db: &Db,
    request: RecordSleepRequest,
    default_source: &str,
) -> Result<(SleepSession, bool)> {
    let lie_in_bed_mins = request.lie_in_bed_mins.unwrap_or(DEFAULT_LIE_IN_BED_MINS);
    if !(MIN_LIE_IN_BED_MINS..=MAX_LIE_IN_BED_MINS).contains(&lie_in_bed_mins) {
        return Err(Error::invalid(format!(
            "lie_in_bed_mins must be between {MIN_LIE_IN_BED_MINS} and {MAX_LIE_IN_BED_MINS}"
        )));
    }
    let dismissed_alarm_count = request.dismissed_alarm_count.unwrap_or(0);
    if dismissed_alarm_count < 0 {
        return Err(Error::invalid("dismissed_alarm_count must be >= 0"));
    }

    time::timestamp(request.screen_off_at_ms)?;
    time::timestamp(request.wake_at_ms)?;

    let sleep_start_ms = match request.sleep_start_ms {
        Some(ts) => {
            time::timestamp(ts)?;
            ts
        }
        None => request
            .screen_off_at_ms
            .checked_add(i64::from(lie_in_bed_mins) * time::MINUTE_MS)
            .ok_or_else(|| Error::invalid("sleep_start_ms overflow"))?,
    };
    if sleep_start_ms < request.screen_off_at_ms {
        return Err(Error::invalid("sleep_start_ms must be >= screen_off_at_ms"));
    }
    if request.wake_at_ms <= sleep_start_ms {
        return Err(Error::invalid("wake_at_ms must be > sleep_start_ms"));
    }

    let source = request
        .source
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or(default_source)
        .to_owned();
    if source.chars().count() > 64 {
        return Err(Error::invalid("source must be <= 64 characters"));
    }

    let external_id = request
        .external_id
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned);
    if let Some(ext) = external_id.as_deref()
        && ext.chars().count() > 256
    {
        return Err(Error::invalid("external_id must be <= 256 characters"));
    }

    db.write(|tx| {
        let now = db::change_time(tx)?;
        if let Some(ext) = external_id.as_deref()
            && let Some(existing) = tx
                .prepare_cached("SELECT * FROM sleep_sessions WHERE external_id = ?1")?
                .query_row([ext], SleepSession::row)
                .optional()?
        {
            let next_source = if request
                .source
                .as_deref()
                .map(str::trim)
                .is_some_and(|s| !s.is_empty())
            {
                source.clone()
            } else {
                existing.source.clone()
            };
            tx.prepare_cached(
                "UPDATE sleep_sessions
                 SET screen_off_at_ms = :screen_off_at_ms,
                     sleep_start_ms = :sleep_start_ms,
                     wake_at_ms = :wake_at_ms,
                     lie_in_bed_mins = :lie_in_bed_mins,
                     dismissed_alarm_count = :dismissed_alarm_count,
                     source = :source,
                     updated_at_ms = :updated_at_ms
                 WHERE id = :id",
            )?
            .execute(named_params! {
                ":screen_off_at_ms": request.screen_off_at_ms,
                ":sleep_start_ms": sleep_start_ms,
                ":wake_at_ms": request.wake_at_ms,
                ":lie_in_bed_mins": lie_in_bed_mins,
                ":dismissed_alarm_count": dismissed_alarm_count,
                ":source": next_source,
                ":updated_at_ms": now,
                ":id": existing.id,
            })?;
            return Ok((
                SleepSession {
                    id: existing.id,
                    screen_off_at_ms: request.screen_off_at_ms,
                    sleep_start_ms,
                    wake_at_ms: request.wake_at_ms,
                    lie_in_bed_mins,
                    dismissed_alarm_count,
                    source: next_source,
                    external_id: existing.external_id,
                    created_at_ms: existing.created_at_ms,
                    updated_at_ms: now,
                },
                false,
            ));
        }

        let session = SleepSession {
            id: db::new_id(),
            screen_off_at_ms: request.screen_off_at_ms,
            sleep_start_ms,
            wake_at_ms: request.wake_at_ms,
            lie_in_bed_mins,
            dismissed_alarm_count,
            source,
            external_id,
            created_at_ms: now,
            updated_at_ms: now,
        };
        tx.prepare_cached(
            "INSERT INTO sleep_sessions (
                id, screen_off_at_ms, sleep_start_ms, wake_at_ms,
                lie_in_bed_mins, dismissed_alarm_count, source, external_id,
                created_at_ms, updated_at_ms
             ) VALUES (
                :id, :screen_off_at_ms, :sleep_start_ms, :wake_at_ms,
                :lie_in_bed_mins, :dismissed_alarm_count, :source, :external_id,
                :created_at_ms, :updated_at_ms
             )",
        )?
        .execute(named_params! {
            ":id": session.id,
            ":screen_off_at_ms": session.screen_off_at_ms,
            ":sleep_start_ms": session.sleep_start_ms,
            ":wake_at_ms": session.wake_at_ms,
            ":lie_in_bed_mins": session.lie_in_bed_mins,
            ":dismissed_alarm_count": session.dismissed_alarm_count,
            ":source": session.source,
            ":external_id": session.external_id,
            ":created_at_ms": session.created_at_ms,
            ":updated_at_ms": session.updated_at_ms,
        })?;
        Ok((session, true))
    })
}

/// List sleep sessions overlapping `[from_ms, to_ms)` ordered by `sleep_start_ms ASC`.
pub fn list_in_window(conn: &Connection, from_ms: i64, to_ms: i64) -> Result<Vec<SleepSession>> {
    if from_ms >= to_ms {
        return Err(Error::invalid("from_ms must be < to_ms"));
    }
    Ok(conn
        .prepare_cached(
            "SELECT * FROM sleep_sessions
             WHERE sleep_start_ms < ?2 AND wake_at_ms > ?1
             ORDER BY sleep_start_ms ASC, id ASC",
        )?
        .query_map(params![from_ms, to_ms], SleepSession::row)?
        .collect::<rusqlite::Result<_>>()?)
}

pub fn list(conn: &Connection, query: &SleepQuery) -> Result<Vec<SleepSession>> {
    match (query.from_ms, query.to_ms) {
        (Some(from), Some(to)) => list_in_window(conn, from, to),
        (None, None) => Ok(conn
            .prepare_cached("SELECT * FROM sleep_sessions ORDER BY sleep_start_ms ASC, id ASC")?
            .query_map([], SleepSession::row)?
            .collect::<rusqlite::Result<_>>()?),
        _ => Err(Error::invalid(
            "from_ms and to_ms must be supplied together",
        )),
    }
}

pub fn edit(db: &Db, id: &str, request: EditSleepRequest) -> Result<SleepSession> {
    let id = id.trim();
    if id.is_empty() {
        return Err(Error::NotFound("sleep_session"));
    }
    if request.sleep_start_ms.is_none() && request.wake_at_ms.is_none() {
        return Err(Error::invalid("sleep_start_ms or wake_at_ms is required"));
    }
    if let Some(ts) = request.sleep_start_ms {
        time::timestamp(ts)?;
    }
    if let Some(ts) = request.wake_at_ms {
        time::timestamp(ts)?;
    }

    db.write(|tx| {
        let mut existing = tx
            .prepare_cached("SELECT * FROM sleep_sessions WHERE id = ?1")?
            .query_row([id], SleepSession::row)
            .optional()?
            .ok_or(Error::NotFound("sleep_session"))?;

        let new_start = request.sleep_start_ms.unwrap_or(existing.sleep_start_ms);
        let new_wake = request.wake_at_ms.unwrap_or(existing.wake_at_ms);
        if new_start >= new_wake {
            return Err(Error::invalid("wake_at_ms must be > sleep_start_ms"));
        }
        let new_screen_off = if request.sleep_start_ms.is_some() {
            existing.screen_off_at_ms.min(new_start)
        } else {
            existing.screen_off_at_ms
        };
        let now = db::change_time(tx)?;

        tx.prepare_cached(
            "UPDATE sleep_sessions
             SET screen_off_at_ms = :screen_off_at_ms,
                 sleep_start_ms = :sleep_start_ms,
                 wake_at_ms = :wake_at_ms,
                 updated_at_ms = :updated_at_ms
             WHERE id = :id",
        )?
        .execute(named_params! {
            ":screen_off_at_ms": new_screen_off,
            ":sleep_start_ms": new_start,
            ":wake_at_ms": new_wake,
            ":updated_at_ms": now,
            ":id": existing.id,
        })?;

        existing.screen_off_at_ms = new_screen_off;
        existing.sleep_start_ms = new_start;
        existing.wake_at_ms = new_wake;
        existing.updated_at_ms = now;
        Ok(existing)
    })
}

pub fn delete(db: &Db, id: &str) -> Result<()> {
    let id = id.trim();
    if id.is_empty() {
        return Err(Error::NotFound("sleep_session"));
    }
    db.write(|tx| {
        let deleted = tx
            .prepare_cached("DELETE FROM sleep_sessions WHERE id = ?1")?
            .execute([id])?;
        if deleted == 0 {
            return Err(Error::NotFound("sleep_session"));
        }
        db::change_time(tx)?;
        Ok(())
    })
}
