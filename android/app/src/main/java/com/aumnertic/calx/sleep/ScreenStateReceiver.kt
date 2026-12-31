package com.aumnertic.calx.sleep

import android.app.AlarmManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build

/**
 * Dynamically registered BroadcastReceiver capturing screen off/on, keyguard unlock,
 * and common Android/OEM alarm clock firing broadcasts.
 */
class ScreenStateReceiver(
    private val onSignal: (SleepSignal) -> Unit,
) : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        val now = System.currentTimeMillis()

        when (action) {
            Intent.ACTION_SCREEN_OFF -> {
                onSignal(SleepSignal.ScreenOff(now))
            }

            Intent.ACTION_SCREEN_ON -> {
                val nextAlarmMs = queryNextAlarmClockMs(context)
                val nearAlarm = nextAlarmMs != null &&
                    now >= nextAlarmMs - ALARM_PRE_WINDOW_MS &&
                    now <= nextAlarmMs + ALARM_POST_FALLBACK_MS
                onSignal(
                    SleepSignal.ScreenOn(
                        timestampMs = now,
                        nextAlarmAtMs = nextAlarmMs,
                        isAlarmClockWindow = nearAlarm,
                    )
                )
            }

            Intent.ACTION_USER_PRESENT -> {
                onSignal(SleepSignal.UserUnlocked(now))
            }

            in ALARM_ALERT_ACTIONS -> {
                onSignal(SleepSignal.AlarmTriggered(now))
            }
        }
    }

    private fun queryNextAlarmClockMs(context: Context): Long? {
        return runCatching {
            val am = context.getSystemService(Context.ALARM_SERVICE) as? AlarmManager
            am?.nextAlarmClock?.triggerTime
        }.getOrNull()
    }

    companion object {
        private const val ALARM_PRE_WINDOW_MS = 2 * 60_000L
        private const val ALARM_POST_FALLBACK_MS = 20 * 60_000L

        /** Well-known AOSP, Google DeskClock, Samsung, MIUI, ColorOS, and OnePlus alarm broadcasts. */
        val ALARM_ALERT_ACTIONS = setOf(
            "com.android.deskclock.ALARM_ALERT",
            "com.google.android.deskclock.ALARM_ALERT",
            "com.samsung.sec.android.clockpackage.alarm.ALARM_ALERT",
            "com.sec.android.app.clockpackage.alarm.ALARM_ALERT",
            "com.miui.clock.ALARM_ALERT",
            "com.oppo.alarmclock.alarmclock.ALARM_ALERT",
            "com.oneplus.deskclock.ALARM_ALERT",
            "com.huawei.deskclock.ALARM_ALERT",
            "com.lge.clock.ALARM_ALERT",
            "com.sonyericsson.alarm.ALARM_ALERT",
            AlarmManager.ACTION_NEXT_ALARM_CLOCK_CHANGED,
        )

        fun buildIntentFilter(): IntentFilter = IntentFilter().apply {
            addAction(Intent.ACTION_SCREEN_OFF)
            addAction(Intent.ACTION_SCREEN_ON)
            addAction(Intent.ACTION_USER_PRESENT)
            ALARM_ALERT_ACTIONS.forEach { addAction(it) }
        }

        fun registerCompat(context: Context, receiver: ScreenStateReceiver) {
            val filter = buildIntentFilter()
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                context.registerReceiver(receiver, filter, Context.RECEIVER_EXPORTED)
            } else {
                @Suppress("DEPRECATION")
                context.registerReceiver(receiver, filter)
            }
        }
    }
}
