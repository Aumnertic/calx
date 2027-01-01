package com.aumnertic.calx.sleep

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.aumnertic.calx.data.CalxRepository
import java.util.concurrent.TimeUnit

/**
 * Guaranteed offline sleep upload worker.
 * Triggers automatically as soon as connectivity returns (e.g. airplane mode turned off).
 */
class SleepSyncWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val repo = CalxRepository.getInstance(applicationContext)
        runCatching { repo.flushPendingSleepUploads() }
        runCatching { repo.fetchSettings() }

        val remaining = repo.preferences.getPendingSleepUploads().size
        return if (remaining > 0) Result.retry() else Result.success()
    }

    companion object {
        private const val SYNC_WORK_NAME = "calx_sleep_immediate_sync"
        private const val WATCHDOG_WORK_NAME = "calx_sleep_periodic_watchdog"

        fun enqueueImmediateSync(context: Context) {
            runCatching {
                val constraints = Constraints.Builder()
                    .setRequiredNetworkType(NetworkType.CONNECTED)
                    .build()
                val request = OneTimeWorkRequestBuilder<SleepSyncWorker>()
                    .setConstraints(constraints)
                    .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 15, TimeUnit.SECONDS)
                    .build()
                WorkManager.getInstance(context.applicationContext).enqueueUniqueWork(
                    SYNC_WORK_NAME,
                    ExistingWorkPolicy.REPLACE,
                    request,
                )
            }
        }

        fun schedulePeriodicWatchdog(context: Context) {
            runCatching {
                val request = PeriodicWorkRequestBuilder<SleepWatchdogWorker>(
                    30,
                    TimeUnit.MINUTES,
                ).build()
                WorkManager.getInstance(context.applicationContext).enqueueUniquePeriodicWork(
                    WATCHDOG_WORK_NAME,
                    ExistingPeriodicWorkPolicy.KEEP,
                    request,
                )
            }
        }
    }
}

/**
 * Periodic 30-minute keep-alive watchdog:
 * - Restarts [SleepMonitorService] if an OEM ROM killed it while auto-sleep is enabled.
 * - Opportunistically flushes any pending offline sleep uploads when online.
 */
class SleepWatchdogWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val repo = CalxRepository.getInstance(applicationContext)
        if (repo.isServiceEnabled() &&
            repo.getCachedSettings().autoSleepEnabled &&
            !SleepMonitorService.isRunning.value
        ) {
            // Guard against Android 12+ background FGS start restrictions.
            runCatching { SleepMonitorService.start(applicationContext) }
        }
        if (repo.preferences.getPendingSleepUploads().isNotEmpty()) {
            runCatching { repo.flushPendingSleepUploads() }
        }
        return Result.success()
    }
}
