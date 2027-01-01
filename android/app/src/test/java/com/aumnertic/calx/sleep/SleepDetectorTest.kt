package com.aumnertic.calx.sleep

import com.aumnertic.calx.data.FlowSettings
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDateTime
import java.time.ZoneId

class SleepDetectorTest {

    private val zone = ZoneId.of("Asia/Shanghai")

    private fun ts(
        year: Int = 2026,
        month: Int = 1,
        day: Int,
        hour: Int,
        minute: Int,
        second: Int = 0,
    ): Long = LocalDateTime.of(year, month, day, hour, minute, second)
        .atZone(zone)
        .toInstant()
        .toEpochMilli()

    private fun defaultDetector(
        autoSleepEnabled: Boolean = true,
        expectedBedtimeMin: Int = 23 * 60, // 23:00
        lieInBedMins: Int = 15,
        minSleepScreenOffMins: Int = 60,
        alarmSnoozeFilterMins: Int = 20,
    ): SleepDetector = SleepDetector(
        SleepConfig(
            autoSleepEnabled = autoSleepEnabled,
            expectedBedtimeMin = expectedBedtimeMin,
            lieInBedMins = lieInBedMins,
            minSleepScreenOffMins = minSleepScreenOffMins,
            alarmSnoozeFilterMins = alarmSnoozeFilterMins,
            zoneId = zone.id,
        )
    )

    @Test
    fun normalOvernightSleep_recordsFormulaExact() {
        // 23:10 off -> 07:00 wake => sleepStart = 23:25, duration = 7h35m (455m)
        val detector = defaultDetector()
        assertNull(detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10))))
        assertEquals(DetectorPhase.SLEEPING, detector.snapshot().phase)

        assertNull(detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0))))
        assertNull(detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5))))

        val record = detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 5)))
        assertNotNull("Expected sleep record to be finalized after sustained wake", record)
        record!!
        assertEquals(ts(day = 10, hour = 23, minute = 10), record.screenOffAtMs)
        assertEquals(ts(day = 10, hour = 23, minute = 25), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 0), record.wakeAtMs)
        assertEquals(455L, record.sleepDurationMins)
        assertEquals(15, record.lieInBedMins)
        assertEquals(0, record.dismissedAlarmCount)
        assertEquals("android-sleep-${ts(day = 10, hour = 23, minute = 10)}", record.externalId)
        assertFalse(record.isUpdate)
    }

    @Test
    fun shortScreenOffUnderMinimum_isRejected() {
        // 23:10 off -> 23:55 wake (45 min < 60 min minSleepScreenOffMins) => rejected!
        val detector = defaultDetector()
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        detector.onSignal(SleepSignal.ScreenOn(ts(day = 10, hour = 23, minute = 55)))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 10, hour = 23, minute = 55, second = 5)))
        assertNull(detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 0, minute = 15))))
        assertNull(detector.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 0, minute = 20))))
        assertNull(detector.snapshot().lastEmitted)
    }

    @Test
    fun rule2_preBedtimeNormalScreenOff_rejected100Percent() {
        // User turns off screen at 21:30, works on PC, unlocks at 22:45 (75m off, BEFORE 23:00!)
        // Must be rejected 100% even though 75m >= 60m!
        val detector = defaultDetector()
        assertNull(detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 21, minute = 30))))
        assertNull(detector.onSignal(SleepSignal.ScreenOn(ts(day = 10, hour = 22, minute = 45))))
        assertNull(detector.onSignal(SleepSignal.UserUnlocked(ts(day = 10, hour = 22, minute = 45, second = 5))))
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)
        assertNull(detector.onSignal(SleepSignal.Tick(ts(day = 10, hour = 23, minute = 5))))
        assertNull(detector.snapshot().lastEmitted)
    }

    @Test
    fun rule2_earlyBedtimeCrossingExpectedBedtime_isAccepted() {
        // 22:30 off (inside [21:00, 23:00)) -> stays off past 23:00 -> wakes 06:30
        // Accepted: sleepStart = 22:45, wake = 06:30, duration = 7h45m (465m)
        val detector = defaultDetector()
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 22, minute = 30)))
        // Even a brief lock-screen notification at 22:50 without unlock must NOT break sleep!
        detector.onSignal(SleepSignal.ScreenOn(ts(day = 10, hour = 22, minute = 50)))
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 22, minute = 50, second = 15)))

        detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 6, minute = 30)))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 6, minute = 30, second = 5)))
        val record = detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 6, minute = 35)))

        assertNotNull(record)
        record!!
        assertEquals(ts(day = 10, hour = 22, minute = 30), record.screenOffAtMs)
        assertEquals(ts(day = 10, hour = 22, minute = 45), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 6, minute = 30), record.wakeAtMs)
        assertEquals(465L, record.sleepDurationMins)
        assertEquals(0, record.dismissedAlarmCount)
    }

    @Test
    fun rule3_lateNightShortOffBeforeRealBed_discardedAndOnlyRealSleepRecorded() {
        // 23:10–00:20 (70 min off while working on PC) -> 20m active phone use (00:20–00:40)
        // -> real sleep 00:40–07:30 => ONLY 00:55–07:30 (6h35m = 395m) recorded!
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        // First off: 23:10–00:20
        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 0, minute = 20)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 0, minute = 20, second = 5)))
        // Active phone use ticks at 00:25, 00:30, 00:35 -> 00:35 reaches 15m sustained usage => discarded!
        send(SleepSignal.Tick(ts(day = 11, hour = 0, minute = 25)))
        send(SleepSignal.Tick(ts(day = 11, hour = 0, minute = 30)))
        send(SleepSignal.Tick(ts(day = 11, hour = 0, minute = 35)))
        assertTrue("23:10-00:20 must NOT be emitted as sleep", emitted.isEmpty())
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)

        // Real bedtime: 00:40–07:30
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 0, minute = 40)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 30)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 30, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 35)))

        assertEquals(1, emitted.size)
        val record = emitted.single()
        assertEquals(ts(day = 11, hour = 0, minute = 40), record.screenOffAtMs)
        assertEquals(ts(day = 11, hour = 0, minute = 55), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 30), record.wakeAtMs)
        assertEquals(395L, record.sleepDurationMins)
    }

    @Test
    fun rule3_lateNightShortOffWithoutIntermediateTicks_discardedOnNextScreenOff() {
        // Same as above, but without periodic ticks between 00:20 and 00:40.
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 0, minute = 20)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 0, minute = 20, second = 5)))
        // Directly turns screen off at 00:40 after 20m active phone use
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 0, minute = 40)))
        assertTrue("23:10-00:20 must be discarded, not finalized", emitted.isEmpty())

        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 30)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 30, second = 5)))
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 40))) // 10m awake => finalizes!

        assertEquals(1, emitted.size)
        assertEquals(ts(day = 11, hour = 0, minute = 55), emitted.single().sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 30), emitted.single().wakeAtMs)
    }

    @Test
    fun rule1And4_daytimeScreenOffAfterWakeup_isCompletelyIgnored() {
        // Night sleep 23:10–07:00, then daytime class screen-off 10:00–12:00 => ignored!
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        // Night sleep
        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 5)))
        assertEquals(1, emitted.size)

        // Daytime class 10:00–12:00
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 10, minute = 0)))
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 12, minute = 0)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 12, minute = 0, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 12, minute = 10)))

        // Early evening 19:00–20:30 (before 21:00 grace window) => also ignored!
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 19, minute = 0)))
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 20, minute = 30)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 20, minute = 30, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 20, minute = 40)))

        assertEquals("Only the overnight sleep should be recorded", 1, emitted.size)
    }

    @Test
    fun alarmLockScreenSnoozeTwice_singleSessionWithDismissedAlarmCount2() {
        // 23:10 off -> 07:00 alarm lock-screen snooze -> 07:10 alarm lock-screen snooze -> 07:30 real wake
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))

        // Alarm #1 at 07:00 (lock screen only, no unlock)
        send(SleepSignal.AlarmTriggered(ts(day = 11, hour = 7, minute = 0)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0, second = 1), isAlarmClockWindow = true))
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 1)))
        assertTrue(emitted.isEmpty())
        assertEquals(DetectorPhase.SLEEPING, detector.snapshot().phase)

        // Alarm #2 at 07:10 (lock screen only, no unlock)
        send(SleepSignal.AlarmTriggered(ts(day = 11, hour = 7, minute = 10)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 10, second = 1), isAlarmClockWindow = true))
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 10, second = 45)))
        assertTrue(emitted.isEmpty())
        assertEquals(DetectorPhase.SLEEPING, detector.snapshot().phase)

        // Real wake at 07:30
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 30)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 30, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 35)))

        assertEquals(1, emitted.size)
        val record = emitted.single()
        assertEquals(ts(day = 10, hour = 23, minute = 10), record.screenOffAtMs)
        assertEquals(ts(day = 10, hour = 23, minute = 25), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 30), record.wakeAtMs)
        assertEquals(2, record.dismissedAlarmCount)
    }

    @Test
    fun briefUnlockAndBackToSleep_mergesIntoSingleSession() {
        // 23:10 off -> 07:00 unlock for 40s (in alarm window) -> screen off 07:00:40 -> sleeps until 07:45
        // => single merged session ending at 07:45 with dismissedAlarmCount = 1!
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        val alarmAt7 = ts(day = 11, hour = 7, minute = 0)
        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        send(SleepSignal.ScreenOn(alarmAt7, nextAlarmAtMs = alarmAt7))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 0, second = 40)))
        assertEquals(DetectorPhase.VERIFYING_BACK_TO_SLEEP, detector.snapshot().phase)
        assertTrue(emitted.isEmpty())

        // Stays off >= 15m -> merges back into SLEEPING
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 20)))
        assertEquals(DetectorPhase.SLEEPING, detector.snapshot().phase)

        // Real wake at 07:45
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 45)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 45, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 50)))

        assertEquals(1, emitted.size)
        val record = emitted.single()
        assertEquals(ts(day = 10, hour = 23, minute = 25), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 45), record.wakeAtMs)
        assertEquals(1, record.dismissedAlarmCount)
    }

    @Test
    fun briefUnlockWithoutBackToSleep_finalizesAtOriginalWakeTime() {
        // 23:10 off -> 07:00 brief unlock (40s) -> screen off 07:00:40 -> wakes again at 07:05 (< 15m off)
        // and stays on phone -> wakeAtMs should be 07:00 (not 07:05)!
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        send(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 0, second = 40)))

        // Wakes up again 4m20s later (< 15m)
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 5)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 5, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 10)))

        assertEquals(1, emitted.size)
        assertEquals(ts(day = 11, hour = 7, minute = 0), emitted.single().wakeAtMs)
    }

    @Test
    fun customLieInBedMins_andPostMidnightExpectedBedtime() {
        // Night owl: expectedBedtime = 01:00 (60m), lieInBed = 30m.
        // Screen off 00:30 (inside pre-bedtime grace [23:00, 01:00)) -> wakes 09:00
        // => sleepStart = 01:00, wake = 09:00, duration = 8h00m (480m).
        val detector = defaultDetector(
            expectedBedtimeMin = 60,
            lieInBedMins = 30,
        )
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 0, minute = 30)))
        detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 9, minute = 0)))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 9, minute = 0, second = 5)))
        val record = detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 9, minute = 5)))

        assertNotNull(record)
        record!!
        assertEquals(ts(day = 11, hour = 1, minute = 0), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 9, minute = 0), record.wakeAtMs)
        assertEquals(480L, record.sleepDurationMins)
        assertEquals(30, record.lieInBedMins)
    }

    @Test
    fun idempotentPostFinalizeResleep_emitsSameExternalIdWithUpdateFlag() {
        // User wakes at 07:00, stays unlocked 5 min -> finalized (wake=07:00),
        // then puts phone down at 07:06 (within 10m grace) and sleeps 45m until 07:51
        // => emits update with SAME externalId = "android-sleep-${23:10}" and wake = 07:51!
        val detector = defaultDetector()
        val emitted = mutableListOf<DetectedSleepRecord>()

        fun send(signal: SleepSignal) {
            detector.onSignal(signal)?.let { emitted.add(it) }
        }

        val offAt = ts(day = 10, hour = 23, minute = 10)
        send(SleepSignal.ScreenOff(offAt))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 5)))
        assertEquals(1, emitted.size)
        assertEquals(ts(day = 11, hour = 7, minute = 0), emitted[0].wakeAtMs)
        assertFalse(emitted[0].isUpdate)

        // Falls back asleep 6m after wake for 45m
        send(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 6)))
        send(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 51)))
        send(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 51, second = 5)))
        send(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 56)))

        assertEquals(2, emitted.size)
        assertEquals(emitted[0].externalId, emitted[1].externalId)
        assertEquals("android-sleep-$offAt", emitted[1].externalId)
        assertEquals(ts(day = 11, hour = 7, minute = 51), emitted[1].wakeAtMs)
        assertTrue(emitted[1].isUpdate)
    }

    @Test
    fun autoSleepDisabled_ignoresAllSignalsAndEmitsNothing() {
        val detector = defaultDetector(autoSleepEnabled = false)
        assertNull(detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10))))
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)
        assertNull(detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0))))
        assertNull(detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5))))
        assertNull(detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 10))))
        assertNull(detector.snapshot().lastEmitted)

        // Also verify disabling mid-sleep clears transient candidate cleanly.
        detector.updateConfig(SleepConfig.fromFlowSettings(FlowSettings(autoSleepEnabled = true), zone.id))
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        assertEquals(DetectorPhase.SLEEPING, detector.snapshot().phase)
        detector.updateConfig(SleepConfig.fromFlowSettings(FlowSettings(autoSleepEnabled = false), zone.id))
        assertEquals(DetectorPhase.IDLE, detector.snapshot().phase)
    }

    @Test
    fun midNightNotificationWithoutAlarm_keepsSleepUnbrokenAndZeroAlarmCount() {
        val detector = defaultDetector()
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 15)))
        // Random notification at 03:00 turns lock screen on for 15s (not near alarm, no unlock)
        detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 3, minute = 0)))
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 3, minute = 0, second = 15)))

        detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0)))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        val record = detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 5)))

        assertNotNull(record)
        record!!
        assertEquals(ts(day = 10, hour = 23, minute = 30), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 0), record.wakeAtMs)
        assertEquals(0, record.dismissedAlarmCount)
    }

    @Test
    fun rule1_graceBoundary2059Rejected_2100CrossingBedtimeAccepted() {
        // 20:59 is 121m before 23:00 -> outside [-120m, +360m] -> ignored!
        val detector1 = defaultDetector()
        detector1.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 20, minute = 59)))
        assertEquals(DetectorPhase.IDLE, detector1.snapshot().phase)

        // 21:00 is exactly -120m before 23:00 -> accepted when staying off past 23:00!
        val detector2 = defaultDetector()
        detector2.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 21, minute = 0)))
        assertEquals(DetectorPhase.SLEEPING, detector2.snapshot().phase)
        detector2.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 6, minute = 0)))
        detector2.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 6, minute = 0, second = 5)))
        val record = detector2.onSignal(SleepSignal.Tick(ts(day = 11, hour = 6, minute = 5)))
        assertNotNull(record)
        assertEquals(ts(day = 10, hour = 21, minute = 15), record!!.sleepStartMs)
    }

    @Test
    fun strictSleepStartLessThanWake_rejectsWhenLieInBedExceedsTotalOff() {
        // minSleepScreenOffMins = 15, lieInBedMins = 30, screen off only 25m -> sleepStart >= wakeAt -> rejected!
        val detector = defaultDetector(
            minSleepScreenOffMins = 15,
            lieInBedMins = 30,
        )
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 3, minute = 0)))
        detector.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 3, minute = 25)))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 3, minute = 25, second = 5)))
        assertNull(detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 3, minute = 35))))
        assertNull(detector.snapshot().lastEmitted)
    }

    @Test
    fun alarmWindow_requiresSustainedUnlockBeforeFinalizing() {
        val detector = defaultDetector()
        val alarmAt7 = ts(day = 11, hour = 7, minute = 0)
        detector.onSignal(SleepSignal.ScreenOff(ts(day = 10, hour = 23, minute = 10)))
        detector.onSignal(SleepSignal.AlarmTriggered(alarmAt7))
        detector.onSignal(SleepSignal.ScreenOn(alarmAt7, nextAlarmAtMs = alarmAt7, isAlarmClockWindow = true))
        detector.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 10)))

        // At 07:02 (only 1m50s unlocked inside alarm window) -> must NOT finalize yet!
        assertNull(detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 2))))
        assertEquals(DetectorPhase.PENDING_WAKE, detector.snapshot().phase)

        // At 07:05 (4m50s continuous unlocked use) -> confirmed awake, finalizes wakeAtMs = 07:00!
        val record = detector.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 5)))
        assertNotNull(record)
        assertEquals(alarmAt7, record!!.wakeAtMs)
    }

    @Test
    fun statePersistence_midNightProcessKillAndRestore_preservesExactSleepRecord() {
        val original = defaultDetector()
        val offAt = ts(day = 10, hour = 23, minute = 10)
        original.onSignal(SleepSignal.ScreenOff(offAt))
        // Alarm snooze at 07:00 before OEM kills process at 07:05
        original.onSignal(SleepSignal.AlarmTriggered(ts(day = 11, hour = 7, minute = 0)))
        original.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0, second = 1), isAlarmClockWindow = true))
        original.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 0, second = 45)))

        val savedJson = original.exportStateJson()
        assertFalse(savedJson.isBlank())

        // Simulate process restart with a brand-new SleepDetector instance
        val restored = defaultDetector()
        assertTrue(restored.restoreStateJson(savedJson))
        assertEquals(DetectorPhase.SLEEPING, restored.snapshot().phase)
        assertEquals(offAt, restored.snapshot().candidateScreenOffAtMs)
        assertEquals(1, restored.snapshot().dismissedAlarmCount)

        // Morning wake at 07:30 after restart
        restored.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 30)))
        restored.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 30, second = 5)))
        val record = restored.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 35)))

        assertNotNull(record)
        record!!
        assertEquals(offAt, record.screenOffAtMs)
        assertEquals(ts(day = 10, hour = 23, minute = 25), record.sleepStartMs)
        assertEquals(ts(day = 11, hour = 7, minute = 30), record.wakeAtMs)
        assertEquals(1, record.dismissedAlarmCount)
        assertEquals("android-sleep-$offAt", record.externalId)
    }

    @Test
    fun statePersistence_verifyingBackToSleepDaytimeGuardAndCorruptJson() {
        val original = defaultDetector()
        val offAt = ts(day = 10, hour = 23, minute = 10)
        original.onSignal(SleepSignal.ScreenOff(offAt))
        original.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 0)))
        original.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 0, second = 5)))
        original.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 7, minute = 0, second = 35)))
        assertEquals(DetectorPhase.VERIFYING_BACK_TO_SLEEP, original.snapshot().phase)

        val restored = defaultDetector()
        assertFalse(restored.restoreStateJson(null))
        assertFalse(restored.restoreStateJson("{broken json"))
        assertTrue(restored.restoreStateJson(original.exportStateJson()))
        assertEquals(DetectorPhase.VERIFYING_BACK_TO_SLEEP, restored.snapshot().phase)

        // Back-to-sleep completes at 07:45
        restored.onSignal(SleepSignal.ScreenOn(ts(day = 11, hour = 7, minute = 45)))
        restored.onSignal(SleepSignal.UserUnlocked(ts(day = 11, hour = 7, minute = 45, second = 5)))
        val record = restored.onSignal(SleepSignal.Tick(ts(day = 11, hour = 7, minute = 50)))
        assertNotNull(record)
        assertEquals(ts(day = 11, hour = 7, minute = 45), record!!.wakeAtMs)

        // Export after confirmation and verify daytime guard survives restart
        val afterConfirm = defaultDetector()
        assertTrue(afterConfirm.restoreStateJson(restored.exportStateJson()))
        afterConfirm.onSignal(SleepSignal.ScreenOff(ts(day = 11, hour = 10, minute = 0)))
        assertEquals(DetectorPhase.IDLE, afterConfirm.snapshot().phase)
    }
}
