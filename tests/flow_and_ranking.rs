use axum::{
    Router,
    body::{Body, to_bytes},
    http::{Request, StatusCode, header},
};
use calx::{
    auth::Tokens,
    config::{self, Config},
    db::{self, Db},
    flow,
    server::{self, App},
    time,
    workdays::{self, Day},
};
use http_body_util::BodyExt;
use serde_json::{Value, json};
use std::time::Duration;
use tower::ServiceExt;

fn options_with_share(share: Option<&str>) -> Config {
    Config {
        tokens: Tokens {
            human: Some("human-test".into()),
            agent: Some("agent-test".into()),
            ics: Some("feed-test".into()),
            share: share.map(str::to_owned),
        },
        mcp_origins: vec!["https://cal.example.test".into()],
        ..Config::default()
    }
}

fn server_with_share(share: Option<&str>) -> (Db, Router) {
    let db = Db::open(":memory:".as_ref()).unwrap();
    let (app, worker) = App::new(db.clone(), options_with_share(share)).unwrap();
    assert!(worker.is_none());
    (db, server::router(app))
}

async fn send(
    app: &Router,
    method: &str,
    path: &str,
    token: Option<&str>,
    input: Value,
) -> (StatusCode, axum::http::HeaderMap, Vec<u8>) {
    let mut builder = Request::builder().method(method).uri(path);
    if let Some(tok) = token {
        builder = builder.header("authorization", format!("Bearer {tok}"));
    }
    let body = if input.is_null() {
        Body::empty()
    } else {
        builder = builder.header("content-type", "application/json");
        Body::from(input.to_string())
    };
    let request = builder.body(body).unwrap();
    let response = app.clone().oneshot(request).await.unwrap();
    let status = response.status();
    let headers = response.headers().clone();
    let bytes = to_bytes(response.into_body(), 8 * 1024 * 1024)
        .await
        .unwrap()
        .to_vec();
    (status, headers, bytes)
}

async fn json_at(
    app: &Router,
    method: &str,
    path: &str,
    token: Option<&str>,
    input: Value,
    expected: u16,
) -> Value {
    let (status, _, bytes) = send(app, method, path, token, input).await;
    assert_eq!(
        status.as_u16(),
        expected,
        "{method} {path} -> {}",
        String::from_utf8_lossy(&bytes)
    );
    serde_json::from_slice(&bytes).unwrap()
}

fn ts_shanghai(local_iso: &str) -> i64 {
    let zone = time::zone("Asia/Shanghai").unwrap();
    time::parse_in(local_iso, &zone).unwrap()
}

#[tokio::test]
async fn migration_0006_upgrades_v5_database_with_defaults_and_seeds() {
    let temp = tempfile::tempdir().unwrap();
    let db_path = temp.path().join("legacy_v5.db");
    {
        let conn = rusqlite::Connection::open(&db_path).unwrap();
        conn.execute_batch(include_str!("../migrations/0001_init.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0002_sync_recovery.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0003_web_sessions.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0004_goals_and_tracking.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0005_workdays.sql"))
            .unwrap();
        conn.pragma_update(None, "user_version", 5).unwrap();
        conn.execute(
            "INSERT INTO todos(id,list_slug,source,title,notes,status,priority,version,created_at_ms,updated_at_ms)
             VALUES ('todo_v5','inbox','manual','Legacy v5 task','keep me','todo',2,1,1000,1000)",
            [],
        )
        .unwrap();
    }

    let db = Db::open(&db_path).unwrap();
    let schema_ver: u32 = db
        .read(|conn| Ok(conn.pragma_query_value(None, "user_version", |r| r.get(0))?))
        .unwrap();
    assert_eq!(schema_ver, 9);

    let (app_state, _) = App::new(db, options_with_share(Some("share-test"))).unwrap();
    let app = server::router(app_state);

    let list = json_at(&app, "GET", "/v1/todos", Some("human-test"), Value::Null, 200).await;
    let t = &list["todos"][0];
    assert_eq!(t["id"], "todo_v5");
    assert_eq!(t["important"], false);
    assert_eq!(t["urgent"], false);
    assert_eq!(t["size"], "short");
    assert_eq!(t["difficulty"], "easy");
    assert_eq!(t["repeat_rule"], Value::Null);
    assert_eq!(t["daily_done_date"], Value::Null);
    assert_eq!(t["daily_skipped_date"], Value::Null);

    let profiles = json_at(
        &app,
        "GET",
        "/v1/time-profiles",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(profiles["workday"].as_array().unwrap().len(), 3);
    assert_eq!(profiles["off_day"].as_array().unwrap().len(), 2);
    assert_eq!(profiles["workday"][0]["id"], "wd-deep-focus");
    assert_eq!(profiles["off_day"][0]["id"], "off-morning");
    assert_eq!(profiles["fallback"]["id"], "fallback-free");
    assert_eq!(profiles["fallback"]["is_fallback"], true);
}

#[tokio::test]
async fn attributes_validation_and_repeat_rule_canonicalization() {
    let (_, app) = server_with_share(None);

    // Valid keywords & custom unsorted/duplicate array canonicalization
    for (raw, expected) in [
        ("daily", "daily"),
        ("weekdays", "weekdays"),
        ("weekends", "weekends"),
        ("workdays", "workdays"),
        ("offdays", "offdays"),
        ("[3, 1, 5, 1]", "[1,3,5]"),
    ] {
        let created = json_at(
            &app,
            "POST",
            "/v1/todos",
            Some("human-test"),
            json!({
                "title": format!("Habit {raw}"),
                "important": true,
                "urgent": false,
                "size": "medium",
                "difficulty": "hard",
                "repeat_rule": raw,
            }),
            201,
        )
        .await;
        assert_eq!(created["important"], true);
        assert_eq!(created["urgent"], false);
        assert_eq!(created["size"], "medium");
        assert_eq!(created["difficulty"], "hard");
        assert_eq!(created["repeat_rule"], expected);
    }

    // Invalid size, difficulty, repeat_rule, daily_done_date
    for bad in [
        json!({"title": "bad size", "size": "huge"}),
        json!({"title": "bad diff", "difficulty": "medium"}),
        json!({"title": "bad rule empty", "repeat_rule": ""}),
        json!({"title": "bad rule keyword", "repeat_rule": "weekly"}),
        json!({"title": "bad rule empty arr", "repeat_rule": "[]"}),
        json!({"title": "bad rule low", "repeat_rule": "[0, 1]"}),
        json!({"title": "bad rule high", "repeat_rule": "[1, 8]"}),
        json!({"title": "bad rule str", "repeat_rule": "[\"1\"]"}),
        json!({"title": "bad done date", "daily_done_date": "2026-13-40"}),
    ] {
        json_at(&app, "POST", "/v1/todos", Some("human-test"), bad, 400).await;
    }
}

#[tokio::test]
async fn due_date_escalation_computed_at_rank_time_without_mutating_urgent() {
    let (db, app) = server_with_share(None);
    // 2026-12-28 is a Monday; 10:00 CST is in wd-deep-focus (09:00..12:00)
    let now = ts_shanghai("2026-12-28T10:00:00");

    let overdue = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Overdue task",
            "urgent": false,
            "due_date": "2026-12-27"
        }),
        201,
    )
    .await;
    let due_4h = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Due within 4h",
            "urgent": false,
            "due_at_ms": now + 2 * 3_600_000
        }),
        201,
    )
    .await;
    let due_today = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Due today date-only",
            "urgent": false,
            "due_date": "2026-12-28"
        }),
        201,
    )
    .await;
    let future = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Due next week",
            "urgent": false,
            "due_date": "2027-01-05"
        }),
        201,
    )
    .await;

    let snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap.active_profile.id, "wd-deep-focus");
    assert_eq!(snap.top3.len(), 3);
    assert_eq!(snap.rest.len(), 1);

    // Order: overdue (1.1 + 0.3 = 1.4) > due_4h (1.1, earlier due tie-break) > due_today (1.1, end-of-day due) > future (-0.5)
    assert_eq!(snap.top3[0].todo.id, overdue["id"]);
    assert!((snap.top3[0].score - 1.4).abs() < 1e-6);
    assert!(snap.top3[0].is_overdue);
    assert!(snap.top3[0].due_escalated);
    assert!(snap.top3[0].effective_urgent);
    assert!(!snap.top3[0].todo.fields.urgent);
    assert_eq!(snap.top3[0].reasons[0], "已逾期");

    assert_eq!(snap.top3[1].todo.id, due_4h["id"]);
    assert!((snap.top3[1].score - 1.1).abs() < 1e-6);
    assert!(!snap.top3[1].is_overdue);
    assert!(snap.top3[1].due_within_24h);
    assert!(snap.top3[1].effective_urgent);
    assert!(!snap.top3[1].todo.fields.urgent);
    assert_eq!(snap.top3[1].reasons[0], "24h内截止");

    assert_eq!(snap.top3[2].todo.id, due_today["id"]);
    assert!((snap.top3[2].score - 1.1).abs() < 1e-6);
    assert!(snap.top3[2].due_within_24h);
    assert!(snap.top3[2].effective_urgent);
    assert!(!snap.top3[2].todo.fields.urgent);

    assert_eq!(snap.rest[0].todo.id, future["id"]);
    assert!((snap.rest[0].score - (-0.5)).abs() < 1e-6);
    assert!(!snap.rest[0].due_escalated);
    assert!(!snap.rest[0].effective_urgent);

    // Verify stored urgent flag in DB was NEVER mutated
    let fetched = json_at(
        &app,
        "GET",
        &format!("/v1/todos/{}", overdue["id"].as_str().unwrap()),
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(fetched["urgent"], false);
}

#[tokio::test]
async fn gap_suppression_fixed_event_walls_and_all_day_exclusion() {
    let (db, app) = server_with_share(None);
    // Monday 2026-12-28 09:30 CST (wd-deep-focus: w_important=2.2, w_size_long=1.4, w_size_short=-0.3, w_diff_hard=1.3, w_diff_easy=-0.2)
    let now = ts_shanghai("2026-12-28T09:30:00");

    // Add an all-day banner and a point reminder -> must NOT collapse gap_mins!
    json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Conference Banner",
            "all_day": true,
            "start_date": "2026-12-28",
            "end_date": "2026-12-29"
        }),
        201,
    )
    .await;
    json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Point Deadline",
            "event_kind": "deadline",
            "start_at_ms": ts_shanghai("2026-12-28T09:45:00")
        }),
        201,
    )
    .await;

    let long_task = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Deep long architecture",
            "important": true,
            "size": "long",
            "difficulty": "hard"
        }),
        201,
    )
    .await;
    let short_task = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Quick email reply",
            "important": true,
            "size": "short",
            "difficulty": "easy"
        }),
        201,
    )
    .await;

    // 1. No span wall ahead -> gap_mins = None, long+hard dominates in wd-deep-focus
    let open_snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(open_snap.gap_mins, None);
    assert_eq!(open_snap.today_events.len(), 2);
    assert_eq!(open_snap.top3[0].todo.id, long_task["id"]);
    assert!(open_snap.top3[0].reasons.contains(&"适合整块专注".to_string()));
    assert!(open_snap.top3[0].reasons.contains(&"高能窗口匹配".to_string()));
    // Fixed events must never appear in top3 or rest
    assert!(open_snap
        .top3
        .iter()
        .all(|item| item.todo.fields.title != "Conference Banner" && item.todo.fields.title != "Point Deadline"));

    // 2. Add a confirmed span meeting 50 minutes from now (10:20..11:00) -> 30 <= gap < 75
    let meeting_50 = json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Design Sync",
            "start_at_ms": ts_shanghai("2026-12-28T10:20:00"),
            "end_at_ms": ts_shanghai("2026-12-28T11:00:00")
        }),
        201,
    )
    .await;
    let med_gap_snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(med_gap_snap.gap_mins, Some(50));
    assert_eq!(
        med_gap_snap.next_fixed_event.as_ref().unwrap().occurrence.event.id,
        meeting_50["id"]
    );
    // Long task penalized by -1.5: 2.2 + 1.4 + 1.3 - 1.5 = 3.4
    let long_med = med_gap_snap
        .top3
        .iter()
        .find(|i| i.todo.id == long_task["id"])
        .unwrap();
    assert!((long_med.score - 3.4).abs() < 1e-6);

    // 3. Add a confirmed span meeting 20 minutes from now (09:50..10:15) -> gap < 30
    json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Standup",
            "start_at_ms": ts_shanghai("2026-12-28T09:50:00"),
            "end_at_ms": ts_shanghai("2026-12-28T10:15:00")
        }),
        201,
    )
    .await;
    let tight_snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(tight_snap.gap_mins, Some(20));
    // Short: 2.2 - 0.3 - 0.2 + 1.2 = 2.9; Long: 2.2 + 1.4 + 1.3 - 4.0 = 0.9
    assert_eq!(tight_snap.top3[0].todo.id, short_task["id"]);
    assert!((tight_snap.top3[0].score - 2.9).abs() < 1e-6);
    assert!(tight_snap.top3[0].reasons.contains(&"空档正好".to_string()));
    assert_eq!(tight_snap.top3[1].todo.id, long_task["id"]);
    assert!((tight_snap.top3[1].score - 0.9).abs() < 1e-6);
}

#[tokio::test]
async fn deterministic_tie_breaker_order() {
    let (db, app) = server_with_share(None);
    // Set a neutral TimeProfile where all weights are 0 so we can test pure tie-breakers!
    // Monday 2026-12-28 10:00 CST
    let now = ts_shanghai("2026-12-28T10:00:00");
    json_at(
        &app,
        "PUT",
        "/v1/time-profiles",
        Some("human-test"),
        json!({
            "day_type": "workday",
            "profiles": [{
                "id": "neutral",
                "name": "中性测试",
                "start_min": 0,
                "end_min": 1440,
                "w_important": 0.0,
                "w_urgent": 0.0,
                "w_size_short": 0.0,
                "w_size_medium": 0.0,
                "w_size_long": 0.0,
                "w_diff_easy": 0.0,
                "w_diff_hard": 0.0
            }]
        }),
        200,
    )
    .await;

    // 1. Two tasks with identical score = 0.0, both no due, not habits -> oldest created_at_ms wins
    let older = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Older one-off"}),
        201,
    )
    .await;
    let newer = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Newer one-off"}),
        201,
    )
    .await;

    // 2. Future due beats no due at equal score (both score = 0.0)
    let future_later = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Future later", "due_date": "2027-01-10"}),
        201,
    )
    .await;
    let future_sooner = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Future sooner", "due_date": "2027-01-03"}),
        201,
    )
    .await;

    let snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    let ordered_ids: Vec<&str> = snap
        .top3
        .iter()
        .chain(snap.rest.iter())
        .map(|r| r.todo.id.as_str())
        .collect();
    assert_eq!(
        ordered_ids,
        vec![
            future_sooner["id"].as_str().unwrap(),
            future_later["id"].as_str().unwrap(),
            older["id"].as_str().unwrap(),
            newer["id"].as_str().unwrap(),
        ]
    );

    // 3. Test tie-breaker between unstarted today's habit vs one-off at IDENTICAL score:
    // Give w_important = 0.4 so an important one-off has raw_score = 0.4,
    // matching an unimportant unstarted habit's habit_bonus = 0.4!
    json_at(
        &app,
        "PUT",
        "/v1/time-profiles",
        Some("human-test"),
        json!({
            "day_type": "workday",
            "profiles": [{
                "id": "tie-habit",
                "name": "习惯同分测试",
                "start_min": 0,
                "end_min": 1440,
                "w_important": 0.4,
                "w_urgent": 0.0,
                "w_size_short": 0.0,
                "w_size_medium": 0.0,
                "w_size_long": 0.0,
                "w_diff_easy": 0.0,
                "w_diff_hard": 0.0
            }]
        }),
        200,
    )
    .await;

    let imp_oneoff = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Important one-off", "important": true}),
        201,
    )
    .await;
    let habit = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Daily reading", "repeat_rule": "daily"}),
        201,
    )
    .await;

    let snap2 = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert!((snap2.top3[0].score - 0.4).abs() < 1e-6);
    assert!((snap2.top3[1].score - 0.4).abs() < 1e-6);
    // Unstarted today's habit beats one-off created earlier at equal score and equal due_tier
    assert_eq!(snap2.top3[0].todo.id, habit["id"]);
    assert_eq!(snap2.top3[1].todo.id, imp_oneoff["id"]);
}

#[tokio::test]
async fn habits_daily_done_daily_skip_and_focus_session_interactions() {
    let (db, app) = server_with_share(None);

    let oneoff = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "One-off deliverable"}),
        201,
    )
    .await;
    let habit = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Daily guitar", "repeat_rule": "daily"}),
        201,
    )
    .await;
    let weekend_habit = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Weekend hike", "repeat_rule": "weekends"}),
        201,
    )
    .await;

    // One-off rejects daily-done and daily-skip with 409 Conflict
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-done", oneoff["id"].as_str().unwrap()),
        Some("human-test"),
        json!({}),
        409,
    )
    .await;
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", oneoff["id"].as_str().unwrap()),
        Some("human-test"),
        json!({}),
        409,
    )
    .await;

    // Start working on the repeating habit
    let started_habit = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": habit["id"]}),
        200,
    )
    .await;
    assert_eq!(started_habit["session"]["kind"], "working");
    assert_eq!(started_habit["session"]["todo_id"], habit["id"]);
    assert_eq!(started_habit["session"]["label"], "Daily guitar");
    assert_eq!(started_habit["closed_session"], Value::Null);

    // Mark habit daily-done for 2026-12-28 (Monday) -> stays status='todo' AND does NOT close active working session!
    let done_habit = json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-done", habit["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1, "done": true, "date": "2026-12-28"}),
        200,
    )
    .await;
    assert_eq!(done_habit["status"], "todo");
    assert_eq!(done_habit["daily_done_date"], "2026-12-28");
    assert_eq!(done_habit["version"], 2);

    // Verify active working session is still open and references habit!
    let mon_now = ts_shanghai("2026-12-28T10:00:00");
    let snap = flow::snapshot_at(&db, mon_now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(
        snap.current_session.as_ref().unwrap().id,
        started_habit["session"]["id"].as_str().unwrap()
    );
    assert_eq!(snap.completed_today.len(), 1);
    assert_eq!(snap.completed_today[0].id, habit["id"]);
    // Weekend habit is omitted on Monday
    assert!(snap
        .top3
        .iter()
        .chain(snap.rest.iter())
        .all(|r| r.todo.id != weekend_habit["id"]));

    // Habit marked daily-done is STILL startable for another count-up FocusSession
    let restarted = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": habit["id"]}),
        200,
    )
    .await;
    assert_eq!(restarted["session"]["kind"], "working");
    assert_eq!(restarted["session"]["todo_id"], habit["id"]);
    assert_eq!(restarted["closed_session"]["id"], started_habit["session"]["id"]);

    // Switch to daily-skip -> clears daily_done_date for that date
    let skipped = json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 2, "skip": true, "date": "2026-12-28"}),
        200,
    )
    .await;
    assert_eq!(skipped["daily_done_date"], Value::Null);
    assert_eq!(skipped["daily_skipped_date"], "2026-12-28");
    let snap_skip = flow::snapshot_at(&db, mon_now, None, "Asia/Shanghai", false).unwrap();
    assert!(snap_skip.completed_today.is_empty());
    assert_eq!(snap_skip.skipped_today.len(), 1);
    assert_eq!(snap_skip.skipped_today[0].id, habit["id"]);

    // Now start working on the one-off task, then complete it -> auto-closes working and opens free!
    let cursor_before = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let started_oneoff = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": oneoff["id"]}),
        200,
    )
    .await;
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor_before);

    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/complete", oneoff["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;

    let after_complete = json_at(
        &app,
        "GET",
        "/v1/flow",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(after_complete["current_session"]["kind"], "free");
    assert_eq!(after_complete["current_session"]["todo_id"], Value::Null);
    assert_ne!(
        after_complete["current_session"]["id"],
        started_oneoff["session"]["id"]
    );

    // Rest transition & bounds validation
    json_at(
        &app,
        "POST",
        "/v1/flow/rest",
        Some("human-test"),
        json!({"duration_secs": 30}),
        400,
    )
    .await;
    let resting = json_at(
        &app,
        "POST",
        "/v1/flow/rest",
        Some("human-test"),
        json!({"duration_secs": 300}),
        200,
    )
    .await;
    assert_eq!(resting["session"]["kind"], "resting");
    assert_eq!(resting["session"]["rest_target_secs"], 300);
    assert_eq!(resting["session"]["remaining_secs"], 300);
    assert_eq!(resting["session"]["overtime_secs"], 0);

    // Verify overtime calculation at +420s
    let rest_start = resting["session"]["started_at_ms"].as_i64().unwrap();
    let overtime_snap =
        flow::snapshot_at(&db, rest_start + 420_000, None, "Asia/Shanghai", false).unwrap();
    let rs = overtime_snap.current_session.unwrap();
    assert_eq!(rs.elapsed_secs, 420);
    assert_eq!(rs.remaining_secs, Some(0));
    assert_eq!(rs.overtime_secs, Some(120));

    // Free transition + /v1/sync includes focus_sessions and time_profiles
    let freed = json_at(
        &app,
        "POST",
        "/v1/flow/free",
        Some("human-test"),
        json!({}),
        200,
    )
    .await;
    assert_eq!(freed["session"]["kind"], "free");

    // Verify single-open-row invariant in DB
    let open_count: i64 = db
        .read(|conn| {
            Ok(conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?)
        })
        .unwrap();
    assert_eq!(open_count, 1);

    let sync_changes = json_at(
        &app,
        "GET",
        "/v1/sync?updated_since_ms=0",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert!(sync_changes["focus_sessions"].as_array().unwrap().len() >= 4);
    assert!(sync_changes["time_profiles"].as_array().unwrap().is_empty()); // seeds have updated_at_ms=0
}

#[tokio::test]
async fn time_profiles_workday_switching_fallback_overlap_and_soft_nudge() {
    let (db, app) = server_with_share(None);

    // Mark 2026-12-28 (Monday) as an official holiday, and 2026-12-26 (Saturday) as make-up workday
    workdays::replace(
        &db,
        2026,
        &[
            Day {
                date: "2026-12-26".into(),
                off_day: false,
                name: "调休上班".into(),
            },
            Day {
                date: "2026-12-28".into(),
                off_day: true,
                name: "元旦调休".into(),
            },
        ],
    )
    .unwrap();

    // 1. Official holiday Monday at 10:30 CST -> off-morning (600..750)
    let holiday_snap = flow::snapshot_at(
        &db,
        ts_shanghai("2026-12-28T10:30:00"),
        None,
        "Asia/Shanghai",
        false,
    )
    .unwrap();
    assert!(holiday_snap.day_status.is_off_day);
    assert_eq!(holiday_snap.day_status.source, "official_notice");
    assert_eq!(
        holiday_snap.day_status.holiday_name.as_deref(),
        Some("元旦调休")
    );
    assert_eq!(holiday_snap.active_profile.id, "off-morning");
    assert!(!holiday_snap.active_profile.is_fallback);

    // 2. Make-up workday Saturday at 09:30 CST -> wd-deep-focus (540..720)
    let makeup_snap = flow::snapshot_at(
        &db,
        ts_shanghai("2026-12-26T09:30:00"),
        None,
        "Asia/Shanghai",
        false,
    )
    .unwrap();
    assert!(!makeup_snap.day_status.is_off_day);
    assert_eq!(makeup_snap.day_status.source, "official_notice");
    assert_eq!(makeup_snap.active_profile.id, "wd-deep-focus");

    // 3. Regular Tuesday at 13:00 CST (780 min, gap between 720 and 840) -> fallback-free
    let fallback_snap = flow::snapshot_at(
        &db,
        ts_shanghai("2026-12-29T13:00:00"),
        None,
        "Asia/Shanghai",
        false,
    )
    .unwrap();
    assert_eq!(fallback_snap.day_status.source, "weekday_default");
    assert!(!fallback_snap.day_status.is_off_day);
    assert_eq!(fallback_snap.active_profile.id, "fallback-free");
    assert!(fallback_snap.active_profile.is_fallback);
    assert_eq!(fallback_snap.active_profile.start_min, 720);
    assert_eq!(fallback_snap.active_profile.end_min, 840);
    assert_eq!(
        fallback_snap.soft_nudge.next_window.as_ref().unwrap().id,
        "wd-core-exec"
    );
    assert_eq!(
        fallback_snap
            .soft_nudge
            .next_window
            .as_ref()
            .unwrap()
            .starts_in_mins,
        60
    );

    // 4. Non-interrupting soft_nudge: insert an open working session started at 09:30 (wd-deep-focus),
    // evaluate snapshot at 14:30 (wd-core-exec) -> session remains open, soft_nudge fires!
    let started = ts_shanghai("2026-12-29T09:30:00");
    db.write(|tx| {
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('sess-soft','working','Deep coding',?1,NULL,?1,?1)",
            [started],
        )?;
        Ok(())
    })
    .unwrap();

    let crossed = flow::snapshot_at(
        &db,
        ts_shanghai("2026-12-29T14:30:00"),
        None,
        "Asia/Shanghai",
        false,
    )
    .unwrap();
    assert_eq!(crossed.current_session.as_ref().unwrap().id, "sess-soft");
    assert_eq!(crossed.current_session.as_ref().unwrap().ended_at_ms, None);
    assert!(crossed.soft_nudge.window_changed_since_session_start);
    assert_eq!(
        crossed.soft_nudge.previous_profile_name.as_deref(),
        Some("深度专注")
    );
    assert_eq!(crossed.soft_nudge.current_profile_name, "核心推进");
    assert!(crossed
        .soft_nudge
        .message
        .as_deref()
        .unwrap()
        .contains("核心推进"));

    // 5. PUT /v1/time-profiles rejects overlapping windows & out-of-range weights
    json_at(
        &app,
        "PUT",
        "/v1/time-profiles",
        Some("human-test"),
        json!({
            "day_type": "workday",
            "profiles": [
                {
                    "name": "A", "start_min": 540, "end_min": 720,
                    "w_important": 1.0, "w_urgent": 1.0,
                    "w_size_short": 0.0, "w_size_medium": 0.0, "w_size_long": 0.0,
                    "w_diff_easy": 0.0, "w_diff_hard": 0.0
                },
                {
                    "name": "B", "start_min": 700, "end_min": 840,
                    "w_important": 1.0, "w_urgent": 1.0,
                    "w_size_short": 0.0, "w_size_medium": 0.0, "w_size_long": 0.0,
                    "w_diff_easy": 0.0, "w_diff_hard": 0.0
                }
            ]
        }),
        400,
    )
    .await;

    // Valid non-overlapping update succeeds and appears in /v1/sync
    let updated = json_at(
        &app,
        "PUT",
        "/v1/time-profiles",
        Some("human-test"),
        json!({
            "day_type": "off_day",
            "profiles": [
                {
                    "name": "周末清晨", "start_min": 540, "end_min": 720,
                    "w_important": 2.0, "w_urgent": 1.0,
                    "w_size_short": 0.2, "w_size_medium": 0.5, "w_size_long": 1.2,
                    "w_diff_easy": 0.0, "w_diff_hard": 0.9
                }
            ]
        }),
        200,
    )
    .await;
    assert_eq!(updated["off_day"].as_array().unwrap().len(), 1);
    assert_eq!(updated["off_day"][0]["name"], "周末清晨");

    let sync_changes = json_at(
        &app,
        "GET",
        "/v1/sync?updated_since_ms=0",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(sync_changes["time_profiles"].as_array().unwrap().len(), 1);
}

#[tokio::test]
async fn public_share_readonly_sanitization_security_and_sse() {
    let temp = tempfile::tempdir().unwrap();
    let cfg_path = temp.path().join("cal.toml");
    let init = config::initialize_profile(
        &cfg_path,
        "127.0.0.1:18099".parse().unwrap(),
        "Asia/Shanghai",
    )
    .unwrap();
    let secrets = config::read_secrets_env(&init.secrets_path).unwrap();
    assert_eq!(secrets.get("AUMN_CAL_SHARE_TOKEN").unwrap().len(), 64);

    let (db, app) = server_with_share(Some("share-secret-token"));

    // Seed private todo, tentative proposal, and event with private description
    let today = time::day_of(db::now_ms(), &time::zone("Asia/Shanghai").unwrap())
        .unwrap()
        .to_string();
    let day_start = time::midnight(time::date(&today).unwrap(), &time::zone("Asia/Shanghai").unwrap()).unwrap();
    json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Public title visible",
            "notes": "TOP SECRET PRIVATE NOTES",
            "source_ref": "mail://private",
            "external_id": "ext-secret-1",
            "important": true
        }),
        201,
    )
    .await;
    json_at(
        &app,
        "POST",
        "/v1/todos/proposals",
        Some("agent-test"),
        json!({"title": "Unconfirmed agent proposal"}),
        201,
    )
    .await;
    json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Sync Meeting",
            "description": "CONFIDENTIAL MEETING LINK",
            "source_ref": "gcal://secret",
            "external_id": "ev-ext-1",
            "start_at_ms": day_start + 10 * 3_600_000,
            "end_at_ms": day_start + 11 * 3_600_000
        }),
        201,
    )
    .await;

    // 1. GET /v1/share-link: human succeeds, agent forbidden
    let link = json_at(
        &app,
        "GET",
        "/v1/share-link",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(link["enabled"], true);
    assert_eq!(link["path"], "/s/share-secret-token");
    json_at(
        &app,
        "GET",
        "/v1/share-link",
        Some("agent-test"),
        Value::Null,
        403,
    )
    .await;

    // 2. Share token rejected as Bearer on /v1/* and /mcp with 403
    json_at(
        &app,
        "GET",
        "/v1/flow",
        Some("share-secret-token"),
        Value::Null,
        403,
    )
    .await;
    json_at(
        &app,
        "POST",
        "/mcp",
        Some("share-secret-token"),
        json!({"jsonrpc": "2.0", "id": 1, "method": "ping"}),
        403,
    )
    .await;

    // 3. GET /s/{token} returns SPA HTML with no-store & no-referrer; invalid token -> 404
    let (status, headers, body) = send(&app, "GET", "/s/share-secret-token", None, Value::Null).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        headers.get(header::CACHE_CONTROL).and_then(|v| v.to_str().ok()),
        Some("no-store")
    );
    assert_eq!(
        headers.get(header::REFERRER_POLICY).and_then(|v| v.to_str().ok()),
        Some("no-referrer")
    );
    assert!(String::from_utf8_lossy(&body).contains("<!doctype html>") || String::from_utf8_lossy(&body).contains("<html"));

    let (bad_status, _, _) = send(&app, "GET", "/s/wrong-token", None, Value::Null).await;
    assert_eq!(bad_status, StatusCode::NOT_FOUND);

    // 4. GET /v1/public/{token}/flow returns sanitized read-only snapshot; invalid -> 404
    let pub_flow = json_at(
        &app,
        "GET",
        "/v1/public/share-secret-token/flow",
        None,
        Value::Null,
        200,
    )
    .await;
    assert_eq!(pub_flow["read_only"], true);
    assert!(pub_flow.get("share_enabled").is_none());
    assert!(pub_flow["pending_proposals"]["events"].as_array().unwrap().is_empty());
    assert!(pub_flow["pending_proposals"]["todos"].as_array().unwrap().is_empty());
    let pub_todo = &pub_flow["top3"][0]["todo"];
    assert_eq!(pub_todo["title"], "Public title visible");
    assert_eq!(pub_todo["notes"], "");
    assert_eq!(pub_todo["source_ref"], Value::Null);
    assert_eq!(pub_todo["external_id"], Value::Null);
    let pub_ev = &pub_flow["today_events"][0];
    assert_eq!(pub_ev["title"], "Sync Meeting");
    assert_eq!(pub_ev["description"], "");
    assert_eq!(pub_ev["source_ref"], Value::Null);
    assert_eq!(pub_ev["external_id"], Value::Null);

    json_at(
        &app,
        "GET",
        "/v1/public/wrong-token/flow",
        None,
        Value::Null,
        404,
    )
    .await;

    // 5. Write methods on public routes strictly rejected (405 Method Not Allowed)
    for method in ["POST", "PUT", "PATCH", "DELETE"] {
        let (st1, _, _) = send(&app, method, "/s/share-secret-token", None, json!({})).await;
        assert_eq!(st1, StatusCode::METHOD_NOT_ALLOWED);
        let (st2, _, _) = send(
            &app,
            method,
            "/v1/public/share-secret-token/flow",
            None,
            json!({}),
        )
        .await;
        assert_eq!(st2, StatusCode::METHOD_NOT_ALLOWED);
        let (st3, _, _) = send(
            &app,
            method,
            "/v1/public/share-secret-token/stream",
            None,
            json!({}),
        )
        .await;
        assert_eq!(st3, StatusCode::METHOD_NOT_ALLOWED);
    }

    // 6. GET /v1/public/{token}/stream emits `event: change` when flow mutates
    let cursor0 = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let req = Request::builder()
        .method("GET")
        .uri(format!(
            "/v1/public/share-secret-token/stream?updated_since_ms={cursor0}"
        ))
        .body(Body::empty())
        .unwrap();
    let resp = app.clone().oneshot(req).await.unwrap();
    assert_eq!(resp.status(), StatusCode::OK);
    let mut stream_body = resp.into_body();

    // Trigger a flow write to advance change_clock and wake SSE
    json_at(
        &app,
        "POST",
        "/v1/flow/free",
        Some("human-test"),
        json!({"label": "Break"}),
        200,
    )
    .await;

    let frame = tokio::time::timeout(Duration::from_secs(2), stream_body.frame())
        .await
        .expect("public SSE frame timeout")
        .expect("stream ended")
        .expect("frame error");
    let text = String::from_utf8_lossy(frame.data_ref().unwrap());
    assert!(text.contains("event: change"), "unexpected SSE frame: {text}");
    assert!(text.contains("cursor_ms"), "unexpected SSE frame: {text}");

    // 7. When share token is unset, public routes return 404 and share-link reports disabled
    let (_, no_share_app) = server_with_share(None);
    let disabled_link = json_at(
        &no_share_app,
        "GET",
        "/v1/share-link",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(disabled_link["enabled"], false);
    assert_eq!(disabled_link["path"], Value::Null);
    let (st, _, _) = send(&no_share_app, "GET", "/s/anything", None, Value::Null).await;
    assert_eq!(st, StatusCode::NOT_FOUND);
}

#[tokio::test]
async fn mcp_flow_habits_and_time_profiles_tools() {
    let (_, app) = server_with_share(Some("share-tok"));

    async fn call_mcp(app: &Router, name: &str, arguments: Value) -> Value {
        let resp = json_at(
            app,
            "POST",
            "/mcp",
            Some("agent-test"),
            json!({
                "jsonrpc": "2.0",
                "id": 1,
                "method": "tools/call",
                "params": {"name": name, "arguments": arguments}
            }),
            200,
        )
        .await;
        assert_eq!(
            resp["result"]["isError"], false,
            "MCP {name} failed: {resp}"
        );
        resp["result"]["structuredContent"].clone()
    }

    // 1. tools/list advertises the 4 new tools
    let list = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({"jsonrpc": "2.0", "id": 1, "method": "tools/list"}),
        200,
    )
    .await;
    let names: Vec<&str> = list["result"]["tools"]
        .as_array()
        .unwrap()
        .iter()
        .map(|t| t["name"].as_str().unwrap())
        .collect();
    for expected in ["flow", "flow_switch", "time_profiles", "set_time_profiles"] {
        assert!(names.contains(&expected), "missing MCP tool {expected}");
    }

    // 2. add_todo & propose_todo with 4 attributes and repeat_rule
    let habit = call_mcp(
        &app,
        "add_todo",
        json!({
            "title": "MCP daily habit",
            "important": true,
            "urgent": false,
            "size": "short",
            "difficulty": "easy",
            "repeat_rule": "[5,1,3]"
        }),
    )
    .await;
    assert_eq!(habit["important"], true);
    assert_eq!(habit["repeat_rule"], "[1,3,5]");

    let proposed = call_mcp(
        &app,
        "propose_todo",
        json!({
            "title": "MCP proposed task",
            "important": true,
            "urgent": true,
            "size": "long",
            "difficulty": "hard"
        }),
    )
    .await;
    assert_eq!(proposed["status"], "tentative");
    assert_eq!(proposed["size"], "long");
    assert_eq!(proposed["difficulty"], "hard");

    // 3. todo_action edit + daily_done + daily_skip
    let edited = call_mcp(
        &app,
        "todo_action",
        json!({
            "id": habit["id"],
            "version": 1,
            "action": "edit",
            "patch": {"repeat_rule": "daily", "difficulty": "hard"}
        }),
    )
    .await;
    assert_eq!(edited["repeat_rule"], "daily");
    assert_eq!(edited["difficulty"], "hard");
    assert_eq!(edited["version"], 2);

    let done = call_mcp(
        &app,
        "todo_action",
        json!({
            "id": habit["id"],
            "version": 2,
            "action": "daily_done",
            "done": true,
            "date": "2026-12-28"
        }),
    )
    .await;
    assert_eq!(done["daily_done_date"], "2026-12-28");

    let skipped = call_mcp(
        &app,
        "todo_action",
        json!({
            "id": habit["id"],
            "action": "daily_skip",
            "skip": true,
            "date": "2026-12-28"
        }),
    )
    .await;
    assert_eq!(skipped["daily_skipped_date"], "2026-12-28");
    assert_eq!(skipped["daily_done_date"], Value::Null);

    // 4. flow_switch working -> resting -> free, and flow snapshot
    let sw_work = call_mcp(
        &app,
        "flow_switch",
        json!({"mode": "working", "todo_id": habit["id"]}),
    )
    .await;
    assert_eq!(sw_work["session"]["kind"], "working");
    assert_eq!(sw_work["session"]["todo_id"], habit["id"]);

    let sw_rest = call_mcp(
        &app,
        "flow_switch",
        json!({"mode": "resting", "duration_secs": 600, "label": "Tea break"}),
    )
    .await;
    assert_eq!(sw_rest["session"]["kind"], "resting");
    assert_eq!(sw_rest["session"]["rest_target_secs"], 600);
    assert_eq!(sw_rest["closed_session"]["id"], sw_work["session"]["id"]);

    let flow_snap = call_mcp(&app, "flow", json!({})).await;
    assert_eq!(flow_snap["current_session"]["id"], sw_rest["session"]["id"]);
    assert_eq!(flow_snap["pending_proposals"]["todos"].as_array().unwrap().len(), 1);

    let sw_free = call_mcp(&app, "flow_switch", json!({"mode": "free"})).await;
    assert_eq!(sw_free["session"]["kind"], "free");

    // 5. time_profiles & set_time_profiles
    let tp = call_mcp(&app, "time_profiles", json!({})).await;
    assert_eq!(tp["workday"].as_array().unwrap().len(), 3);

    let tp_set = call_mcp(
        &app,
        "set_time_profiles",
        json!({
            "day_type": "workday",
            "profiles": [{
                "name": "自定义窗口",
                "start_min": 600,
                "end_min": 900,
                "w_important": 2.5,
                "w_urgent": 1.5,
                "w_size_short": 0.0,
                "w_size_medium": 0.5,
                "w_size_long": 1.0,
                "w_diff_easy": 0.0,
                "w_diff_hard": 1.0
            }]
        }),
    )
    .await;
    assert_eq!(tp_set["workday"].as_array().unwrap().len(), 1);
    assert_eq!(tp_set["workday"][0]["name"], "自定义窗口");
}

#[tokio::test]
async fn time_profile_governs_priority_across_deep_focus_and_light_sweep() {
    let (db, app) = server_with_share(None);
    // Monday 2026-12-28
    let deep_focus_now = ts_shanghai("2026-12-28T10:00:00"); // wd-deep-focus (09:00..12:00)
    let light_sweep_now = ts_shanghai("2026-12-28T19:30:00"); // wd-light-sweep (19:00..21:00)

    let important_deep = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Design storage engine",
            "important": true,
            "urgent": false,
            "size": "long",
            "difficulty": "hard"
        }),
        201,
    )
    .await;
    let overdue_errand = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Pick up parcel",
            "important": false,
            "urgent": false,
            "size": "short",
            "difficulty": "easy",
            "due_date": "2026-12-27"
        }),
        201,
    )
    .await;
    let plain_errand = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Clear desktop screenshots",
            "important": false,
            "urgent": false,
            "size": "short",
            "difficulty": "easy"
        }),
        201,
    )
    .await;

    // 1. In wd-deep-focus: important hard long task (4.9) beats unimportant overdue short errand (1.4)
    let deep_snap =
        flow::snapshot_at(&db, deep_focus_now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(deep_snap.active_profile.id, "wd-deep-focus");
    assert_eq!(deep_snap.top3.len(), 3);
    assert_eq!(deep_snap.top3[0].todo.id, important_deep["id"]);
    assert!((deep_snap.top3[0].score - 4.9).abs() < 1e-6);
    assert_eq!(deep_snap.top3[1].todo.id, overdue_errand["id"]);
    assert!(deep_snap.top3[1].is_overdue);
    assert!(deep_snap.top3[1].effective_urgent);
    assert!((deep_snap.top3[1].score - 1.4).abs() < 1e-6);
    assert_eq!(deep_snap.top3[2].todo.id, plain_errand["id"]);
    assert!((deep_snap.top3[2].score - (-0.5)).abs() < 1e-6);

    // 2. In wd-light-sweep: short easy errands (overdue 5.2, plain 2.9) rank above hard long task (-1.5)
    let sweep_snap =
        flow::snapshot_at(&db, light_sweep_now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(sweep_snap.active_profile.id, "wd-light-sweep");
    assert_eq!(sweep_snap.top3.len(), 3);
    assert_eq!(sweep_snap.top3[0].todo.id, overdue_errand["id"]);
    assert!((sweep_snap.top3[0].score - 5.2).abs() < 1e-6);
    assert_eq!(sweep_snap.top3[1].todo.id, plain_errand["id"]);
    assert!((sweep_snap.top3[1].score - 2.9).abs() < 1e-6);
    assert_eq!(sweep_snap.top3[2].todo.id, important_deep["id"]);
    assert!((sweep_snap.top3[2].score - (-1.5)).abs() < 1e-6);
}

#[tokio::test]
async fn continuous_flow_invariants_and_fixed_event_visibility_across_sessions() {
    let (db, app) = server_with_share(None);
    // Monday 2026-12-28
    let during_meeting = ts_shanghai("2026-12-28T10:15:00");
    let between_meetings = ts_shanghai("2026-12-28T11:15:00");

    let meeting_now = json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Architecture Review",
            "start_at_ms": ts_shanghai("2026-12-28T10:00:00"),
            "end_at_ms": ts_shanghai("2026-12-28T11:00:00")
        }),
        201,
    )
    .await;
    let meeting_next = json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "1:1 Sync",
            "start_at_ms": ts_shanghai("2026-12-28T11:30:00"),
            "end_at_ms": ts_shanghai("2026-12-28T12:00:00")
        }),
        201,
    )
    .await;

    let todo_a = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Active one-off A"}),
        201,
    )
    .await;
    let todo_b = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Other one-off B"}),
        201,
    )
    .await;
    let todo_c = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Cancel one-off C"}),
        201,
    )
    .await;

    // Start working on todo_a
    let work_a = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": todo_a["id"]}),
        200,
    )
    .await;
    let work_a_id = work_a["session"]["id"].as_str().unwrap().to_owned();

    // 1. During `working`, both active_event and next_fixed_event are cleanly populated
    let snap_working =
        flow::snapshot_at(&db, during_meeting, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap_working.current_session.as_ref().unwrap().kind, "working");
    assert_eq!(
        snap_working.active_event.as_ref().unwrap().event.id,
        meeting_now["id"]
    );
    assert_eq!(
        snap_working
            .next_fixed_event
            .as_ref()
            .unwrap()
            .occurrence
            .event
            .id,
        meeting_next["id"]
    );
    assert_eq!(snap_working.next_fixed_event.as_ref().unwrap().starts_in_mins, 75);
    assert_eq!(snap_working.gap_mins, Some(0));

    // Completing an UNRELATED todo_b does NOT interrupt the working session on todo_a
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/complete", todo_b["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;
    let snap_still_a =
        flow::snapshot_at(&db, during_meeting, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap_still_a.current_session.as_ref().unwrap().id, work_a_id);
    assert_eq!(snap_still_a.current_session.as_ref().unwrap().kind, "working");

    // 2. Completing active todo_a atomically closes working and opens a live ticking `free` session (zero gap)
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/complete", todo_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;

    let (closed_end, free_start, open_count): (i64, i64, i64) = db
        .read(|conn| {
            let closed_end: i64 = conn.query_row(
                "SELECT ended_at_ms FROM focus_sessions WHERE id = ?1",
                [&work_a_id],
                |r| r.get(0),
            )?;
            let free_start: i64 = conn.query_row(
                "SELECT started_at_ms FROM focus_sessions WHERE ended_at_ms IS NULL AND kind = 'free'",
                [],
                |r| r.get(0),
            )?;
            let open_count: i64 = conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?;
            Ok((closed_end, free_start, open_count))
        })
        .unwrap();
    assert_eq!(open_count, 1);
    assert_eq!(closed_end, free_start);

    // During `free`, active_event and next_fixed_event remain cleanly populated
    let snap_free =
        flow::snapshot_at(&db, during_meeting, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap_free.current_session.as_ref().unwrap().kind, "free");
    assert_eq!(snap_free.current_session.as_ref().unwrap().ended_at_ms, None);
    assert_eq!(
        snap_free.active_event.as_ref().unwrap().event.id,
        meeting_now["id"]
    );
    assert_eq!(
        snap_free
            .next_fixed_event
            .as_ref()
            .unwrap()
            .occurrence
            .event
            .id,
        meeting_next["id"]
    );
    assert_eq!(snap_free.gap_mins, Some(0));

    // 3. During `resting`, active_event and next_fixed_event remain cleanly populated
    json_at(
        &app,
        "POST",
        "/v1/flow/rest",
        Some("human-test"),
        json!({"duration_secs": 300}),
        200,
    )
    .await;
    let snap_resting =
        flow::snapshot_at(&db, during_meeting, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap_resting.current_session.as_ref().unwrap().kind, "resting");
    assert_eq!(
        snap_resting.active_event.as_ref().unwrap().event.id,
        meeting_now["id"]
    );
    assert_eq!(
        snap_resting
            .next_fixed_event
            .as_ref()
            .unwrap()
            .occurrence
            .event
            .id,
        meeting_next["id"]
    );
    assert_eq!(snap_resting.gap_mins, Some(0));

    // Between meetings, active_event is None and next_fixed_event is populated with exact gap across resting/working/free
    let snap_rest_gap =
        flow::snapshot_at(&db, between_meetings, None, "Asia/Shanghai", false).unwrap();
    assert!(snap_rest_gap.active_event.is_none());
    assert_eq!(
        snap_rest_gap
            .next_fixed_event
            .as_ref()
            .unwrap()
            .occurrence
            .event
            .id,
        meeting_next["id"]
    );
    assert_eq!(snap_rest_gap.gap_mins, Some(15));

    // 4. Cancelling active todo_c also transitions atomically into a live ticking `free` session (zero gap)
    let work_c = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": todo_c["id"]}),
        200,
    )
    .await;
    let work_c_id = work_c["session"]["id"].as_str().unwrap().to_owned();

    let snap_work_gap =
        flow::snapshot_at(&db, between_meetings, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap_work_gap.current_session.as_ref().unwrap().kind, "working");
    assert!(snap_work_gap.active_event.is_none());
    assert_eq!(snap_work_gap.gap_mins, Some(15));

    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/cancel", todo_c["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;

    let snap_after_cancel =
        flow::snapshot_at(&db, between_meetings, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(
        snap_after_cancel.current_session.as_ref().unwrap().kind,
        "free"
    );
    assert_eq!(
        snap_after_cancel.current_session.as_ref().unwrap().ended_at_ms,
        None
    );
    assert!(snap_after_cancel.active_event.is_none());
    assert_eq!(snap_after_cancel.gap_mins, Some(15));

    let (cancel_end, cancel_free_start): (i64, i64) = db
        .read(|conn| {
            let cancel_end: i64 = conn.query_row(
                "SELECT ended_at_ms FROM focus_sessions WHERE id = ?1",
                [&work_c_id],
                |r| r.get(0),
            )?;
            let cancel_free_start: i64 = conn.query_row(
                "SELECT started_at_ms FROM focus_sessions WHERE ended_at_ms IS NULL AND kind = 'free'",
                [],
                |r| r.get(0),
            )?;
            Ok((cancel_end, cancel_free_start))
        })
        .unwrap();
    assert_eq!(cancel_end, cancel_free_start);
}

#[tokio::test]
async fn event_cancel_and_dismiss_close_linked_working_session_atomically() {
    let (db, app) = server_with_share(None);
    let now = db::now_ms();

    let ev_active = json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Design Review",
            "start_at_ms": now,
            "end_at_ms": now + 3_600_000
        }),
        201,
    )
    .await;
    let ev_other = json_at(
        &app,
        "POST",
        "/v1/events",
        Some("human-test"),
        json!({
            "title": "Unrelated Meeting",
            "start_at_ms": now,
            "end_at_ms": now + 3_600_000
        }),
        201,
    )
    .await;
    let ev_tentative = json_at(
        &app,
        "POST",
        "/v1/events/proposals",
        Some("agent-test"),
        json!({
            "title": "Tentative Sync",
            "start_at_ms": now,
            "end_at_ms": now + 1_800_000
        }),
        201,
    )
    .await;

    // 1. Start working on ev_active; editing its title syncs the open session label
    let work_ev = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"event_id": ev_active["id"]}),
        200,
    )
    .await;
    let work_ev_id = work_ev["session"]["id"].as_str().unwrap().to_owned();
    assert_eq!(work_ev["session"]["label"], "Design Review");

    json_at(
        &app,
        "PATCH",
        &format!("/v1/events/{}", ev_active["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1, "title": "Design Review v2"}),
        200,
    )
    .await;
    let snap_edited = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_edited["current_session"]["id"], work_ev_id);
    assert_eq!(snap_edited["current_session"]["label"], "Design Review v2");

    // 2. Cancelling an UNRELATED event does NOT disturb the active session on ev_active
    json_at(
        &app,
        "POST",
        &format!("/v1/events/{}/cancel", ev_other["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;
    let snap_still = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_still["current_session"]["id"], work_ev_id);
    assert_eq!(snap_still["current_session"]["kind"], "working");

    // 3. Cancelling ev_active atomically closes working session and opens a ticking free session
    json_at(
        &app,
        "POST",
        &format!("/v1/events/{}/cancel", ev_active["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 2}),
        200,
    )
    .await;
    let (closed_end, free_start, open_count): (i64, i64, i64) = db
        .read(|conn| {
            let closed_end: i64 = conn.query_row(
                "SELECT ended_at_ms FROM focus_sessions WHERE id = ?1",
                [&work_ev_id],
                |r| r.get(0),
            )?;
            let free_start: i64 = conn.query_row(
                "SELECT started_at_ms FROM focus_sessions WHERE ended_at_ms IS NULL AND kind = 'free'",
                [],
                |r| r.get(0),
            )?;
            let open_count: i64 = conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?;
            Ok((closed_end, free_start, open_count))
        })
        .unwrap();
    assert_eq!(open_count, 1);
    assert_eq!(closed_end, free_start);

    // 4. Dismissing a tentative event linked to an open working session also closes it to free
    let ev_tent_id = ev_tentative["id"].as_str().unwrap().to_owned();
    db.write(|tx| {
        let ts = db::change_time(tx)?;
        tx.execute(
            "UPDATE focus_sessions SET ended_at_ms = ?1, updated_at_ms = ?1 WHERE ended_at_ms IS NULL",
            [ts],
        )?;
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,event_id,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('sess-tent-ev','working',?1,'Tentative Sync',?2,NULL,?2,?2)",
            rusqlite::params![&ev_tent_id, ts],
        )?;
        Ok(())
    })
    .unwrap();

    json_at(
        &app,
        "POST",
        &format!("/v1/events/{ev_tent_id}/dismiss"),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;

    let (dismiss_end, dismiss_free_start, dismiss_open_count): (i64, i64, i64) = db
        .read(|conn| {
            let closed_end: i64 = conn.query_row(
                "SELECT ended_at_ms FROM focus_sessions WHERE id = 'sess-tent-ev'",
                [],
                |r| r.get(0),
            )?;
            let free_start: i64 = conn.query_row(
                "SELECT started_at_ms FROM focus_sessions WHERE ended_at_ms IS NULL AND kind = 'free'",
                [],
                |r| r.get(0),
            )?;
            let open_count: i64 = conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?;
            Ok((closed_end, free_start, open_count))
        })
        .unwrap();
    assert_eq!(dismiss_open_count, 1);
    assert_eq!(dismiss_end, dismiss_free_start);
}

#[tokio::test]
async fn habit_daily_skip_today_closes_working_session_while_daily_done_and_other_dates_preserve_it()
{
    let (db, app) = server_with_share(None);
    let zone = time::zone("Asia/Shanghai").unwrap();
    let today_date = time::day_of(db::now_ms(), &zone).unwrap();
    let tomorrow_str = today_date.tomorrow().unwrap().to_string();
    let today_str = today_date.to_string();

    let habit_a = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Read 20 pages", "repeat_rule": "daily"}),
        201,
    )
    .await;
    let habit_b = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Stretch", "repeat_rule": "daily"}),
        201,
    )
    .await;

    let work_a = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": habit_a["id"]}),
        200,
    )
    .await;
    let work_a_id = work_a["session"]["id"].as_str().unwrap().to_owned();

    // 1. Editing active todo title updates the mirrored open session label
    json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{}", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1, "title": "Read 30 pages"}),
        200,
    )
    .await;
    let snap_renamed = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_renamed["current_session"]["id"], work_a_id);
    assert_eq!(snap_renamed["current_session"]["label"], "Read 30 pages");

    // 2. daily-done for today does NOT close active working session (anti-guilt continued focus)
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-done", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 2, "done": true}),
        200,
    )
    .await;
    let snap_done = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_done["current_session"]["id"], work_a_id);
    assert_eq!(snap_done["current_session"]["kind"], "working");

    // 3. daily-skip for a DIFFERENT date (tomorrow) does NOT close today's working session
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 3, "skip": true, "date": tomorrow_str}),
        200,
    )
    .await;
    let snap_tomorrow = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_tomorrow["current_session"]["id"], work_a_id);
    assert_eq!(snap_tomorrow["current_session"]["kind"], "working");

    // 4. daily-skip on UNRELATED habit_b for today does NOT close habit_a's working session
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit_b["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 1, "skip": true}),
        200,
    )
    .await;
    let snap_other = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_other["current_session"]["id"], work_a_id);

    // 5. daily-skip with skip=false for today does NOT close habit_a's working session
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 4, "skip": false, "date": today_str}),
        200,
    )
    .await;
    let snap_unskip = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_unskip["current_session"]["id"], work_a_id);

    // 6. daily-skip with skip=true for today atomically closes habit_a's working session into free
    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 5, "skip": true}),
        200,
    )
    .await;
    let (closed_end, free_start, open_count): (i64, i64, i64) = db
        .read(|conn| {
            let closed_end: i64 = conn.query_row(
                "SELECT ended_at_ms FROM focus_sessions WHERE id = ?1",
                [&work_a_id],
                |r| r.get(0),
            )?;
            let free_start: i64 = conn.query_row(
                "SELECT started_at_ms FROM focus_sessions WHERE ended_at_ms IS NULL AND kind = 'free'",
                [],
                |r| r.get(0),
            )?;
            let open_count: i64 = conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?;
            Ok((closed_end, free_start, open_count))
        })
        .unwrap();
    assert_eq!(open_count, 1);
    assert_eq!(closed_end, free_start);

    // 7. Re-starting habit_a after already skipped today and calling daily-skip(skip=true) again still closes it
    let work_a2 = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": habit_a["id"], "label": "Custom Label"}),
        200,
    )
    .await;
    let work_a2_id = work_a2["session"]["id"].as_str().unwrap().to_owned();

    // Editing todo title must NOT overwrite an explicit custom session label
    json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{}", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"version": 6, "title": "Read 40 pages"}),
        200,
    )
    .await;
    let snap_custom = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_custom["current_session"]["label"], "Custom Label");

    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{}/daily-skip", habit_a["id"].as_str().unwrap()),
        Some("human-test"),
        json!({"skip": true}),
        200,
    )
    .await;
    let snap_reskip = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(snap_reskip["current_session"]["kind"], "free");
    assert_ne!(snap_reskip["current_session"]["id"], work_a2_id);
}

#[tokio::test]
async fn completed_today_includes_oneoff_done_todos_and_habits_sorted_cleanly() {
    let (db, app) = server_with_share(Some("share-completed-test"));
    let now = ts_shanghai("2026-12-28T15:00:00");
    let t_yesterday = ts_shanghai("2026-12-27T23:59:59");
    let t_early = ts_shanghai("2026-12-28T09:00:00");
    let t_tie = ts_shanghai("2026-12-28T10:00:00");
    let t_habit = ts_shanghai("2026-12-28T11:00:00");
    let t_late = ts_shanghai("2026-12-28T13:00:00");
    let t_tomorrow = ts_shanghai("2026-12-29T00:00:00");

    db.write(|tx| {
        let mut insert = tx.prepare(
            "INSERT INTO todos(
                id,list_slug,source,source_ref,external_id,title,notes,status,priority,
                completed_at_ms,version,created_at_ms,updated_at_ms,repeat_rule,daily_done_date
             ) VALUES (?1,'inbox','manual',?2,?3,?4,?5,?6,2,?7,1,?8,?9,?10,?11)",
        )?;
        // Excluded: completed yesterday
        insert.execute(rusqlite::params![
            "todo-yesterday", None::<&str>, None::<&str>, "Yesterday done", "", "done",
            Some(t_yesterday), t_yesterday, t_yesterday, None::<&str>, None::<&str>
        ])?;
        // Excluded: completed at exact tomorrow midnight (exclusive upper bound)
        insert.execute(rusqlite::params![
            "todo-tomorrow", None::<&str>, None::<&str>, "Tomorrow done", "", "done",
            Some(t_tomorrow), t_tomorrow, t_tomorrow, None::<&str>, None::<&str>
        ])?;
        // Excluded: cancelled one-off
        insert.execute(rusqlite::params![
            "todo-cancelled", None::<&str>, None::<&str>, "Cancelled", "", "cancelled",
            None::<i64>, t_early, t_early, None::<&str>, None::<&str>
        ])?;
        // Included: one-off completed early today (with private fields to verify public sanitization)
        insert.execute(rusqlite::params![
            "todo-early", Some("mail://secret"), Some("ext-early"), "One-off early", "PRIVATE NOTE", "done",
            Some(t_early), t_early, t_early, None::<&str>, None::<&str>
        ])?;
        // Included: two tied one-offs at t_tie -> must sort deterministically by id ASC (tie-a before tie-b)
        insert.execute(rusqlite::params![
            "todo-tie-b", None::<&str>, None::<&str>, "Tie B", "", "done",
            Some(t_tie), t_tie, t_tie, None::<&str>, None::<&str>
        ])?;
        insert.execute(rusqlite::params![
            "todo-tie-a", None::<&str>, None::<&str>, "Tie A", "", "done",
            Some(t_tie), t_tie, t_tie, None::<&str>, None::<&str>
        ])?;
        // Included: repeating habit marked daily_done for 2026-12-28
        insert.execute(rusqlite::params![
            "habit-mid", None::<&str>, None::<&str>, "Daily meditation", "HABIT NOTE", "todo",
            None::<i64>, t_early, t_habit, Some("daily"), Some("2026-12-28")
        ])?;
        // Included: one-off completed late today (with updated_at_ms > completed_at_ms; primary sort uses completed_at_ms)
        insert.execute(rusqlite::params![
            "todo-late", None::<&str>, None::<&str>, "One-off late", "", "done",
            Some(t_late), t_early, t_late + 60_000, None::<&str>, None::<&str>
        ])?;
        // Excluded: repeating habit with status='done' (repeat_rule IS NOT NULL)
        insert.execute(rusqlite::params![
            "habit-archived-done", None::<&str>, None::<&str>, "Archived habit", "", "done",
            Some(t_late), t_early, t_late, Some("daily"), None::<&str>
        ])?;
        Ok(())
    })
    .unwrap();

    let snap = flow::snapshot_at(&db, now, None, "Asia/Shanghai", true).unwrap();
    let ids: Vec<&str> = snap.completed_today.iter().map(|t| t.id.as_str()).collect();
    assert_eq!(
        ids,
        vec![
            "todo-late",
            "habit-mid",
            "todo-tie-a",
            "todo-tie-b",
            "todo-early",
        ]
    );

    // PublicFlowSnapshot preserves completed_today while sanitizing private fields
    let public = flow::PublicFlowSnapshot::from_flow(snap);
    assert_eq!(public.completed_today.len(), 5);
    let early_pub = public
        .completed_today
        .iter()
        .find(|t| t.id == "todo-early")
        .unwrap();
    assert_eq!(early_pub.fields.notes, "");
    assert_eq!(early_pub.source_ref, None);
    assert_eq!(early_pub.external_id, None);
    let habit_pub = public
        .completed_today
        .iter()
        .find(|t| t.id == "habit-mid")
        .unwrap();
    assert_eq!(habit_pub.fields.notes, "");

    // End-to-end HTTP complete -> appears in GET /v1/flow completed_today; reopen -> removed
    let live_todo = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({"title": "Ship backend fix"}),
        201,
    )
    .await;
    let live_id = live_todo["id"].as_str().unwrap();

    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{live_id}/complete"),
        Some("human-test"),
        json!({"version": 1}),
        200,
    )
    .await;
    let flow_after_complete =
        json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert!(
        flow_after_complete["completed_today"]
            .as_array()
            .unwrap()
            .iter()
            .any(|t| t["id"] == live_id),
        "completed one-off todo must appear in /v1/flow completed_today"
    );

    json_at(
        &app,
        "POST",
        &format!("/v1/todos/{live_id}/reopen"),
        Some("human-test"),
        json!({"version": 2}),
        200,
    )
    .await;
    let flow_after_reopen =
        json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert!(
        flow_after_reopen["completed_today"]
            .as_array()
            .unwrap()
            .iter()
            .all(|t| t["id"] != live_id),
        "reopened one-off todo must leave completed_today"
    );
}

#[tokio::test]
async fn switch_tx_monotonic_boundary_and_soft_nudge_distinct_gaps_and_over_24h() {
    let (db, app) = server_with_share(None);

    // Part A: switch_tx preserves strict monotonic boundary when open session started_at_ms > now
    let future_start = db::now_ms() + 3_600_000;
    db.write(|tx| {
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('sess-future','working','Clock rollback task',?1,NULL,?1,?1)",
            [future_start],
        )?;
        Ok(())
    })
    .unwrap();

    let to_rest = json_at(
        &app,
        "POST",
        "/v1/flow/rest",
        Some("human-test"),
        json!({"duration_secs": 300}),
        200,
    )
    .await;
    assert_eq!(to_rest["closed_session"]["id"], "sess-future");
    assert_eq!(to_rest["closed_session"]["ended_at_ms"], future_start);
    assert_eq!(to_rest["session"]["started_at_ms"], future_start);

    let to_free = json_at(
        &app,
        "POST",
        "/v1/flow/free",
        Some("human-test"),
        json!({}),
        200,
    )
    .await;
    assert_eq!(to_free["closed_session"]["ended_at_ms"], future_start);
    assert_eq!(to_free["session"]["started_at_ms"], future_start);

    let to_work = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"label": "Next focus"}),
        200,
    )
    .await;
    assert_eq!(to_work["closed_session"]["ended_at_ms"], future_start);
    assert_eq!(to_work["session"]["started_at_ms"], future_start);

    // Verify all rows form a non-overlapping contiguous monotonic chain in insertion order
    let intervals: Vec<(i64, Option<i64>)> = db
        .read(|conn| {
            Ok(conn
                .prepare("SELECT started_at_ms, ended_at_ms FROM focus_sessions ORDER BY rowid ASC")?
                .query_map([], |r| Ok((r.get(0)?, r.get(1)?)))?
                .collect::<rusqlite::Result<_>>()?)
        })
        .unwrap();
    assert_eq!(intervals.len(), 4);
    for pair in intervals.windows(2) {
        let (s0, e0) = pair[0];
        let (s1, _) = pair[1];
        let e0 = e0.expect("non-final session must be closed");
        assert!(e0 >= s0);
        assert_eq!(e0, s1, "sessions must be contiguous with zero overlap");
    }

    // Part B: compute_soft_nudge distinguishes separate fallback-free gaps and >24h sessions
    // Tuesday 2026-12-29 workday defaults have fallback gaps at 12:00..14:00 (720..840) and 18:00..19:00 (1080..1140)
    let gap1_start = ts_shanghai("2026-12-29T12:30:00");
    let gap1_later = ts_shanghai("2026-12-29T13:30:00");
    let gap2_time = ts_shanghai("2026-12-29T18:30:00");

    db.write(|tx| {
        tx.execute("DELETE FROM focus_sessions", [])?;
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('sess-gap1','working','Noon flow',?1,NULL,?1,?1)",
            [gap1_start],
        )?;
        Ok(())
    })
    .unwrap();

    // Still inside the same fallback-free gap (720..840) -> no nudge
    let same_gap = flow::snapshot_at(&db, gap1_later, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(same_gap.active_profile.id, "fallback-free");
    assert!(!same_gap.soft_nudge.window_changed_since_session_start);
    assert_eq!(same_gap.soft_nudge.message, None);

    // Crossed afternoon core-exec into evening fallback-free gap (1080..1140) -> nudge fires!
    let diff_gap = flow::snapshot_at(&db, gap2_time, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(diff_gap.active_profile.id, "fallback-free");
    assert!(diff_gap.soft_nudge.window_changed_since_session_start);
    assert_eq!(
        diff_gap.soft_nudge.previous_profile_name.as_deref(),
        Some("自由时间")
    );
    assert_eq!(diff_gap.soft_nudge.current_profile_name, "自由时间");
    assert!(diff_gap.soft_nudge.message.is_some());

    // >24h session starting Monday 09:30 (wd-deep-focus) evaluated Tuesday 10:00 (same wd-deep-focus ID) -> nudge fires!
    let mon_morning = ts_shanghai("2026-12-28T09:30:00");
    let mon_same_window = ts_shanghai("2026-12-28T10:30:00");
    let tue_same_profile = ts_shanghai("2026-12-29T10:00:00");
    db.write(|tx| {
        tx.execute("DELETE FROM focus_sessions", [])?;
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('sess-24h','working','Marathon session',?1,NULL,?1,?1)",
            [mon_morning],
        )?;
        Ok(())
    })
    .unwrap();

    let same_day = flow::snapshot_at(&db, mon_same_window, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(same_day.active_profile.id, "wd-deep-focus");
    assert!(!same_day.soft_nudge.window_changed_since_session_start);

    let next_day = flow::snapshot_at(&db, tue_same_profile, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(next_day.active_profile.id, "wd-deep-focus");
    assert!(next_day.soft_nudge.window_changed_since_session_start);
    assert_eq!(
        next_day.soft_nudge.previous_profile_name.as_deref(),
        Some("深度专注")
    );
    assert_eq!(next_day.soft_nudge.current_profile_name, "深度专注");
    assert!(next_day.soft_nudge.message.is_some());
}

#[tokio::test]
async fn ensure_open_session_is_idempotent_and_preserves_continuity() {
    let (db, _app) = server_with_share(None);

    // 1. Fresh DB starts with 0 rows; ensure_open_session inserts an open `free` session.
    let initial = flow::ensure_open_session(&db).unwrap();
    assert_eq!(initial.kind, "free");
    assert_eq!(initial.label, "自由时间");
    assert_eq!(initial.ended_at_ms, None);

    let cursor_after_first = db.read(|c| Ok(db::cursor(c)?)).unwrap();

    // 2. Calling again is a strict no-op: returns same session and does not advance change_clock.
    let second = flow::ensure_open_session(&db).unwrap();
    assert_eq!(second.id, initial.id);
    assert_eq!(
        db.read(|c| Ok(db::cursor(c)?)).unwrap(),
        cursor_after_first
    );

    // 3. When an open `working` session is active, ensure_open_session leaves it untouched.
    let started = flow::start(
        &db,
        flow::StartFlowRequest {
            label: Some("Deep work".into()),
            ..Default::default()
        },
    )
    .unwrap();
    let kept = flow::ensure_open_session(&db).unwrap();
    assert_eq!(kept.id, started.session.id);
    assert_eq!(kept.kind, "working");

    // 4. If historical closed rows exist with no open row, ensure_open_session bridges contiguously.
    let closed_end = ts_shanghai("2026-12-28T09:30:00");
    db.write(|tx| {
        tx.execute("DELETE FROM focus_sessions", [])?;
        tx.execute(
            "INSERT INTO focus_sessions(id,kind,label,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES ('hist-1','working','Morning sprint',?1,?2,?1,?2)",
            rusqlite::params![closed_end - 1_800_000, closed_end],
        )?;
        Ok(())
    })
    .unwrap();

    let bridged = flow::ensure_open_session(&db).unwrap();
    assert_eq!(bridged.kind, "free");
    assert_eq!(bridged.started_at_ms, closed_end);
    assert_eq!(bridged.ended_at_ms, None);

    let open_count: i64 = db
        .read(|conn| {
            Ok(conn.query_row(
                "SELECT count(*) FROM focus_sessions WHERE ended_at_ms IS NULL",
                [],
                |r| r.get(0),
            )?)
        })
        .unwrap();
    assert_eq!(open_count, 1);
}

#[tokio::test]
async fn migration_0007_upgrades_v6_database_with_empty_inferred_fields() {
    let temp = tempfile::tempdir().unwrap();
    let db_path = temp.path().join("legacy_v6.db");
    {
        let conn = rusqlite::Connection::open(&db_path).unwrap();
        conn.execute_batch(include_str!("../migrations/0001_init.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0002_sync_recovery.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0003_web_sessions.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0004_goals_and_tracking.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0005_workdays.sql"))
            .unwrap();
        conn.execute_batch(include_str!("../migrations/0006_flow_and_ranking.sql"))
            .unwrap();
        conn.pragma_update(None, "user_version", 6).unwrap();
        conn.execute(
            "INSERT INTO todos(id,list_slug,source,title,notes,status,priority,version,created_at_ms,updated_at_ms,important,urgent,size,difficulty)
             VALUES ('todo_v6','inbox','manual','Legacy v6 task','still works','todo',2,1,2000,2000,1,0,'medium','hard')",
            [],
        )
        .unwrap();
    }

    let db = Db::open(&db_path).unwrap();
    let schema_ver: u32 = db
        .read(|conn| Ok(conn.pragma_query_value(None, "user_version", |r| r.get(0))?))
        .unwrap();
    assert_eq!(schema_ver, 9);

    let (app_state, _) = App::new(db, options_with_share(Some("share-test"))).unwrap();
    let app = server::router(app_state);

    let fetched = json_at(
        &app,
        "GET",
        "/v1/todos/todo_v6",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(fetched["id"], "todo_v6");
    assert_eq!(fetched["important"], true);
    assert_eq!(fetched["size"], "medium");
    assert_eq!(fetched["difficulty"], "hard");
    assert_eq!(fetched["inferred_fields"], json!([]));
}

#[tokio::test]
async fn inferred_fields_validation_human_override_and_public_sanitization() {
    let (_, app) = server_with_share(Some("share-secret"));

    // Reject unknown field names with 400
    for bad in [
        json!({"title": "bad inferred", "inferred_fields": ["title"]}),
        json!({"title": "bad inferred 2", "inferred_fields": ["size", "due_date"]}),
        json!({"title": "bad inferred empty", "inferred_fields": [""]}),
    ] {
        json_at(&app, "POST", "/v1/todos", Some("agent-test"), bad, 400).await;
    }

    // Agent writes unsorted duplicate inferred_fields -> canonicalized (dedup + sorted)
    let created = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("agent-test"),
        json!({
            "title": "Draft quarterly architecture RFC",
            "notes": "Private spec notes",
            "important": true,
            "urgent": false,
            "size": "long",
            "difficulty": "hard",
            "inferred_fields": ["size", "important", "difficulty", "size"]
        }),
        201,
    )
    .await;
    let id = created["id"].as_str().unwrap();
    assert_eq!(created["source"], "agent");
    assert_eq!(
        created["inferred_fields"],
        json!(["difficulty", "important", "size"])
    );

    // Agent patch touching `size` without passing `inferred_fields` keeps inferred_fields intact
    let agent_patched = json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{id}"),
        Some("agent-test"),
        json!({"version": 1, "size": "medium"}),
        200,
    )
    .await;
    assert_eq!(agent_patched["size"], "medium");
    assert_eq!(
        agent_patched["inferred_fields"],
        json!(["difficulty", "important", "size"])
    );

    // Human patch touching only `notes` (non-inferable) preserves inferred_fields
    let human_notes = json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{id}"),
        Some("human-test"),
        json!({"version": 2, "notes": "Updated notes by human"}),
        200,
    )
    .await;
    assert_eq!(
        human_notes["inferred_fields"],
        json!(["difficulty", "important", "size"])
    );

    // Human patch touching `size` & `difficulty` without passing `inferred_fields` auto-clears only those two
    let human_override = json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{id}"),
        Some("human-test"),
        json!({"version": 3, "size": "long", "difficulty": "hard"}),
        200,
    )
    .await;
    assert_eq!(human_override["size"], "long");
    assert_eq!(human_override["inferred_fields"], json!(["important"]));

    // Human patch explicitly passing `inferred_fields` validates & applies directly
    json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{id}"),
        Some("human-test"),
        json!({"version": 4, "inferred_fields": ["bogus"]}),
        400,
    )
    .await;
    let human_explicit = json_at(
        &app,
        "PATCH",
        &format!("/v1/todos/{id}"),
        Some("human-test"),
        json!({"version": 4, "inferred_fields": ["urgent", "important", "urgent"]}),
        200,
    )
    .await;
    assert_eq!(
        human_explicit["inferred_fields"],
        json!(["important", "urgent"])
    );

    // Agent proposal + Human confirm with patch auto-clears patched field
    let proposal = json_at(
        &app,
        "POST",
        "/v1/todos/proposals",
        Some("agent-test"),
        json!({
            "title": "Morning stretch",
            "repeat_rule": "daily",
            "size": "short",
            "inferred_fields": ["repeat_rule", "size"]
        }),
        201,
    )
    .await;
    let prop_id = proposal["id"].as_str().unwrap();
    let confirmed = json_at(
        &app,
        "POST",
        &format!("/v1/todos/{prop_id}/confirm"),
        Some("human-test"),
        json!({"version": 1, "patch": {"repeat_rule": "weekdays"}}),
        200,
    )
    .await;
    assert_eq!(confirmed["status"], "todo");
    assert_eq!(confirmed["repeat_rule"], "weekdays");
    assert_eq!(confirmed["inferred_fields"], json!(["size"]));

    // Authenticated /v1/flow exposes inferred_fields, while PublicFlowSnapshot clears them
    let private_flow = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    let private_item = private_flow["top3"]
        .as_array()
        .unwrap()
        .iter()
        .chain(private_flow["rest"].as_array().unwrap().iter())
        .find(|item| item["todo"]["id"] == id)
        .expect("todo present in private flow");
    assert_eq!(
        private_item["todo"]["inferred_fields"],
        json!(["important", "urgent"])
    );

    let public_flow = json_at(
        &app,
        "GET",
        "/v1/public/share-secret/flow",
        None,
        Value::Null,
        200,
    )
    .await;
    let public_item = public_flow["top3"]
        .as_array()
        .unwrap()
        .iter()
        .chain(public_flow["rest"].as_array().unwrap().iter())
        .find(|item| item["todo"]["id"] == id)
        .expect("todo present in public flow");
    assert_eq!(public_item["todo"]["inferred_fields"], json!([]));
    assert_eq!(public_item["todo"]["notes"], "");
}

#[tokio::test]
async fn mcp_tools_list_exposes_inferred_fields_schema_and_prompts() {
    let (_, app) = server_with_share(None);

    let list_res = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 1,
            "method": "tools/list",
            "params": {}
        }),
        200,
    )
    .await;
    let tools = list_res["result"]["tools"].as_array().unwrap();

    for tool_name in ["add_todo", "propose_todo"] {
        let tool = tools
            .iter()
            .find(|t| t["name"] == tool_name)
            .unwrap_or_else(|| panic!("missing tool {tool_name}"));
        let desc = tool["description"].as_str().unwrap();
        assert!(
            desc.contains("inferred_fields"),
            "{tool_name} description should guide inferred_fields: {desc}"
        );
        let props = &tool["inputSchema"]["properties"];
        for field in [
            "important",
            "urgent",
            "size",
            "difficulty",
            "repeat_rule",
            "inferred_fields",
        ] {
            let field_desc = props[field]["description"]
                .as_str()
                .unwrap_or_else(|| panic!("{tool_name}.{field} missing description"));
            assert!(
                !field_desc.trim().is_empty(),
                "{tool_name}.{field} description must be non-empty"
            );
        }
        assert_eq!(
            props["inferred_fields"]["items"]["enum"],
            json!(["important", "urgent", "size", "difficulty", "repeat_rule"])
        );
    }

    let todo_action = tools
        .iter()
        .find(|t| t["name"] == "todo_action")
        .expect("missing todo_action");
    let action_desc = todo_action["description"].as_str().unwrap();
    assert!(action_desc.contains("backfill"));
    assert!(action_desc.contains("inferred_fields"));
    let patch_desc = todo_action["inputSchema"]["properties"]["patch"]["description"]
        .as_str()
        .expect("todo_action.patch missing description");
    assert!(patch_desc.contains("inferred_fields"));

    // Verify MCP add_todo + todo_action(edit) backfill with inferred_fields end-to-end
    let added = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 2,
            "method": "tools/call",
            "params": {
                "name": "add_todo",
                "arguments": {
                    "title": "Refactor auth middleware",
                    "important": true,
                    "size": "long",
                    "difficulty": "hard",
                    "inferred_fields": ["size", "difficulty", "important"]
                }
            }
        }),
        200,
    )
    .await;
    assert_eq!(added["result"]["isError"], false);
    let todo = &added["result"]["structuredContent"];
    assert_eq!(
        todo["inferred_fields"],
        json!(["difficulty", "important", "size"])
    );

    // Human MCP edit backfilling/confirming `size` auto-clears `size` from inferred_fields
    let edited = json_at(
        &app,
        "POST",
        "/mcp",
        Some("human-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 3,
            "method": "tools/call",
            "params": {
                "name": "todo_action",
                "arguments": {
                    "id": todo["id"],
                    "version": 1,
                    "action": "edit",
                    "patch": {"size": "medium"}
                }
            }
        }),
        200,
    )
    .await;
    assert_eq!(edited["result"]["isError"], false);
    assert_eq!(
        edited["result"]["structuredContent"]["inferred_fields"],
        json!(["difficulty", "important"])
    );
}

#[tokio::test]
async fn defer_postpones_without_mutating_due_date_closes_working_and_resurfaces_on_time() {
    let (db, app) = server_with_share(Some("share-defer"));
    let t_now = ts_shanghai("2026-12-28T10:00:00");
    let t_later = ts_shanghai("2026-12-28T18:00:00");
    let t_after = ts_shanghai("2026-12-28T18:00:01");

    // Create a task with a hard due_date and notes
    let created = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "洗羽绒服",
            "notes": "Private laundry note",
            "due_date": "2026-12-28",
            "important": true,
            "size": "medium",
            "difficulty": "hard"
        }),
        201,
    )
    .await;
    let id = created["id"].as_str().unwrap();
    assert_eq!(created["deferred_until_ms"], Value::Null);

    // Start focus on this task
    let started = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": id}),
        200,
    )
    .await;
    assert_eq!(started["session"]["kind"], "working");
    assert_eq!(started["session"]["todo_id"], id);

    // Defer via POST /v1/todos/{id}/defer into the future -> preserves due_date & closes working session to free
    let future_ms = db::now_ms() + 3_600_000;
    let deferred = json_at(
        &app,
        "POST",
        &format!("/v1/todos/{id}/defer"),
        Some("human-test"),
        json!({"version": 1, "until_ms": future_ms}),
        200,
    )
    .await;
    assert_eq!(deferred["deferred_until_ms"], future_ms);
    assert_eq!(deferred["due_date"], "2026-12-28");

    let live_flow = json_at(&app, "GET", "/v1/flow", Some("human-test"), Value::Null, 200).await;
    assert_eq!(live_flow["current_session"]["kind"], "free");
    assert!(
        live_flow["top3"]
            .as_array()
            .unwrap()
            .iter()
            .chain(live_flow["rest"].as_array().unwrap().iter())
            .all(|r| r["todo"]["id"] != id),
        "deferred task must be excluded from active ranked queue"
    );
    assert!(
        live_flow["deferred"]
            .as_array()
            .unwrap()
            .iter()
            .any(|t| t["id"] == id),
        "deferred task must appear in flow.deferred"
    );

    // PublicFlowSnapshot sanitizes private notes on deferred tasks
    let pub_flow = json_at(
        &app,
        "GET",
        "/v1/public/share-defer/flow",
        None,
        Value::Null,
        200,
    )
    .await;
    let pub_def = pub_flow["deferred"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == id)
        .expect("deferred item present in public snapshot");
    assert_eq!(pub_def["notes"], "");

    // Deterministic time-based resurfacing: set deferred_until_ms = t_later
    let set_fixed = json_at(
        &app,
        "POST",
        &format!("/v1/todos/{id}/defer"),
        Some("human-test"),
        json!({"version": 2, "until_ms": t_later}),
        200,
    )
    .await;
    assert_eq!(set_fixed["deferred_until_ms"], t_later);

    let before_snap = flow::snapshot_at(&db, t_now, None, "Asia/Shanghai", false).unwrap();
    assert!(before_snap.deferred.iter().any(|t| t.id == id));
    assert!(before_snap.top3.iter().all(|r| r.todo.id != id));

    let after_snap = flow::snapshot_at(&db, t_after, None, "Asia/Shanghai", false).unwrap();
    assert!(after_snap.deferred.iter().all(|t| t.id != id));
    assert!(after_snap.top3.iter().any(|r| r.todo.id == id));

    // Starting focus on a deferred task automatically clears deferred_until_ms
    let resumed = json_at(
        &app,
        "POST",
        "/v1/flow/start",
        Some("human-test"),
        json!({"todo_id": id}),
        200,
    )
    .await;
    assert_eq!(resumed["session"]["todo_id"], id);
    let fetched = json_at(
        &app,
        "GET",
        &format!("/v1/todos/{id}"),
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(fetched["deferred_until_ms"], Value::Null);

    // MCP todo_action(action="defer") works end-to-end (set and clear)
    let v = fetched["version"].as_i64().unwrap();
    let mcp_defer = json_at(
        &app,
        "POST",
        "/mcp",
        Some("human-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 10,
            "method": "tools/call",
            "params": {
                "name": "todo_action",
                "arguments": {
                    "id": id,
                    "version": v,
                    "action": "defer",
                    "until_ms": t_later
                }
            }
        }),
        200,
    )
    .await;
    assert_eq!(mcp_defer["result"]["isError"], false);
    assert_eq!(
        mcp_defer["result"]["structuredContent"]["deferred_until_ms"],
        t_later
    );

    let mcp_clear = json_at(
        &app,
        "POST",
        "/mcp",
        Some("human-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 11,
            "method": "tools/call",
            "params": {
                "name": "todo_action",
                "arguments": {
                    "id": id,
                    "version": v + 1,
                    "action": "defer",
                    "until_ms": Value::Null
                }
            }
        }),
        200,
    )
    .await;
    assert_eq!(mcp_clear["result"]["isError"], false);
    assert_eq!(
        mcp_clear["result"]["structuredContent"]["deferred_until_ms"],
        Value::Null
    );
}

#[tokio::test]
async fn settings_bounds_validation_and_dynamic_size_aware_auto_urgency() {
    let (db, app) = server_with_share(None);
    // Monday 2026-12-28 10:00 CST (wd-deep-focus)
    let now = ts_shanghai("2026-12-28T10:00:00");

    // 1. Default settings returned by GET /v1/settings
    let defaults = json_at(
        &app,
        "GET",
        "/v1/settings",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(defaults["auto_urgent_enabled"], true);
    assert_eq!(defaults["auto_urgent_short_mins"], 1440);
    assert_eq!(defaults["auto_urgent_medium_mins"], 1440);
    assert_eq!(defaults["auto_urgent_long_mins"], 2880);
    assert_eq!(defaults["auto_sleep_enabled"], true);
    assert_eq!(defaults["expected_bedtime_min"], 1380);
    assert_eq!(defaults["lie_in_bed_mins"], 15);
    assert_eq!(defaults["min_sleep_screen_off_mins"], 60);
    assert_eq!(defaults["alarm_snooze_filter_mins"], 20);

    // 2. Bounds validation rejects out-of-range values with 400
    for bad in [
        json!({"auto_urgent_short_mins": 30}),
        json!({"auto_urgent_long_mins": 50000}),
        json!({"expected_bedtime_min": 1440}),
        json!({"expected_bedtime_min": -1}),
        json!({"lie_in_bed_mins": 121}),
        json!({"min_sleep_screen_off_mins": 10}),
        json!({"min_sleep_screen_off_mins": 721}),
        json!({"alarm_snooze_filter_mins": 121}),
    ] {
        json_at(&app, "PUT", "/v1/settings", Some("human-test"), bad, 400).await;
    }

    // 3. Seed tasks of varying sizes & deadlines
    let long_2d_date = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Long task due in 2 days (date)",
            "size": "long",
            "urgent": false,
            "due_date": "2026-12-30"
        }),
        201,
    )
    .await;
    let long_48h_ts = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Long task due in 48h (timestamp)",
            "size": "long",
            "urgent": false,
            "due_at_ms": now + 48 * 3_600_000
        }),
        201,
    )
    .await;
    let long_3d_date = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Long task due in 3 days",
            "size": "long",
            "urgent": false,
            "due_date": "2026-12-31"
        }),
        201,
    )
    .await;
    let short_2d_date = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Short task due in 2 days",
            "size": "short",
            "urgent": false,
            "due_date": "2026-12-30"
        }),
        201,
    )
    .await;
    let short_tomorrow = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Short task due tomorrow",
            "size": "short",
            "urgent": false,
            "due_date": "2026-12-29"
        }),
        201,
    )
    .await;
    let short_today = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Short task due today",
            "size": "short",
            "urgent": false,
            "due_date": "2026-12-28"
        }),
        201,
    )
    .await;
    let overdue_task = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Overdue non-urgent task",
            "size": "short",
            "urgent": false,
            "due_date": "2026-12-27"
        }),
        201,
    )
    .await;
    let manual_urgent = json_at(
        &app,
        "POST",
        "/v1/todos",
        Some("human-test"),
        json!({
            "title": "Explicit manual urgent",
            "size": "short",
            "urgent": true
        }),
        201,
    )
    .await;

    let find_item = |snap: &flow::FlowSnapshot, id: &Value| {
        snap.top3
            .iter()
            .chain(snap.rest.iter())
            .find(|r| r.todo.id == id.as_str().unwrap())
            .unwrap()
            .clone()
    };

    // With defaults (short=1440, medium=1440, long=2880):
    let snap1 = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert_eq!(snap1.settings.auto_urgent_long_mins, 2880);

    let r_long_2d = find_item(&snap1, &long_2d_date["id"]);
    assert!(r_long_2d.due_escalated);
    assert!(r_long_2d.effective_urgent);
    assert!(!r_long_2d.due_within_24h);
    assert!(!r_long_2d.todo.fields.urgent);
    assert!(r_long_2d.reasons.contains(&"临近截止".to_string()));

    let r_long_48h = find_item(&snap1, &long_48h_ts["id"]);
    assert!(r_long_48h.due_escalated);
    assert!(r_long_48h.effective_urgent);
    assert!(!r_long_48h.due_within_24h);
    assert!(r_long_48h.reasons.contains(&"临近截止".to_string()));

    let r_long_3d = find_item(&snap1, &long_3d_date["id"]);
    assert!(!r_long_3d.due_escalated);
    assert!(!r_long_3d.effective_urgent);

    let r_short_2d = find_item(&snap1, &short_2d_date["id"]);
    assert!(!r_short_2d.due_escalated);
    assert!(!r_short_2d.effective_urgent);

    let r_short_tmr = find_item(&snap1, &short_tomorrow["id"]);
    assert!(!r_short_tmr.due_escalated);
    assert!(!r_short_tmr.effective_urgent);

    let r_short_today = find_item(&snap1, &short_today["id"]);
    assert!(r_short_today.due_escalated);
    assert!(r_short_today.effective_urgent);
    assert!(r_short_today.due_within_24h);
    assert!(r_short_today.reasons.contains(&"24h内截止".to_string()));

    // 4. Customize auto_urgent_long_mins to 4320 (72h / 3 days) & auto_urgent_short_mins to 360 (6h)
    let cursor_before = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let updated = json_at(
        &app,
        "PUT",
        "/v1/settings",
        Some("human-test"),
        json!({
            "auto_urgent_long_mins": 4320,
            "auto_urgent_short_mins": 360
        }),
        200,
    )
    .await;
    assert_eq!(updated["auto_urgent_long_mins"], 4320);
    assert_eq!(updated["auto_urgent_short_mins"], 360);
    assert_eq!(updated["auto_urgent_medium_mins"], 1440);
    assert!(updated["updated_at_ms"].as_i64().unwrap() > cursor_before);
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor_before);

    // At 10:00: long_3d now escalates, while short_today (14h before midnight > 6h) does NOT!
    let snap2 = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    assert!(find_item(&snap2, &long_3d_date["id"]).due_escalated);
    assert!(find_item(&snap2, &long_3d_date["id"]).effective_urgent);
    assert!(!find_item(&snap2, &short_today["id"]).due_escalated);
    assert!(!find_item(&snap2, &short_today["id"]).effective_urgent);

    // At 19:00 (5h before midnight <= 6h): short_today DOES escalate!
    let evening_now = ts_shanghai("2026-12-28T19:00:00");
    let snap_eve = flow::snapshot_at(&db, evening_now, None, "Asia/Shanghai", false).unwrap();
    assert!(find_item(&snap_eve, &short_today["id"]).due_escalated);
    assert!(find_item(&snap_eve, &short_today["id"]).effective_urgent);

    // 5. Disable auto_urgent_enabled (round-tripping full settings payload including updated_at_ms)
    let mut full_payload = updated.clone();
    full_payload["auto_urgent_enabled"] = json!(false);
    let disabled = json_at(
        &app,
        "PUT",
        "/v1/settings",
        Some("human-test"),
        full_payload,
        200,
    )
    .await;
    assert_eq!(disabled["auto_urgent_enabled"], false);

    let snap_off = flow::snapshot_at(&db, now, None, "Asia/Shanghai", false).unwrap();
    let off_long = find_item(&snap_off, &long_2d_date["id"]);
    assert!(!off_long.due_escalated);
    assert!(!off_long.effective_urgent);
    assert!(!off_long.reasons.contains(&"临近截止".to_string()));

    let off_overdue = find_item(&snap_off, &overdue_task["id"]);
    assert!(off_overdue.is_overdue);
    assert!(!off_overdue.due_escalated);
    assert!(!off_overdue.effective_urgent);

    let off_manual = find_item(&snap_off, &manual_urgent["id"]);
    assert!(!off_manual.due_escalated);
    assert!(off_manual.effective_urgent);
}

#[tokio::test]
async fn sleep_sessions_crud_idempotency_public_sanitization_and_mcp_tools() {
    let (db, app) = server_with_share(Some("share-sleep-tok"));

    // Overnight sleep: 2026-12-27 23:30 screen-off, 23:45 sleep start, 2026-12-28 07:15 wake
    let off_ms = ts_shanghai("2026-12-27T23:30:00");
    let start_ms = ts_shanghai("2026-12-27T23:45:00");
    let wake_ms = ts_shanghai("2026-12-28T07:15:00");

    // 1. Reject invalid bounds
    for bad in [
        json!({"screen_off_at_ms": off_ms, "sleep_start_ms": start_ms, "wake_at_ms": start_ms}),
        json!({"screen_off_at_ms": off_ms, "sleep_start_ms": off_ms - 1000, "wake_at_ms": wake_ms}),
        json!({"screen_off_at_ms": off_ms, "wake_at_ms": wake_ms, "lie_in_bed_mins": 121}),
        json!({"screen_off_at_ms": off_ms, "wake_at_ms": wake_ms, "dismissed_alarm_count": -1}),
    ] {
        json_at(&app, "POST", "/v1/sleep", Some("human-test"), bad, 400).await;
    }

    // 2. Create sleep session (201) and verify change_clock advances
    let cursor0 = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let created = json_at(
        &app,
        "POST",
        "/v1/sleep",
        Some("human-test"),
        json!({
            "screen_off_at_ms": off_ms,
            "sleep_start_ms": start_ms,
            "wake_at_ms": wake_ms,
            "lie_in_bed_mins": 15,
            "dismissed_alarm_count": 1,
            "source": "android_auto",
            "external_id": "android-sleep-1"
        }),
        201,
    )
    .await;
    let sleep_id = created["id"].as_str().unwrap().to_owned();
    assert_eq!(created["sleep_start_ms"], start_ms);
    assert_eq!(created["wake_at_ms"], wake_ms);
    assert_eq!(created["dismissed_alarm_count"], 1);
    assert_eq!(created["external_id"], "android-sleep-1");
    let cursor1 = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    assert!(cursor1 > cursor0);

    // 3. Idempotent upsert on same external_id (200) updates wake_at_ms & alarm count without duplicating
    let wake_ms_v2 = ts_shanghai("2026-12-28T07:35:00");
    let upserted = json_at(
        &app,
        "POST",
        "/v1/sleep",
        Some("human-test"),
        json!({
            "screen_off_at_ms": off_ms,
            "sleep_start_ms": start_ms,
            "wake_at_ms": wake_ms_v2,
            "lie_in_bed_mins": 15,
            "dismissed_alarm_count": 2,
            "external_id": "android-sleep-1"
        }),
        200,
    )
    .await;
    assert_eq!(upserted["id"], sleep_id);
    assert_eq!(upserted["wake_at_ms"], wake_ms_v2);
    assert_eq!(upserted["dismissed_alarm_count"], 2);
    assert_eq!(upserted["source"], "android_auto");
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor1);

    // 4. GET /v1/sleep?from_ms=...&to_ms=... overlaps properly; partial query rejected
    json_at(
        &app,
        "GET",
        &format!("/v1/sleep?from_ms={off_ms}"),
        Some("human-test"),
        Value::Null,
        400,
    )
    .await;
    let day28_start = ts_shanghai("2026-12-28T00:00:00");
    let day28_end = ts_shanghai("2026-12-29T00:00:00");
    let listed = json_at(
        &app,
        "GET",
        &format!("/v1/sleep?from_ms={day28_start}&to_ms={day28_end}"),
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(listed["sessions"].as_array().unwrap().len(), 1);
    assert_eq!(listed["sessions"][0]["id"], sleep_id);

    // 5. GET /v1/flow?date=2026-12-28 includes today_sleep & settings; public flow strips external_id & omits settings
    let flow_resp = json_at(
        &app,
        "GET",
        "/v1/flow?date=2026-12-28",
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(flow_resp["today_sleep"].as_array().unwrap().len(), 1);
    assert_eq!(flow_resp["today_sleep"][0]["id"], sleep_id);
    assert_eq!(flow_resp["today_sleep"][0]["external_id"], "android-sleep-1");
    assert_eq!(flow_resp["settings"]["expected_bedtime_min"], 1380);

    let pub_resp = json_at(
        &app,
        "GET",
        "/v1/public/share-sleep-tok/flow?date=2026-12-28",
        None,
        Value::Null,
        200,
    )
    .await;
    assert!(pub_resp.get("settings").is_none());
    assert_eq!(pub_resp["today_sleep"].as_array().unwrap().len(), 1);
    assert_eq!(pub_resp["today_sleep"][0]["id"], sleep_id);
    assert_eq!(pub_resp["today_sleep"][0]["external_id"], Value::Null);

    // 6. DELETE /v1/sleep/{id} removes record and advances change_clock; second delete -> 404
    let cursor_del = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let del = json_at(
        &app,
        "DELETE",
        &format!("/v1/sleep/{sleep_id}"),
        Some("human-test"),
        Value::Null,
        200,
    )
    .await;
    assert_eq!(del["deleted"], true);
    assert_eq!(del["id"], sleep_id);
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor_del);
    json_at(
        &app,
        "DELETE",
        &format!("/v1/sleep/{sleep_id}"),
        Some("human-test"),
        Value::Null,
        404,
    )
    .await;

    // 7. MCP tools: settings, update_settings, record_sleep
    let mcp_list = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({"jsonrpc": "2.0", "id": 1, "method": "tools/list"}),
        200,
    )
    .await;
    let tool_names: Vec<&str> = mcp_list["result"]["tools"]
        .as_array()
        .unwrap()
        .iter()
        .map(|t| t["name"].as_str().unwrap())
        .collect();
    for expected in ["settings", "update_settings", "record_sleep"] {
        assert!(tool_names.contains(&expected), "missing MCP tool {expected}");
    }

    let mcp_get = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 2,
            "method": "tools/call",
            "params": {"name": "settings", "arguments": {}}
        }),
        200,
    )
    .await;
    assert_eq!(mcp_get["result"]["isError"], false);
    assert_eq!(mcp_get["result"]["structuredContent"]["lie_in_bed_mins"], 15);

    let mcp_upd = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 3,
            "method": "tools/call",
            "params": {
                "name": "update_settings",
                "arguments": {"lie_in_bed_mins": 20, "auto_urgent_long_mins": 3600}
            }
        }),
        200,
    )
    .await;
    assert_eq!(mcp_upd["result"]["isError"], false);
    assert_eq!(mcp_upd["result"]["structuredContent"]["lie_in_bed_mins"], 20);
    assert_eq!(
        mcp_upd["result"]["structuredContent"]["auto_urgent_long_mins"],
        3600
    );

    let mcp_sleep = json_at(
        &app,
        "POST",
        "/mcp",
        Some("agent-test"),
        json!({
            "jsonrpc": "2.0",
            "id": 4,
            "method": "tools/call",
            "params": {
                "name": "record_sleep",
                "arguments": {
                    "screen_off_at_ms": off_ms,
                    "wake_at_ms": wake_ms,
                    "lie_in_bed_mins": 20,
                    "external_id": "mcp-sleep-1"
                }
            }
        }),
        200,
    )
    .await;
    assert_eq!(mcp_sleep["result"]["isError"], false);
    assert_eq!(
        mcp_sleep["result"]["structuredContent"]["sleep_start_ms"],
        off_ms + 20 * 60_000
    );
    assert_eq!(mcp_sleep["result"]["structuredContent"]["source"], "agent");
}

#[tokio::test]
async fn edit_focus_session_bounds_preserves_24_7_contiguity_and_validates_overlaps() {
    let (db, app) = server_with_share(None);
    let base = db::now_ms() - 6 * 3_600_000;
    let t = |mins: i64| base + mins * 60_000;

    let read_chain = |db: &Db| -> Vec<(String, String, i64, Option<i64>)> {
        db.read(|conn| {
            Ok(conn
                .prepare(
                    "SELECT id, kind, started_at_ms, ended_at_ms
                     FROM focus_sessions
                     ORDER BY started_at_ms ASC, CASE WHEN ended_at_ms IS NULL THEN 1 ELSE 0 END ASC, id ASC",
                )?
                .query_map([], |r| Ok((r.get(0)?, r.get(1)?, r.get(2)?, r.get(3)?)))?
                .collect::<rusqlite::Result<_>>()?)
        })
        .unwrap()
    };

    let assert_contiguous = |chain: &[(String, String, i64, Option<i64>)]| {
        assert!(!chain.is_empty());
        let open_count = chain.iter().filter(|(_, _, _, e)| e.is_none()).count();
        assert_eq!(open_count, 1, "must keep exactly one open session: {chain:?}");
        assert!(
            chain.last().unwrap().3.is_none(),
            "open session must be last: {chain:?}"
        );
        for pair in chain.windows(2) {
            let e0 = pair[0].3.expect("non-final session must be closed");
            assert!(e0 > pair[0].2, "session must have positive duration: {:?}", pair[0]);
            assert_eq!(e0, pair[1].2, "gap or overlap between {:?} and {:?}", pair[0], pair[1]);
        }
    };

    // Seed contiguous chain:
    // s1: working [0, 60]
    // s2: free    [60, 90]
    // s3: working [90, 150]
    // s4: free    [150, 180]
    // s5: resting [180, 210]
    // s6: working [210, NULL] (open)
    db.write(|tx| {
        let mut ins = tx.prepare(
            "INSERT INTO focus_sessions(id,kind,label,rest_target_secs,started_at_ms,ended_at_ms,created_at_ms,updated_at_ms)
             VALUES (?1,?2,?3,?4,?5,?6,?5,?5)",
        )?;
        ins.execute(rusqlite::params!["s1", "working", "Task 1", None::<i64>, t(0), Some(t(60))])?;
        ins.execute(rusqlite::params!["s2", "free", "自由时间", None::<i64>, t(60), Some(t(90))])?;
        ins.execute(rusqlite::params!["s3", "working", "Task 2", None::<i64>, t(90), Some(t(150))])?;
        ins.execute(rusqlite::params!["s4", "free", "自由时间", None::<i64>, t(150), Some(t(180))])?;
        ins.execute(rusqlite::params!["s5", "resting", "休息", Some(300i64), t(180), Some(t(210))])?;
        ins.execute(rusqlite::params!["s6", "working", "Open task", None::<i64>, t(210), None::<i64>])?;
        Ok(())
    })
    .unwrap();

    // 1. Validation & error cases
    json_at(&app, "PATCH", "/v1/flow/sessions/nonexistent", Some("human-test"), json!({"started_at_ms": t(10)}), 404).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({}), 400).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(150), "ended_at_ms": t(150)}), 400).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": db::now_ms() + 60_000}), 400).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s6", Some("human-test"), json!({"ended_at_ms": t(240)}), 400).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s6", Some("human-test"), json!({"started_at_ms": db::now_ms() + 60_000}), 400).await;
    // Cannot cross before prev.started_at_ms (s2 starts at t(60))
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(55)}), 400).await;

    // 2. Move closed s3 start earlier (90 -> 75): trims prev free s2 to [60, 75]
    let cursor0 = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let res = json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(75)}), 200).await;
    assert_eq!(res["started_at_ms"], t(75));
    assert_eq!(res["ended_at_ms"], t(150));
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor0);
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[1], ("s2".into(), "free".into(), t(60), Some(t(75))));
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(75), Some(t(150))));

    // 3. Move s3 start later (75 -> 85): extends prev free s2 to [60, 85]
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(85)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[1], ("s2".into(), "free".into(), t(60), Some(t(85))));
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(85), Some(t(150))));

    // 4. Move s3 start earlier to exact s2.started_at_ms (60): absorbs & deletes free s2!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(60)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 5);
    assert_eq!(chain[0], ("s1".into(), "working".into(), t(0), Some(t(60))));
    assert_eq!(chain[1], ("s3".into(), "working".into(), t(60), Some(t(150))));

    // 5. Now prev of s3 is non-free s1 [0, 60]:
    //    - Moving s3 start to 0 (covering non-free s1) MUST fail with 400!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(0)}), 400).await;
    //    - Moving s3 start earlier to 50 trims s1 to [0, 50]
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(50)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[0], ("s1".into(), "working".into(), t(0), Some(t(50))));
    assert_eq!(chain[1], ("s3".into(), "working".into(), t(50), Some(t(150))));
    //    - Moving s3 start later (50 -> 65) after non-free s1 inserts a new free session [50, 65]!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"started_at_ms": t(65)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 6);
    assert_eq!(chain[0], ("s1".into(), "working".into(), t(0), Some(t(50))));
    assert_eq!(chain[1].1, "free");
    assert_eq!(chain[1].2, t(50));
    assert_eq!(chain[1].3, Some(t(65)));
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(65), Some(t(150))));

    // 6. Move closed s3 end earlier (150 -> 140): pulls next free s4 to [140, 180]
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(140)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(65), Some(t(140))));
    assert_eq!(chain[3], ("s4".into(), "free".into(), t(140), Some(t(180))));

    // 7. Move s3 end later to exact s4.ended_at_ms (180): absorbs & deletes closed free s4!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(180)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 5);
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(65), Some(t(180))));
    assert_eq!(chain[3], ("s5".into(), "resting".into(), t(180), Some(t(210))));

    // 8. Now next of s3 is non-free s5 [180, 210]:
    //    - Moving s3 end to 210 (covering non-free s5) or 220 MUST fail with 400!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(210)}), 400).await;
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(220)}), 400).await;
    //    - Moving s3 end later to 195 trims s5 to [195, 210]
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(195)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(65), Some(t(195))));
    assert_eq!(chain[3], ("s5".into(), "resting".into(), t(195), Some(t(210))));
    //    - Moving s3 end earlier (195 -> 185) before non-free s5 inserts a new free session [185, 195]!
    json_at(&app, "PATCH", "/v1/flow/sessions/s3", Some("human-test"), json!({"ended_at_ms": t(185)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 6);
    assert_eq!(chain[2], ("s3".into(), "working".into(), t(65), Some(t(185))));
    assert_eq!(chain[3].1, "free");
    assert_eq!(chain[3].2, t(185));
    assert_eq!(chain[3].3, Some(t(195)));
    assert_eq!(chain[4], ("s5".into(), "resting".into(), t(195), Some(t(210))));

    // 9. Edit open session s6 [210, NULL]:
    //    - Move start earlier (210 -> 200): trims non-free s5 to [195, 200]
    let open_earlier = json_at(&app, "PATCH", "/v1/flow/sessions/s6", Some("human-test"), json!({"started_at_ms": t(200)}), 200).await;
    assert_eq!(open_earlier["started_at_ms"], t(200));
    assert_eq!(open_earlier["ended_at_ms"], Value::Null);
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain[4], ("s5".into(), "resting".into(), t(195), Some(t(200))));
    assert_eq!(chain[5], ("s6".into(), "working".into(), t(200), None));

    //    - Move open s6 start later (200 -> 215): inserts new free gap [200, 215] after non-free s5
    let open_later = json_at(&app, "PATCH", "/v1/flow/sessions/s6", Some("human-test"), json!({"started_at_ms": t(215)}), 200).await;
    assert_eq!(open_later["started_at_ms"], t(215));
    assert_eq!(open_later["ended_at_ms"], Value::Null);
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 7);
    assert_eq!(chain[5].1, "free");
    assert_eq!(chain[5].2, t(200));
    assert_eq!(chain[5].3, Some(t(215)));
    assert_eq!(chain[6], ("s6".into(), "working".into(), t(215), None));

    //    - Move open s6 start later again (215 -> 225): extends the free gap [200, 225]
    json_at(&app, "PATCH", "/v1/flow/sessions/s6", Some("human-test"), json!({"started_at_ms": t(225)}), 200).await;
    let chain = read_chain(&db);
    assert_contiguous(&chain);
    assert_eq!(chain.len(), 7);
    assert_eq!(chain[5].2, t(200));
    assert_eq!(chain[5].3, Some(t(225)));
    assert_eq!(chain[6], ("s6".into(), "working".into(), t(225), None));
}

#[tokio::test]
async fn patch_sleep_session_updates_bounds_validates_and_advances_cursor() {
    let (db, app) = server_with_share(None);
    let off_ms = ts_shanghai("2026-12-27T23:30:00");
    let start_ms = ts_shanghai("2026-12-27T23:45:00");
    let wake_ms = ts_shanghai("2026-12-28T07:15:00");

    let created = json_at(
        &app,
        "POST",
        "/v1/sleep",
        Some("human-test"),
        json!({
            "screen_off_at_ms": off_ms,
            "sleep_start_ms": start_ms,
            "wake_at_ms": wake_ms,
            "lie_in_bed_mins": 15
        }),
        201,
    )
    .await;
    let id = created["id"].as_str().unwrap();

    // Validation & 404
    json_at(&app, "PATCH", "/v1/sleep/missing-id", Some("human-test"), json!({"wake_at_ms": wake_ms}), 404).await;
    json_at(&app, "PATCH", &format!("/v1/sleep/{id}"), Some("human-test"), json!({}), 400).await;
    json_at(
        &app,
        "PATCH",
        &format!("/v1/sleep/{id}"),
        Some("human-test"),
        json!({"sleep_start_ms": wake_ms, "wake_at_ms": wake_ms}),
        400,
    )
    .await;

    // Move sleep_start_ms earlier than original screen_off_at_ms and adjust wake_at_ms
    let new_start = ts_shanghai("2026-12-27T23:10:00");
    let new_wake = ts_shanghai("2026-12-28T07:40:00");
    let cursor0 = db.read(|c| Ok(db::cursor(c)?)).unwrap();
    let updated = json_at(
        &app,
        "PATCH",
        &format!("/v1/sleep/{id}"),
        Some("human-test"),
        json!({"sleep_start_ms": new_start, "wake_at_ms": new_wake}),
        200,
    )
    .await;
    assert_eq!(updated["id"], id);
    assert_eq!(updated["sleep_start_ms"], new_start);
    assert_eq!(updated["wake_at_ms"], new_wake);
    assert_eq!(updated["screen_off_at_ms"], new_start);
    assert!(updated["updated_at_ms"].as_i64().unwrap() > cursor0);
    assert!(db.read(|c| Ok(db::cursor(c)?)).unwrap() > cursor0);

    // Partial wake-only update
    let wake_v2 = ts_shanghai("2026-12-28T07:20:00");
    let partial = json_at(
        &app,
        "PATCH",
        &format!("/v1/sleep/{id}"),
        Some("human-test"),
        json!({"wake_at_ms": wake_v2}),
        200,
    )
    .await;
    assert_eq!(partial["sleep_start_ms"], new_start);
    assert_eq!(partial["wake_at_ms"], wake_v2);
}
