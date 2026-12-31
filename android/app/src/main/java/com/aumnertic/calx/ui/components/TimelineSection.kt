package com.aumnertic.calx.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Bedtime
import androidx.compose.material.icons.rounded.CalendarToday
import androidx.compose.material.icons.rounded.FreeBreakfast
import androidx.compose.material.icons.rounded.History
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.FlowSnapshot
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.theme.TabularLabelStyle
import com.aumnertic.calx.ui.util.CalxFormatting
import kotlin.math.max
import kotlin.math.min

private enum class TimelineItemKind { SLEEP, WORKING, RESTING, WALL, IDLE }

private data class TimelineBlock(
    val id: String,
    val kind: TimelineItemKind,
    val title: String,
    val subtitle: String?,
    val startMs: Long,
    val endMs: Long,
    val isLive: Boolean = false,
) {
    val durationMins: Float get() = max(1f, (endMs - startMs) / 60_000f)
}

private fun buildDayTimelineBlocks(
    day: FlowSnapshot,
    nowMs: Long,
    isToday: Boolean,
): List<TimelineBlock> {
    val (dayStart, dayEnd) = CalxFormatting.dayBoundsMs(day.date, day.timezone)
    val effectiveNow = if (isToday) nowMs.coerceIn(dayStart, dayEnd) else dayEnd

    val todoTitles = buildMap {
        day.allRanked.forEach { put(it.todo.id, it.todo.title) }
        day.completedToday.forEach { put(it.id, it.title) }
        day.skippedToday.forEach { put(it.id, it.title) }
        day.deferred.forEach { put(it.id, it.title) }
    }
    val eventTitles = buildMap {
        day.todayEvents.forEach { ev ->
            put(ev.id, ev.title)
            ev.occurrenceId?.let { put(it, ev.title) }
        }
    }

    val raw = mutableListOf<TimelineBlock>()

    // 1. Sleep blocks overlapping this day
    for (s in day.todaySleep) {
        val st = max(s.sleepStartMs, dayStart)
        val en = min(s.wakeAtMs, dayEnd)
        if (en > st) {
            val totalSpan = CalxFormatting.fmtSpanMs(s.wakeAtMs - s.sleepStartMs)
            val alarmNote = if (s.dismissedAlarmCount > 0) " · 过滤 ${s.dismissedAlarmCount} 次闹钟" else ""
            raw += TimelineBlock(
                id = "sleep-${s.id}",
                kind = TimelineItemKind.SLEEP,
                title = "睡眠 · $totalSpan",
                subtitle = "${CalxFormatting.hhmm(s.sleepStartMs, day.timezone)}–${CalxFormatting.hhmm(s.wakeAtMs, day.timezone)}$alarmNote",
                startMs = st,
                endMs = en,
            )
        }
    }

    // 2. Fixed calendar span walls
    for (ev in day.todayEvents) {
        if (ev.allDay || ev.eventKind != "span" || ev.endAtMs <= ev.startAtMs) continue
        val st = max(ev.startAtMs, dayStart)
        val en = min(ev.endAtMs, dayEnd)
        if (en > st) {
            raw += TimelineBlock(
                id = "wall-${ev.occurrenceId ?: ev.id}-${ev.startAtMs}",
                kind = TimelineItemKind.WALL,
                title = ev.title,
                subtitle = "${CalxFormatting.hhmm(ev.startAtMs, day.timezone)}–${CalxFormatting.hhmm(ev.endAtMs, day.timezone)}",
                startMs = st,
                endMs = en,
                isLive = isToday && ev.startAtMs <= nowMs && ev.endAtMs > nowMs,
            )
        }
    }

    // 3. Focus & Rest sessions (skip pure free sessions here; we compress gaps explicitly below)
    for (sess in day.todaySessions) {
        if (sess.kind == "free") continue
        val st = max(sess.startedAtMs, dayStart)
        val en = min(sess.endedAtMs ?: effectiveNow, dayEnd)
        if (en <= st + 30_000L && sess.endedAtMs != null) continue
        val resolvedTitle = when (sess.kind) {
            "resting" -> "休息"
            else -> sess.todoId?.let { todoTitles[it] }
                ?: sess.eventId?.let { eventTitles[it] }
                ?: sess.label.ifBlank { "专注" }
        }
        val durText = CalxFormatting.fmtSpanMs(max(60_000L, en - st))
        raw += TimelineBlock(
            id = "sess-${sess.id}",
            kind = if (sess.kind == "resting") TimelineItemKind.RESTING else TimelineItemKind.WORKING,
            title = resolvedTitle,
            subtitle = durText,
            startMs = st,
            endMs = max(en, st + 60_000L),
            isLive = isToday && sess.endedAtMs == null,
        )
    }

    if (raw.isEmpty()) return emptyList()

    val sorted = raw.sortedWith(compareBy<TimelineBlock> { it.startMs }.thenByDescending { it.endMs })

    // Insert compressed idle gaps whenever there is >= 25m unallocated gap between blocks.
    val withGaps = mutableListOf<TimelineBlock>()
    var cursorEnd = sorted.first().startMs
    for (block in sorted) {
        val gapMs = block.startMs - cursorEnd
        if (gapMs >= 25 * 60_000L) {
            withGaps += TimelineBlock(
                id = "gap-$cursorEnd-${block.startMs}",
                kind = TimelineItemKind.IDLE,
                title = "自由留白 · ${CalxFormatting.fmtSpanMs(gapMs)}",
                subtitle = null,
                startMs = cursorEnd,
                endMs = block.startMs,
            )
        }
        withGaps += block
        cursorEnd = max(cursorEnd, block.endMs)
    }
    return withGaps
}

@Composable
fun TimelineSection(
    todayFlow: FlowSnapshot,
    pastDays: List<FlowSnapshot>,
    nowMs: Long,
    loadingPastDay: Boolean,
    onLoadEarlierDay: () -> Unit,
) {
    val p = CalxTheme.palette
    // Display chronologically: oldest loaded past day first -> yesterday -> today
    val orderedDays = remember(todayFlow, pastDays) {
        (pastDays.sortedBy { it.date } + todayFlow).distinctBy { it.date }
    }

    val nextOlderLabel = remember(pastDays) {
        if (pastDays.isEmpty()) "查看昨天" else "加载更早一天"
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        // Section Header + Load Earlier Day button
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 2.dp, vertical = 6.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "时间线",
                color = p.title,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
            )

            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .background(p.inset)
                    .border(1.dp, p.edge, RoundedCornerShape(8.dp))
                    .clickable(enabled = !loadingPastDay, onClick = onLoadEarlierDay)
                    .padding(horizontal = 10.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (loadingPastDay) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(12.dp),
                        strokeWidth = 1.6.dp,
                        color = p.accent,
                    )
                } else {
                    Icon(
                        imageVector = Icons.Rounded.History,
                        contentDescription = null,
                        tint = p.muted,
                        modifier = Modifier.size(14.dp),
                    )
                }
                Spacer(Modifier.width(5.dp))
                Text(
                    text = if (loadingPastDay) "加载中…" else nextOlderLabel,
                    color = p.ink,
                    fontSize = 12.sp,
                )
            }
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(p.page)
                .border(1.dp, p.edge, RoundedCornerShape(14.dp))
                .padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            orderedDays.forEach { day ->
                val isToday = day.date == todayFlow.date
                val blocks = remember(day, if (isToday) nowMs / 30_000L else 0L) {
                    buildDayTimelineBlocks(day, nowMs, isToday)
                }

                // Compute day focus + sleep summary
                val workedMins = remember(day, if (isToday) nowMs / 60_000L else 0L) {
                    val (dStart, dEnd) = CalxFormatting.dayBoundsMs(day.date, day.timezone)
                    val endCap = if (isToday) nowMs.coerceIn(dStart, dEnd) else dEnd
                    day.todaySessions
                        .filter { it.kind == "working" }
                        .sumOf { s ->
                            val st = max(s.startedAtMs, dStart)
                            val en = min(s.endedAtMs ?: endCap, dEnd)
                            max(0L, en - st)
                        } / 60_000L
                }
                val sleepMins = remember(day.todaySleep) {
                    day.todaySleep.sumOf { it.durationMins }
                }

                Column(
                    modifier = Modifier.fillMaxWidth(),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    // Day header
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = CalxFormatting.formatDayHeading(day.date, todayFlow.date),
                            color = if (isToday) p.title else p.muted,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        val summaryParts = buildList {
                            if (sleepMins > 0) add("睡眠 ${CalxFormatting.fmtSpan(sleepMins.toDouble())}")
                            if (workedMins > 0) add("专注 ${CalxFormatting.fmtSpan(workedMins.toDouble())}")
                        }
                        if (summaryParts.isNotEmpty()) {
                            Text(
                                text = summaryParts.joinToString(" · "),
                                color = p.muted,
                                fontSize = 11.5.sp,
                            )
                        }
                    }

                    if (blocks.isEmpty()) {
                        Text(
                            text = if (isToday) "今天还没有专注、日程或睡眠记录" else "这一天没有记录",
                            color = p.dim,
                            fontSize = 12.5.sp,
                            modifier = Modifier.padding(vertical = 8.dp),
                        )
                    } else {
                        Column(
                            modifier = Modifier.fillMaxWidth(),
                            verticalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            blocks.forEach { block ->
                                NonlinearTimelineRow(block = block, tzId = day.timezone)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun NonlinearTimelineRow(
    block: TimelineBlock,
    tzId: String?,
) {
    val p = CalxTheme.palette
    val isIdle = block.kind == TimelineItemKind.IDLE
    val heightDp = CalxFormatting.nonlinearHeightDp(block.durationMins, isIdle = isIdle).dp

    val accentColor: Color
    val bgColor: Color
    val borderColor: Color
    when (block.kind) {
        TimelineItemKind.SLEEP -> {
            accentColor = p.sleep
            bgColor = p.sleepBg
            borderColor = p.sleep.copy(alpha = 0.35f)
        }
        TimelineItemKind.WORKING -> {
            accentColor = p.work
            bgColor = p.workSoft
            borderColor = p.work.copy(alpha = 0.32f)
        }
        TimelineItemKind.RESTING -> {
            accentColor = p.rest
            bgColor = p.restSoft
            borderColor = p.rest.copy(alpha = 0.32f)
        }
        TimelineItemKind.WALL -> {
            accentColor = p.wall
            bgColor = p.wallSoft
            borderColor = p.wall.copy(alpha = 0.36f)
        }
        TimelineItemKind.IDLE -> {
            accentColor = p.dim
            bgColor = Color.Transparent
            borderColor = p.edge
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(heightDp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Left tabular start time label
        Box(
            modifier = Modifier
                .width(44.dp)
                .fillMaxHeight(),
            contentAlignment = if (isIdle) Alignment.CenterStart else Alignment.TopStart,
        ) {
            Text(
                text = if (isIdle) "" else CalxFormatting.hhmm(block.startMs, tzId),
                style = TabularLabelStyle,
                color = p.dim,
                fontSize = 11.sp,
                modifier = Modifier.padding(top = if (isIdle) 0.dp else 4.dp),
            )
        }

        if (isIdle) {
            // Compressed idle gap indicator
            Row(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .padding(horizontal = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    modifier = Modifier
                        .width(2.dp)
                        .fillMaxHeight(0.75f)
                        .background(p.edge),
                )
                Spacer(Modifier.width(10.dp))
                Text(
                    text = block.title,
                    color = p.dim,
                    fontSize = 11.5.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        } else {
            // Active nonlinear block (working / resting / wall / sleep)
            Row(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .clip(RoundedCornerShape(9.dp))
                    .background(bgColor)
                    .border(1.dp, borderColor, RoundedCornerShape(9.dp)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // Left tone stripe
                Box(
                    modifier = Modifier
                        .width(3.5.dp)
                        .fillMaxHeight()
                        .background(accentColor),
                )
                Column(
                    modifier = Modifier
                        .weight(1f)
                        .padding(horizontal = 10.dp, vertical = 5.dp),
                    verticalArrangement = Arrangement.Center,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        when (block.kind) {
                            TimelineItemKind.SLEEP -> Icon(
                                Icons.Rounded.Bedtime,
                                contentDescription = null,
                                tint = accentColor,
                                modifier = Modifier.size(13.dp),
                            )
                            TimelineItemKind.WALL -> Icon(
                                Icons.Rounded.CalendarToday,
                                contentDescription = null,
                                tint = accentColor,
                                modifier = Modifier.size(12.dp),
                            )
                            TimelineItemKind.RESTING -> Icon(
                                Icons.Rounded.FreeBreakfast,
                                contentDescription = null,
                                tint = accentColor,
                                modifier = Modifier.size(12.dp),
                            )
                            else -> if (block.isLive) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(accentColor),
                                )
                            }
                        }
                        Text(
                            text = block.title,
                            color = p.title,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        // When compact (< 50dp), show concise subtitle inline on the right
                        if (heightDp < 50.dp && block.subtitle != null) {
                            Text(
                                text = block.subtitle,
                                style = TabularLabelStyle,
                                color = p.muted,
                                fontSize = 11.sp,
                                maxLines = 1,
                            )
                        }
                    }
                    if (heightDp >= 50.dp && block.subtitle != null) {
                        Spacer(Modifier.height(2.dp))
                        Text(
                            text = block.subtitle,
                            style = TabularLabelStyle,
                            color = p.muted,
                            fontSize = 11.5.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }
    }
}
