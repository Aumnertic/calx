package com.aumnertic.calx.data

import android.content.Context
import com.aumnertic.calx.sleep.SleepMonitorService
import com.aumnertic.calx.sleep.SleepSyncWorker
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * Single source of truth for Calx Android UI & background sleep service.
 * Bridges CalxApiClient, CalxPreferences, and SleepMonitorService state.
 */
class CalxRepository private constructor(
    private val appContext: Context,
) {
    val preferences: CalxPreferences = CalxPreferences(appContext)

    private val api: CalxApiClient = CalxApiClient(
        serverUrlProvider = { preferences.serverUrl },
        authTokenProvider = { preferences.authToken },
    )

    fun getServerUrl(): String = preferences.serverUrl
    fun setServerUrl(url: String) {
        preferences.serverUrl = url
    }

    fun getAuthToken(): String = preferences.authToken
    fun setAuthToken(token: String) {
        preferences.authToken = token
    }

    fun getThemeMode(): ThemeMode = preferences.themeMode
    fun setThemeMode(mode: ThemeMode) {
        preferences.themeMode = mode
    }

    fun isServiceEnabled(): Boolean = preferences.serviceEnabled
    fun setServiceEnabled(enabled: Boolean) {
        preferences.serviceEnabled = enabled
    }

    fun getCachedSettings(): FlowSettings = preferences.cachedSettings

    fun getCachedFlow(): FlowSnapshot? {
        val raw = preferences.cachedFlowJson ?: return null
        return runCatching { CalxJson.parseFlowSnapshot(JSONObject(raw)) }.getOrNull()
    }

    fun hasPromptedBatteryWhitelist(): Boolean = preferences.batteryWhitelistPrompted
    fun setPromptedBatteryWhitelist(prompted: Boolean) {
        preferences.batteryWhitelistPrompted = prompted
    }

    suspend fun testConnection(
        serverUrl: String? = null,
        authToken: String? = null,
    ): Result<FlowSettings> = withContext(Dispatchers.IO) {
        runCatching {
            val settings = api.testConnection(overrideUrl = serverUrl, overrideToken = authToken)
            preferences.cachedSettings = settings
            settings
        }
    }

    suspend fun fetchFlow(date: String? = null): FlowSnapshot = withContext(Dispatchers.IO) {
        val raw = api.getFlowRaw(date)
        val snapshot = CalxJson.parseFlowSnapshot(JSONObject(raw))
        if (date.isNullOrBlank()) {
            preferences.cachedFlowJson = raw
            preferences.cachedSettings = snapshot.settings
        }
        snapshot
    }

    suspend fun editFocusSession(
        id: String,
        startedAtMs: Long? = null,
        endedAtMs: Long? = null,
    ): FocusSessionView = withContext(Dispatchers.IO) {
        api.patchFocusSession(id = id, startedAtMs = startedAtMs, endedAtMs = endedAtMs)
    }

    suspend fun editSleepSession(
        id: String,
        sleepStartMs: Long? = null,
        wakeAtMs: Long? = null,
    ): SleepSession = withContext(Dispatchers.IO) {
        api.patchSleepSession(id = id, sleepStartMs = sleepStartMs, wakeAtMs = wakeAtMs)
    }

    suspend fun startFocus(
        todoId: String? = null,
        eventId: String? = null,
        label: String? = null,
    ): FlowSwitchResponse = withContext(Dispatchers.IO) {
        api.startFocus(todoId = todoId, eventId = eventId, label = label)
    }

    suspend fun startRest(
        durationSecs: Long = 300L,
        label: String? = null,
    ): FlowSwitchResponse = withContext(Dispatchers.IO) {
        api.startRest(durationSecs = durationSecs, label = label)
    }

    suspend fun switchToFree(label: String? = null): FlowSwitchResponse = withContext(Dispatchers.IO) {
        api.switchToFree(label = label)
    }

    suspend fun createTodo(input: TodoCreateInput): TodoItem = withContext(Dispatchers.IO) {
        api.createTodo(input)
    }

    suspend fun updateTodo(id: String, input: TodoUpdateInput): TodoItem = withContext(Dispatchers.IO) {
        api.updateTodo(id, input)
    }

    suspend fun completeTodo(id: String, version: Long): TodoItem = withContext(Dispatchers.IO) {
        api.completeTodo(id, version)
    }

    suspend fun reopenTodo(id: String, version: Long): TodoItem = withContext(Dispatchers.IO) {
        api.reopenTodo(id, version)
    }

    suspend fun cancelTodo(id: String, version: Long): TodoItem = withContext(Dispatchers.IO) {
        api.cancelTodo(id, version)
    }

    suspend fun deleteTodo(id: String, version: Long): TodoItem = cancelTodo(id, version)

    suspend fun dailyDoneTodo(
        id: String,
        version: Long? = null,
        done: Boolean = true,
        date: String? = null,
    ): TodoItem = withContext(Dispatchers.IO) {
        api.dailyDoneTodo(id = id, version = version, done = done, date = date)
    }

    suspend fun dailySkipTodo(
        id: String,
        version: Long? = null,
        skip: Boolean = true,
        date: String? = null,
    ): TodoItem = withContext(Dispatchers.IO) {
        api.dailySkipTodo(id = id, version = version, skip = skip, date = date)
    }

    suspend fun deferTodo(
        id: String,
        version: Long? = null,
        untilMs: Long?,
    ): TodoItem = withContext(Dispatchers.IO) {
        api.deferTodo(id = id, version = version, untilMs = untilMs)
    }

    suspend fun fetchSettings(): FlowSettings = withContext(Dispatchers.IO) {
        val settings = api.getSettings()
        preferences.cachedSettings = settings
        SleepMonitorService.updateConfig(appContext, settings)
        settings
    }

    suspend fun saveSettings(settings: FlowSettings): FlowSettings = withContext(Dispatchers.IO) {
        val saved = api.putSettings(settings)
        preferences.cachedSettings = saved
        SleepMonitorService.updateConfig(appContext, saved)
        saved
    }

    /**
     * Records a detected or manual sleep session locally first, then pushes to POST /v1/sleep.
     * On network/server failure, queues it for automatic retry when connectivity returns.
     */
    suspend fun recordSleep(upload: SleepUpload): Result<SleepSession> = withContext(Dispatchers.IO) {
        val now = System.currentTimeMillis()
        preferences.upsertLocalSleepLog(
            LocalSleepLog(
                externalId = upload.externalId,
                screenOffAtMs = upload.screenOffAtMs,
                sleepStartMs = upload.sleepStartMs,
                wakeAtMs = upload.wakeAtMs,
                lieInBedMins = upload.lieInBedMins,
                dismissedAlarmCount = upload.dismissedAlarmCount,
                synced = false,
                recordedAtMs = now,
            )
        )

        runCatching {
            val session = api.recordSleep(upload)
            preferences.removePendingSleepUpload(upload.externalId)
            preferences.markSleepLogSynced(upload.externalId, System.currentTimeMillis())
            session
        }.onFailure { err ->
            preferences.enqueueSleepUpload(upload)
            preferences.markSleepLogError(upload.externalId, err.message ?: "上传失败，待重试")
            SleepSyncWorker.enqueueImmediateSync(appContext)
        }
    }

    suspend fun listSleep(fromMs: Long, toMs: Long): List<SleepSession> = withContext(Dispatchers.IO) {
        api.listSleep(fromMs, toMs)
    }

    suspend fun deleteSleep(id: String): Boolean = withContext(Dispatchers.IO) {
        api.deleteSleep(id)
    }

    /**
     * Retries all locally queued offline sleep uploads. Returns count of successfully synced records.
     */
    suspend fun flushPendingSleepUploads(): Int = withContext(Dispatchers.IO) {
        val pending = preferences.getPendingSleepUploads()
        var syncedCount = 0
        for (upload in pending) {
            val result = runCatching { api.recordSleep(upload) }
            if (result.isSuccess) {
                preferences.removePendingSleepUpload(upload.externalId)
                preferences.markSleepLogSynced(upload.externalId, System.currentTimeMillis())
                syncedCount += 1
            } else {
                val msg = result.exceptionOrNull()?.message ?: "同步失败"
                preferences.markSleepLogError(upload.externalId, msg)
            }
        }
        syncedCount
    }

    fun getSleepDetectorStatus(): SleepDetectorStatus {
        val settings = preferences.cachedSettings
        return SleepDetectorStatus(
            serviceRunning = SleepMonitorService.isRunning.value,
            autoSleepEnabled = settings.autoSleepEnabled,
            phase = SleepMonitorService.detectorPhase.value,
            candidateScreenOffAtMs = SleepMonitorService.candidateScreenOffAtMs.value,
            pendingSyncCount = preferences.getPendingSleepUploads().size,
            lastSyncAtMs = preferences.lastSyncAtMs,
            lastError = preferences.lastSyncError,
            recentLogs = preferences.getLocalSleepLogs(),
        )
    }

    companion object {
        @Volatile
        private var instance: CalxRepository? = null

        fun getInstance(context: Context): CalxRepository {
            return instance ?: synchronized(this) {
                instance ?: CalxRepository(context.applicationContext).also { instance = it }
            }
        }
    }
}
