package com.aumnertic.calx.sleep

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import com.aumnertic.calx.MainActivity
import com.aumnertic.calx.R
import com.aumnertic.calx.data.CalxRepository
import com.aumnertic.calx.data.FlowSettings
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/**
 * Low-priority silent Foreground Service (FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
 * that monitors screen-off/screen-on/unlock/alarm signals via [SleepDetector],
 * periodically syncs [FlowSettings] from GET /v1/settings, uploads confirmed sleep
 * sessions via POST /v1/sleep, and retries offline failures automatically.
 */
class SleepMonitorService : Service() {

    private val serviceScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var repository: CalxRepository
    private lateinit var detector: SleepDetector
    private var receiver: ScreenStateReceiver? = null
    private var tickJob: Job? = null
    private var syncJob: Job? = null

    private val detectorLock = Any()

    override fun onCreate() {
        super.onCreate()
        repository = CalxRepository.getInstance(applicationContext)
        val initialConfig = SleepConfig.fromFlowSettings(repository.getCachedSettings())
        detector = SleepDetector(initialConfig)

        ensureNotificationChannel()
        startAsForeground()

        val r = ScreenStateReceiver { signal -> handleSignal(signal) }
        ScreenStateReceiver.registerCompat(this, r)
        receiver = r

        _isRunning.value = true
        publishDetectorSnapshot()
        startBackgroundLoops()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                repository.setServiceEnabled(false)
                stopSelf()
                return START_NOT_STICKY
            }

            ACTION_SYNC_NOW -> {
                serviceScope.launch {
                    syncSettingsAndFlushPending()
                }
            }

            ACTION_REFRESH_CONFIG -> {
                applySettingsToDetector(repository.getCachedSettings())
            }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        tickJob?.cancel()
        syncJob?.cancel()
        receiver?.let { r ->
            runCatching { unregisterReceiver(r) }
        }
        receiver = null
        _isRunning.value = false
        _detectorPhase.value = DetectorPhase.IDLE.name
        _candidateScreenOffAtMs.value = null
        serviceScope.cancel()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun handleSignal(signal: SleepSignal) {
        val emitted = synchronized(detectorLock) {
            val res = detector.onSignal(signal)
            publishDetectorSnapshotLocked()
            res
        }

        if (emitted != null) {
            serviceScope.launch {
                repository.recordSleep(emitted.toUpload())
                updateForegroundNotification()
            }
        } else if (signal is SleepSignal.ScreenOff || signal is SleepSignal.UserUnlocked) {
            updateForegroundNotification()
        }
    }

    private fun applySettingsToDetector(settings: FlowSettings) {
        synchronized(detectorLock) {
            detector.updateConfig(SleepConfig.fromFlowSettings(settings))
            publishDetectorSnapshotLocked()
        }
        updateForegroundNotification()
    }

    private fun startBackgroundLoops() {
        // Periodic 60s tick to finalize pending wakes once confirmation windows elapse.
        tickJob = serviceScope.launch {
            while (isActive) {
                delay(TICK_INTERVAL_MS)
                handleSignal(SleepSignal.Tick(System.currentTimeMillis()))
            }
        }

        // Periodic settings sync & offline sleep queue retry (every 30 minutes, plus immediate startup sync).
        syncJob = serviceScope.launch {
            syncSettingsAndFlushPending()
            while (isActive) {
                delay(SYNC_INTERVAL_MS)
                syncSettingsAndFlushPending()
            }
        }
    }

    private suspend fun syncSettingsAndFlushPending() {
        runCatching {
            val remote = repository.fetchSettings()
            applySettingsToDetector(remote)
        }
        runCatching {
            repository.flushPendingSleepUploads()
        }
        updateForegroundNotification()
    }

    private fun publishDetectorSnapshot() {
        synchronized(detectorLock) {
            publishDetectorSnapshotLocked()
        }
    }

    private fun publishDetectorSnapshotLocked() {
        val snap = detector.snapshot()
        _detectorPhase.value = snap.phase.name
        _candidateScreenOffAtMs.value = snap.candidateScreenOffAtMs
    }

    private fun ensureNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val manager = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val channel = NotificationChannel(
                CHANNEL_ID,
                "Calx 睡眠监测",
                NotificationManager.IMPORTANCE_MIN,
            ).apply {
                description = "夜间息屏自动记录睡眠（静默低功耗运行）"
                setShowBadge(false)
                enableLights(false)
                enableVibration(false)
                setSound(null, null)
            }
            manager.createNotificationChannel(channel)
        }
    }

    private fun buildNotification(): Notification {
        val launchIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val contentPendingIntent = PendingIntent.getActivity(
            this,
            0,
            launchIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val settings = repository.getCachedSettings()
        val bedtimeHour = settings.expectedBedtimeMin / 60
        val bedtimeMin = settings.expectedBedtimeMin % 60
        val bedtimeText = "%02d:%02d".format(bedtimeHour, bedtimeMin)
        val pendingCount = repository.preferences.getPendingSleepUploads().size

        val statusText = when {
            !settings.autoSleepEnabled -> "自动记录睡眠已暂停"
            _detectorPhase.value == DetectorPhase.SLEEPING.name -> "夜间睡眠监测中…"
            pendingCount > 0 -> "待同步 $pendingCount 条睡眠记录 · 期望入睡 $bedtimeText"
            else -> "静默待命 · 期望入睡 $bedtimeText（躺床 ${settings.lieInBedMins} 分钟）"
        }

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_launcher_foreground)
            .setContentTitle("Calx 睡眠监测")
            .setContentText(statusText)
            .setOngoing(true)
            .setSilent(true)
            .setPriority(NotificationCompat.PRIORITY_MIN)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setContentIntent(contentPendingIntent)
            .build()
    }

    private fun startAsForeground() {
        val notification = buildNotification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE,
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    private fun updateForegroundNotification() {
        runCatching {
            val manager = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            manager.notify(NOTIFICATION_ID, buildNotification())
        }
    }

    companion object {
        private const val CHANNEL_ID = "calx_sleep_monitor"
        private const val NOTIFICATION_ID = 3001
        private const val TICK_INTERVAL_MS = 60_000L
        private const val SYNC_INTERVAL_MS = 30 * 60_000L

        private const val ACTION_START = "com.aumnertic.calx.sleep.START"
        private const val ACTION_STOP = "com.aumnertic.calx.sleep.STOP"
        private const val ACTION_SYNC_NOW = "com.aumnertic.calx.sleep.SYNC_NOW"
        private const val ACTION_REFRESH_CONFIG = "com.aumnertic.calx.sleep.REFRESH_CONFIG"

        private val _isRunning = MutableStateFlow(false)
        val isRunning: StateFlow<Boolean> = _isRunning.asStateFlow()

        private val _detectorPhase = MutableStateFlow(DetectorPhase.IDLE.name)
        val detectorPhase: StateFlow<String> = _detectorPhase.asStateFlow()

        private val _candidateScreenOffAtMs = MutableStateFlow<Long?>(null)
        val candidateScreenOffAtMs: StateFlow<Long?> = _candidateScreenOffAtMs.asStateFlow()

        fun start(context: Context) {
            val appCtx = context.applicationContext
            CalxRepository.getInstance(appCtx).setServiceEnabled(true)
            val intent = Intent(appCtx, SleepMonitorService::class.java).apply {
                action = ACTION_START
            }
            ContextCompat.startForegroundService(appCtx, intent)
        }

        fun stop(context: Context) {
            val appCtx = context.applicationContext
            CalxRepository.getInstance(appCtx).setServiceEnabled(false)
            if (_isRunning.value) {
                val intent = Intent(appCtx, SleepMonitorService::class.java).apply {
                    action = ACTION_STOP
                }
                appCtx.startService(intent)
            }
        }

        fun triggerSyncNow(context: Context) {
            val appCtx = context.applicationContext
            if (_isRunning.value) {
                val intent = Intent(appCtx, SleepMonitorService::class.java).apply {
                    action = ACTION_SYNC_NOW
                }
                appCtx.startService(intent)
            }
        }

        fun updateConfig(context: Context, settings: FlowSettings) {
            val appCtx = context.applicationContext
            if (_isRunning.value) {
                val intent = Intent(appCtx, SleepMonitorService::class.java).apply {
                    action = ACTION_REFRESH_CONFIG
                }
                appCtx.startService(intent)
            } else if (settings.autoSleepEnabled && CalxRepository.getInstance(appCtx).isServiceEnabled()) {
                // Keep service off until explicitly started or booted unless already active.
            }
        }
    }
}
