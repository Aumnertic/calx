package com.aumnertic.calx.data

import org.json.JSONArray
import org.json.JSONObject

/**
 * Calx 3.0 Android domain models and org.json codec.
 * Pure Kotlin + org.json (zero Android framework dependencies),
 * matching the Rust backend REST schema 1:1.
 */

enum class ThemeMode(val wire: String) {
    SYSTEM("system"),
    DARK("dark"),
    LIGHT("light");

    companion object {
        fun fromWire(value: String?): ThemeMode =
            entries.firstOrNull { it.wire.equals(value, ignoreCase = true) } ?: SYSTEM
    }
}

class CalxApiException(
    val statusCode: Int,
    override val message: String,
) : Exception(message)

data class DayStatus(
    val date: String,
    val isOffDay: Boolean,
    val source: String = "weekday_default",
    val holidayName: String? = null,
)

data class FocusSessionView(
    val id: String,
    val kind: String, // "working" | "resting" | "free"
    val todoId: String? = null,
    val eventId: String? = null,
    val label: String = "",
    val restTargetSecs: Long? = null,
    val startedAtMs: Long,
    val endedAtMs: Long? = null,
    val elapsedSecs: Long = 0L,
    val remainingSecs: Long? = null,
    val overtimeSecs: Long? = null,
)

data class FlowSwitchResponse(
    val session: FocusSessionView,
    val closedSession: FocusSessionView? = null,
)

data class ActiveTimeProfile(
    val id: String = "fallback-free",
    val dayType: String = "workday",
    val name: String = "自由时间",
    val startMin: Int = 0,
    val endMin: Int = 1440,
    val wImportant: Double = 1.0,
    val wUrgent: Double = 1.4,
    val wSizeShort: Double = 0.4,
    val wSizeMedium: Double = 0.1,
    val wSizeLong: Double = -0.2,
    val wDiffEasy: Double = 0.4,
    val wDiffHard: Double = -0.3,
    val isFallback: Boolean = true,
)

data class NextTimeWindow(
    val id: String,
    val name: String,
    val startMin: Int,
    val endMin: Int,
    val startsInMins: Int,
)

data class SoftNudge(
    val windowChangedSinceSessionStart: Boolean = false,
    val previousProfileName: String? = null,
    val currentProfileName: String = "自由时间",
    val message: String? = null,
    val nextWindow: NextTimeWindow? = null,
)

data class CalEvent(
    val id: String,
    val occurrenceId: String? = null,
    val title: String,
    val description: String = "",
    val location: String? = null,
    val category: String = "general",
    val eventKind: String = "span",
    val allDay: Boolean = false,
    val startAtMs: Long = 0L,
    val endAtMs: Long = 0L,
    val startDate: String? = null,
    val endDate: String? = null,
    val timezone: String = "Asia/Shanghai",
    val rrule: String? = null,
    val status: String = "confirmed",
    val version: Long = 1L,
    val createdAtMs: Long = 0L,
    val source: String = "local",
)

data class NextFixedEvent(
    val occurrence: CalEvent,
    val startsInMins: Long,
)

data class TodoItem(
    val id: String,
    val title: String,
    val notes: String = "",
    val listSlug: String = "inbox",
    val parentId: String? = null,
    val dueDate: String? = null,
    val dueAtMs: Long? = null,
    val scheduledEventId: String? = null,
    val goalId: String? = null,
    val trackedItemId: String? = null,
    val priority: Int = 2,
    val important: Boolean = false,
    val urgent: Boolean = false,
    val size: String = "short", // "short" | "medium" | "long"
    val difficulty: String = "easy", // "easy" | "hard"
    val repeatRule: String? = null,
    val dailyDoneDate: String? = null,
    val dailySkippedDate: String? = null,
    val deferredUntilMs: Long? = null,
    val inferredFields: List<String> = emptyList(),
    val status: String = "todo",
    val version: Long = 1L,
    val createdAtMs: Long = 0L,
    val updatedAtMs: Long = 0L,
    val completedAtMs: Long? = null,
    val source: String = "local",
) {
    val isRepeating: Boolean get() = !repeatRule.isNullOrBlank()
}

data class RankedTodo(
    val todo: TodoItem,
    val score: Double = 0.0,
    val effectiveUrgent: Boolean = false,
    val dueEscalated: Boolean = false,
    val isOverdue: Boolean = false,
    val dueWithin24h: Boolean = false,
    val isUnstartedTodayHabit: Boolean = false,
    val reasons: List<String> = emptyList(),
    val reason: String = "",
)

data class FlowSettings(
    val autoUrgentEnabled: Boolean = true,
    val autoUrgentShortMins: Int = 1440,
    val autoUrgentMediumMins: Int = 1440,
    val autoUrgentLongMins: Int = 2880,
    val autoSleepEnabled: Boolean = true,
    val expectedBedtimeMin: Int = 1380,
    val lieInBedMins: Int = 15,
    val minSleepScreenOffMins: Int = 60,
    val alarmSnoozeFilterMins: Int = 20,
    val updatedAtMs: Long = 0L,
)

data class SleepSession(
    val id: String,
    val screenOffAtMs: Long,
    val sleepStartMs: Long,
    val wakeAtMs: Long,
    val lieInBedMins: Int = 15,
    val dismissedAlarmCount: Int = 0,
    val source: String = "android_auto",
    val externalId: String? = null,
    val createdAtMs: Long = 0L,
    val updatedAtMs: Long = 0L,
) {
    val durationMins: Long get() = ((wakeAtMs - sleepStartMs) / 60_000L).coerceAtLeast(0L)
}

data class SleepUpload(
    val screenOffAtMs: Long,
    val sleepStartMs: Long,
    val wakeAtMs: Long,
    val lieInBedMins: Int,
    val dismissedAlarmCount: Int = 0,
    val source: String = "android_auto",
    val externalId: String,
)

data class LocalSleepLog(
    val externalId: String,
    val screenOffAtMs: Long,
    val sleepStartMs: Long,
    val wakeAtMs: Long,
    val lieInBedMins: Int,
    val dismissedAlarmCount: Int = 0,
    val synced: Boolean = false,
    val recordedAtMs: Long = 0L,
    val lastError: String? = null,
) {
    val durationMins: Long get() = ((wakeAtMs - sleepStartMs) / 60_000L).coerceAtLeast(0L)
}

data class SleepDetectorStatus(
    val serviceRunning: Boolean = false,
    val autoSleepEnabled: Boolean = true,
    val phase: String = "IDLE",
    val candidateScreenOffAtMs: Long? = null,
    val pendingSyncCount: Int = 0,
    val lastSyncAtMs: Long? = null,
    val lastError: String? = null,
    val recentLogs: List<LocalSleepLog> = emptyList(),
)

data class FlowSnapshot(
    val nowMs: Long,
    val date: String,
    val timezone: String,
    val dayStatus: DayStatus,
    val currentSession: FocusSessionView? = null,
    val activeProfile: ActiveTimeProfile = ActiveTimeProfile(),
    val softNudge: SoftNudge = SoftNudge(),
    val activeEvent: CalEvent? = null,
    val nextFixedEvent: NextFixedEvent? = null,
    val gapMins: Long? = null,
    val top3: List<RankedTodo> = emptyList(),
    val rest: List<RankedTodo> = emptyList(),
    val completedToday: List<TodoItem> = emptyList(),
    val skippedToday: List<TodoItem> = emptyList(),
    val deferred: List<TodoItem> = emptyList(),
    val todayEvents: List<CalEvent> = emptyList(),
    val todaySessions: List<FocusSessionView> = emptyList(),
    val todaySleep: List<SleepSession> = emptyList(),
    val settings: FlowSettings = FlowSettings(),
    val shareEnabled: Boolean = false,
) {
    val allRanked: List<RankedTodo> get() = top3 + rest

    companion object {
        fun fromJson(obj: JSONObject): FlowSnapshot = CalxJson.parseFlowSnapshot(obj)
    }
}

data class TodoCreateInput(
    val title: String,
    val notes: String = "",
    val important: Boolean = false,
    val urgent: Boolean = false,
    val size: String = "short",
    val difficulty: String = "easy",
    val repeatRule: String? = null,
    val dueDate: String? = null,
    val dueAtMs: Long? = null,
    val deferredUntilMs: Long? = null,
    val listSlug: String = "inbox",
)

data class TodoUpdateInput(
    val version: Long,
    val title: String? = null,
    val notes: String? = null,
    val important: Boolean? = null,
    val urgent: Boolean? = null,
    val size: String? = null,
    val difficulty: String? = null,
    val repeatRule: String? = null,
    val clearRepeatRule: Boolean = false,
    val dueDate: String? = null,
    val clearDueDate: Boolean = false,
    val dueAtMs: Long? = null,
    val clearDueAtMs: Boolean = false,
    val deferredUntilMs: Long? = null,
    val clearDeferredUntilMs: Boolean = false,
)

/** Pure org.json serializer/deserializer shared by API client, preferences, and unit tests. */
object CalxJson {

    private fun JSONObject.optStringOrNull(key: String): String? =
        if (has(key) && !isNull(key)) optString(key) else null

    private fun JSONObject.optLongOrNull(key: String): Long? =
        if (has(key) && !isNull(key)) optLong(key) else null

    private fun JSONObject.optStringList(key: String): List<String> {
        val arr = optJSONArray(key) ?: return emptyList()
        return buildList(arr.length()) {
            for (i in 0 until arr.length()) {
                val v = arr.optString(i)
                if (v.isNotEmpty()) add(v)
            }
        }
    }

    private fun <T> JSONArray?.mapObjects(transform: (JSONObject) -> T): List<T> {
        if (this == null) return emptyList()
        return buildList(length()) {
            for (i in 0 until length()) {
                val obj = optJSONObject(i)
                if (obj != null) add(transform(obj))
            }
        }
    }

    fun parseDayStatus(obj: JSONObject): DayStatus = DayStatus(
        date = obj.optString("date", ""),
        isOffDay = obj.optBoolean("is_off_day", false),
        source = obj.optString("source", "weekday_default"),
        holidayName = obj.optStringOrNull("holiday_name"),
    )

    fun parseFocusSession(obj: JSONObject): FocusSessionView = FocusSessionView(
        id = obj.optString("id", ""),
        kind = obj.optString("kind", "free"),
        todoId = obj.optStringOrNull("todo_id"),
        eventId = obj.optStringOrNull("event_id"),
        label = obj.optString("label", ""),
        restTargetSecs = obj.optLongOrNull("rest_target_secs"),
        startedAtMs = obj.optLong("started_at_ms", 0L),
        endedAtMs = obj.optLongOrNull("ended_at_ms"),
        elapsedSecs = obj.optLong("elapsed_secs", 0L),
        remainingSecs = obj.optLongOrNull("remaining_secs"),
        overtimeSecs = obj.optLongOrNull("overtime_secs"),
    )

    fun parseFlowSwitchResponse(obj: JSONObject): FlowSwitchResponse = FlowSwitchResponse(
        session = parseFocusSession(obj.getJSONObject("session")),
        closedSession = obj.optJSONObject("closed_session")?.let(::parseFocusSession),
    )

    fun parseActiveTimeProfile(obj: JSONObject): ActiveTimeProfile = ActiveTimeProfile(
        id = obj.optString("id", "fallback-free"),
        dayType = obj.optString("day_type", "workday"),
        name = obj.optString("name", "自由时间"),
        startMin = obj.optInt("start_min", 0),
        endMin = obj.optInt("end_min", 1440),
        wImportant = obj.optDouble("w_important", 1.0),
        wUrgent = obj.optDouble("w_urgent", 1.4),
        wSizeShort = obj.optDouble("w_size_short", 0.4),
        wSizeMedium = obj.optDouble("w_size_medium", 0.1),
        wSizeLong = obj.optDouble("w_size_long", -0.2),
        wDiffEasy = obj.optDouble("w_diff_easy", 0.4),
        wDiffHard = obj.optDouble("w_diff_hard", -0.3),
        isFallback = obj.optBoolean("is_fallback", false),
    )

    fun parseNextTimeWindow(obj: JSONObject): NextTimeWindow = NextTimeWindow(
        id = obj.optString("id", ""),
        name = obj.optString("name", ""),
        startMin = obj.optInt("start_min", 0),
        endMin = obj.optInt("end_min", 0),
        startsInMins = obj.optInt("starts_in_mins", 0),
    )

    fun parseSoftNudge(obj: JSONObject): SoftNudge = SoftNudge(
        windowChangedSinceSessionStart = obj.optBoolean("window_changed_since_session_start", false),
        previousProfileName = obj.optStringOrNull("previous_profile_name"),
        currentProfileName = obj.optString("current_profile_name", "自由时间"),
        message = obj.optStringOrNull("message"),
        nextWindow = obj.optJSONObject("next_window")?.let(::parseNextTimeWindow),
    )

    fun parseCalEvent(obj: JSONObject): CalEvent = CalEvent(
        id = obj.optString("id", ""),
        occurrenceId = obj.optStringOrNull("occurrence_id"),
        title = obj.optString("title", ""),
        description = obj.optString("description", ""),
        location = obj.optStringOrNull("location"),
        category = obj.optString("category", "general"),
        eventKind = obj.optString("event_kind", "span"),
        allDay = obj.optBoolean("all_day", false),
        startAtMs = obj.optLong("start_at_ms", 0L),
        endAtMs = obj.optLong("end_at_ms", 0L),
        startDate = obj.optStringOrNull("start_date"),
        endDate = obj.optStringOrNull("end_date"),
        timezone = obj.optString("timezone", "Asia/Shanghai"),
        rrule = obj.optStringOrNull("rrule"),
        status = obj.optString("status", "confirmed"),
        version = obj.optLong("version", 1L),
        createdAtMs = obj.optLong("created_at_ms", 0L),
        source = obj.optString("source", "local"),
    )

    fun parseNextFixedEvent(obj: JSONObject): NextFixedEvent = NextFixedEvent(
        occurrence = parseCalEvent(obj.getJSONObject("occurrence")),
        startsInMins = obj.optLong("starts_in_mins", 0L),
    )

    fun parseTodo(obj: JSONObject): TodoItem = TodoItem(
        id = obj.optString("id", ""),
        title = obj.optString("title", ""),
        notes = obj.optString("notes", ""),
        listSlug = obj.optString("list_slug", "inbox"),
        parentId = obj.optStringOrNull("parent_id"),
        dueDate = obj.optStringOrNull("due_date"),
        dueAtMs = obj.optLongOrNull("due_at_ms"),
        scheduledEventId = obj.optStringOrNull("scheduled_event_id"),
        goalId = obj.optStringOrNull("goal_id"),
        trackedItemId = obj.optStringOrNull("tracked_item_id"),
        priority = obj.optInt("priority", 2),
        important = obj.optBoolean("important", false),
        urgent = obj.optBoolean("urgent", false),
        size = obj.optString("size", "short"),
        difficulty = obj.optString("difficulty", "easy"),
        repeatRule = obj.optStringOrNull("repeat_rule"),
        dailyDoneDate = obj.optStringOrNull("daily_done_date"),
        dailySkippedDate = obj.optStringOrNull("daily_skipped_date"),
        deferredUntilMs = obj.optLongOrNull("deferred_until_ms"),
        inferredFields = obj.optStringList("inferred_fields"),
        status = obj.optString("status", "todo"),
        version = obj.optLong("version", 1L),
        createdAtMs = obj.optLong("created_at_ms", 0L),
        updatedAtMs = obj.optLong("updated_at_ms", 0L),
        completedAtMs = obj.optLongOrNull("completed_at_ms"),
        source = obj.optString("source", "local"),
    )

    fun parseRankedTodo(obj: JSONObject): RankedTodo = RankedTodo(
        todo = parseTodo(obj.getJSONObject("todo")),
        score = obj.optDouble("score", 0.0),
        effectiveUrgent = obj.optBoolean("effective_urgent", false),
        dueEscalated = obj.optBoolean("due_escalated", false),
        isOverdue = obj.optBoolean("is_overdue", false),
        dueWithin24h = obj.optBoolean("due_within_24h", false),
        isUnstartedTodayHabit = obj.optBoolean("is_unstarted_today_habit", false),
        reasons = obj.optStringList("reasons"),
        reason = obj.optString("reason", ""),
    )

    fun parseFlowSettings(obj: JSONObject): FlowSettings = FlowSettings(
        autoUrgentEnabled = obj.optBoolean("auto_urgent_enabled", true),
        autoUrgentShortMins = obj.optInt("auto_urgent_short_mins", 1440),
        autoUrgentMediumMins = obj.optInt("auto_urgent_medium_mins", 1440),
        autoUrgentLongMins = obj.optInt("auto_urgent_long_mins", 2880),
        autoSleepEnabled = obj.optBoolean("auto_sleep_enabled", true),
        expectedBedtimeMin = obj.optInt("expected_bedtime_min", 1380),
        lieInBedMins = obj.optInt("lie_in_bed_mins", 15),
        minSleepScreenOffMins = obj.optInt("min_sleep_screen_off_mins", 60),
        alarmSnoozeFilterMins = obj.optInt("alarm_snooze_filter_mins", 20),
        updatedAtMs = obj.optLong("updated_at_ms", 0L),
    )

    fun encodeFlowSettings(settings: FlowSettings): JSONObject = JSONObject().apply {
        put("auto_urgent_enabled", settings.autoUrgentEnabled)
        put("auto_urgent_short_mins", settings.autoUrgentShortMins)
        put("auto_urgent_medium_mins", settings.autoUrgentMediumMins)
        put("auto_urgent_long_mins", settings.autoUrgentLongMins)
        put("auto_sleep_enabled", settings.autoSleepEnabled)
        put("expected_bedtime_min", settings.expectedBedtimeMin)
        put("lie_in_bed_mins", settings.lieInBedMins)
        put("min_sleep_screen_off_mins", settings.minSleepScreenOffMins)
        put("alarm_snooze_filter_mins", settings.alarmSnoozeFilterMins)
    }

    fun parseSleepSession(obj: JSONObject): SleepSession = SleepSession(
        id = obj.optString("id", ""),
        screenOffAtMs = obj.optLong("screen_off_at_ms", 0L),
        sleepStartMs = obj.optLong("sleep_start_ms", 0L),
        wakeAtMs = obj.optLong("wake_at_ms", 0L),
        lieInBedMins = obj.optInt("lie_in_bed_mins", 15),
        dismissedAlarmCount = obj.optInt("dismissed_alarm_count", 0),
        source = obj.optString("source", "android_auto"),
        externalId = obj.optStringOrNull("external_id"),
        createdAtMs = obj.optLong("created_at_ms", 0L),
        updatedAtMs = obj.optLong("updated_at_ms", 0L),
    )

    fun parseSleepSessionList(rawJson: String): List<SleepSession> {
        val trimmed = rawJson.trim()
        if (trimmed.startsWith("[")) {
            return JSONArray(trimmed).mapObjects(::parseSleepSession)
        }
        val obj = JSONObject(trimmed)
        val arr = obj.optJSONArray("sessions")
            ?: obj.optJSONArray("sleep_sessions")
            ?: obj.optJSONArray("items")
        return arr.mapObjects(::parseSleepSession)
    }

    fun encodeSleepUpload(upload: SleepUpload): JSONObject = JSONObject().apply {
        put("screen_off_at_ms", upload.screenOffAtMs)
        put("sleep_start_ms", upload.sleepStartMs)
        put("wake_at_ms", upload.wakeAtMs)
        put("lie_in_bed_mins", upload.lieInBedMins)
        put("dismissed_alarm_count", upload.dismissedAlarmCount)
        put("source", upload.source)
        put("external_id", upload.externalId)
    }

    fun parseSleepUpload(obj: JSONObject): SleepUpload = SleepUpload(
        screenOffAtMs = obj.optLong("screen_off_at_ms", 0L),
        sleepStartMs = obj.optLong("sleep_start_ms", 0L),
        wakeAtMs = obj.optLong("wake_at_ms", 0L),
        lieInBedMins = obj.optInt("lie_in_bed_mins", 15),
        dismissedAlarmCount = obj.optInt("dismissed_alarm_count", 0),
        source = obj.optString("source", "android_auto"),
        externalId = obj.optString("external_id", ""),
    )

    fun encodeLocalSleepLog(log: LocalSleepLog): JSONObject = JSONObject().apply {
        put("external_id", log.externalId)
        put("screen_off_at_ms", log.screenOffAtMs)
        put("sleep_start_ms", log.sleepStartMs)
        put("wake_at_ms", log.wakeAtMs)
        put("lie_in_bed_mins", log.lieInBedMins)
        put("dismissed_alarm_count", log.dismissedAlarmCount)
        put("synced", log.synced)
        put("recorded_at_ms", log.recordedAtMs)
        if (log.lastError != null) put("last_error", log.lastError)
    }

    fun parseLocalSleepLog(obj: JSONObject): LocalSleepLog = LocalSleepLog(
        externalId = obj.optString("external_id", ""),
        screenOffAtMs = obj.optLong("screen_off_at_ms", 0L),
        sleepStartMs = obj.optLong("sleep_start_ms", 0L),
        wakeAtMs = obj.optLong("wake_at_ms", 0L),
        lieInBedMins = obj.optInt("lie_in_bed_mins", 15),
        dismissedAlarmCount = obj.optInt("dismissed_alarm_count", 0),
        synced = obj.optBoolean("synced", false),
        recordedAtMs = obj.optLong("recorded_at_ms", 0L),
        lastError = obj.optStringOrNull("last_error"),
    )

    fun parseFlowSnapshot(obj: JSONObject): FlowSnapshot = FlowSnapshot(
        nowMs = obj.optLong("now_ms", System.currentTimeMillis()),
        date = obj.optString("date", ""),
        timezone = obj.optString("timezone", "Asia/Shanghai"),
        dayStatus = obj.optJSONObject("day_status")?.let(::parseDayStatus)
            ?: DayStatus(date = obj.optString("date", ""), isOffDay = false),
        currentSession = obj.optJSONObject("current_session")?.let(::parseFocusSession),
        activeProfile = obj.optJSONObject("active_profile")?.let(::parseActiveTimeProfile)
            ?: ActiveTimeProfile(),
        softNudge = obj.optJSONObject("soft_nudge")?.let(::parseSoftNudge) ?: SoftNudge(),
        activeEvent = obj.optJSONObject("active_event")?.let(::parseCalEvent),
        nextFixedEvent = obj.optJSONObject("next_fixed_event")?.let(::parseNextFixedEvent),
        gapMins = obj.optLongOrNull("gap_mins"),
        top3 = obj.optJSONArray("top3").mapObjects(::parseRankedTodo),
        rest = obj.optJSONArray("rest").mapObjects(::parseRankedTodo),
        completedToday = obj.optJSONArray("completed_today").mapObjects(::parseTodo),
        skippedToday = obj.optJSONArray("skipped_today").mapObjects(::parseTodo),
        deferred = obj.optJSONArray("deferred").mapObjects(::parseTodo),
        todayEvents = obj.optJSONArray("today_events").mapObjects(::parseCalEvent),
        todaySessions = obj.optJSONArray("today_sessions").mapObjects(::parseFocusSession),
        todaySleep = obj.optJSONArray("today_sleep").mapObjects(::parseSleepSession),
        settings = obj.optJSONObject("settings")?.let(::parseFlowSettings) ?: FlowSettings(),
        shareEnabled = obj.optBoolean("share_enabled", false),
    )

    fun encodeTodoCreate(input: TodoCreateInput): JSONObject = JSONObject().apply {
        put("title", input.title)
        put("notes", input.notes)
        put("list_slug", input.listSlug)
        put("important", input.important)
        put("urgent", input.urgent)
        put("size", input.size)
        put("difficulty", input.difficulty)
        if (input.repeatRule != null) put("repeat_rule", input.repeatRule)
        if (input.dueAtMs != null) {
            put("due_at_ms", input.dueAtMs)
        } else if (input.dueDate != null) {
            put("due_date", input.dueDate)
        }
        if (input.deferredUntilMs != null) {
            put("deferred_until_ms", input.deferredUntilMs)
        }
    }

    fun encodeTodoUpdate(input: TodoUpdateInput): JSONObject = JSONObject().apply {
        put("version", input.version)
        if (input.title != null) put("title", input.title)
        if (input.notes != null) put("notes", input.notes)
        if (input.important != null) put("important", input.important)
        if (input.urgent != null) put("urgent", input.urgent)
        if (input.size != null) put("size", input.size)
        if (input.difficulty != null) put("difficulty", input.difficulty)
        if (input.clearRepeatRule) {
            put("repeat_rule", JSONObject.NULL)
        } else if (input.repeatRule != null) {
            put("repeat_rule", input.repeatRule)
        }
        // due_date and due_at_ms are mutually exclusive in Calx backend.
        when {
            input.dueAtMs != null -> {
                put("due_at_ms", input.dueAtMs)
                put("due_date", JSONObject.NULL)
            }
            input.dueDate != null -> {
                put("due_date", input.dueDate)
                put("due_at_ms", JSONObject.NULL)
            }
            else -> {
                if (input.clearDueDate) put("due_date", JSONObject.NULL)
                if (input.clearDueAtMs) put("due_at_ms", JSONObject.NULL)
            }
        }
        if (input.clearDeferredUntilMs) {
            put("deferred_until_ms", JSONObject.NULL)
        } else if (input.deferredUntilMs != null) {
            put("deferred_until_ms", input.deferredUntilMs)
        }
    }
}
