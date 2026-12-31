//! Calx 3.0 singleton automation settings (size-aware auto-urgency escalation &
//! mobile auto-sleep detection thresholds).

use crate::{
    db::{self, Db},
    error::{Error, Result},
};
use rusqlite::{Connection, OptionalExtension, Row, named_params};
use serde::{Deserialize, Serialize};

pub const MIN_AUTO_URGENT_MINS: i64 = 60;
pub const MAX_AUTO_URGENT_MINS: i64 = 43_200;
pub const MIN_EXPECTED_BEDTIME_MIN: i32 = 0;
pub const MAX_EXPECTED_BEDTIME_MIN: i32 = 1_439;
pub const MIN_LIE_IN_BED_MINS: i32 = 0;
pub const MAX_LIE_IN_BED_MINS: i32 = 120;
pub const MIN_SLEEP_SCREEN_OFF_MINS: i32 = 15;
pub const MAX_SLEEP_SCREEN_OFF_MINS: i32 = 720;
pub const MIN_ALARM_SNOOZE_FILTER_MINS: i32 = 0;
pub const MAX_ALARM_SNOOZE_FILTER_MINS: i32 = 120;

#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct FlowSettings {
    pub auto_urgent_enabled: bool,
    pub auto_urgent_short_mins: i64,
    pub auto_urgent_medium_mins: i64,
    pub auto_urgent_long_mins: i64,
    pub auto_sleep_enabled: bool,
    pub expected_bedtime_min: i32,
    pub lie_in_bed_mins: i32,
    pub min_sleep_screen_off_mins: i32,
    pub alarm_snooze_filter_mins: i32,
    pub updated_at_ms: i64,
}

impl Default for FlowSettings {
    fn default() -> Self {
        Self {
            auto_urgent_enabled: true,
            auto_urgent_short_mins: 1440,
            auto_urgent_medium_mins: 1440,
            auto_urgent_long_mins: 2880,
            auto_sleep_enabled: true,
            expected_bedtime_min: 1380,
            lie_in_bed_mins: 15,
            min_sleep_screen_off_mins: 60,
            alarm_snooze_filter_mins: 20,
            updated_at_ms: 0,
        }
    }
}

impl FlowSettings {
    fn row(row: &Row<'_>) -> rusqlite::Result<Self> {
        let auto_urgent: i64 = row.get("auto_urgent_enabled")?;
        let auto_sleep: i64 = row.get("auto_sleep_enabled")?;
        Ok(Self {
            auto_urgent_enabled: auto_urgent != 0,
            auto_urgent_short_mins: row.get("auto_urgent_short_mins")?,
            auto_urgent_medium_mins: row.get("auto_urgent_medium_mins")?,
            auto_urgent_long_mins: row.get("auto_urgent_long_mins")?,
            auto_sleep_enabled: auto_sleep != 0,
            expected_bedtime_min: row.get("expected_bedtime_min")?,
            lie_in_bed_mins: row.get("lie_in_bed_mins")?,
            min_sleep_screen_off_mins: row.get("min_sleep_screen_off_mins")?,
            alarm_snooze_filter_mins: row.get("alarm_snooze_filter_mins")?,
            updated_at_ms: row.get("updated_at_ms")?,
        })
    }

    pub fn lead_mins_for_size(&self, size: &str) -> i64 {
        match size {
            "long" => self.auto_urgent_long_mins,
            "medium" => self.auto_urgent_medium_mins,
            _ => self.auto_urgent_short_mins,
        }
    }

    fn validate(&self) -> Result<()> {
        for (name, val) in [
            ("auto_urgent_short_mins", self.auto_urgent_short_mins),
            ("auto_urgent_medium_mins", self.auto_urgent_medium_mins),
            ("auto_urgent_long_mins", self.auto_urgent_long_mins),
        ] {
            if !(MIN_AUTO_URGENT_MINS..=MAX_AUTO_URGENT_MINS).contains(&val) {
                return Err(Error::invalid(format!(
                    "{name} must be between {MIN_AUTO_URGENT_MINS} and {MAX_AUTO_URGENT_MINS}"
                )));
            }
        }
        if !(MIN_EXPECTED_BEDTIME_MIN..=MAX_EXPECTED_BEDTIME_MIN).contains(&self.expected_bedtime_min)
        {
            return Err(Error::invalid(format!(
                "expected_bedtime_min must be between {MIN_EXPECTED_BEDTIME_MIN} and {MAX_EXPECTED_BEDTIME_MIN}"
            )));
        }
        if !(MIN_LIE_IN_BED_MINS..=MAX_LIE_IN_BED_MINS).contains(&self.lie_in_bed_mins) {
            return Err(Error::invalid(format!(
                "lie_in_bed_mins must be between {MIN_LIE_IN_BED_MINS} and {MAX_LIE_IN_BED_MINS}"
            )));
        }
        if !(MIN_SLEEP_SCREEN_OFF_MINS..=MAX_SLEEP_SCREEN_OFF_MINS)
            .contains(&self.min_sleep_screen_off_mins)
        {
            return Err(Error::invalid(format!(
                "min_sleep_screen_off_mins must be between {MIN_SLEEP_SCREEN_OFF_MINS} and {MAX_SLEEP_SCREEN_OFF_MINS}"
            )));
        }
        if !(MIN_ALARM_SNOOZE_FILTER_MINS..=MAX_ALARM_SNOOZE_FILTER_MINS)
            .contains(&self.alarm_snooze_filter_mins)
        {
            return Err(Error::invalid(format!(
                "alarm_snooze_filter_mins must be between {MIN_ALARM_SNOOZE_FILTER_MINS} and {MAX_ALARM_SNOOZE_FILTER_MINS}"
            )));
        }
        Ok(())
    }
}

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct UpdateSettingsRequest {
    pub auto_urgent_enabled: Option<bool>,
    pub auto_urgent_short_mins: Option<i64>,
    pub auto_urgent_medium_mins: Option<i64>,
    pub auto_urgent_long_mins: Option<i64>,
    pub auto_sleep_enabled: Option<bool>,
    pub expected_bedtime_min: Option<i32>,
    pub lie_in_bed_mins: Option<i32>,
    pub min_sleep_screen_off_mins: Option<i32>,
    pub alarm_snooze_filter_mins: Option<i32>,
    /// Accepted for convenience when clients round-trip a full FlowSettings object;
    /// always ignored on write in favor of server change_time.
    #[allow(dead_code)]
    pub updated_at_ms: Option<i64>,
}

pub fn get(conn: &Connection) -> Result<FlowSettings> {
    let row = conn
        .prepare_cached("SELECT * FROM flow_settings WHERE id = 1")?
        .query_row([], FlowSettings::row)
        .optional()?;
    Ok(row.unwrap_or_default())
}

pub fn update(db: &Db, request: UpdateSettingsRequest) -> Result<FlowSettings> {
    db.write(|tx| {
        let mut next = get(tx)?;
        if let Some(v) = request.auto_urgent_enabled {
            next.auto_urgent_enabled = v;
        }
        if let Some(v) = request.auto_urgent_short_mins {
            next.auto_urgent_short_mins = v;
        }
        if let Some(v) = request.auto_urgent_medium_mins {
            next.auto_urgent_medium_mins = v;
        }
        if let Some(v) = request.auto_urgent_long_mins {
            next.auto_urgent_long_mins = v;
        }
        if let Some(v) = request.auto_sleep_enabled {
            next.auto_sleep_enabled = v;
        }
        if let Some(v) = request.expected_bedtime_min {
            next.expected_bedtime_min = v;
        }
        if let Some(v) = request.lie_in_bed_mins {
            next.lie_in_bed_mins = v;
        }
        if let Some(v) = request.min_sleep_screen_off_mins {
            next.min_sleep_screen_off_mins = v;
        }
        if let Some(v) = request.alarm_snooze_filter_mins {
            next.alarm_snooze_filter_mins = v;
        }
        next.validate()?;

        let now = db::change_time(tx)?;
        next.updated_at_ms = now;

        tx.prepare_cached(
            "INSERT INTO flow_settings (
                id, auto_urgent_enabled, auto_urgent_short_mins, auto_urgent_medium_mins,
                auto_urgent_long_mins, auto_sleep_enabled, expected_bedtime_min,
                lie_in_bed_mins, min_sleep_screen_off_mins, alarm_snooze_filter_mins,
                updated_at_ms
             ) VALUES (
                1, :auto_urgent_enabled, :auto_urgent_short_mins, :auto_urgent_medium_mins,
                :auto_urgent_long_mins, :auto_sleep_enabled, :expected_bedtime_min,
                :lie_in_bed_mins, :min_sleep_screen_off_mins, :alarm_snooze_filter_mins,
                :updated_at_ms
             )
             ON CONFLICT(id) DO UPDATE SET
                auto_urgent_enabled       = excluded.auto_urgent_enabled,
                auto_urgent_short_mins    = excluded.auto_urgent_short_mins,
                auto_urgent_medium_mins   = excluded.auto_urgent_medium_mins,
                auto_urgent_long_mins     = excluded.auto_urgent_long_mins,
                auto_sleep_enabled        = excluded.auto_sleep_enabled,
                expected_bedtime_min      = excluded.expected_bedtime_min,
                lie_in_bed_mins           = excluded.lie_in_bed_mins,
                min_sleep_screen_off_mins = excluded.min_sleep_screen_off_mins,
                alarm_snooze_filter_mins  = excluded.alarm_snooze_filter_mins,
                updated_at_ms             = excluded.updated_at_ms",
        )?
        .execute(named_params! {
            ":auto_urgent_enabled": i64::from(next.auto_urgent_enabled),
            ":auto_urgent_short_mins": next.auto_urgent_short_mins,
            ":auto_urgent_medium_mins": next.auto_urgent_medium_mins,
            ":auto_urgent_long_mins": next.auto_urgent_long_mins,
            ":auto_sleep_enabled": i64::from(next.auto_sleep_enabled),
            ":expected_bedtime_min": next.expected_bedtime_min,
            ":lie_in_bed_mins": next.lie_in_bed_mins,
            ":min_sleep_screen_off_mins": next.min_sleep_screen_off_mins,
            ":alarm_snooze_filter_mins": next.alarm_snooze_filter_mins,
            ":updated_at_ms": next.updated_at_ms,
        })?;
        Ok(next)
    })
}
