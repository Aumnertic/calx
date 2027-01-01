package com.aumnertic.calx.ui.components

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.CalEvent
import com.aumnertic.calx.data.FlowSnapshot
import com.aumnertic.calx.data.FocusSessionView
import com.aumnertic.calx.data.SleepSession
import com.aumnertic.calx.ui.theme.CalxPalette
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.theme.TabularLabelStyle
import com.aumnertic.calx.ui.util.CalxFormatting
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min

private const val HOUR_MS = 3_600_000L
private const val MIN_MS = 60_000L
private const val TICK_MIN_GAP_DP = 22f
private const val TICK_NOW_CLEARANCE_DP = 15f
private const val GUTTER_DP = 48f

enum class TimelineBlockKind { WORKING, RESTING, SLEEPING, FREE }

data class TimelineActualBlock(
    val id: String,
    val kind: TimelineBlockKind,
    val startMs: Long,
    val endMs: Long,
    val label: String,
    val mergeKey: String,
    val eventId: String?,
    val todoId: String?,
    val current: Boolean,
    val sleep: SleepSession? = null,
    val pendingSync: Boolean = false,
    val firstSessionId: String? = null,
    val lastSessionId: String? = null,
    val origStartMs: Long = startMs,
    val origEndMs: Long? = endMs,
    val editable: Boolean = false,
) {
    fun displayName(): String = when (kind) {
        TimelineBlockKind.SLEEPING -> label.trim().ifEmpty { "睡眠" }
        TimelineBlockKind.RESTING -> label.trim().ifEmpty { "休息" }
        TimelineBlockKind.FREE -> label.trim().ifEmpty { "自由时间" }
        TimelineBlockKind.WORKING -> label.trim().ifEmpty { "专注" }
    }
}

data class TimelinePlanWall(
    val event: CalEvent,
    val startMs: Long,
    val endMs: Long,
    val col: Int,
    val cols: Int,
    val isPast: Boolean,
    val isLive: Boolean,
    val linkedWorkedMs: Long = 0L,
    val hasLinkedCurrent: Boolean = false,
)

data class TimelineScaleSegment(
    val t0: Long,
    val t1: Long,
    val y0: Float,
    val y1: Float,
    val isFuture: Boolean,
)

class TimelineScale(
    val from: Long,
    val to: Long,
    val totalDp: Float,
    val segments: List<TimelineScaleSegment>,
) {
    fun y(t: Long): Float {
        if (t <= from || segments.isEmpty()) return 0f
        if (t >= to) return totalDp
        var lo = 0
        var hi = segments.lastIndex
        while (lo <= hi) {
            val mid = (lo + hi) ushr 1
            val seg = segments[mid]
            if (t < seg.t0) hi = mid - 1
            else if (t > seg.t1) lo = mid + 1
            else {
                val dt = seg.t1 - seg.t0
                if (dt <= 0L) return seg.y0
                return seg.y0 + ((t - seg.t0).toFloat() / dt.toFloat()) * (seg.y1 - seg.y0)
            }
        }
        return totalDp
    }

    fun spanDp(start: Long, end: Long): Float = max(0f, y(end) - y(start))
}

data class TimelineHourTick(
    val timeMs: Long,
    val y: Float,
    val label: String,
    val showLabel: Boolean,
    val showLine: Boolean,
)

data class TimelineDayData(
    val date: String,
    val timezone: String,
    val isPastDay: Boolean,
    val nowMs: Long,
    val from: Long,
    val to: Long,
    val dayStart: Long,
    val dayEnd: Long,
    val actuals: List<TimelineActualBlock>,
    val walls: List<TimelinePlanWall>,
    val focusMs: Long,
    val restMs: Long,
    val sleepMs: Long,
    val hasSleep: Boolean,
    val isEmpty: Boolean,
    val gapStart: Long,
    val gapEnd: Long,
    val nextWall: TimelinePlanWall?,
    val scale: TimelineScale,
    val hourTicks: List<TimelineHourTick>,
)

private data class TimeRange(val start: Long, val end: Long)

private fun subtractRanges(start: Long, end: Long, cuts: List<TimeRange>): List<TimeRange> {
    if (end <= start) return emptyList()
    var pieces = listOf(TimeRange(start, end))
    for (cut in cuts) {
        if (cut.end <= start || cut.start >= end) continue
        val next = mutableListOf<TimeRange>()
        for (p in pieces) {
            if (cut.end <= p.start || cut.start >= p.end) {
                next += p
            } else {
                if (cut.start > p.start) next += TimeRange(p.start, cut.start)
                if (cut.end < p.end) next += TimeRange(cut.end, p.end)
            }
        }
        pieces = next
        if (pieces.isEmpty()) break
    }
    return pieces
}

private fun isLinkedToEvent(eventId: String?, ev: CalEvent): Boolean {
    if (eventId.isNullOrBlank()) return false
    return eventId == ev.id || (ev.occurrenceId != null && eventId == ev.occurrenceId)
}

private fun layoutWalls(
    rawWalls: List<CalEvent>,
    dayStart: Long,
    dayEnd: Long,
    nowMs: Long,
): List<TimelinePlanWall> {
    data class ClampedWall(val event: CalEvent, val start: Long, val end: Long)

    val clamped = rawWalls
        .map { ev -> ClampedWall(ev, max(ev.startAtMs, dayStart), min(ev.endAtMs, dayEnd)) }
        .filter { it.end > it.start }
        .sortedWith(compareBy<ClampedWall> { it.start }.thenByDescending { it.end - it.start })

    val shaped = mutableListOf<TimelinePlanWall>()
    val cluster = mutableListOf<Int>()
    var clusterEnd = Long.MIN_VALUE
    val colEnds = mutableListOf<Long>()

    fun flush() {
        val cols = max(1, colEnds.size)
        for (idx in cluster) {
            shaped[idx] = shaped[idx].copy(cols = cols)
        }
        cluster.clear()
        colEnds.clear()
        clusterEnd = Long.MIN_VALUE
    }

    for (item in clamped) {
        if (cluster.isNotEmpty() && item.start >= clusterEnd) flush()
        var col = colEnds.indexOfFirst { it <= item.start }
        if (col == -1) {
            col = colEnds.size
            colEnds += item.end
        } else {
            colEnds[col] = item.end
        }
        clusterEnd = max(clusterEnd, item.end)
        val idx = shaped.size
        shaped += TimelinePlanWall(
            event = item.event,
            startMs = item.start,
            endMs = item.end,
            col = col,
            cols = 1,
            isPast = item.end <= nowMs,
            isLive = item.start <= nowMs && item.end > nowMs,
        )
        cluster += idx
    }
    if (cluster.isNotEmpty()) flush()
    return shaped
}

private fun overlaySleep(
    actuals: List<TimelineActualBlock>,
    rawSleep: List<SleepSession>,
    pendingSleepExternalIds: Set<String>,
    dayStart: Long,
    capEnd: Long,
): Pair<List<TimelineActualBlock>, Long> {
    if (rawSleep.isEmpty()) return actuals to 0L

    val activeRanges = actuals
        .filter { it.kind == TimelineBlockKind.WORKING || it.kind == TimelineBlockKind.RESTING }
        .map { TimeRange(it.startMs, it.endMs) }

    val sortedSleep = rawSleep
        .filter { it.wakeAtMs > it.sleepStartMs }
        .sortedBy { it.sleepStartMs }

    val sleepBlocks = mutableListOf<TimelineActualBlock>()
    val occupiedSleepRanges = mutableListOf<TimeRange>()

    for (s in sortedSleep) {
        val clampedStart = max(s.sleepStartMs, dayStart)
        val clampedEnd = min(s.wakeAtMs, capEnd)
        if (clampedEnd <= clampedStart) continue

        val isPending = (s.externalId != null && s.externalId in pendingSleepExternalIds) || s.id.startsWith("local-pending:")
        val pieces = subtractRanges(clampedStart, clampedEnd, activeRanges + occupiedSleepRanges)
        pieces.forEachIndexed { idx, piece ->
            if (piece.end - piece.start < 1_000L) return@forEachIndexed
            occupiedSleepRanges += piece
            sleepBlocks += TimelineActualBlock(
                id = "sleep-${s.id}${if (idx > 0) "-$idx" else ""}",
                kind = TimelineBlockKind.SLEEPING,
                startMs = piece.start,
                endMs = piece.end,
                label = "睡眠",
                mergeKey = "sleep:${s.id}",
                eventId = null,
                todoId = null,
                current = false,
                sleep = s,
                pendingSync = isPending,
                firstSessionId = null,
                lastSessionId = null,
                origStartMs = s.sleepStartMs,
                origEndMs = s.wakeAtMs,
                editable = !isPending && s.id.isNotBlank(),
            )
        }
    }

    if (sleepBlocks.isEmpty()) return actuals to 0L

    val remaining = mutableListOf<TimelineActualBlock>()
    for (b in actuals) {
        if (b.kind != TimelineBlockKind.FREE) {
            remaining += b
            continue
        }
        val pieces = subtractRanges(b.startMs, b.endMs, occupiedSleepRanges)
        if (pieces.isEmpty()) {
            if (b.current) {
                remaining += b.copy(startMs = max(b.startMs, b.endMs))
            }
            continue
        }
        pieces.forEachIndexed { idx, piece ->
            val isLast = idx == pieces.lastIndex
            remaining += b.copy(
                id = if (pieces.size == 1) b.id else "${b.id}-p$idx",
                startMs = piece.start,
                endMs = piece.end,
                current = b.current && isLast,
            )
        }
    }

    val combined = (remaining + sleepBlocks).sortedWith(
        compareBy<TimelineActualBlock> { it.startMs }.thenBy { if (it.current) 1 else 0 }
    )

    val continuous = mutableListOf<TimelineActualBlock>()
    for (item in combined) {
        val prev = continuous.lastOrNull()
        if (prev != null && item.startMs > prev.endMs + 1_000L) {
            if (prev.kind == TimelineBlockKind.FREE && !prev.editable) {
                continuous[continuous.lastIndex] = prev.copy(endMs = item.startMs, origEndMs = item.startMs)
            } else {
                continuous += TimelineActualBlock(
                    id = "sleep-gap-${prev.endMs}-${item.startMs}",
                    kind = TimelineBlockKind.FREE,
                    startMs = prev.endMs,
                    endMs = item.startMs,
                    label = "自由时间",
                    mergeKey = "free:自由时间",
                    eventId = null,
                    todoId = null,
                    current = false,
                    firstSessionId = null,
                    lastSessionId = null,
                    origStartMs = prev.endMs,
                    origEndMs = item.startMs,
                    editable = false,
                )
            }
        }
        val tail = continuous.lastOrNull()
        val snappedStart = if (tail != null && item.startMs > tail.endMs && item.startMs - tail.endMs <= 1_000L) {
            tail.endMs
        } else {
            item.startMs
        }
        if (
            tail != null &&
            tail.kind == TimelineBlockKind.FREE &&
            item.kind == TimelineBlockKind.FREE &&
            tail.editable == item.editable &&
            tail.mergeKey == item.mergeKey &&
            snappedStart <= tail.endMs + 1_000L
        ) {
            continuous[continuous.lastIndex] = tail.copy(
                endMs = max(tail.endMs, item.endMs),
                current = tail.current || item.current,
                lastSessionId = item.lastSessionId ?: tail.lastSessionId,
                origEndMs = item.origEndMs,
            )
            continue
        }
        continuous += item.copy(
            startMs = snappedStart,
            endMs = max(snappedStart, item.endMs),
        )
    }

    val sleepMs = sleepBlocks.sumOf { max(0L, it.endMs - it.startMs) }
    return continuous to sleepMs
}

private fun buildTimelineScale(
    from: Long,
    to: Long,
    nowMs: Long,
    isPastDay: Boolean,
    actuals: List<TimelineActualBlock>,
    walls: List<TimelinePlanWall>,
): TimelineScale {
    if (to <= from) return TimelineScale(from, to, 0f, emptyList())

    fun clampT(t: Long) = t.coerceIn(from, to)
    val pointSet = sortedSetOf(from, to)
    if (!isPastDay && nowMs in (from + 1) until to) pointSet += nowMs
    for (b in actuals) {
        val s = clampT(b.startMs)
        val e = clampT(b.endMs)
        if (e > s) {
            pointSet += s
            pointSet += e
        }
    }
    for (w in walls) {
        val s = clampT(w.startMs)
        val e = clampT(w.endMs)
        if (e > s) {
            pointSet += s
            pointSet += e
        }
    }

    val points = pointSet.toList()
    val segments = mutableListOf<TimelineScaleSegment>()
    var cursorY = 0f

    for (i in 0 until points.lastIndex) {
        val t0 = points[i]
        val t1 = points[i + 1]
        if (t1 <= t0) continue
        val mid = (t0 + t1) / 2L
        val hasWall = walls.any { it.startMs <= mid && it.endMs >= mid }
        val block = actuals.firstOrNull { it.startMs <= mid && it.endMs >= mid }

        val isFuture = !hasWall && block == null && !isPastDay && t0 >= nowMs
        val dtMins = (t1 - t0).toDouble() / MIN_MS.toDouble()
        val h = CalxFormatting.intervalHeightDp(dtMins, isFuture = isFuture)
        segments += TimelineScaleSegment(t0, t1, cursorY, cursorY + h, isFuture)
        cursorY += h
    }

    return TimelineScale(from, to, cursorY, segments)
}

private fun buildHourTicks(
    from: Long,
    to: Long,
    dayEnd: Long,
    nowMs: Long,
    isPastDay: Boolean,
    scale: TimelineScale,
    tzId: String?,
): List<TimelineHourTick> {
    val hours = mutableListOf<Long>()
    var t = from
    while (t <= to) {
        hours += t
        t += HOUR_MS
    }
    if (hours.lastOrNull()?.let { it < to } == true) hours += to

    val nowY = if (isPastDay) Float.NEGATIVE_INFINITY else scale.y(nowMs)
    val ticks = mutableListOf<TimelineHourTick>()
    var lastLabelY = Float.NEGATIVE_INFINITY
    var lastLineY = Float.NEGATIVE_INFINITY

    for (h in hours) {
        val pos = scale.y(h)
        val nearNow = !isPastDay && abs(pos - nowY) < TICK_NOW_CLEARANCE_DP
        val tooCloseLabel = pos - lastLabelY < TICK_MIN_GAP_DP
        val showLabel = !nearNow && !tooCloseLabel
        val showLine = showLabel || (nearNow && pos - lastLineY >= TICK_MIN_GAP_DP)
        if (!showLabel && !showLine) continue
        ticks += TimelineHourTick(
            timeMs = h,
            y = pos,
            label = CalxFormatting.hourTickText(h, dayEnd, tzId),
            showLabel = showLabel,
            showLine = showLine,
        )
        if (showLabel) lastLabelY = pos
        if (showLine) lastLineY = pos
    }
    return ticks
}

fun shapeTimelineDay(
    flow: FlowSnapshot,
    rawNowMs: Long,
    isPastDay: Boolean,
    pendingSleepExternalIds: Set<String> = emptySet(),
): TimelineDayData {
    val (dayStart, dayEnd) = CalxFormatting.dayBoundsMs(flow.date, flow.timezone)
    val nowMs = if (isPastDay) dayEnd else rawNowMs.coerceIn(dayStart, dayEnd)

    val todoTitles = buildMap {
        flow.allRanked.forEach { put(it.todo.id, it.todo.title) }
        flow.completedToday.forEach { put(it.id, it.title) }
        flow.skippedToday.forEach { put(it.id, it.title) }
        flow.deferred.forEach { put(it.id, it.title) }
    }
    val eventTitles = buildMap {
        flow.todayEvents.forEach { ev ->
            put(ev.id, ev.title)
            ev.occurrenceId?.let { put(it, ev.title) }
        }
    }

    val sourceSessions = flow.todaySessions.toMutableList()
    val curSession = if (isPastDay) null else flow.currentSession
    if (curSession != null && sourceSessions.none { it.id == curSession.id }) {
        for (i in sourceSessions.indices) {
            if (sourceSessions[i].endedAtMs == null) {
                sourceSessions[i] = sourceSessions[i].copy(
                    endedAtMs = max(sourceSessions[i].startedAtMs, curSession.startedAtMs),
                )
            }
        }
        sourceSessions += curSession
    }

    data class ClampedSession(
        val raw: FocusSessionView,
        val start: Long,
        val end: Long,
        val current: Boolean,
        val resolvedLabel: String,
    )

    val sessions = sourceSessions.map { s ->
        val current = !isPastDay && s.endedAtMs == null
        val start = max(s.startedAtMs, dayStart)
        val end = when {
            s.endedAtMs == null && isPastDay -> dayEnd
            s.endedAtMs == null -> min(max(nowMs, start), dayEnd)
            else -> min(s.endedAtMs, dayEnd)
        }
        val liveLabel = if (current && s.kind == "working") {
            s.todoId?.let { todoTitles[it] }
                ?: s.eventId?.let { eventTitles[it] }
                ?: s.label
        } else s.label
        ClampedSession(s, start, end, current, liveLabel)
    }
        .filter { if (it.current) it.start < dayEnd else it.end > it.start }
        .sortedWith(compareBy<ClampedSession> { it.start }.thenBy { if (it.current) 1 else 0 })

    var focusMs = 0L
    var restMs = 0L
    val baseActuals = mutableListOf<TimelineActualBlock>()

    for (s in sessions) {
        val kind = when (s.raw.kind) {
            "working" -> TimelineBlockKind.WORKING
            "resting" -> TimelineBlockKind.RESTING
            else -> TimelineBlockKind.FREE
        }
        val dur = max(0L, s.end - s.start)
        if (kind == TimelineBlockKind.WORKING) focusMs += dur
        else if (kind == TimelineBlockKind.RESTING) restMs += dur

        val cleanLabel = s.resolvedLabel.trim()
        val mergeKey = when {
            kind == TimelineBlockKind.FREE -> "free:${cleanLabel.ifEmpty { "自由时间" }}"
            s.raw.eventId != null -> "ev:${s.raw.eventId}"
            s.raw.todoId != null -> "todo:${s.raw.todoId}"
            else -> "lbl:$cleanLabel"
        }

        val prev = baseActuals.lastOrNull()
        if (prev != null && s.start > prev.endMs + 1_000L) {
            if (prev.kind == TimelineBlockKind.FREE && !prev.editable) {
                baseActuals[baseActuals.lastIndex] = prev.copy(endMs = s.start, origEndMs = s.start)
            } else {
                baseActuals += TimelineActualBlock(
                    id = "gap-${prev.endMs}-${s.start}",
                    kind = TimelineBlockKind.FREE,
                    startMs = prev.endMs,
                    endMs = s.start,
                    label = "自由时间",
                    mergeKey = "free:自由时间",
                    eventId = null,
                    todoId = null,
                    current = false,
                    firstSessionId = null,
                    lastSessionId = null,
                    origStartMs = prev.endMs,
                    origEndMs = s.start,
                    editable = false,
                )
            }
        }

        val tail = baseActuals.lastOrNull()
        if (
            tail != null &&
            tail.editable &&
            tail.kind == kind &&
            tail.mergeKey == mergeKey &&
            s.start - tail.endMs <= 1_000L
        ) {
            baseActuals[baseActuals.lastIndex] = tail.copy(
                endMs = max(tail.endMs, s.end),
                current = tail.current || s.current,
                lastSessionId = s.raw.id,
                origEndMs = s.raw.endedAtMs,
                label = tail.label.ifBlank { s.resolvedLabel },
            )
            continue
        }

        val snappedStart = if (tail != null && s.start > tail.endMs && s.start - tail.endMs <= 1_000L) {
            tail.endMs
        } else s.start

        baseActuals += TimelineActualBlock(
            id = s.raw.id,
            kind = kind,
            startMs = snappedStart,
            endMs = max(snappedStart, s.end),
            label = s.resolvedLabel,
            mergeKey = mergeKey,
            eventId = s.raw.eventId,
            todoId = s.raw.todoId,
            current = s.current,
            firstSessionId = s.raw.id,
            lastSessionId = s.raw.id,
            origStartMs = s.raw.startedAtMs,
            origEndMs = s.raw.endedAtMs,
            editable = true,
        )
    }

    val (overlaid, sleepMs) = overlaySleep(
        actuals = baseActuals,
        rawSleep = flow.todaySleep,
        pendingSleepExternalIds = pendingSleepExternalIds,
        dayStart = dayStart,
        capEnd = nowMs,
    )
    val actuals = overlaid.toMutableList()

    if (!isPastDay) {
        val lastActual = actuals.lastOrNull()
        if (lastActual != null && !lastActual.current && lastActual.endMs < nowMs - 1_000L) {
            if (lastActual.kind == TimelineBlockKind.FREE && !lastActual.editable) {
                actuals[actuals.lastIndex] = lastActual.copy(endMs = nowMs, origEndMs = nowMs)
            } else {
                actuals += TimelineActualBlock(
                    id = "tail-free-${lastActual.endMs}",
                    kind = TimelineBlockKind.FREE,
                    startMs = lastActual.endMs,
                    endMs = nowMs,
                    label = "自由时间",
                    mergeKey = "free:自由时间",
                    eventId = null,
                    todoId = null,
                    current = false,
                    firstSessionId = null,
                    lastSessionId = null,
                    origStartMs = lastActual.endMs,
                    origEndMs = nowMs,
                    editable = false,
                )
            }
        }
    }

    val rawWalls = flow.todayEvents.filter { ev ->
        !ev.allDay &&
            ev.eventKind == "span" &&
            ev.endAtMs > ev.startAtMs &&
            ev.status != "cancelled" &&
            ev.status != "dismissed"
    }
    val walls = layoutWalls(rawWalls, dayStart, dayEnd, nowMs).toMutableList()

    for (b in actuals) {
        if (b.kind != TimelineBlockKind.WORKING || b.eventId == null) continue
        for (i in walls.indices) {
            val w = walls[i]
            if (!isLinkedToEvent(b.eventId, w.event)) continue
            val ovStart = max(b.startMs, w.startMs)
            val ovEnd = min(b.endMs, w.endMs)
            if (ovEnd > ovStart) {
                val isCur = !isPastDay && b.current && w.isLive
                walls[i] = w.copy(
                    linkedWorkedMs = w.linkedWorkedMs + (ovEnd - ovStart),
                    hasLinkedCurrent = w.hasLinkedCurrent || isCur,
                )
            } else if (!isPastDay && b.current && w.isLive && b.startMs in w.startMs..w.endMs) {
                walls[i] = w.copy(hasLinkedCurrent = true)
            }
        }
    }

    val hasSleep = actuals.any { it.kind == TimelineBlockKind.SLEEPING }
    val isEmpty = actuals.isEmpty() && walls.isEmpty()

    var from: Long
    var to: Long
    if (isPastDay) {
        if (isEmpty) {
            from = dayStart + 8 * HOUR_MS
            to = dayStart + 20 * HOUR_MS
        } else {
            val firstData = min(actuals.firstOrNull()?.startMs ?: dayEnd, walls.firstOrNull()?.startMs ?: dayEnd)
            val lastData = max(actuals.lastOrNull()?.endMs ?: dayStart, walls.lastOrNull()?.endMs ?: dayStart)
            from = max(dayStart, floor((firstData - dayStart).toDouble() / HOUR_MS).toLong() * HOUR_MS + dayStart)
            to = min(dayEnd, ceil((lastData - dayStart).toDouble() / HOUR_MS).toLong() * HOUR_MS + dayStart)
            if (to <= from) to = min(dayEnd, from + HOUR_MS)
        }
    } else {
        val firstData = minOf(actuals.firstOrNull()?.startMs ?: nowMs, walls.firstOrNull()?.startMs ?: nowMs, nowMs - 2 * HOUR_MS)
        val lastData = maxOf(actuals.lastOrNull()?.endMs ?: nowMs, walls.lastOrNull()?.endMs ?: nowMs, nowMs + 2 * HOUR_MS)
        from = max(dayStart, floor((firstData - dayStart).toDouble() / HOUR_MS).toLong() * HOUR_MS + dayStart)
        to = min(dayEnd, ceil((lastData - dayStart).toDouble() / HOUR_MS).toLong() * HOUR_MS + dayStart)
        if (to - from < 8 * HOUR_MS) {
            to = min(dayEnd, from + 8 * HOUR_MS)
            from = max(dayStart, to - 8 * HOUR_MS)
        }
    }

    var gapStart = nowMs
    var nextWall: TimelinePlanWall? = null
    var gapEnd = nowMs
    if (!isPastDay) {
        for (w in walls) {
            if (w.startMs <= gapStart && w.endMs > gapStart) {
                gapStart = max(gapStart, w.endMs)
            }
        }
        nextWall = walls.firstOrNull { it.startMs > gapStart }
        gapEnd = nextWall?.startMs ?: to
    }

    val scale = buildTimelineScale(from, to, nowMs, isPastDay, actuals, walls)
    val hourTicks = buildHourTicks(from, to, dayEnd, nowMs, isPastDay, scale, flow.timezone)

    return TimelineDayData(
        date = flow.date,
        timezone = flow.timezone,
        isPastDay = isPastDay,
        nowMs = nowMs,
        from = from,
        to = to,
        dayStart = dayStart,
        dayEnd = dayEnd,
        actuals = actuals,
        walls = walls,
        focusMs = focusMs,
        restMs = restMs,
        sleepMs = sleepMs,
        hasSleep = hasSleep,
        isEmpty = isEmpty,
        gapStart = gapStart,
        gapEnd = gapEnd,
        nextWall = nextWall,
        scale = scale,
        hourTicks = hourTicks,
    )
}

private data class BlockColors(
    val bg: Color,
    val border: Color,
    val rail: Color,
    val ink: Color,
    val meta: Color,
    val dot: Color,
)

private fun blockColors(p: CalxPalette, kind: TimelineBlockKind, current: Boolean): BlockColors {
    return if (p.isDark) {
        when (kind) {
            TimelineBlockKind.WORKING -> if (current) {
                BlockColors(
                    bg = Color(0xFF2F4B3E),
                    border = Color(0xC272D4AC),
                    rail = Color(0xFF6FD1A9),
                    ink = Color(0xFFF0FAF5),
                    meta = Color(0xFFA8CFBE),
                    dot = Color(0xFF7CE0B7),
                )
            } else {
                BlockColors(
                    bg = Color(0xFF25352E),
                    border = Color(0xFF3A574A),
                    rail = Color(0xFF54B28B),
                    ink = Color(0xFFDCECE4),
                    meta = Color(0xFF93B8A7),
                    dot = Color(0xFF5DB893),
                )
            }
            TimelineBlockKind.RESTING -> if (current) {
                BlockColors(
                    bg = Color(0xFF493A26),
                    border = Color(0xBDF0BC72),
                    rail = Color(0xFFEFB86A),
                    ink = Color(0xFFFDF3E4),
                    meta = Color(0xFFD8B584),
                    dot = Color(0xFFF5C680),
                )
            } else {
                BlockColors(
                    bg = Color(0xFF382D21),
                    border = Color(0xFF5C4831),
                    rail = Color(0xFFDDA04E),
                    ink = Color(0xFFF1DEC2),
                    meta = Color(0xFFC5A373),
                    dot = Color(0xFFDFA455),
                )
            }
            TimelineBlockKind.SLEEPING -> BlockColors(
                bg = Color(0xFF272936),
                border = Color(0xFF434863),
                rail = Color(0xFF7B84B8),
                ink = Color(0xFFD4D8EE),
                meta = Color(0xFF969EC4),
                dot = Color(0xFF7B84B8),
            )
            TimelineBlockKind.FREE -> if (current) {
                BlockColors(
                    bg = Color(0xFF2A2927),
                    border = Color(0xFF5A5954),
                    rail = p.muted,
                    ink = p.ink,
                    meta = p.muted,
                    dot = p.body,
                )
            } else {
                BlockColors(
                    bg = p.inset,
                    border = p.border.copy(alpha = 0.68f),
                    rail = p.dim.copy(alpha = 0.68f),
                    ink = p.muted,
                    meta = p.dim,
                    dot = p.dim,
                )
            }
        }
    } else {
        when (kind) {
            TimelineBlockKind.WORKING -> if (current) {
                BlockColors(
                    bg = Color(0xFFCEE3D7),
                    border = Color(0xB81F7D5A),
                    rail = Color(0xFF1C7855),
                    ink = Color(0xFF102E23),
                    meta = Color(0xFF2E5C4B),
                    dot = Color(0xFF187A56),
                )
            } else {
                BlockColors(
                    bg = Color(0xFFDFECE4),
                    border = Color(0xFFA7CBB8),
                    rail = Color(0xFF2B8362),
                    ink = Color(0xFF1A3D30),
                    meta = Color(0xFF3F6B5A),
                    dot = Color(0xFF2D8A68),
                )
            }
            TimelineBlockKind.RESTING -> if (current) {
                BlockColors(
                    bg = Color(0xFFF3DEC0),
                    border = Color(0xB3B86E18),
                    rail = Color(0xFFB56A14),
                    ink = Color(0xFF472909),
                    meta = Color(0xFF7E511B),
                    dot = Color(0xFFB56A14),
                )
            } else {
                BlockColors(
                    bg = Color(0xFFF7E9D4),
                    border = Color(0xFFDDC09A),
                    rail = Color(0xFFC47922),
                    ink = Color(0xFF5A3710),
                    meta = Color(0xFF875A24),
                    dot = Color(0xFFCF8224),
                )
            }
            TimelineBlockKind.SLEEPING -> BlockColors(
                bg = Color(0xFFE7E9F4),
                border = Color(0xFFB8BDD8),
                rail = Color(0xFF586299),
                ink = Color(0xFF2C3357),
                meta = Color(0xFF5A6289),
                dot = Color(0xFF586299),
            )
            TimelineBlockKind.FREE -> if (current) {
                BlockColors(
                    bg = Color(0xFFE0DED4),
                    border = Color(0xFFA4A296),
                    rail = p.muted,
                    ink = p.ink,
                    meta = p.muted,
                    dot = p.body,
                )
            } else {
                BlockColors(
                    bg = p.inset,
                    border = p.border.copy(alpha = 0.78f),
                    rail = p.dim.copy(alpha = 0.50f),
                    ink = p.muted,
                    meta = p.dim,
                    dot = p.dim,
                )
            }
        }
    }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun DaySpineCanvas(
    data: TimelineDayData,
    dualLane: Boolean,
    heading: Pair<String, String>?,
    onBlockClick: (TimelineActualBlock) -> Unit,
) {
    val p = CalxTheme.palette
    val tz = data.timezone

    val clipped = remember(data.actuals, data.from, data.to) {
        data.actuals.mapNotNull { b ->
            val visStart = max(b.startMs, data.from)
            val visEnd = min(b.endMs, data.to)
            if (visEnd > visStart || b.current) Triple(b, visStart, visEnd) else null
        }
    }

    val spineHeightDp = max(120f, data.scale.totalDp)
    val nowY = data.scale.y(data.nowMs)

    Column(modifier = Modifier.fillMaxWidth()) {
        if (heading != null) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 6.dp, bottom = 8.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = heading.first,
                    color = if (data.isPastDay) p.muted else p.title,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = heading.second,
                    color = p.muted,
                    fontSize = 12.sp,
                )
            }
        }

        if (data.isPastDay && data.isEmpty) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(p.page)
                    .border(1.dp, p.edge, RoundedCornerShape(10.dp))
                    .padding(vertical = 18.dp),
                contentAlignment = Alignment.Center,
            ) {
                Text("这一天没有专注或日程记录", color = p.dim, fontSize = 12.5.sp)
            }
        } else {
            BoxWithConstraints(
            modifier = Modifier
                .fillMaxWidth()
                .height((spineHeightDp + 18f).dp),
        ) {
            val trackStartDp = GUTTER_DP
            val trackWidthDp = (maxWidth.value - trackStartDp).coerceAtLeast(120f)
            val realityWidthDp = if (dualLane) trackWidthDp * 0.56f - 4f else trackWidthDp
            val planStartDp = trackStartDp + trackWidthDp * 0.56f + 4f
            val planWidthDp = (trackWidthDp * 0.44f - 4f).coerceAtLeast(60f)

            // 1. Vertical axis & optional dual-lane divider
            Box(
                modifier = Modifier
                    .offset(x = (trackStartDp - 1f).dp, y = 0.dp)
                    .width(1.dp)
                    .height(spineHeightDp.dp)
                    .background(p.edge),
            )
            if (dualLane) {
                Box(
                    modifier = Modifier
                        .offset(x = (trackStartDp + trackWidthDp * 0.56f).dp, y = 0.dp)
                        .width(1.dp)
                        .height(spineHeightDp.dp)
                        .background(p.edge.copy(alpha = 0.55f)),
                )
            }

            // 2. Nonlinear hour ticks (left gutter labels + faint hairline dividers)
            data.hourTicks.forEach { tick ->
                if (tick.showLabel) {
                    Text(
                        text = tick.label,
                        style = TabularLabelStyle,
                        color = p.dim,
                        fontSize = 11.sp,
                        modifier = Modifier
                            .offset(x = 0.dp, y = (tick.y - 7f).coerceAtLeast(0f).dp)
                            .width((GUTTER_DP - 8f).dp),
                    )
                }
                if (tick.showLine) {
                    Box(
                        modifier = Modifier
                            .offset(x = trackStartDp.dp, y = tick.y.dp)
                            .width(trackWidthDp.dp)
                            .height(1.dp)
                            .background(p.edge.copy(alpha = 0.65f)),
                    )
                }
            }

            // 3. Continuous seamless Reality blocks (working / resting / sleeping / free)
            clipped.forEachIndexed { idx, (b, visStart, visEnd) ->
                val prev = clipped.getOrNull(idx - 1)
                val next = clipped.getOrNull(idx + 1)
                val joinedTop = prev != null && abs(visStart - prev.third) <= 2_000L
                val joinedBottom = next != null && abs(next.second - visEnd) <= 2_000L

                val topY = data.scale.y(visStart)
                val endY = data.scale.y(visEnd)
                val rawH = max(0f, endY - topY)
                val boxTop = if (b.current && rawH < 5f) max(0f, endY - 5f) else topY
                val boxH = if (b.current && rawH < 5f) 5f else max(2f, rawH - if (joinedTop) 1f else 0f)
                val colors = blockColors(p, b.kind, b.current)

                val topRadius = if (joinedTop) 0.dp else 6.dp
                val bottomRadius = if (joinedBottom) 0.dp else 6.dp
                val shape = RoundedCornerShape(
                    topStart = topRadius,
                    topEnd = topRadius,
                    bottomStart = bottomRadius,
                    bottomEnd = bottomRadius,
                )

                val showLabel = when (b.kind) {
                    TimelineBlockKind.FREE -> if (b.current) boxH >= 17f else boxH >= 22f
                    else -> boxH >= 16f
                }
                val showTimeRow = showLabel && boxH >= 42f
                val showInlineTime = showLabel && !showTimeRow && boxH >= 24f
                val timeSpanText = if (b.current) {
                    "${CalxFormatting.hhmm(b.startMs, tz)} 开始"
                } else {
                    "${CalxFormatting.hhmm(b.startMs, tz)}–${CalxFormatting.hhmm(b.endMs, tz)}"
                }

                Box(
                    modifier = Modifier
                        .offset(
                            x = (trackStartDp + 4f).dp,
                            y = (boxTop + if (joinedTop) 1f else 0f).dp,
                        )
                        .width((realityWidthDp - 4f).coerceAtLeast(40f).dp)
                        .height(boxH.dp)
                        .clip(shape)
                        .background(colors.bg)
                        .border(0.75.dp, colors.border, shape)
                        .then(
                            if (b.editable) {
                                Modifier.combinedClickable(
                                    onClick = { onBlockClick(b) },
                                    onLongClick = { onBlockClick(b) },
                                )
                            } else Modifier
                        ),
                ) {
                    // 3dp left accent rail
                    Box(
                        modifier = Modifier
                            .width(3.dp)
                            .fillMaxHeight()
                            .background(colors.rail),
                    )

                    if (showLabel) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .fillMaxHeight()
                                .padding(start = 9.dp, end = 7.dp, top = if (boxH >= 34f) 5.dp else 1.dp, bottom = 2.dp),
                            verticalArrangement = if (showTimeRow) Arrangement.Top else Arrangement.Center,
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(5.dp),
                            ) {
                                if (b.current) {
                                    Box(
                                        modifier = Modifier
                                            .size(6.dp)
                                            .clip(CircleShape)
                                            .background(colors.dot),
                                    )
                                }
                                Text(
                                    text = b.displayName(),
                                    color = colors.ink,
                                    fontSize = if (boxH < 24f) 11.sp else 12.5.sp,
                                    fontWeight = if (b.kind == TimelineBlockKind.FREE) FontWeight.Normal else FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f, fill = false),
                                )
                                if (b.pendingSync) {
                                    Text(
                                        text = "待同步",
                                        color = p.due,
                                        fontSize = 9.5.sp,
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(4.dp))
                                            .background(p.warnSoft)
                                            .padding(horizontal = 4.dp, vertical = 1.dp),
                                    )
                                }
                                if (showInlineTime) {
                                    Text(
                                        text = timeSpanText,
                                        style = TabularLabelStyle,
                                        color = colors.meta,
                                        fontSize = 10.5.sp,
                                        maxLines = 1,
                                    )
                                }
                            }
                            if (showTimeRow) {
                                Spacer(Modifier.height(2.dp))
                                val extra = if (b.kind == TimelineBlockKind.SLEEPING && (b.sleep?.dismissedAlarmCount ?: 0) > 0) {
                                    " · 过滤 ${b.sleep?.dismissedAlarmCount} 次闹钟"
                                } else ""
                                Text(
                                    text = "$timeSpanText · ${CalxFormatting.fmtSpanMs(max(MIN_MS, b.endMs - b.startMs))}$extra",
                                    style = TabularLabelStyle,
                                    color = colors.meta,
                                    fontSize = 11.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }
                        }
                    }
                }
            }

            // 4. Plan walls (right 44% lane when events exist)
            if (dualLane) {
                val wallBg = if (p.isDark) Color(0xFF2C2E45) else Color(0xFFE7E8F9)
                val wallPastBg = if (p.isDark) Color(0xFF232433) else Color(0xFFEEEFF7)
                val wallBorder = if (p.isDark) Color(0xFF5D61A3) else Color(0xFF9EA2DB)
                val wallRail = if (p.isDark) Color(0xFF9297ED) else Color(0xFF4C52B5)
                val wallInk = if (p.isDark) Color(0xFFEEF0FF) else Color(0xFF202348)
                val wallMeta = if (p.isDark) Color(0xFFB5B8DE) else Color(0xFF494E7A)

                data.walls.forEach { w ->
                    val visStart = max(w.startMs, data.from)
                    val visEnd = min(w.endMs, data.to)
                    if (visEnd <= visStart) return@forEach
                    val topY = data.scale.y(visStart) + 1f
                    val endY = data.scale.y(visEnd)
                    val wallH = max(6f, endY - topY - 1f)
                    val colW = (planWidthDp / w.cols.toFloat()) - if (w.col < w.cols - 1) 3f else 0f
                    val colX = planStartDp + (planWidthDp * w.col.toFloat() / w.cols.toFloat())
                    val shape = RoundedCornerShape(6.dp)

                    Box(
                        modifier = Modifier
                            .offset(x = colX.dp, y = topY.dp)
                            .width(colW.coerceAtLeast(36f).dp)
                            .height(wallH.dp)
                            .clip(shape)
                            .background(if (w.isPast) wallPastBg else wallBg)
                            .border(0.75.dp, wallBorder.copy(alpha = if (w.isPast) 0.5f else 0.85f), shape),
                    ) {
                        Box(
                            modifier = Modifier
                                .width(3.dp)
                                .fillMaxHeight()
                                .background(wallRail.copy(alpha = if (w.isPast) 0.6f else 1f)),
                        )
                        if (wallH >= 16f) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .fillMaxHeight()
                                    .padding(start = 7.dp, end = 5.dp, top = if (wallH >= 36f) 4.dp else 1.dp),
                                verticalArrangement = if (wallH >= 36f) Arrangement.Top else Arrangement.Center,
                            ) {
                                Text(
                                    text = w.event.title,
                                    color = wallInk.copy(alpha = if (w.isPast) 0.78f else 1f),
                                    fontSize = 11.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                if (wallH >= 36f) {
                                    Text(
                                        text = "${CalxFormatting.hhmm(w.startMs, tz)}–${CalxFormatting.hhmm(w.endMs, tz)}",
                                        style = TabularLabelStyle,
                                        color = wallMeta,
                                        fontSize = 10.sp,
                                        maxLines = 1,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 5. Dashed future open gap ("之后都空着" / "空档 X 分钟") below `now` on today
            if (!data.isPastDay) {
                val gapTopY = data.scale.y(data.gapStart)
                val gapEndY = data.scale.y(data.gapEnd)
                val gapDp = max(0f, gapEndY - gapTopY)
                val gapMins = (data.gapEnd - data.gapStart).toDouble() / MIN_MS.toDouble()
                if (gapMins >= 10.0 && gapDp >= 20f) {
                    val gapBoxH = max(18f, gapDp - 8f)
                    val borderColor = p.border
                    Box(
                        modifier = Modifier
                            .offset(x = (trackStartDp + 4f).dp, y = (gapTopY + 5f).dp)
                            .width((realityWidthDp - 4f).coerceAtLeast(60f).dp)
                            .height(gapBoxH.dp)
                            .clip(RoundedCornerShape(8.dp))
                            .background(p.page.copy(alpha = 0.58f))
                            .drawBehind {
                                drawRoundRect(
                                    color = borderColor,
                                    cornerRadius = CornerRadius(8.dp.toPx(), 8.dp.toPx()),
                                    style = Stroke(
                                        width = 1.dp.toPx(),
                                        pathEffect = PathEffect.dashPathEffect(floatArrayOf(10f, 8f)),
                                    ),
                                )
                            },
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = if (data.nextWall != null) "空档 ${CalxFormatting.fmtSpan(gapMins)}" else "之后都空着",
                            color = p.muted,
                            fontSize = 11.5.sp,
                        )
                    }
                }
            }

            // 6. High-contrast `now` frontier pill + dot + horizontal line (today only)
            if (!data.isPastDay) {
                // Horizontal now line across Reality (and subtle dashed across Plan)
                Box(
                    modifier = Modifier
                        .offset(x = trackStartDp.dp, y = nowY.dp)
                        .width(realityWidthDp.dp)
                        .height(1.5.dp)
                        .background(p.title),
                )
                if (dualLane) {
                    val planLineColor = p.title.copy(alpha = 0.34f)
                    Box(
                        modifier = Modifier
                            .offset(x = planStartDp.dp, y = nowY.dp)
                            .width(planWidthDp.dp)
                            .height(1.5.dp)
                            .drawBehind {
                                drawLine(
                                    color = planLineColor,
                                    start = Offset(0f, size.height / 2f),
                                    end = Offset(size.width, size.height / 2f),
                                    strokeWidth = 1.2.dp.toPx(),
                                    pathEffect = PathEffect.dashPathEffect(floatArrayOf(8f, 6f)),
                                )
                            },
                    )
                }
                // Dot on axis
                Box(
                    modifier = Modifier
                        .offset(x = (trackStartDp - 3.5f).dp, y = (nowY - 3f).dp)
                        .size(7.dp)
                        .clip(CircleShape)
                        .background(p.title),
                )
                // High-contrast time pill in left gutter
                Box(
                    modifier = Modifier
                        .offset(x = 0.dp, y = (nowY - 10f).coerceAtLeast(0f).dp)
                        .clip(RoundedCornerShape(5.dp))
                        .background(p.title)
                        .padding(horizontal = 5.dp, vertical = 2.dp),
                ) {
                    Text(
                        text = CalxFormatting.hhmm(data.nowMs, tz),
                        style = TabularLabelStyle,
                        color = p.paper,
                        fontSize = 10.5.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                }
            }
        }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TimelineBlockEditSheet(
    block: TimelineActualBlock,
    timezone: String,
    nowMs: Long,
    onSaveFocus: (sessionId: String, startedAtMs: Long?, endedAtMs: Long?, onDone: (String?) -> Unit) -> Unit,
    onSaveSleep: (sleepId: String, sleepStartMs: Long?, wakeAtMs: Long?, onDone: (String?) -> Unit) -> Unit,
    onDismiss: () -> Unit,
) {
    val p = CalxTheme.palette
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val isSleep = block.kind == TimelineBlockKind.SLEEPING && block.sleep != null
    val isOpen = !isSleep && block.origEndMs == null

    val startDateInit = remember(block.id) { CalxFormatting.localDateString(block.origStartMs, timezone) }
    val startTimeInit = remember(block.id) { CalxFormatting.hhmm(block.origStartMs, timezone) }
    val endRefMs = block.origEndMs ?: nowMs
    val endDateInit = remember(block.id) { CalxFormatting.localDateString(endRefMs, timezone) }
    val endTimeInit = remember(block.id) { CalxFormatting.hhmm(endRefMs, timezone) }
    val crossMidnight = startDateInit != endDateInit

    var startDate by remember(block.id) { mutableStateOf(startDateInit) }
    var startTime by remember(block.id) { mutableStateOf(startTimeInit) }
    var endDate by remember(block.id) { mutableStateOf(endDateInit) }
    var endTime by remember(block.id) { mutableStateOf(endTimeInit) }
    var saving by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    val parsedStartMs = remember(startDate, startTime, timezone) {
        CalxFormatting.localDateTimeToMs(startDate, startTime, timezone)
    }
    val parsedEndMs = remember(endDate, endTime, timezone, isOpen) {
        if (isOpen) null else CalxFormatting.localDateTimeToMs(endDate, endTime, timezone)
    }

    val previewDurMs = remember(parsedStartMs, parsedEndMs, nowMs, isOpen) {
        val s = parsedStartMs ?: return@remember null
        val e = if (isOpen) nowMs else (parsedEndMs ?: return@remember null)
        if (e > s) e - s else null
    }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = p.accent,
        unfocusedBorderColor = p.border,
        focusedTextColor = p.title,
        unfocusedTextColor = p.ink,
        focusedLabelColor = p.accent,
        unfocusedLabelColor = p.muted,
    )

    ModalBottomSheet(
        onDismissRequest = { if (!saving) onDismiss() },
        sheetState = sheetState,
        containerColor = p.page,
        contentColor = p.ink,
        dragHandle = null,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp)
                .padding(top = 18.dp, bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = block.displayName(),
                        color = p.title,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = if (isSleep) "修改睡眠起止时间" else "修改时间段（自动保持 24/7 连续流）",
                        color = p.muted,
                        fontSize = 12.sp,
                    )
                }
                IconButton(onClick = { if (!saving) onDismiss() }) {
                    Icon(Icons.Rounded.Close, contentDescription = "关闭", tint = p.muted)
                }
            }

            HorizontalDivider(color = p.edge)

            // Start time
            Text("开始时间", color = p.muted, fontSize = 12.sp)
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (crossMidnight) {
                    OutlinedTextField(
                        value = startDate,
                        onValueChange = { startDate = it },
                        label = { Text("日期 YYYY-MM-DD", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1.2f),
                        colors = fieldColors,
                    )
                }
                OutlinedTextField(
                    value = startTime,
                    onValueChange = { startTime = it },
                    label = { Text("时间 HH:MM", fontSize = 11.sp) },
                    singleLine = true,
                    modifier = Modifier.weight(1f),
                    colors = fieldColors,
                )
            }

            // End time
            Text("结束时间", color = p.muted, fontSize = 12.sp)
            if (isOpen) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(p.inset)
                        .border(1.dp, p.edge, RoundedCornerShape(10.dp))
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                ) {
                    Text("进行中（实时）", color = p.work, fontSize = 13.5.sp, fontWeight = FontWeight.Medium)
                }
            } else {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (crossMidnight) {
                        OutlinedTextField(
                            value = endDate,
                            onValueChange = { endDate = it },
                            label = { Text("日期 YYYY-MM-DD", fontSize = 11.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1.2f),
                            colors = fieldColors,
                        )
                    }
                    OutlinedTextField(
                        value = endTime,
                        onValueChange = { endTime = it },
                        label = { Text("时间 HH:MM", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                }
            }

            // Live duration preview
            if (previewDurMs != null) {
                Text(
                    text = "共 ${CalxFormatting.fmtSpanMs(previewDurMs)}",
                    style = TabularLabelStyle,
                    color = p.muted,
                    fontSize = 12.5.sp,
                )
            }

            error?.let { err ->
                Text(
                    text = err,
                    color = p.over,
                    fontSize = 12.5.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(9.dp))
                        .background(p.dangerSoft)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                )
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedButton(
                    onClick = onDismiss,
                    enabled = !saving,
                    modifier = Modifier.weight(1f),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    Text("取消", color = p.ink)
                }
                Button(
                    onClick = {
                        val sMs = parsedStartMs
                        if (sMs == null) {
                            error = "开始时间格式无效，请使用 HH:MM"
                            return@Button
                        }
                        if (!isOpen) {
                            val eMs = parsedEndMs
                            if (eMs == null) {
                                error = "结束时间格式无效，请使用 HH:MM"
                                return@Button
                            }
                            if (eMs <= sMs) {
                                error = "结束时间必须晚于开始时间"
                                return@Button
                            }
                        }
                        saving = true
                        error = null
                        if (isSleep) {
                            val sleepId = block.sleep?.id
                            if (sleepId.isNullOrBlank()) {
                                saving = false
                                error = "无法编辑该睡眠记录"
                                return@Button
                            }
                            onSaveSleep(sleepId, sMs, parsedEndMs) { errMsg ->
                                saving = false
                                if (errMsg == null) onDismiss() else error = errMsg
                            }
                        } else {
                            val firstId = block.firstSessionId
                            val lastId = block.lastSessionId ?: firstId
                            if (firstId.isNullOrBlank()) {
                                saving = false
                                error = "无法编辑该合成时间段"
                                return@Button
                            }
                            if (firstId == lastId || isOpen) {
                                onSaveFocus(firstId, sMs, if (isOpen) null else parsedEndMs) { errMsg ->
                                    saving = false
                                    if (errMsg == null) onDismiss() else error = errMsg
                                }
                            } else {
                                // Merged multi-session block: update start on first session, end on last session.
                                onSaveFocus(firstId, sMs, null) { err1 ->
                                    if (err1 != null) {
                                        saving = false
                                        error = err1
                                    } else {
                                        onSaveFocus(lastId!!, null, parsedEndMs) { err2 ->
                                            saving = false
                                            if (err2 == null) onDismiss() else error = err2
                                        }
                                    }
                                }
                            }
                        }
                    },
                    enabled = !saving,
                    modifier = Modifier.weight(1.3f),
                    colors = ButtonDefaults.buttonColors(containerColor = p.accent, contentColor = p.accentInk),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    if (saving) {
                        CircularProgressIndicator(modifier = Modifier.size(15.dp), strokeWidth = 2.dp, color = p.accentInk)
                        Spacer(Modifier.width(6.dp))
                    }
                    Text("保存时间")
                }
            }
        }
    }
}
