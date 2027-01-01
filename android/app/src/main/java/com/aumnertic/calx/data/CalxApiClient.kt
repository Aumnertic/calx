package com.aumnertic.calx.data

import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.util.UUID

/**
 * Lightweight zero-dependency REST client for the Calx 3.0 server
 * using java.net.HttpURLConnection and org.json.
 */
class CalxApiClient(
    private val serverUrlProvider: () -> String,
    private val authTokenProvider: () -> String,
    private val connectTimeoutMs: Int = 10_000,
    private val readTimeoutMs: Int = 15_000,
) {

    fun testConnection(overrideUrl: String? = null, overrideToken: String? = null): FlowSettings {
        val raw = execute(
            method = "GET",
            path = "/v1/settings",
            overrideBaseUrl = overrideUrl,
            overrideToken = overrideToken,
        )
        return CalxJson.parseFlowSettings(JSONObject(raw))
    }

    fun getFlowRaw(date: String? = null): String {
        val path = if (!date.isNullOrBlank()) {
            "/v1/flow?date=${encode(date)}"
        } else {
            "/v1/flow"
        }
        return execute("GET", path)
    }

    fun getFlow(date: String? = null): FlowSnapshot =
        CalxJson.parseFlowSnapshot(JSONObject(getFlowRaw(date)))

    fun patchFocusSession(
        id: String,
        startedAtMs: Long? = null,
        endedAtMs: Long? = null,
    ): FocusSessionView {
        val body = JSONObject().apply {
            if (startedAtMs != null) put("started_at_ms", startedAtMs)
            if (endedAtMs != null) put("ended_at_ms", endedAtMs)
        }
        val raw = execute("PATCH", "/v1/flow/sessions/${encode(id)}", body.toString())
        return CalxJson.parseFocusSession(JSONObject(raw))
    }

    fun startFocus(
        todoId: String? = null,
        eventId: String? = null,
        label: String? = null,
    ): FlowSwitchResponse {
        val body = JSONObject().apply {
            if (!todoId.isNullOrBlank()) put("todo_id", todoId)
            if (!eventId.isNullOrBlank()) put("event_id", eventId)
            if (!label.isNullOrBlank()) put("label", label)
        }
        val raw = execute("POST", "/v1/flow/start", body.toString())
        return CalxJson.parseFlowSwitchResponse(JSONObject(raw))
    }

    fun startRest(durationSecs: Long = 300L, label: String? = null): FlowSwitchResponse {
        val body = JSONObject().apply {
            put("duration_secs", durationSecs.coerceIn(60L, 7200L))
            if (!label.isNullOrBlank()) put("label", label)
        }
        val raw = execute("POST", "/v1/flow/rest", body.toString())
        return CalxJson.parseFlowSwitchResponse(JSONObject(raw))
    }

    fun switchToFree(label: String? = null): FlowSwitchResponse {
        val body = JSONObject().apply {
            if (!label.isNullOrBlank()) put("label", label)
        }
        val raw = execute("POST", "/v1/flow/free", body.toString())
        return CalxJson.parseFlowSwitchResponse(JSONObject(raw))
    }

    fun createTodo(input: TodoCreateInput): TodoItem {
        val body = CalxJson.encodeTodoCreate(input)
        val raw = execute(
            method = "POST",
            path = "/v1/todos",
            jsonBody = body.toString(),
            idempotencyKey = "cal-android-${UUID.randomUUID()}",
        )
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun updateTodo(id: String, input: TodoUpdateInput): TodoItem {
        val body = CalxJson.encodeTodoUpdate(input)
        val raw = execute("PATCH", "/v1/todos/${encode(id)}", body.toString())
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun completeTodo(id: String, version: Long): TodoItem =
        postTodoAction(id, "complete", version)

    fun reopenTodo(id: String, version: Long): TodoItem =
        postTodoAction(id, "reopen", version)

    fun cancelTodo(id: String, version: Long): TodoItem =
        postTodoAction(id, "cancel", version)

    private fun postTodoAction(id: String, action: String, version: Long): TodoItem {
        val body = JSONObject().apply {
            put("version", version)
        }
        val raw = execute("POST", "/v1/todos/${encode(id)}/$action", body.toString())
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun dailyDoneTodo(
        id: String,
        version: Long? = null,
        done: Boolean = true,
        date: String? = null,
    ): TodoItem {
        val body = JSONObject().apply {
            if (version != null) put("version", version)
            put("done", done)
            if (!date.isNullOrBlank()) put("date", date)
        }
        val raw = execute("POST", "/v1/todos/${encode(id)}/daily-done", body.toString())
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun dailySkipTodo(
        id: String,
        version: Long? = null,
        skip: Boolean = true,
        date: String? = null,
    ): TodoItem {
        val body = JSONObject().apply {
            if (version != null) put("version", version)
            put("skip", skip)
            if (!date.isNullOrBlank()) put("date", date)
        }
        val raw = execute("POST", "/v1/todos/${encode(id)}/daily-skip", body.toString())
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun deferTodo(id: String, version: Long? = null, untilMs: Long?): TodoItem {
        val body = JSONObject().apply {
            if (version != null) put("version", version)
            if (untilMs != null) put("until_ms", untilMs) else put("until_ms", JSONObject.NULL)
        }
        val raw = execute("POST", "/v1/todos/${encode(id)}/defer", body.toString())
        return CalxJson.parseTodo(JSONObject(raw))
    }

    fun getSettings(): FlowSettings {
        val raw = execute("GET", "/v1/settings")
        return CalxJson.parseFlowSettings(JSONObject(raw))
    }

    fun putSettings(settings: FlowSettings): FlowSettings {
        val body = CalxJson.encodeFlowSettings(settings)
        val raw = execute("PUT", "/v1/settings", body.toString())
        return CalxJson.parseFlowSettings(JSONObject(raw))
    }

    fun recordSleep(upload: SleepUpload): SleepSession {
        val body = CalxJson.encodeSleepUpload(upload)
        val raw = execute("POST", "/v1/sleep", body.toString())
        return CalxJson.parseSleepSession(JSONObject(raw))
    }

    fun patchSleepSession(
        id: String,
        sleepStartMs: Long? = null,
        wakeAtMs: Long? = null,
    ): SleepSession {
        val body = JSONObject().apply {
            if (sleepStartMs != null) put("sleep_start_ms", sleepStartMs)
            if (wakeAtMs != null) put("wake_at_ms", wakeAtMs)
        }
        val raw = execute("PATCH", "/v1/sleep/${encode(id)}", body.toString())
        return CalxJson.parseSleepSession(JSONObject(raw))
    }

    fun listSleep(fromMs: Long, toMs: Long): List<SleepSession> {
        val raw = execute("GET", "/v1/sleep?from_ms=$fromMs&to_ms=$toMs")
        return CalxJson.parseSleepSessionList(raw)
    }

    fun deleteSleep(id: String): Boolean {
        execute("DELETE", "/v1/sleep/${encode(id)}")
        return true
    }

    private fun execute(
        method: String,
        path: String,
        jsonBody: String? = null,
        idempotencyKey: String? = null,
        overrideBaseUrl: String? = null,
        overrideToken: String? = null,
    ): String {
        val baseUrl = (overrideBaseUrl ?: serverUrlProvider()).trim().trimEnd('/')
        if (baseUrl.isEmpty()) {
            throw CalxApiException(0, "请先在设置中填写 Calx 服务器地址")
        }
        val token = (overrideToken ?: authTokenProvider()).trim()
        val url = URI("$baseUrl$path").toURL()
        val conn = (url.openConnection() as HttpURLConnection).apply {
            connectTimeout = connectTimeoutMs
            readTimeout = readTimeoutMs
            requestMethod = method
            useCaches = false
            setRequestProperty("Accept", "application/json")
            setRequestProperty("X-Cal-Request", "1")
            if (token.isNotEmpty()) {
                setRequestProperty("Authorization", "Bearer $token")
            }
            if (!idempotencyKey.isNullOrBlank()) {
                setRequestProperty("Idempotency-Key", idempotencyKey)
            }
            if (jsonBody != null) {
                doOutput = true
                setRequestProperty("Content-Type", "application/json; charset=utf-8")
            }
        }

        try {
            if (jsonBody != null) {
                OutputStreamWriter(conn.outputStream, StandardCharsets.UTF_8).use { writer ->
                    writer.write(jsonBody)
                }
            }

            val code = conn.responseCode
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val text = if (stream != null) {
                BufferedReader(InputStreamReader(stream, StandardCharsets.UTF_8)).use { it.readText() }
            } else {
                ""
            }

            if (code !in 200..299) {
                val parsedMsg = extractErrorMessage(text, code)
                throw CalxApiException(code, parsedMsg)
            }
            return text
        } catch (e: CalxApiException) {
            throw e
        } catch (e: Exception) {
            throw CalxApiException(0, e.message ?: "无法连接到 Calx 服务器")
        } finally {
            conn.disconnect()
        }
    }

    private fun extractErrorMessage(raw: String, statusCode: Int): String {
        if (statusCode == 409) {
            return "这条记录刚刚更新，请刷新后重试。"
        }
        if (statusCode == 401 || statusCode == 403) {
            return "身份认证失败（HTTP $statusCode），请检查 Bearer Token。"
        }
        return runCatching {
            val obj = JSONObject(raw)
            obj.optJSONObject("error")?.optString("message")?.takeIf { it.isNotBlank() }
                ?: obj.optString("message").takeIf { it.isNotBlank() }
        }.getOrNull() ?: "请求失败（HTTP $statusCode）"
    }

    private fun encode(value: String): String =
        URLEncoder.encode(value, StandardCharsets.UTF_8.name())
}
