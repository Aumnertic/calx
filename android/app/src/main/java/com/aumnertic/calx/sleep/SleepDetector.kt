package com.aumnertic.calx.sleep

import com.aumnertic.calx.data.FlowSettings
import com.aumnertic.calx.data.SleepUpload
import org.json.JSONObject
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import kotlin.math.abs

/**
 * Smart Auto-Sleep Detection Engine — Pure Deterministic Kotlin (ZERO Android framework imports).
 *
 * Core formula:
 *   sleepStartMs = screenOffAtMs + lieInBedMins * 60_000L
 *   wakeAtMs     = confirmedWakeMs  (strictly requires sleepStartMs < wakeAtMs)
 *   duration     = totalScreenOff - lieInBed
 *
 * Filtering guarantees:
 * 1. Outside sleep-onset window [bedtime - graceBefore, bedtime + maxOnsetAfter] => ignored.
 * 2. Pre-bedtime grace window [bedtime - 120m, bedtime): only qualifies if screen stays
 *    continuously off PAST expectedBedtimeMin AND total off >= minSleepScreenOffMins.
 * 3. Short evening screen-off before real bed: off < 150m ending in [bedtime, bedtime + 210m]
 *    followed by >= 15m sustained active phone usage => discarded as normal pre-sleep screen-off.
 * 4. Post-wake daytime guard: once a night cycle's sleep has been confirmed woken up after
 *    (bedtime + 240m), subsequent daytime screen-offs (e.g. 10:00–12:00) are ignored.
 * 5. Multi-signal alarm-snooze & back-to-sleep ("回笼觉") filter:
 *    - Lock-screen-only ScreenOn (no UserUnlocked) returning to ScreenOff => ignored, sleep unbroken.
 *    - Brief unlock (<= 4m) followed by >= 15m continuous ScreenOff => merged into SAME sleep session.
 *    - Inside scheduled alarm window [-2m, +alarmSnoozeFilterMins], stronger wake confirmation
 *      (sustained unlocked >= 3m OR remaining awake past alarmSnoozeFilterMins) is required.
 *    - Deterministic externalId = "android-sleep-${screenOffAtMs}" for idempotent server upsert.
 */

data class SleepConfig(
    val autoSleepEnabled: Boolean = true,
    /** Expected bedtime in minutes from local midnight [0, 1439], default 23:00 = 1380. */
    val expectedBedtimeMin: Int = 1380,
    /** Time spent lying in bed before falling asleep (minutes), default 15. */
    val lieInBedMins: Int = 15,
    /** Minimum total continuous screen-off duration (minutes) to qualify as sleep, default 60. */
    val minSleepScreenOffMins: Int = 60,
    /** Post-alarm snooze / back-to-sleep filter window (minutes), default 20. */
    val alarmSnoozeFilterMins: Int = 20,
    /** Pre-bedtime grace window (minutes before expectedBedtimeMin), default 120 (2h). */
    val graceBeforeBedtimeMins: Int = 120,
    /** Maximum sleep onset offset after expectedBedtimeMin (minutes), default 360 (6h). */
    val maxOnsetAfterBedtimeMins: Int = 360,
    /** Evening active-usage discard window after expectedBedtimeMin (minutes), default 210 (3.5h). */
    val eveningActiveDiscardWindowMins: Int = 210,
    /** Max screen-off duration (minutes) eligible for Rule 3 evening discard, default 150 (2.5h). */
    val eveningShortOffMaxMins: Int = 150,
    /** Sustained unlocked active usage duration (minutes) that discards a short evening screen-off, default 15. */
    val sustainedActiveUsageMins: Int = 15,
    /** Max brief lock-screen wake duration without unlock (minutes) ignored cleanly, default 3. */
    val briefLockScreenWakeMaxMins: Int = 3,
    /** Max brief unlocked wake duration (minutes) eligible for back-to-sleep merge, default 4. */
    val briefUnlockWakeMaxMins: Int = 4,
    /** Min continuous re-sleep screen-off duration (minutes) to merge a brief wake, default 15. */
    val backToSleepMinOffMins: Int = 15,
    /** Min sustained unlocked screen-on duration (minutes) to confirm wake inside alarm window, default 3. */
    val alarmWakeConfirmMins: Int = 3,
    /** Wake offset after bedtime (minutes) that arms the post-wake daytime guard, default 240 (4h). */
    val daytimeGuardAfterBedtimeMins: Int = 240,
    /** Grace window (minutes) after an already-finalized wake in which an immediate return to sleep >= 30m triggers an idempotent update with the same externalId. */
    val postFinalizeResleepGraceMins: Int = 10,
    /** Min continuous screen-off duration (minutes) for a post-finalize idempotent re-sleep update. */
    val postFinalizeResleepMinOffMins: Int = 30,
    /** IANA ZoneId used to map epoch ms to local clock time. */
    val zoneId: String = ZoneId.systemDefault().id,
) {
    companion object {
        fun fromFlowSettings(
            settings: FlowSettings,
            zoneId: String = ZoneId.systemDefault().id,
        ): SleepConfig = SleepConfig(
            autoSleepEnabled = settings.autoSleepEnabled,
            expectedBedtimeMin = settings.expectedBedtimeMin.coerceIn(0, 1439),
            lieInBedMins = settings.lieInBedMins.coerceIn(0, 120),
            minSleepScreenOffMins = settings.minSleepScreenOffMins.coerceIn(15, 720),
            alarmSnoozeFilterMins = settings.alarmSnoozeFilterMins.coerceIn(0, 120),
            zoneId = zoneId,
        )
    }
}

sealed class SleepSignal {
    abstract val timestampMs: Long

    data class ScreenOff(override val timestampMs: Long) : SleepSignal()

    data class ScreenOn(
        override val timestampMs: Long,
        val nextAlarmAtMs: Long? = null,
        val isAlarmClockWindow: Boolean = false,
    ) : SleepSignal()

    data class UserUnlocked(override val timestampMs: Long) : SleepSignal()

    data class AlarmTriggered(override val timestampMs: Long) : SleepSignal()

    data class Tick(override val timestampMs: Long) : SleepSignal()
}

data class DetectedSleepRecord(
    val externalId: String,
    val screenOffAtMs: Long,
    val sleepStartMs: Long,
    val wakeAtMs: Long,
    val lieInBedMins: Int,
    val dismissedAlarmCount: Int,
    val source: String = "android_auto",
    val isUpdate: Boolean = false,
) {
    val totalScreenOffMins: Long get() = (wakeAtMs - screenOffAtMs) / 60_000L
    val sleepDurationMins: Long get() = (wakeAtMs - sleepStartMs) / 60_000L

    fun toUpload(): SleepUpload = SleepUpload(
        screenOffAtMs = screenOffAtMs,
        sleepStartMs = sleepStartMs,
        wakeAtMs = wakeAtMs,
        lieInBedMins = lieInBedMins,
        dismissedAlarmCount = dismissedAlarmCount,
        source = source,
        externalId = externalId,
    )
}

enum class DetectorPhase {
    IDLE,
    SLEEPING,
    PENDING_WAKE,
    VERIFYING_BACK_TO_SLEEP,
}

data class DetectorSnapshot(
    val phase: DetectorPhase,
    val candidateScreenOffAtMs: Long?,
    val dismissedAlarmCount: Int,
    val lastEmitted: DetectedSleepRecord?,
)

class SleepDetector(initialConfig: SleepConfig = SleepConfig()) {

    companion object {
        private const val MINUTE_MS = 60_000L
        private const val DAY_MS = 86_400_000L
        private const val ALARM_PRE_WINDOW_MS = 2L * MINUTE_MS
    }

    private data class NightCycle(
        val cycleDate: LocalDate,
        val bedtimeMs: Long,
    )

    private data class ActiveCandidate(
        val cycle: NightCycle,
        val screenOffAtMs: Long,
        val startedBeforeBedtime: Boolean,
        var dismissedAlarmCount: Int = 0,
        var isResleepExtension: Boolean = false,
    )

    private data class PendingWake(
        val candidateWakeMs: Long,
        var currentScreenOnMs: Long,
        var unlocked: Boolean,
        var firstUnlockedAtMs: Long?,
        var inAlarmContext: Boolean,
        val isEveningShortOff: Boolean,
        var alarmCountedForThisWake: Boolean = false,
    )

    private data class BackToSleepCheck(
        val pendingWake: PendingWake,
        val backOffAtMs: Long,
        val requiredOffMs: Long,
        val countAlarmOnMerge: Boolean,
    )

    private data class ConfirmedCycle(
        val cycleDate: LocalDate,
        val bedtimeMs: Long,
        val record: DetectedSleepRecord,
        val daytimeGuardArmed: Boolean,
    )

    private var config: SleepConfig = initialConfig
    private var zone: ZoneId = ZoneId.of(initialConfig.zoneId)

    private var active: ActiveCandidate? = null
    private var pendingWake: PendingWake? = null
    private var backToSleep: BackToSleepCheck? = null
    private var lastAlarmTriggeredAtMs: Long? = null
    private var lastKnownNextAlarmAtMs: Long? = null
    private var lastConfirmedCycle: ConfirmedCycle? = null
    private var lastEmittedRecord: DetectedSleepRecord? = null

    fun currentConfig(): SleepConfig = config

    fun updateConfig(newConfig: SleepConfig) {
        config = newConfig
        zone = ZoneId.of(newConfig.zoneId)
        if (!config.autoSleepEnabled) {
            resetTransientState()
        }
    }

    fun snapshot(): DetectorSnapshot {
        val phase = when {
            backToSleep != null -> DetectorPhase.VERIFYING_BACK_TO_SLEEP
            pendingWake != null -> DetectorPhase.PENDING_WAKE
            active != null -> DetectorPhase.SLEEPING
            else -> DetectorPhase.IDLE
        }
        return DetectorSnapshot(
            phase = phase,
            candidateScreenOffAtMs = active?.screenOffAtMs,
            dismissedAlarmCount = active?.dismissedAlarmCount ?: 0,
            lastEmitted = lastEmittedRecord,
        )
    }

    fun reset() {
        resetTransientState()
        lastAlarmTriggeredAtMs = null
        lastKnownNextAlarmAtMs = null
        lastConfirmedCycle = null
        lastEmittedRecord = null
    }

    /**
     * Serializes the full detector state machine to JSON so [SleepMonitorService] can survive
     * aggressive OEM process kills mid-night without losing `screenOffAtMs` or alarm counts.
     */
    fun exportStateJson(): String {
        val root = JSONObject()
        root.put("schema_version", 1)
        active?.let { a ->
            root.put("active", JSONObject().apply {
                put("cycle_date", a.cycle.cycleDate.toString())
                put("bedtime_ms", a.cycle.bedtimeMs)
                put("screen_off_at_ms", a.screenOffAtMs)
                put("started_before_bedtime", a.startedBeforeBedtime)
                put("dismissed_alarm_count", a.dismissedAlarmCount)
                put("is_resleep_extension", a.isResleepExtension)
            })
        }
        pendingWake?.let { pw ->
            root.put("pending_wake", encodePendingWake(pw))
        }
        backToSleep?.let { bts ->
            root.put("back_to_sleep", JSONObject().apply {
                put("pending_wake", encodePendingWake(bts.pendingWake))
                put("back_off_at_ms", bts.backOffAtMs)
                put("required_off_ms", bts.requiredOffMs)
                put("count_alarm_on_merge", bts.countAlarmOnMerge)
            })
        }
        lastAlarmTriggeredAtMs?.let { root.put("last_alarm_triggered_at_ms", it) }
        lastKnownNextAlarmAtMs?.let { root.put("last_known_next_alarm_at_ms", it) }
        lastConfirmedCycle?.let { cc ->
            root.put("last_confirmed_cycle", JSONObject().apply {
                put("cycle_date", cc.cycleDate.toString())
                put("bedtime_ms", cc.bedtimeMs)
                put("record", encodeDetectedRecord(cc.record))
                put("daytime_guard_armed", cc.daytimeGuardArmed)
            })
        }
        lastEmittedRecord?.let { rec ->
            root.put("last_emitted_record", encodeDetectedRecord(rec))
        }
        return root.toString()
    }

    /**
     * Restores previously exported JSON state. Returns true if restored cleanly, false otherwise.
     */
    fun restoreStateJson(json: String?): Boolean {
        if (json.isNullOrBlank()) return false
        return runCatching {
            val root = JSONObject(json)
            val restoredActive = root.optJSONObject("active")?.let { a ->
                ActiveCandidate(
                    cycle = NightCycle(
                        cycleDate = LocalDate.parse(a.getString("cycle_date")),
                        bedtimeMs = a.getLong("bedtime_ms"),
                    ),
                    screenOffAtMs = a.getLong("screen_off_at_ms"),
                    startedBeforeBedtime = a.optBoolean("started_before_bedtime", false),
                    dismissedAlarmCount = a.optInt("dismissed_alarm_count", 0),
                    isResleepExtension = a.optBoolean("is_resleep_extension", false),
                )
            }
            val restoredPending = root.optJSONObject("pending_wake")?.let(::decodePendingWake)
            val restoredBackToSleep = root.optJSONObject("back_to_sleep")?.let { b ->
                BackToSleepCheck(
                    pendingWake = decodePendingWake(b.getJSONObject("pending_wake")),
                    backOffAtMs = b.getLong("back_off_at_ms"),
                    requiredOffMs = b.getLong("required_off_ms"),
                    countAlarmOnMerge = b.optBoolean("count_alarm_on_merge", false),
                )
            }
            val restoredLastAlarm = root.optLongOrNull("last_alarm_triggered_at_ms")
            val restoredNextAlarm = root.optLongOrNull("last_known_next_alarm_at_ms")
            val restoredConfirmed = root.optJSONObject("last_confirmed_cycle")?.let { cc ->
                ConfirmedCycle(
                    cycleDate = LocalDate.parse(cc.getString("cycle_date")),
                    bedtimeMs = cc.getLong("bedtime_ms"),
                    record = decodeDetectedRecord(cc.getJSONObject("record")),
                    daytimeGuardArmed = cc.optBoolean("daytime_guard_armed", false),
                )
            }
            val restoredEmitted = root.optJSONObject("last_emitted_record")?.let(::decodeDetectedRecord)

            active = if (config.autoSleepEnabled) restoredActive else null
            pendingWake = if (config.autoSleepEnabled) restoredPending else null
            backToSleep = if (config.autoSleepEnabled) restoredBackToSleep else null
            lastAlarmTriggeredAtMs = restoredLastAlarm
            lastKnownNextAlarmAtMs = restoredNextAlarm
            lastConfirmedCycle = restoredConfirmed
            lastEmittedRecord = restoredEmitted
            true
        }.getOrDefault(false)
    }

    private fun encodePendingWake(pw: PendingWake): JSONObject = JSONObject().apply {
        put("candidate_wake_ms", pw.candidateWakeMs)
        put("current_screen_on_ms", pw.currentScreenOnMs)
        put("unlocked", pw.unlocked)
        pw.firstUnlockedAtMs?.let { put("first_unlocked_at_ms", it) }
        put("in_alarm_context", pw.inAlarmContext)
        put("is_evening_short_off", pw.isEveningShortOff)
        put("alarm_counted_for_this_wake", pw.alarmCountedForThisWake)
    }

    private fun decodePendingWake(obj: JSONObject): PendingWake = PendingWake(
        candidateWakeMs = obj.getLong("candidate_wake_ms"),
        currentScreenOnMs = obj.getLong("current_screen_on_ms"),
        unlocked = obj.optBoolean("unlocked", false),
        firstUnlockedAtMs = obj.optLongOrNull("first_unlocked_at_ms"),
        inAlarmContext = obj.optBoolean("in_alarm_context", false),
        isEveningShortOff = obj.optBoolean("is_evening_short_off", false),
        alarmCountedForThisWake = obj.optBoolean("alarm_counted_for_this_wake", false),
    )

    private fun encodeDetectedRecord(rec: DetectedSleepRecord): JSONObject = JSONObject().apply {
        put("external_id", rec.externalId)
        put("screen_off_at_ms", rec.screenOffAtMs)
        put("sleep_start_ms", rec.sleepStartMs)
        put("wake_at_ms", rec.wakeAtMs)
        put("lie_in_bed_mins", rec.lieInBedMins)
        put("dismissed_alarm_count", rec.dismissedAlarmCount)
        put("source", rec.source)
        put("is_update", rec.isUpdate)
    }

    private fun decodeDetectedRecord(obj: JSONObject): DetectedSleepRecord = DetectedSleepRecord(
        externalId = obj.getString("external_id"),
        screenOffAtMs = obj.getLong("screen_off_at_ms"),
        sleepStartMs = obj.getLong("sleep_start_ms"),
        wakeAtMs = obj.getLong("wake_at_ms"),
        lieInBedMins = obj.getInt("lie_in_bed_mins"),
        dismissedAlarmCount = obj.optInt("dismissed_alarm_count", 0),
        source = obj.optString("source", "android_auto"),
        isUpdate = obj.optBoolean("is_update", false),
    )

    private fun JSONObject.optLongOrNull(key: String): Long? =
        if (has(key) && !isNull(key)) optLong(key) else null

    private fun resetTransientState() {
        active = null
        pendingWake = null
        backToSleep = null
    }

    /**
     * Feed a chronological signal into the sleep detector.
     * Returns a newly finalized (or idempotently updated) [DetectedSleepRecord] when wake is confirmed,
     * or null when no record should be emitted yet.
     */
    fun onSignal(signal: SleepSignal): DetectedSleepRecord? {
        if (!config.autoSleepEnabled) {
            resetTransientState()
            return null
        }

        return when (signal) {
            is SleepSignal.AlarmTriggered -> {
                lastAlarmTriggeredAtMs = signal.timestampMs
                pendingWake?.let { pw ->
                    pw.inAlarmContext = true
                }
                null
            }
            is SleepSignal.ScreenOff -> handleScreenOff(signal.timestampMs)
            is SleepSignal.ScreenOn -> handleScreenOn(signal)
            is SleepSignal.UserUnlocked -> handleUserUnlocked(signal.timestampMs)
            is SleepSignal.Tick -> handleTick(signal.timestampMs)
        }
    }

    private fun handleScreenOff(ts: Long): DetectedSleepRecord? {
        // Case 1: Currently waiting on a pending wake -> decide whether to ignore lock-screen wake,
        // start verifying back-to-sleep ("回笼觉"), discard evening short-off, or finalize wake.
        val cand = active
        val pw = pendingWake
        if (cand != null && pw != null) {
            val wakeOnDurationMs = (ts - pw.currentScreenOnMs).coerceAtLeast(0L)
            val totalAwakeSpanMs = (ts - pw.candidateWakeMs).coerceAtLeast(0L)

            // Signal 1: Lock-screen-only wake (NEVER unlocked) returning to ScreenOff.
            if (!pw.unlocked) {
                val maxLockScreenMs = maxOf(
                    config.briefLockScreenWakeMaxMins * MINUTE_MS,
                    if (pw.inAlarmContext) config.alarmSnoozeFilterMins * MINUTE_MS else 0L,
                )
                if (wakeOnDurationMs <= maxLockScreenMs) {
                    if (pw.inAlarmContext && !pw.alarmCountedForThisWake) {
                        cand.dismissedAlarmCount += 1
                    }
                    pendingWake = null
                    return null
                }
            }

            // Rule 3: Short evening screen-off followed by sustained active usage -> DISCARD,
            // then immediately treat THIS ScreenOff as a brand-new onset candidate!
            if (pw.isEveningShortOff && pw.unlocked &&
                totalAwakeSpanMs >= config.sustainedActiveUsageMins * MINUTE_MS
            ) {
                resetTransientState()
                return startNewCandidateIfEligible(ts)
            }

            // Signal 2: Brief unlock (<= briefUnlockWakeMaxMins) -> verify back-to-sleep (>= 15m).
            if (pw.unlocked && totalAwakeSpanMs <= config.briefUnlockWakeMaxMins * MINUTE_MS) {
                backToSleep = BackToSleepCheck(
                    pendingWake = pw,
                    backOffAtMs = ts,
                    requiredOffMs = config.backToSleepMinOffMins * MINUTE_MS,
                    countAlarmOnMerge = pw.inAlarmContext && !pw.alarmCountedForThisWake,
                )
                pendingWake = null
                return null
            }

            // Rule 3 intermediate case: unlocked > briefUnlockMax but < sustainedActiveUsageMins
            // during an evening short-off -> keep verifying whether they sleep or stay actively awake.
            if (pw.isEveningShortOff && pw.unlocked) {
                backToSleep = BackToSleepCheck(
                    pendingWake = pw,
                    backOffAtMs = ts,
                    requiredOffMs = config.backToSleepMinOffMins * MINUTE_MS,
                    countAlarmOnMerge = false,
                )
                pendingWake = null
                return null
            }

            // Otherwise, user was unlocked > briefUnlockWakeMaxMins (e.g. > 4m) before turning screen off:
            // finalize the wake at pw.candidateWakeMs!
            val emitted = finalizeCandidate(cand, pw.candidateWakeMs)
            // If user just went back to sleep immediately after an early finalize? No, ScreenOff just ended a >4m active stretch.
            // Check if a brand-new candidate is eligible (usually blocked by daytime guard if morning).
            if (emitted == null) {
                startNewCandidateIfEligible(ts)
            }
            return emitted
        }

        // Already sleeping or verifying back-to-sleep: ignore duplicate ScreenOff.
        if (cand != null) {
            return null
        }

        // IDLE state: check if this is an immediate post-finalize re-sleep extension
        // (within postFinalizeResleepGraceMins of last wake) OR a brand-new sleep onset candidate.
        val confirmed = lastConfirmedCycle
        if (confirmed != null) {
            val gapAfterWakeMs = ts - confirmed.record.wakeAtMs
            if (gapAfterWakeMs in 0..(config.postFinalizeResleepGraceMins * MINUTE_MS)) {
                val resleepCand = ActiveCandidate(
                    cycle = NightCycle(confirmed.cycleDate, confirmed.bedtimeMs),
                    screenOffAtMs = confirmed.record.screenOffAtMs,
                    startedBeforeBedtime = confirmed.record.screenOffAtMs < confirmed.bedtimeMs,
                    dismissedAlarmCount = confirmed.record.dismissedAlarmCount,
                    isResleepExtension = true,
                )
                active = resleepCand
                backToSleep = BackToSleepCheck(
                    pendingWake = PendingWake(
                        candidateWakeMs = confirmed.record.wakeAtMs,
                        currentScreenOnMs = confirmed.record.wakeAtMs,
                        unlocked = true,
                        firstUnlockedAtMs = confirmed.record.wakeAtMs,
                        inAlarmContext = isNearAlarm(confirmed.record.wakeAtMs, null, false),
                        isEveningShortOff = false,
                    ),
                    backOffAtMs = ts,
                    requiredOffMs = config.postFinalizeResleepMinOffMins * MINUTE_MS,
                    countAlarmOnMerge = false,
                )
                return null
            }
        }

        return startNewCandidateIfEligible(ts)
    }

    private fun startNewCandidateIfEligible(ts: Long): DetectedSleepRecord? {
        val cycle = resolveNightCycle(ts)
        val deltaMs = ts - cycle.bedtimeMs
        val earliestMs = -config.graceBeforeBedtimeMins * MINUTE_MS
        val latestMs = config.maxOnsetAfterBedtimeMins * MINUTE_MS

        // Rule 1: Outside sleep-onset window => completely ignored.
        if (deltaMs < earliestMs || deltaMs > latestMs) {
            return null
        }

        // Rule 4: Post-wake daytime guard — if we already confirmed wake for this night cycle
        // after (bedtime + daytimeGuardAfterBedtimeMins), do NOT start another sleep session.
        val confirmed = lastConfirmedCycle
        if (confirmed != null && confirmed.cycleDate == cycle.cycleDate && confirmed.daytimeGuardArmed) {
            return null
        }

        active = ActiveCandidate(
            cycle = cycle,
            screenOffAtMs = ts,
            startedBeforeBedtime = ts < cycle.bedtimeMs,
        )
        return null
    }

    private fun handleScreenOn(signal: SleepSignal.ScreenOn): DetectedSleepRecord? {
        val ts = signal.timestampMs
        if (signal.nextAlarmAtMs != null) {
            lastKnownNextAlarmAtMs = signal.nextAlarmAtMs
        }

        val cand = active ?: return null

        // Check if we were verifying a back-to-sleep ("回笼觉") stretch.
        val bts = backToSleep
        if (bts != null) {
            val reOffDurationMs = (ts - bts.backOffAtMs).coerceAtLeast(0L)
            if (reOffDurationMs >= bts.requiredOffMs) {
                // Back-to-sleep confirmed! Merge seamlessly into the same sleep session.
                if (bts.countAlarmOnMerge) {
                    cand.dismissedAlarmCount += 1
                }
                backToSleep = null
                // Now evaluate THIS ScreenOn as a fresh wake attempt on the merged session.
            } else {
                // Re-off was too short (< 15m): user did NOT fall back asleep.
                backToSleep = null
                if (cand.isResleepExtension) {
                    // The post-finalize extension failed; discard without re-emitting.
                    resetTransientState()
                    return null
                }
                // Resume tracking the original pendingWake.
                val resumed = bts.pendingWake
                resumed.currentScreenOnMs = ts
                if (isNearAlarm(ts, signal.nextAlarmAtMs, signal.isAlarmClockWindow)) {
                    resumed.inAlarmContext = true
                }
                pendingWake = resumed
                return evaluatePendingWake(ts)
            }
        }

        // If already in PENDING_WAKE, update alarm context & evaluate.
        val existingPw = pendingWake
        if (existingPw != null) {
            existingPw.currentScreenOnMs = ts
            if (isNearAlarm(ts, signal.nextAlarmAtMs, signal.isAlarmClockWindow)) {
                existingPw.inAlarmContext = true
            }
            return evaluatePendingWake(ts)
        }

        // Fresh ScreenOn while SLEEPING.
        val offDurationMs = (ts - cand.screenOffAtMs).coerceAtLeast(0L)
        val inAlarm = isNearAlarm(ts, signal.nextAlarmAtMs, signal.isAlarmClockWindow)

        // Check whether this qualifies as a Rule 3 "short evening screen-off" candidate.
        val deltaFromBedtimeMs = ts - cand.cycle.bedtimeMs
        val isEveningShortOff = !cand.isResleepExtension &&
            deltaFromBedtimeMs >= 0L &&
            deltaFromBedtimeMs <= config.eveningActiveDiscardWindowMins * MINUTE_MS &&
            offDurationMs < config.eveningShortOffMaxMins * MINUTE_MS

        pendingWake = PendingWake(
            candidateWakeMs = ts,
            currentScreenOnMs = ts,
            unlocked = false,
            firstUnlockedAtMs = null,
            inAlarmContext = inAlarm,
            isEveningShortOff = isEveningShortOff,
        )
        return null
    }

    private fun handleUserUnlocked(ts: Long): DetectedSleepRecord? {
        val cand = active ?: return null

        // If UserUnlocked arrives while in backToSleep (rare OS ordering without ScreenOn),
        // treat as waking from backToSleep.
        if (backToSleep != null && pendingWake == null) {
            val res = handleScreenOn(SleepSignal.ScreenOn(ts))
            if (res != null) return res
        }

        val pw = pendingWake ?: PendingWake(
            candidateWakeMs = ts,
            currentScreenOnMs = ts,
            unlocked = false,
            firstUnlockedAtMs = null,
            inAlarmContext = isNearAlarm(ts, null, false),
            isEveningShortOff = false,
        ).also { pendingWake = it }

        pw.unlocked = true
        if (pw.firstUnlockedAtMs == null) {
            pw.firstUnlockedAtMs = ts
        }

        // Rule 2: Pre-bedtime grace window — if candidate started BEFORE expectedBedtimeMin
        // and the user UNLOCKS before expectedBedtimeMin, reject immediately as normal pre-bedtime off!
        if (cand.startedBeforeBedtime && pw.candidateWakeMs < cand.cycle.bedtimeMs) {
            resetTransientState()
            return null
        }

        // Reject immediately if total screen-off is below minimum threshold (unless inside alarm window
        // where user might still be snoozing — no, if off < minSleepScreenOffMins even with snooze?
        // Wait: if off < 60m and user unlocks briefly (<=4m) then sleeps 7h, they could accumulate >= 60m!
        // So do NOT discard a <60m sleep on the instant of unlock; let brief-unlock merge or wake finalization decide!)
        return evaluatePendingWake(ts)
    }

    private fun handleTick(ts: Long): DetectedSleepRecord? {
        val cand = active ?: return null

        // If verifying back-to-sleep and screen has now stayed off >= requiredOffMs:
        val bts = backToSleep
        if (bts != null) {
            val reOffDurationMs = (ts - bts.backOffAtMs).coerceAtLeast(0L)
            if (reOffDurationMs >= bts.requiredOffMs) {
                if (bts.countAlarmOnMerge) {
                    cand.dismissedAlarmCount += 1
                }
                backToSleep = null
            }
            return null
        }

        return evaluatePendingWake(ts)
    }

    private fun evaluatePendingWake(ts: Long): DetectedSleepRecord? {
        val cand = active ?: return null
        val pw = pendingWake ?: return null

        // Rule 2 guard (also double-checked here).
        if (cand.startedBeforeBedtime && pw.unlocked && pw.candidateWakeMs < cand.cycle.bedtimeMs) {
            resetTransientState()
            return null
        }

        if (!pw.unlocked) {
            // Never confirm wake from lock screen alone unless screen has been continuously on
            // way past both lock-screen & alarm snooze bounds (abnormal edge case).
            return null
        }

        val unlockedDurationMs = (ts - (pw.firstUnlockedAtMs ?: pw.candidateWakeMs)).coerceAtLeast(0L)
        val totalAwakeSpanMs = (ts - pw.candidateWakeMs).coerceAtLeast(0L)

        // Rule 3: Short evening screen-off before real bedtime.
        // Hold off finalizing until sustainedActiveUsageMins (15m) of active usage:
        // once reached, DISCARD this pre-bedtime screen-off completely!
        if (pw.isEveningShortOff) {
            if (totalAwakeSpanMs >= config.sustainedActiveUsageMins * MINUTE_MS) {
                resetTransientState()
            }
            return null
        }

        // Normal / Alarm wake confirmation:
        // Require continuous unlocked screen-on >= confirmThresholdMs OR total awake span
        // (without a qualifying >= 15m back-to-sleep) exceeding windowThresholdMs.
        val confirmThresholdMs = if (pw.inAlarmContext) {
            maxOf(config.alarmWakeConfirmMins, config.briefUnlockWakeMaxMins) * MINUTE_MS
        } else {
            config.briefUnlockWakeMaxMins * MINUTE_MS
        }

        val awakeWindowThresholdMs = if (pw.inAlarmContext) {
            maxOf(config.alarmSnoozeFilterMins, config.backToSleepMinOffMins) * MINUTE_MS
        } else {
            config.backToSleepMinOffMins * MINUTE_MS
        }

        val confirmedBySustainedUse = unlockedDurationMs >= confirmThresholdMs
        val confirmedByElapsedAwake = totalAwakeSpanMs >= awakeWindowThresholdMs

        if (confirmedBySustainedUse || confirmedByElapsedAwake) {
            return finalizeCandidate(cand, pw.candidateWakeMs)
        }

        return null
    }

    private fun finalizeCandidate(cand: ActiveCandidate, wakeAtMs: Long): DetectedSleepRecord? {
        resetTransientState()

        // Rule 2: Pre-bedtime grace window MUST stay off past expectedBedtimeMin.
        if (cand.startedBeforeBedtime && wakeAtMs < cand.cycle.bedtimeMs) {
            return null
        }

        // Minimum screen-off duration check.
        val totalOffMs = wakeAtMs - cand.screenOffAtMs
        if (totalOffMs < config.minSleepScreenOffMins * MINUTE_MS) {
            return null
        }

        // Core formula: sleepStartMs = screenOffAtMs + lieInBedMins * 60_000L.
        val sleepStartMs = cand.screenOffAtMs + config.lieInBedMins * MINUTE_MS
        if (sleepStartMs >= wakeAtMs) {
            return null
        }

        val externalId = "android-sleep-${cand.screenOffAtMs}"
        val record = DetectedSleepRecord(
            externalId = externalId,
            screenOffAtMs = cand.screenOffAtMs,
            sleepStartMs = sleepStartMs,
            wakeAtMs = wakeAtMs,
            lieInBedMins = config.lieInBedMins,
            dismissedAlarmCount = cand.dismissedAlarmCount,
            source = "android_auto",
            isUpdate = cand.isResleepExtension || (lastEmittedRecord?.externalId == externalId),
        )

        val wakeDeltaFromBedtimeMs = wakeAtMs - cand.cycle.bedtimeMs
        val armDaytimeGuard = wakeDeltaFromBedtimeMs >= config.daytimeGuardAfterBedtimeMins * MINUTE_MS

        lastConfirmedCycle = ConfirmedCycle(
            cycleDate = cand.cycle.cycleDate,
            bedtimeMs = cand.cycle.bedtimeMs,
            record = record,
            daytimeGuardArmed = armDaytimeGuard,
        )
        lastEmittedRecord = record
        return record
    }

    private fun isNearAlarm(
        ts: Long,
        nextAlarmAtMs: Long?,
        isAlarmClockWindow: Boolean,
    ): Boolean {
        if (isAlarmClockWindow) return true
        val postWindowMs = config.alarmSnoozeFilterMins * MINUTE_MS

        val triggered = lastAlarmTriggeredAtMs
        if (triggered != null && ts >= triggered - ALARM_PRE_WINDOW_MS && ts <= triggered + postWindowMs) {
            return true
        }

        val scheduled = nextAlarmAtMs ?: lastKnownNextAlarmAtMs
        if (scheduled != null && ts >= scheduled - ALARM_PRE_WINDOW_MS && ts <= scheduled + postWindowMs) {
            return true
        }

        // Also check slight past nextAlarmAtMs if AlarmManager already rolled over to next day
        // right as the alarm fired (within 24h +/- 2m? No, rely on AlarmTriggered / cached previous alarm).
        return false
    }

    /**
     * Map any epoch timestamp to its unique NightCycle whose bedtimeMs satisfies:
     *   (ts - bedtimeMs) in [-graceBeforeBedtimeMins, 1440 - graceBeforeBedtimeMins).
     * Works seamlessly across midnight for any expectedBedtimeMin in [0, 1439].
     */
    private fun resolveNightCycle(ts: Long): NightCycle {
        val localDate = Instant.ofEpochMilli(ts).atZone(zone).toLocalDate()
        val graceMs = config.graceBeforeBedtimeMins * MINUTE_MS
        val upperMs = DAY_MS - graceMs

        var bestDate = localDate
        var bestBedtimeMs = bedtimeInstantMs(localDate)
        var bestAbsDelta = abs(ts - bestBedtimeMs)

        for (offset in -1L..1L) {
            val candidateDate = localDate.plusDays(offset)
            val candidateBedtimeMs = bedtimeInstantMs(candidateDate)
            val delta = ts - candidateBedtimeMs
            if (delta >= -graceMs && delta < upperMs) {
                return NightCycle(candidateDate, candidateBedtimeMs)
            }
            val a = abs(delta)
            if (a < bestAbsDelta) {
                bestAbsDelta = a
                bestDate = candidateDate
                bestBedtimeMs = candidateBedtimeMs
            }
        }
        return NightCycle(bestDate, bestBedtimeMs)
    }

    private fun bedtimeInstantMs(date: LocalDate): Long {
        val hour = config.expectedBedtimeMin / 60
        val minute = config.expectedBedtimeMin % 60
        return date.atTime(hour, minute).atZone(zone).toInstant().toEpochMilli()
    }
}
