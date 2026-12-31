package com.aumnertic.calx.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CalendarToday
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.FreeBreakfast
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Replay
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.CalEvent
import com.aumnertic.calx.data.FlowSnapshot
import com.aumnertic.calx.data.FocusSessionView
import com.aumnertic.calx.data.TodoItem
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.theme.HeroClockStyle
import com.aumnertic.calx.ui.util.CalxFormatting
import kotlin.math.max

private enum class NowMode { WORKING, RESTING, EVENT, FREE }

private data class ResumeTarget(
    val label: String,
    val todoId: String?,
    val eventId: String?,
)

private data class InterruptBanner(
    val event: CalEvent,
    val isActive: Boolean,
    val minsUntil: Long,
)

@Composable
fun NowPanel(
    flow: FlowSnapshot,
    nowMs: Long,
    busy: Boolean,
    onStartFocus: (todoId: String?, eventId: String?) -> Unit,
    onStartRest: (Long) -> Unit,
    onCompleteTodo: (TodoItem) -> Unit,
    onMarkHabitDone: (TodoItem) -> Unit,
    onEditTodo: (TodoItem) -> Unit,
    onDeferTodo: (TodoItem) -> Unit,
    onCreateTask: () -> Unit,
) {
    val p = CalxTheme.palette
    val tz = flow.timezone
    val session: FocusSessionView? = flow.currentSession

    val allTodos = remember(flow) {
        buildMap<String, TodoItem> {
            flow.allRanked.forEach { put(it.todo.id, it.todo) }
            flow.completedToday.forEach { put(it.id, it) }
            flow.skippedToday.forEach { put(it.id, it) }
            flow.deferred.forEach { put(it.id, it) }
        }
    }
    val allEvents = remember(flow) {
        buildMap<String, CalEvent> {
            flow.todayEvents.forEach { ev ->
                put(ev.id, ev)
                ev.occurrenceId?.let { put(it, ev) }
            }
        }
    }

    val currentTodo = session?.todoId?.let { allTodos[it] }
    val currentEvent = session?.eventId?.let { allEvents[it] }

    // Live fixed-event wall check (client-side real-time accuracy)
    val spanWalls = remember(flow.todayEvents) {
        flow.todayEvents
            .filter { !it.allDay && it.eventKind == "span" && it.endAtMs > it.startAtMs && it.status == "confirmed" }
            .sortedBy { it.startAtMs }
    }
    val activeEvent = spanWalls.firstOrNull { it.startAtMs <= nowMs && it.endAtMs > nowMs }
    val nextFixedEvent = spanWalls.firstOrNull { it.startAtMs > nowMs }

    val mode = when {
        session?.kind == "working" -> NowMode.WORKING
        session?.kind == "resting" -> NowMode.RESTING
        activeEvent != null -> NowMode.EVENT
        else -> NowMode.FREE
    }

    // Previous working target to resume from Rest
    val resumeTarget = remember(flow.todaySessions, allTodos, allEvents, session) {
        if (session?.kind != "resting") return@remember null
        val prev = flow.todaySessions
            .asReversed()
            .firstOrNull { it.kind == "working" && it.id != session.id }
            ?: return@remember null
        val todo = prev.todoId?.let { allTodos[it] }?.takeIf { it.status == "todo" }
        val ev = prev.eventId?.let { allEvents[it] }
        when {
            todo != null -> ResumeTarget(todo.title, todo.id, null)
            ev != null -> ResumeTarget(ev.title, null, ev.id)
            else -> null
        }
    }

    // Gentle interruption strip for active or imminent (<= 15m) fixed events
    val interrupt = remember(activeEvent, nextFixedEvent, nowMs, mode, currentEvent) {
        if (mode == NowMode.EVENT) return@remember null
        if (activeEvent != null && currentEvent?.id != activeEvent.id) {
            InterruptBanner(activeEvent, isActive = true, minsUntil = 0L)
        } else if (nextFixedEvent != null) {
            val mins = ((nextFixedEvent.startAtMs - nowMs) / 60_000L).coerceAtLeast(1L)
            if (mins <= 15L) InterruptBanner(nextFixedEvent, isActive = false, minsUntil = mins) else null
        } else null
    }

    val wallLineText = when {
        activeEvent != null -> "「${activeEvent.title}」进行中，到 ${CalxFormatting.hhmm(activeEvent.endAtMs, tz)}"
        nextFixedEvent != null -> "距「${nextFixedEvent.title}」还有 ${CalxFormatting.fmtSpan((nextFixedEvent.startAtMs - nowMs) / 60_000.0)}"
        else -> null
    }

    var restOvertime = false
    var restProgress: Float? = null
    val stateLabel: String
    val dotColor = when (mode) {
        NowMode.WORKING -> p.work
        NowMode.RESTING -> {
            val targetSecs = (session?.restTargetSecs ?: 300L).coerceAtLeast(60L)
            val elapsedSecs = max(0L, (nowMs - (session?.startedAtMs ?: nowMs)) / 1000L)
            restOvertime = elapsedSecs > targetSecs
            restProgress = (elapsedSecs.toFloat() / targetSecs.toFloat()).coerceIn(0f, 1f)
            if (restOvertime) p.over else p.rest
        }
        NowMode.EVENT -> p.wall
        NowMode.FREE -> p.muted
    }

    val sinceText: String?
    val heroTitle: String?
    val clockText: String?
    val clockHintText: String?
    val clockOnClick: (() -> Unit)?
    val isResumeHint: Boolean
    val metaText: String?
    val noteText: String?

    when (mode) {
        NowMode.WORKING -> {
            val s = session!!
            stateLabel = "专注中"
            sinceText = "${CalxFormatting.hhmm(s.startedAtMs, tz)} 开始"
            heroTitle = currentTodo?.title ?: currentEvent?.title ?: s.label.ifBlank { "专注" }
            clockText = CalxFormatting.fmtTimer((nowMs - s.startedAtMs) / 1000L)
            clockHintText = "轻点计时休息 5 分钟"
            clockOnClick = { onStartRest(300L) }
            isResumeHint = false
            metaText = if (interrupt == null) wallLineText else null
            noteText = if (flow.softNudge.windowChangedSinceSessionStart) {
                "已进入「${flow.softNudge.currentProfileName}」时段，不打断你，做完再换"
            } else null
        }
        NowMode.RESTING -> {
            val s = session!!
            val targetSecs = (s.restTargetSecs ?: 300L).coerceAtLeast(60L)
            val elapsedSecs = max(0L, (nowMs - s.startedAtMs) / 1000L)
            val remainingSecs = max(0L, targetSecs - elapsedSecs)
            val overtimeSecs = max(0L, elapsedSecs - targetSecs)
            stateLabel = if (restOvertime) "多休息了一会儿" else "休息"
            sinceText = "${CalxFormatting.hhmm(s.startedAtMs, tz)} 开始"
            heroTitle = null
            clockText = if (restOvertime) "+${CalxFormatting.fmtTimer(overtimeSecs)}" else CalxFormatting.fmtTimer(remainingSecs)
            if (resumeTarget != null) {
                clockHintText = "轻点回到「${resumeTarget.label}」"
                clockOnClick = { onStartFocus(resumeTarget.todoId, resumeTarget.eventId) }
                isResumeHint = true
            } else {
                clockHintText = null
                clockOnClick = null
                isResumeHint = false
            }
            metaText = if (restOvertime) "没关系，准备好了再回来" else "休息 ${CalxFormatting.fmtSpan(targetSecs / 60.0)}"
            noteText = if (interrupt == null) wallLineText else null
        }
        NowMode.EVENT -> {
            val ev = activeEvent!!
            stateLabel = "日程进行中"
            sinceText = "${CalxFormatting.hhmm(ev.startAtMs, tz)}–${CalxFormatting.hhmm(ev.endAtMs, tz)}"
            heroTitle = ev.title
            clockText = null
            clockHintText = null
            clockOnClick = null
            isResumeHint = false
            metaText = "还有 ${CalxFormatting.fmtSpan((ev.endAtMs - nowMs) / 60_000.0)}结束"
            noteText = null
        }
        NowMode.FREE -> {
            stateLabel = "自由时间"
            sinceText = session?.let { "${CalxFormatting.hhmm(it.startedAtMs, tz)} 开始" }
            heroTitle = "此刻留白"
            clockText = session?.let { CalxFormatting.fmtTimer((nowMs - it.startedAtMs) / 1000L) } ?: "00:00"
            clockHintText = "轻点计时休息 5 分钟"
            clockOnClick = { onStartRest(300L) }
            isResumeHint = false
            metaText = if (interrupt == null) (wallLineText ?: "今天没有别的固定安排了") else null
            noteText = if (flow.allRanked.isEmpty()) "清单空了，可以随时添加一件事，或继续留白。" else null
        }
    }

    var menuExpanded by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(p.page)
            .border(1.dp, p.edge, RoundedCornerShape(16.dp))
            .padding(horizontal = 18.dp, vertical = 16.dp),
    ) {
        // State row: live dot + label + started time + more menu
        Row(
            modifier = Modifier.fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(dotColor),
                )
                Spacer(Modifier.width(8.dp))
                Text(
                    text = stateLabel,
                    color = dotColor,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                )
                if (sinceText != null) {
                    Spacer(Modifier.width(10.dp))
                    Text(
                        text = sinceText,
                        color = p.muted,
                        fontSize = 12.sp,
                    )
                }
            }

            if (mode == NowMode.WORKING && currentTodo != null) {
                Box {
                    IconButton(
                        onClick = { menuExpanded = true },
                        modifier = Modifier.size(32.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.MoreHoriz,
                            contentDescription = "更多操作",
                            tint = p.muted,
                            modifier = Modifier.size(18.dp),
                        )
                    }
                    DropdownMenu(
                        expanded = menuExpanded,
                        onDismissRequest = { menuExpanded = false },
                        containerColor = p.elevated,
                    ) {
                        DropdownMenuItem(
                            text = { Text("编辑这件事", color = p.ink, fontSize = 14.sp) },
                            leadingIcon = { Icon(Icons.Rounded.Edit, null, tint = p.muted, modifier = Modifier.size(16.dp)) },
                            onClick = {
                                menuExpanded = false
                                onEditTodo(currentTodo)
                            },
                        )
                        DropdownMenuItem(
                            text = { Text("推迟", color = p.ink, fontSize = 14.sp) },
                            leadingIcon = { Icon(Icons.Rounded.Schedule, null, tint = p.muted, modifier = Modifier.size(16.dp)) },
                            onClick = {
                                menuExpanded = false
                                onDeferTodo(currentTodo)
                            },
                        )
                    }
                }
            }
        }

        // Title + inline Done pill
        if (heroTitle != null) {
            Spacer(Modifier.height(10.dp))
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = heroTitle,
                    color = p.title,
                    fontSize = 21.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )

                if (mode == NowMode.WORKING && currentTodo != null) {
                    Spacer(Modifier.width(10.dp))
                    if (!currentTodo.isRepeating) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(p.workSoft)
                                .border(1.dp, p.work.copy(alpha = 0.45f), RoundedCornerShape(999.dp))
                                .clickable(enabled = !busy) { onCompleteTodo(currentTodo) }
                                .padding(horizontal = 12.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.Check, null, tint = p.work, modifier = Modifier.size(15.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("完成", color = p.work, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                        }
                    } else if (currentTodo.dailyDoneDate != flow.date) {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(p.workSoft)
                                .border(1.dp, p.work.copy(alpha = 0.45f), RoundedCornerShape(999.dp))
                                .clickable(enabled = !busy) { onMarkHabitDone(currentTodo) }
                                .padding(horizontal = 12.dp, vertical = 6.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.Check, null, tint = p.work, modifier = Modifier.size(15.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("今天做过了", color = p.work, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                        }
                    } else {
                        Row(
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(p.inset)
                                .padding(horizontal = 10.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(Icons.Rounded.Check, null, tint = p.work, modifier = Modifier.size(14.dp))
                            Spacer(Modifier.width(4.dp))
                            Text("今天已做", color = p.muted, fontSize = 12.sp)
                        }
                    }
                }
            }
        }

        // Giant thin tabular timer (tap to rest 5m or resume previous task)
        if (clockText != null) {
            Spacer(Modifier.height(10.dp))
            val clockColor = when (mode) {
                NowMode.WORKING -> p.title
                NowMode.RESTING -> if (restOvertime) p.over else p.rest
                else -> p.ink
            }
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .then(
                        if (clockOnClick != null) {
                            Modifier.clickable(enabled = !busy) { clockOnClick() }
                        } else Modifier
                    )
                    .padding(vertical = 4.dp),
            ) {
                Text(
                    text = clockText,
                    style = HeroClockStyle,
                    color = clockColor,
                )
                if (clockHintText != null) {
                    Spacer(Modifier.height(2.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = if (isResumeHint) Icons.Rounded.Replay else Icons.Rounded.FreeBreakfast,
                            contentDescription = null,
                            tint = p.muted,
                            modifier = Modifier.size(14.dp),
                        )
                        Spacer(Modifier.width(5.dp))
                        Text(
                            text = clockHintText,
                            color = p.muted,
                            fontSize = 12.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
        }

        // Subtle rest progress bar
        val barProgress = restProgress
        if (barProgress != null) {
            Spacer(Modifier.height(10.dp))
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(3.dp)
                    .clip(RoundedCornerShape(999.dp))
                    .background(p.inset),
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(barProgress)
                        .height(3.dp)
                        .clip(RoundedCornerShape(999.dp))
                        .background(if (restOvertime) p.over else p.rest),
                )
            }
        }

        if (metaText != null) {
            Spacer(Modifier.height(10.dp))
            Text(
                text = metaText,
                color = p.muted,
                fontSize = 13.sp,
            )
        }

        if (noteText != null) {
            Spacer(Modifier.height(6.dp))
            Text(
                text = noteText,
                color = p.body,
                fontSize = 12.5.sp,
                lineHeight = 18.sp,
            )
        }

        if (mode == NowMode.FREE && flow.allRanked.isEmpty()) {
            Spacer(Modifier.height(12.dp))
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(p.inset)
                    .border(1.dp, p.border, RoundedCornerShape(10.dp))
                    .clickable(enabled = !busy, onClick = onCreateTask)
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Rounded.Add, null, tint = p.title, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("添加一件事", color = p.title, fontSize = 13.sp, fontWeight = FontWeight.Medium)
            }
        }

        if (mode == NowMode.EVENT && activeEvent != null) {
            Spacer(Modifier.height(12.dp))
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(p.wallSoft)
                    .border(1.dp, p.wall.copy(alpha = 0.4f), RoundedCornerShape(10.dp))
                    .clickable(enabled = !busy) { onStartFocus(null, activeEvent.id) }
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Rounded.PlayArrow, null, tint = p.wall, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("记为专注", color = p.title, fontSize = 13.sp, fontWeight = FontWeight.Medium)
            }
        }

        // Fixed-event gentle interruption strip
        if (interrupt != null) {
            Spacer(Modifier.height(12.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(11.dp))
                    .background(p.wallSoft)
                    .border(1.dp, p.wall.copy(alpha = 0.35f), RoundedCornerShape(11.dp))
                    .padding(horizontal = 12.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.CalendarToday,
                        contentDescription = null,
                        tint = p.wall,
                        modifier = Modifier.size(15.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = if (interrupt.isActive) {
                            "「${interrupt.event.title}」已开始 · ${CalxFormatting.hhmm(interrupt.event.startAtMs, tz)}–${CalxFormatting.hhmm(interrupt.event.endAtMs, tz)}"
                        } else {
                            "「${interrupt.event.title}」将在 ${interrupt.minsUntil} 分钟后开始"
                        },
                        color = p.title,
                        fontSize = 12.5.sp,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Spacer(Modifier.width(8.dp))
                Text(
                    text = if (interrupt.isActive) "切换过去" else "提前切过去",
                    color = p.wall,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .background(p.page)
                        .border(1.dp, p.wall.copy(alpha = 0.4f), RoundedCornerShape(8.dp))
                        .clickable(enabled = !busy) { onStartFocus(null, interrupt.event.id) }
                        .padding(horizontal = 10.dp, vertical = 6.dp),
                )
            }
        }
    }
}
