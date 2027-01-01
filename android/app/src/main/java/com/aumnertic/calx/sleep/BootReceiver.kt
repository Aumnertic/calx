package com.aumnertic.calx.sleep

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.aumnertic.calx.data.CalxPreferences

/**
 * Restarts [SleepMonitorService] automatically after device reboot or app update
 * when background auto-sleep tracking is enabled.
 */
class BootReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        if (action == Intent.ACTION_BOOT_COMPLETED ||
            action == Intent.ACTION_LOCKED_BOOT_COMPLETED ||
            action == Intent.ACTION_MY_PACKAGE_REPLACED
        ) {
            val prefs = CalxPreferences(context)
            if (prefs.serviceEnabled && prefs.cachedSettings.autoSleepEnabled) {
                SleepSyncWorker.schedulePeriodicWatchdog(context)
                runCatching { SleepMonitorService.start(context) }
            }
        }
    }
}
