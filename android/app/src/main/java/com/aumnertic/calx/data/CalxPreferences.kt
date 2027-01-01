package com.aumnertic.calx.data

import android.content.Context
import android.content.SharedPreferences
import org.json.JSONArray
import org.json.JSONObject

/**
 * Local persistence for Calx server credentials, cached FlowSettings,
 * sleep history logs, and offline retry queue.
 */
class CalxPreferences(context: Context) {

    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    var serverUrl: String
        get() = prefs.getString(KEY_SERVER_URL, DEFAULT_SERVER_URL) ?: DEFAULT_SERVER_URL
        set(value) {
            prefs.edit().putString(KEY_SERVER_URL, value.trim().trimEnd('/')).apply()
        }

    var authToken: String
        get() = prefs.getString(KEY_AUTH_TOKEN, "") ?: ""
        set(value) {
            prefs.edit().putString(KEY_AUTH_TOKEN, value.trim()).apply()
        }

    var themeMode: ThemeMode
        get() = ThemeMode.fromWire(prefs.getString(KEY_THEME_MODE, ThemeMode.SYSTEM.wire))
        set(value) {
            prefs.edit().putString(KEY_THEME_MODE, value.wire).apply()
        }

    var serviceEnabled: Boolean
        get() = prefs.getBoolean(KEY_SERVICE_ENABLED, true)
        set(value) {
            prefs.edit().putBoolean(KEY_SERVICE_ENABLED, value).apply()
        }

    var cachedSettings: FlowSettings
        get() {
            val raw = prefs.getString(KEY_CACHED_SETTINGS, null) ?: return FlowSettings()
            return runCatching { CalxJson.parseFlowSettings(JSONObject(raw)) }
                .getOrDefault(FlowSettings())
        }
        set(value) {
            val json = CalxJson.encodeFlowSettings(value).apply {
                put("updated_at_ms", value.updatedAtMs)
            }
            prefs.edit().putString(KEY_CACHED_SETTINGS, json.toString()).apply()
        }

    var lastSyncAtMs: Long?
        get() = if (prefs.contains(KEY_LAST_SYNC_AT_MS)) prefs.getLong(KEY_LAST_SYNC_AT_MS, 0L) else null
        set(value) {
            val editor = prefs.edit()
            if (value == null) editor.remove(KEY_LAST_SYNC_AT_MS) else editor.putLong(KEY_LAST_SYNC_AT_MS, value)
            editor.apply()
        }

    var lastSyncError: String?
        get() = prefs.getString(KEY_LAST_SYNC_ERROR, null)
        set(value) {
            val editor = prefs.edit()
            if (value == null) editor.remove(KEY_LAST_SYNC_ERROR) else editor.putString(KEY_LAST_SYNC_ERROR, value)
            editor.apply()
        }

    var detectorStateJson: String?
        get() = prefs.getString(KEY_DETECTOR_STATE_JSON, null)
        set(value) {
            val editor = prefs.edit()
            if (value == null) editor.remove(KEY_DETECTOR_STATE_JSON) else editor.putString(KEY_DETECTOR_STATE_JSON, value)
            editor.apply()
        }

    var cachedFlowJson: String?
        get() = prefs.getString(KEY_CACHED_FLOW_JSON, null)
        set(value) {
            val editor = prefs.edit()
            if (value == null) editor.remove(KEY_CACHED_FLOW_JSON) else editor.putString(KEY_CACHED_FLOW_JSON, value)
            editor.apply()
        }

    var batteryWhitelistPrompted: Boolean
        get() = prefs.getBoolean(KEY_BATTERY_WHITELIST_PROMPTED, false)
        set(value) {
            prefs.edit().putBoolean(KEY_BATTERY_WHITELIST_PROMPTED, value).apply()
        }

    @Synchronized
    fun getLocalSleepLogs(): List<LocalSleepLog> {
        val raw = prefs.getString(KEY_SLEEP_LOGS, null) ?: return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList(arr.length()) {
                for (i in 0 until arr.length()) {
                    arr.optJSONObject(i)?.let { add(CalxJson.parseLocalSleepLog(it)) }
                }
            }.sortedByDescending { it.sleepStartMs }
        }.getOrDefault(emptyList())
    }

    @Synchronized
    fun upsertLocalSleepLog(log: LocalSleepLog) {
        val current = getLocalSleepLogs().filterNot { it.externalId == log.externalId }.toMutableList()
        current.add(0, log)
        val trimmed = current.sortedByDescending { it.sleepStartMs }.take(MAX_STORED_LOGS)
        val arr = JSONArray()
        trimmed.forEach { arr.put(CalxJson.encodeLocalSleepLog(it)) }
        prefs.edit().putString(KEY_SLEEP_LOGS, arr.toString()).apply()
    }

    @Synchronized
    fun markSleepLogSynced(externalId: String, syncedAtMs: Long) {
        val existing = getLocalSleepLogs().firstOrNull { it.externalId == externalId }
        if (existing != null) {
            upsertLocalSleepLog(existing.copy(synced = true, lastError = null))
        }
        lastSyncAtMs = syncedAtMs
        lastSyncError = null
    }

    @Synchronized
    fun markSleepLogError(externalId: String, error: String) {
        val existing = getLocalSleepLogs().firstOrNull { it.externalId == externalId }
        if (existing != null) {
            upsertLocalSleepLog(existing.copy(synced = false, lastError = error))
        }
        lastSyncError = error
    }

    @Synchronized
    fun getPendingSleepUploads(): List<SleepUpload> {
        val raw = prefs.getString(KEY_PENDING_SLEEP_UPLOADS, null) ?: return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            buildList(arr.length()) {
                for (i in 0 until arr.length()) {
                    arr.optJSONObject(i)?.let { add(CalxJson.parseSleepUpload(it)) }
                }
            }
        }.getOrDefault(emptyList())
    }

    @Synchronized
    fun enqueueSleepUpload(upload: SleepUpload) {
        val updated = getPendingSleepUploads()
            .filterNot { it.externalId == upload.externalId }
            .toMutableList()
        updated.add(upload)
        savePendingUploads(updated.takeLast(MAX_PENDING_UPLOADS))
    }

    @Synchronized
    fun removePendingSleepUpload(externalId: String) {
        val updated = getPendingSleepUploads().filterNot { it.externalId == externalId }
        savePendingUploads(updated)
    }

    private fun savePendingUploads(uploads: List<SleepUpload>) {
        val arr = JSONArray()
        uploads.forEach { arr.put(CalxJson.encodeSleepUpload(it)) }
        prefs.edit().putString(KEY_PENDING_SLEEP_UPLOADS, arr.toString()).apply()
    }

    companion object {
        private const val PREFS_NAME = "calx_prefs"
        private const val DEFAULT_SERVER_URL = "http://10.0.2.2:8080"
        private const val MAX_STORED_LOGS = 30
        private const val MAX_PENDING_UPLOADS = 30

        private const val KEY_SERVER_URL = "server_url"
        private const val KEY_AUTH_TOKEN = "auth_token"
        private const val KEY_THEME_MODE = "theme_mode"
        private const val KEY_SERVICE_ENABLED = "service_enabled"
        private const val KEY_CACHED_SETTINGS = "cached_settings"
        private const val KEY_SLEEP_LOGS = "local_sleep_logs"
        private const val KEY_PENDING_SLEEP_UPLOADS = "pending_sleep_uploads"
        private const val KEY_LAST_SYNC_AT_MS = "last_sync_at_ms"
        private const val KEY_LAST_SYNC_ERROR = "last_sync_error"
        private const val KEY_DETECTOR_STATE_JSON = "detector_state_json"
        private const val KEY_CACHED_FLOW_JSON = "cached_flow_json"
        private const val KEY_BATTERY_WHITELIST_PROMPTED = "battery_whitelist_prompted"
    }
}
