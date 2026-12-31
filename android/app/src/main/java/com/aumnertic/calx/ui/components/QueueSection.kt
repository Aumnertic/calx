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
import androidx.compose.material.icons.automirrored.rounded.KeyboardArrowRight
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.DeleteOutline
import androidx.compose.material.icons.rounded.Edit
import androidx.compose.material.icons.rounded.KeyboardArrowDown
import androidx.compose.material.icons.rounded.MoreHoriz
import androidx.compose.material.icons.rounded.Replay
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material.icons.rounded.SkipNext
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.ActiveTimeProfile
import com.aumnertic.calx.data.FlowSnapshot
import com.aumnertic.calx.data.RankedTodo
import com.aumnertic.calx.data.TodoItem
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.theme.TabularLabelStyle
import com.aumnertic.calx.ui.util.CalxFormatting

private data class MetaChip(
    val text: String,
    val warm: Boolean = false,
    val inferred: Boolean = false,
)

private fun windowHint(p: ActiveTimeProfile): String = when {
    p.wSizeLong >= 1.0 || p.wDiffHard >= 0.8 -> "适合攻克困难的"
    p.wSizeShort >= 1.0 || p.wDiffEasy >= 1.0 -> "先清简单的"
    else -> "按轻重缓急"
}

private fun dueInfo(todo: TodoItem, today: String, nowMs: Long, tz: String?): Pair<String, Boolean>? {
    if (todo.dueAtMs != null) {
        val dDate = CalxFormatting.localDateString(todo.dueAtMs, tz)
        val dTime = CalxFormatting.hhmm(todo.dueAtMs, tz)
        if (todo.dueAtMs < nowMs) {
            return if (dDate == today) "$dTime 已到期" to true
            else CalxFormatting.overdueDaysLabel(dDate, today) to true
        }
        if (dDate == today) {
            val evening = CalxFormatting.localMinuteOfDay(todo.dueAtMs, tz) >= 18 * 60
            return "${if (evening) "今晚" else "今天"} $dTime 截止" to true
        }
        if (dDate == CalxFormatting.addDays(today, 1)) {
            return "明天 $dTime 截止" to (todo.dueAtMs - nowMs <= 86_400_000L)
        }
        return "${CalxFormatting.dateWord(dDate, today)}截止" to false
    }
    if (!todo.dueDate.isNullOrBlank()) {
        val d = todo.dueDate
        if (d < today) return CalxFormatting.overdueDaysLabel(d, today) to true
        if (d == today) return "今天截止" to true
        if (d == CalxFormatting.addDays(today, 1)) return "明天截止" to false
        return "${CalxFormatting.dateWord(d, today)}截止" to false
    }
    return null
}

/** Calm A2 reminder when an item's planned defer date has already passed (never warm/urgent). */
private fun passedDeferHint(todo: TodoItem, today: String, nowMs: Long, tz: String?): String? {
    val deferMs = todo.deferredUntilMs ?: return null
    if (deferMs > nowMs) return null
    val dDate = CalxFormatting.localDateString(deferMs, tz)
    if (dDate < today) return "原定${CalxFormatting.pastDateWord(dDate, today)}处理"
    val dTime = CalxFormatting.hhmm(deferMs, tz)
    if (dDate == today && nowMs - deferMs >= 30 * 60_000L && dTime != "09:00") {
        return "原定 $dTime 处理"
    }
    return null
}

private fun reasonPhrase(reason: String): String? = when (reason) {
    "已逾期", "24h内截止", "今日习惯", "重要事项", "紧急推进", "随时可开始" -> null
    "临近截止" -> "临近截止"
    "重要紧急" -> "重要且紧急"
    "空档正好" -> "空档刚好够"
    "适合整块专注" -> "适合整块时间"
    "高能窗口匹配" -> "正是精力好的时候"
    "轻快易起手" -> "容易上手"
    else -> reason
}

private fun buildTaskMeta(
    todo: TodoItem,
    ranked: RankedTodo?,
    today: String,
    nowMs: Long,
    tz: String?,
): List<MetaChip> {
    val inferred = todo.inferredFields.toSet()
    val parts = mutableListOf<MetaChip>()
    val due = dueInfo(todo, today, nowMs, tz)
    val passedDefer = passedDeferHint(todo, today, nowMs, tz)

    when {
        due != null && due.second -> parts += MetaChip(due.first, warm = true)
        ranked?.dueEscalated == true && due != null -> parts += MetaChip(due.first, warm = true)
        passedDefer != null -> parts += MetaChip(passedDefer, warm = false)
        due != null -> parts += MetaChip(due.first, warm = false)
        else -> {
            val repeat = CalxFormatting.repeatWord(todo.repeatRule)
            if (repeat != null) {
                parts += MetaChip(repeat, inferred = "repeat_rule" in inferred)
            } else {
                val r = ranked?.reasons?.firstNotNullOfOrNull { raw ->
                    reasonPhrase(raw)?.let { phrase -> raw to phrase }
                }
                if (r != null) {
                    val isInf = when (r.first) {
                        "重要紧急" -> "important" in inferred || (ranked?.dueEscalated != true && "urgent" in inferred)
                        "空档正好", "适合整块专注" -> "size" in inferred
                        "高能窗口匹配" -> "difficulty" in inferred
                        "轻快易起手" -> (todo.size == "short" && "size" in inferred) || (todo.difficulty == "easy" && "difficulty" in inferred)
                        else -> false
                    }
                    parts += MetaChip(r.second, warm = r.first == "临近截止", inferred = isInf)
                } else if (todo.important && "important" in inferred) {
                    parts += MetaChip("重要", inferred = true)
                }
            }
        }
    }

    val isHard = todo.difficulty == "hard"
    parts += MetaChip(
        text = if (isHard) CalxFormatting.difficultyWord("hard") else CalxFormatting.sizeWord(todo.size),
        inferred = if (isHard) "difficulty" in inferred else "size" in inferred,
    )
    return parts.take(2)
}

@Composable
fun QueueSection(
    flow: FlowSnapshot,
    nowMs: Long,
    busy: Boolean,
    onStartTodo: (TodoItem) -> Unit,
    onSwitchToFree: () -> Unit,
    onDeferTodo: (TodoItem) -> Unit,
    onEditTodo: (TodoItem) -> Unit,
    onCompleteTodo: (TodoItem) -> Unit,
    onReopenTodo: (TodoItem) -> Unit,
    onMarkHabitDone: (TodoItem, Boolean) -> Unit,
    onMarkHabitSkip: (TodoItem, Boolean) -> Unit,
    onDeleteTodo: (TodoItem) -> Unit,
) {
    val p = CalxTheme.palette
    var expanded by remember { mutableStateOf(false) }

    val activeTodoId = flow.currentSession?.takeIf { it.kind == "working" }?.todoId
    val queue = remember(flow.top3, flow.rest, activeTodoId) {
        flow.allRanked.filter { it.todo.id != activeTodoId }
    }
    val head = queue.take(4)
    val tail = queue.drop(4)
    val parkedCount = flow.deferred.size + flow.completedToday.size + flow.skippedToday.size
    val hasMore = tail.isNotEmpty() || parkedCount > 0

    val switching = flow.currentSession?.kind == "working" || flow.currentSession?.kind == "resting"
    if (head.isEmpty() && parkedCount == 0 && !switching) return

    val title = if (switching) "切换到" else "选一件开始"
    val profileLabel = if (flow.activeProfile.isFallback) {
        "按轻重缓急"
    } else {
        "${flow.activeProfile.name} · ${windowHint(flow.activeProfile)}"
    }

    Column(modifier = Modifier.fillMaxWidth()) {
        // Top-left collapsible header + right active profile hint
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 2.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .then(if (hasMore) Modifier.clickable { expanded = !expanded } else Modifier)
                    .padding(horizontal = 4.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (hasMore) {
                    Icon(
                        imageVector = if (expanded) Icons.Rounded.KeyboardArrowDown else Icons.AutoMirrored.Rounded.KeyboardArrowRight,
                        contentDescription = if (expanded) "收起" else "展开",
                        tint = p.muted,
                        modifier = Modifier.size(18.dp),
                    )
                    Spacer(Modifier.width(2.dp))
                }
                Text(
                    text = title,
                    color = p.title,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                if (hasMore) {
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = if (expanded) "全部" else if (head.isNotEmpty()) "前 ${head.size} 件" else "已收纳 $parkedCount",
                        color = p.muted,
                        fontSize = 11.sp,
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(p.inset)
                            .border(1.dp, p.edge, RoundedCornerShape(6.dp))
                            .padding(horizontal = 7.dp, vertical = 2.dp),
                    )
                }
            }

            Text(
                text = profileLabel,
                color = p.muted,
                fontSize = 11.5.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        // Main ranked list card
        if (head.isNotEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(p.page)
                    .border(1.dp, p.edge, RoundedCornerShape(14.dp)),
            ) {
                val visibleRanked = if (expanded) queue else head
                visibleRanked.forEachIndexed { idx, ranked ->
                    if (idx > 0) HorizontalDivider(color = p.edge)
                    TaskQueueRow(
                        todo = ranked.todo,
                        ranked = ranked,
                        rank = idx + 1,
                        flow = flow,
                        nowMs = nowMs,
                        quiet = false,
                        quietNote = null,
                        busy = busy,
                        onStart = { onStartTodo(ranked.todo) },
                        onDefer = { onDeferTodo(ranked.todo) },
                        onEdit = { onEditTodo(ranked.todo) },
                        onComplete = { onCompleteTodo(ranked.todo) },
                        onReopen = { onReopenTodo(ranked.todo) },
                        onHabitDone = { done -> onMarkHabitDone(ranked.todo, done) },
                        onHabitSkip = { skip -> onMarkHabitSkip(ranked.todo, skip) },
                        onDelete = { onDeleteTodo(ranked.todo) },
                    )
                }
            }
        }

        // Free-time switch row when currently working or resting
        if (switching) {
            Spacer(Modifier.height(8.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(12.dp))
                    .background(p.page)
                    .border(1.dp, p.edge, RoundedCornerShape(12.dp))
                    .clickable(enabled = !busy, onClick = onSwitchToFree)
                    .padding(horizontal = 14.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(p.muted.copy(alpha = 0.7f)),
                )
                Spacer(Modifier.width(12.dp))
                Column {
                    Text("自由时间", color = p.title, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                    Text("切到自由计时", color = p.muted, fontSize = 12.sp)
                }
            }
        }

        // Expanded parked section: deferred, done today, skipped today
        if (expanded && parkedCount > 0) {
            Spacer(Modifier.height(14.dp))
            val headingParts = buildList {
                if (flow.deferred.isNotEmpty()) add("已推迟 ${flow.deferred.size}")
                if (flow.completedToday.isNotEmpty()) add("今天已做 ${flow.completedToday.size}")
                if (flow.skippedToday.isNotEmpty()) add("跳过 ${flow.skippedToday.size}")
            }
            Text(
                text = headingParts.joinToString(" · "),
                color = p.muted,
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.padding(start = 4.dp, bottom = 6.dp),
            )
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(p.page)
                    .border(1.dp, p.edge, RoundedCornerShape(14.dp)),
            ) {
                val parkedRows = buildList<Pair<TodoItem, String>> {
                    flow.deferred.forEach { t ->
                        val note = t.deferredUntilMs?.let {
                            CalxFormatting.deferNote(it, flow.date, flow.timezone)
                        } ?: "已推迟"
                        add(t to note)
                    }
                    flow.completedToday.forEach { t ->
                        add(t to if (t.isRepeating) "今天做过了" else "今天已完成")
                    }
                    flow.skippedToday.forEach { t ->
                        add(t to "今天跳过")
                    }
                }
                parkedRows.forEachIndexed { idx, (todo, note) ->
                    if (idx > 0) HorizontalDivider(color = p.edge)
                    TaskQueueRow(
                        todo = todo,
                        ranked = null,
                        rank = null,
                        flow = flow,
                        nowMs = nowMs,
                        quiet = true,
                        quietNote = note,
                        busy = busy,
                        onStart = { onStartTodo(todo) },
                        onDefer = { onDeferTodo(todo) },
                        onEdit = { onEditTodo(todo) },
                        onComplete = { onCompleteTodo(todo) },
                        onReopen = { onReopenTodo(todo) },
                        onHabitDone = { done -> onMarkHabitDone(todo, done) },
                        onHabitSkip = { skip -> onMarkHabitSkip(todo, skip) },
                        onDelete = { onDeleteTodo(todo) },
                    )
                }
            }
        }
    }
}

@Composable
private fun TaskQueueRow(
    todo: TodoItem,
    ranked: RankedTodo?,
    rank: Int?,
    flow: FlowSnapshot,
    nowMs: Long,
    quiet: Boolean,
    quietNote: String?,
    busy: Boolean,
    onStart: () -> Unit,
    onDefer: () -> Unit,
    onEdit: () -> Unit,
    onComplete: () -> Unit,
    onReopen: () -> Unit,
    onHabitDone: (Boolean) -> Unit,
    onHabitSkip: (Boolean) -> Unit,
    onDelete: () -> Unit,
) {
    val p = CalxTheme.palette
    var menuExpanded by remember { mutableStateOf(false) }
    val completedOneOff = !todo.isRepeating && todo.status == "done"

    val metaChips = remember(todo, ranked, flow.date, nowMs / 30_000L, quiet, quietNote) {
        if (quiet) {
            listOfNotNull(quietNote?.let { MetaChip(it) })
        } else {
            buildTaskMeta(todo, ranked, flow.date, nowMs, flow.timezone)
        }
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .alpha(if (quiet) 0.72f else 1f)
            .then(
                if (!completedOneOff) Modifier.clickable(enabled = !busy, onClick = onStart)
                else Modifier
            )
            .padding(start = 14.dp, end = 6.dp, top = 12.dp, bottom = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (rank != null) {
            Text(
                text = rank.toString(),
                style = TabularLabelStyle,
                color = if (rank == 1) p.accent else p.dim,
                modifier = Modifier.width(20.dp),
            )
        }

        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = todo.title,
                color = if (completedOneOff) p.muted else p.title,
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            if (metaChips.isNotEmpty()) {
                Spacer(Modifier.height(3.dp))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    metaChips.forEach { chip ->
                        val chipColor = if (chip.warm) p.due else p.muted
                        Text(
                            text = chip.text,
                            color = chipColor,
                            fontSize = 12.sp,
                            modifier = if (chip.inferred) {
                                Modifier.drawBehind {
                                    drawLine(
                                        color = chipColor.copy(alpha = 0.75f),
                                        start = Offset(0f, size.height),
                                        end = Offset(size.width, size.height),
                                        strokeWidth = 2f,
                                        pathEffect = PathEffect.dashPathEffect(floatArrayOf(5f, 4f)),
                                    )
                                }
                            } else Modifier,
                        )
                    }
                }
            }
        }

        Box {
            IconButton(
                onClick = { menuExpanded = true },
                modifier = Modifier.size(36.dp),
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
                if (todo.status == "todo") {
                    DropdownMenuItem(
                        text = {
                            val deferLabel = when {
                                todo.deferredUntilMs != null && todo.deferredUntilMs > nowMs -> "改期推迟 / 放回现在"
                                todo.deferredUntilMs != null -> "重新推迟"
                                else -> "推迟"
                            }
                            Text(deferLabel, color = p.ink, fontSize = 14.sp)
                        },
                        leadingIcon = { Icon(Icons.Rounded.Schedule, null, tint = p.muted, modifier = Modifier.size(16.dp)) },
                        onClick = {
                            menuExpanded = false
                            onDefer()
                        },
                    )
                }
                DropdownMenuItem(
                    text = { Text("编辑", color = p.ink, fontSize = 14.sp) },
                    leadingIcon = { Icon(Icons.Rounded.Edit, null, tint = p.muted, modifier = Modifier.size(16.dp)) },
                    onClick = {
                        menuExpanded = false
                        onEdit()
                    },
                )
                if (todo.isRepeating) {
                    val doneToday = todo.dailyDoneDate == flow.date
                    DropdownMenuItem(
                        text = { Text(if (doneToday) "撤销今天做过" else "今天做过了", color = p.ink, fontSize = 14.sp) },
                        leadingIcon = {
                            Icon(
                                if (doneToday) Icons.Rounded.Replay else Icons.Rounded.Check,
                                null,
                                tint = p.work,
                                modifier = Modifier.size(16.dp),
                            )
                        },
                        onClick = {
                            menuExpanded = false
                            onHabitDone(!doneToday)
                        },
                    )
                    val skippedToday = todo.dailySkippedDate == flow.date
                    if (!doneToday || skippedToday) {
                        DropdownMenuItem(
                            text = { Text(if (skippedToday) "放回今天" else "今天跳过", color = p.ink, fontSize = 14.sp) },
                            leadingIcon = {
                                Icon(
                                    if (skippedToday) Icons.Rounded.Replay else Icons.Rounded.SkipNext,
                                    null,
                                    tint = p.muted,
                                    modifier = Modifier.size(16.dp),
                                )
                            },
                            onClick = {
                                menuExpanded = false
                                onHabitSkip(!skippedToday)
                            },
                        )
                    }
                } else if (todo.status == "done") {
                    DropdownMenuItem(
                        text = { Text("重新打开", color = p.ink, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Rounded.Replay, null, tint = p.muted, modifier = Modifier.size(16.dp)) },
                        onClick = {
                            menuExpanded = false
                            onReopen()
                        },
                    )
                } else {
                    DropdownMenuItem(
                        text = { Text("完成", color = p.work, fontSize = 14.sp) },
                        leadingIcon = { Icon(Icons.Rounded.Check, null, tint = p.work, modifier = Modifier.size(16.dp)) },
                        onClick = {
                            menuExpanded = false
                            onComplete()
                        },
                    )
                }
                HorizontalDivider(color = p.edge)
                DropdownMenuItem(
                    text = { Text("删除", color = p.over, fontSize = 14.sp) },
                    leadingIcon = { Icon(Icons.Rounded.DeleteOutline, null, tint = p.over, modifier = Modifier.size(16.dp)) },
                    onClick = {
                        menuExpanded = false
                        onDelete()
                    },
                )
            }
        }
    }
}
