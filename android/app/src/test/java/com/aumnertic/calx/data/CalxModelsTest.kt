package com.aumnertic.calx.data

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.BufferedReader
import java.io.InputStreamReader
import java.net.InetAddress
import java.net.ServerSocket
import java.nio.charset.StandardCharsets
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicReference

class CalxModelsTest {

    @Test
    fun parseFlowSnapshot_withSettingsAndTodaySleep() {
        val raw = """
            {
              "now_ms": 1768100000000,
              "date": "2026-01-11",
              "timezone": "Asia/Shanghai",
              "day_status": {
                "date": "2026-01-11",
                "is_off_day": true,
                "source": "weekday_default",
                "holiday_name": null
              },
              "current_session": {
                "id": "sess-1",
                "kind": "working",
                "todo_id": "todo-1",
                "event_id": null,
                "label": "写论文",
                "rest_target_secs": null,
                "started_at_ms": 1768098200000,
                "ended_at_ms": null,
                "elapsed_secs": 1800,
                "remaining_secs": null,
                "overtime_secs": null
              },
              "active_profile": {
                "id": "prof-1",
                "day_type": "off_day",
                "name": "深度工作",
                "start_min": 540,
                "end_min": 720,
                "w_important": 1.8,
                "w_urgent": 1.4,
                "w_size_short": 0.2,
                "w_size_medium": 0.5,
                "w_size_long": 0.8,
                "w_diff_easy": 0.1,
                "w_diff_hard": 0.7,
                "is_fallback": false
              },
              "soft_nudge": {
                "window_changed_since_session_start": false,
                "previous_profile_name": null,
                "current_profile_name": "深度工作",
                "message": null,
                "next_window": null
              },
              "active_event": null,
              "next_fixed_event": null,
              "gap_mins": 90,
              "top3": [
                {
                  "todo": {
                    "id": "todo-1",
                    "title": "写论文",
                    "notes": "完成第三章",
                    "list_slug": "inbox",
                    "parent_id": null,
                    "due_date": "2026-01-13",
                    "due_at_ms": null,
                    "priority": 2,
                    "important": true,
                    "urgent": false,
                    "size": "long",
                    "difficulty": "hard",
                    "repeat_rule": null,
                    "daily_done_date": null,
                    "daily_skipped_date": null,
                    "deferred_until_ms": null,
                    "inferred_fields": ["size"],
                    "status": "todo",
                    "version": 3,
                    "created_at_ms": 1768000000000,
                    "updated_at_ms": 1768050000000,
                    "completed_at_ms": null,
                    "source": "local"
                  },
                  "score": 4.2,
                  "effective_urgent": true,
                  "due_escalated": true,
                  "is_overdue": false,
                  "due_within_24h": false,
                  "is_unstarted_today_habit": false,
                  "reasons": ["临近截止"],
                  "reason": "临近截止"
                }
              ],
              "rest": [],
              "completed_today": [],
              "skipped_today": [],
              "deferred": [],
              "today_events": [],
              "today_sessions": [],
              "today_sleep": [
                {
                  "id": "sleep-1",
                  "screen_off_at_ms": 1768057800000,
                  "sleep_start_ms": 1768058700000,
                  "wake_at_ms": 1768086000000,
                  "lie_in_bed_mins": 15,
                  "dismissed_alarm_count": 2,
                  "source": "android_auto",
                  "external_id": "android-sleep-1768057800000",
                  "created_at_ms": 1768086300000,
                  "updated_at_ms": 1768086300000
                }
              ],
              "settings": {
                "auto_urgent_enabled": true,
                "auto_urgent_short_mins": 1440,
                "auto_urgent_medium_mins": 1440,
                "auto_urgent_long_mins": 2880,
                "auto_sleep_enabled": true,
                "expected_bedtime_min": 1380,
                "lie_in_bed_mins": 15,
                "min_sleep_screen_off_mins": 60,
                "alarm_snooze_filter_mins": 20,
                "updated_at_ms": 1768086000000
              },
              "share_enabled": true
            }
        """.trimIndent()

        val snap = CalxJson.parseFlowSnapshot(JSONObject(raw))
        assertEquals("2026-01-11", snap.date)
        assertTrue(snap.dayStatus.isOffDay)
        assertEquals("working", snap.currentSession?.kind)
        assertEquals(1, snap.allRanked.size)
        assertTrue(snap.top3.single().effectiveUrgent)
        assertEquals(listOf("size"), snap.top3.single().todo.inferredFields)
        assertEquals(1, snap.todaySleep.size)
        assertEquals(455L, snap.todaySleep.single().durationMins)
        assertEquals(2, snap.todaySleep.single().dismissedAlarmCount)
        assertEquals(2880, snap.settings.autoUrgentLongMins)
        assertEquals(1380, snap.settings.expectedBedtimeMin)
        assertTrue(snap.shareEnabled)
    }

    @Test
    fun encodeAndParseFlowSettings_roundTrip() {
        val settings = FlowSettings(
            autoUrgentEnabled = false,
            autoUrgentShortMins = 720,
            autoUrgentMediumMins = 1440,
            autoUrgentLongMins = 4320,
            autoSleepEnabled = true,
            expectedBedtimeMin = 1410,
            lieInBedMins = 20,
            minSleepScreenOffMins = 90,
            alarmSnoozeFilterMins = 25,
        )
        val encoded = CalxJson.encodeFlowSettings(settings)
        val decoded = CalxJson.parseFlowSettings(encoded)
        assertEquals(settings.copy(updatedAtMs = 0L), decoded)
    }

    @Test
    fun parseSleepSessionList_supportsWrappedObjectAndRawArray() {
        val wrapped = """
            {"sessions":[{"id":"s1","screen_off_at_ms":1000,"sleep_start_ms":2000,"wake_at_ms":62000,"lie_in_bed_mins":15,"dismissed_alarm_count":1,"source":"android_auto","external_id":"ext-1","created_at_ms":62000,"updated_at_ms":62000}]}
        """.trimIndent()
        val list1 = CalxJson.parseSleepSessionList(wrapped)
        assertEquals(1, list1.size)
        assertEquals("s1", list1[0].id)
        assertEquals(1L, list1[0].durationMins)

        val rawArray = """
            [{"id":"s2","screen_off_at_ms":1000,"sleep_start_ms":2000,"wake_at_ms":122000,"lie_in_bed_mins":15,"dismissed_alarm_count":0,"source":"android_auto","external_id":null,"created_at_ms":122000,"updated_at_ms":122000}]
        """.trimIndent()
        val list2 = CalxJson.parseSleepSessionList(rawArray)
        assertEquals(1, list2.size)
        assertEquals("s2", list2[0].id)
        assertNull(list2[0].externalId)
    }

    @Test
    fun encodeTodoUpdate_respectsDueDateAndDueAtMsMutualExclusion() {
        val update = TodoUpdateInput(
            version = 4,
            title = "更新标题",
            dueDate = "2026-01-20",
            clearDeferredUntilMs = true,
        )
        val obj = CalxJson.encodeTodoUpdate(update)
        assertEquals(4L, obj.getLong("version"))
        assertEquals("更新标题", obj.getString("title"))
        assertEquals("2026-01-20", obj.getString("due_date"))
        assertTrue(obj.isNull("due_at_ms"))
        assertTrue(obj.isNull("deferred_until_ms"))
        assertFalse(obj.has("repeat_rule"))
    }

    @Test
    fun apiClient_sendsBearerAuthAndParsesSettingsAndSleepUpsert() {
        val serverSocket = ServerSocket(0, 10, InetAddress.getByName("127.0.0.1"))
        val running = AtomicBoolean(true)
        val capturedAuth = AtomicReference<String?>(null)
        val capturedCalHeader = AtomicReference<String?>(null)
        val capturedSleepBody = AtomicReference<String?>(null)

        val thread = Thread {
            while (running.get()) {
                val socket = try {
                    serverSocket.accept()
                } catch (_: Exception) {
                    break
                }
                socket.use { s ->
                    val reader = BufferedReader(InputStreamReader(s.getInputStream(), StandardCharsets.UTF_8))
                    val requestLine = reader.readLine() ?: return@use
                    val path = requestLine.split(" ").getOrNull(1).orEmpty()
                    val headers = mutableMapOf<String, String>()
                    var contentLength = 0
                    while (true) {
                        val line = reader.readLine() ?: break
                        if (line.isEmpty()) break
                        val colon = line.indexOf(':')
                        if (colon > 0) {
                            val k = line.substring(0, colon).trim().lowercase()
                            val v = line.substring(colon + 1).trim()
                            headers[k] = v
                            if (k == "content-length") contentLength = v.toIntOrNull() ?: 0
                        }
                    }
                    val reqBody = if (contentLength > 0) {
                        val chars = CharArray(contentLength)
                        var read = 0
                        while (read < contentLength) {
                            val n = reader.read(chars, read, contentLength - read)
                            if (n <= 0) break
                            read += n
                        }
                        String(chars, 0, read)
                    } else {
                        ""
                    }

                    val (status, respBody) = when (path) {
                        "/v1/settings" -> {
                            capturedAuth.set(headers["authorization"])
                            capturedCalHeader.set(headers["x-cal-request"])
                            "200 OK" to """{"auto_urgent_enabled":true,"auto_urgent_short_mins":1440,"auto_urgent_medium_mins":1440,"auto_urgent_long_mins":2880,"auto_sleep_enabled":true,"expected_bedtime_min":1380,"lie_in_bed_mins":15,"min_sleep_screen_off_mins":60,"alarm_snooze_filter_mins":20,"updated_at_ms":12345}"""
                        }
                        "/v1/sleep" -> {
                            capturedSleepBody.set(reqBody)
                            "201 Created" to """{"id":"slp-1","screen_off_at_ms":1000,"sleep_start_ms":901000,"wake_at_ms":28801000,"lie_in_bed_mins":15,"dismissed_alarm_count":2,"source":"android_auto","external_id":"android-sleep-1000","created_at_ms":28801000,"updated_at_ms":28801000}"""
                        }
                        else -> "404 Not Found" to """{"error":"not found"}"""
                    }

                    val bodyBytes = respBody.toByteArray(StandardCharsets.UTF_8)
                    val respHeader = "HTTP/1.1 $status\r\n" +
                        "Content-Type: application/json\r\n" +
                        "Content-Length: ${bodyBytes.size}\r\n" +
                        "Connection: close\r\n\r\n"
                    val out = s.getOutputStream()
                    out.write(respHeader.toByteArray(StandardCharsets.UTF_8))
                    out.write(bodyBytes)
                    out.flush()
                }
            }
        }
        thread.isDaemon = true
        thread.start()

        try {
            val baseUrl = "http://127.0.0.1:${serverSocket.localPort}"
            val client = CalxApiClient(
                serverUrlProvider = { baseUrl },
                authTokenProvider = { "secret-token-xyz" },
            )
            val settings = client.getSettings()
            assertEquals("Bearer secret-token-xyz", capturedAuth.get())
            assertEquals("1", capturedCalHeader.get())
            assertEquals(2880, settings.autoUrgentLongMins)

            val session = client.recordSleep(
                SleepUpload(
                    screenOffAtMs = 1000L,
                    sleepStartMs = 901000L,
                    wakeAtMs = 28801000L,
                    lieInBedMins = 15,
                    dismissedAlarmCount = 2,
                    externalId = "android-sleep-1000",
                )
            )
            assertEquals("slp-1", session.id)
            assertEquals(2, session.dismissedAlarmCount)
            val sent = JSONObject(capturedSleepBody.get()!!)
            assertEquals("android-sleep-1000", sent.getString("external_id"))
            assertEquals(15, sent.getInt("lie_in_bed_mins"))
        } finally {
            running.set(false)
            serverSocket.close()
            thread.join(2000)
        }
    }
}
