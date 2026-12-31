package com.aumnertic.calx.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CheckBoxOutlineBlank
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.TodoItem
import com.aumnertic.calx.ui.TaskEditorState
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting

private val REPEAT_OPTIONS: List<Pair<String?, String>> = listOf(
    null to "不重复",
    "daily" to "每天",
    "workdays" to "工作日",
    "offdays" to "休息日",
    "weekdays" to "周一至周五",
    "weekends" to "周末",
)

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun TaskEditorSheet(
    state: TaskEditorState,
    flowDate: String,
    tzId: String?,
    onSave: (
        editingTodo: TodoItem?,
        title: String,
        notes: String,
        important: Boolean,
        urgent: Boolean,
        size: String,
        difficulty: String,
        repeatRule: String?,
        dueDate: String?,
        dueAtMs: Long?,
        deferredUntilMs: Long?,
    ) -> Unit,
    onDismiss: () -> Unit,
) {
    val p = CalxTheme.palette
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val editing = state.editingTodo

    var title by remember(editing?.id) { mutableStateOf(editing?.title ?: "") }
    var notes by remember(editing?.id) { mutableStateOf(editing?.notes ?: "") }
    var important by remember(editing?.id) { mutableStateOf(editing?.important ?: false) }
    var urgent by remember(editing?.id) { mutableStateOf(editing?.urgent ?: false) }
    var size by remember(editing?.id) { mutableStateOf(editing?.size ?: "short") }
    var difficulty by remember(editing?.id) { mutableStateOf(editing?.difficulty ?: "easy") }
    var repeatRule by remember(editing?.id) { mutableStateOf(editing?.repeatRule) }

    var dueDateText by remember(editing?.id) {
        mutableStateOf(
            editing?.dueAtMs?.let { CalxFormatting.localDateString(it, tzId) }
                ?: editing?.dueDate
                ?: ""
        )
    }
    var dueTimeText by remember(editing?.id) {
        mutableStateOf(editing?.dueAtMs?.let { CalxFormatting.hhmm(it, tzId) } ?: "")
    }

    var deferDateText by remember(editing?.id) {
        mutableStateOf(editing?.deferredUntilMs?.let { CalxFormatting.localDateString(it, tzId) } ?: "")
    }
    var deferTimeText by remember(editing?.id) {
        mutableStateOf(editing?.deferredUntilMs?.let { CalxFormatting.hhmm(it, tzId) } ?: "09:00")
    }

    val parsedDueDate = dueDateText.trim().takeIf { it.matches(Regex("\\d{4}-\\d{2}-\\d{2}")) }
    val parsedDueAtMs = if (parsedDueDate != null && dueTimeText.trim().matches(Regex("\\d{1,2}:\\d{2}"))) {
        CalxFormatting.localDateTimeToMs(parsedDueDate, dueTimeText.trim(), tzId)
    } else null

    val parsedDeferMs = if (deferDateText.trim().matches(Regex("\\d{4}-\\d{2}-\\d{2}"))) {
        val t = deferTimeText.trim().ifBlank { "09:00" }
        CalxFormatting.localDateTimeToMs(deferDateText.trim(), t, tzId)
    } else null

    val deferPastWarning = remember(parsedDeferMs, parsedDueDate, parsedDueAtMs, flowDate, tzId) {
        CalxFormatting.deferPastDdlWarning(parsedDeferMs, parsedDueDate, parsedDueAtMs, flowDate, tzId)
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
        onDismissRequest = onDismiss,
        sheetState = sheetState,
        containerColor = p.page,
        contentColor = p.ink,
        dragHandle = null,
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp)
                .padding(top = 18.dp, bottom = 28.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = if (editing == null) "新建一件事" else "编辑事项",
                    color = p.title,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                IconButton(onClick = onDismiss) {
                    Icon(Icons.Rounded.Close, contentDescription = "关闭", tint = p.muted)
                }
            }

            if (state.error != null) {
                Text(
                    text = state.error,
                    color = p.over,
                    fontSize = 12.5.sp,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(9.dp))
                        .background(p.dangerSoft)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                )
            }

            OutlinedTextField(
                value = title,
                onValueChange = { title = it },
                label = { Text("标题") },
                placeholder = { Text("例如：整理周报 / 写完实验文档", color = p.dim) },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
                colors = fieldColors,
            )

            // Markdown notes + quick checklist insert
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("备注（支持 Markdown）", color = p.muted, fontSize = 12.sp)
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(p.inset)
                            .border(1.dp, p.edge, RoundedCornerShape(6.dp))
                            .clickable {
                                notes = if (notes.isEmpty() || notes.endsWith("\n")) {
                                    "$notes- [ ] "
                                } else {
                                    "$notes\n- [ ] "
                                }
                            }
                            .padding(horizontal = 8.dp, vertical = 3.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.CheckBoxOutlineBlank, null, tint = p.muted, modifier = Modifier.size(13.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("插入待办项", color = p.ink, fontSize = 11.sp)
                    }
                }
                OutlinedTextField(
                    value = notes,
                    onValueChange = { notes = it },
                    placeholder = { Text("可输入 Markdown 列表、步骤或链接…", color = p.dim) },
                    minLines = 3,
                    maxLines = 6,
                    modifier = Modifier.fillMaxWidth(),
                    colors = fieldColors,
                )
            }

            // Priority pills: 重要 / 紧急
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("优先级", color = p.muted, fontSize = 12.sp)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    TogglePill(
                        label = "重要",
                        selected = important,
                        activeColor = p.accent,
                        onClick = { important = !important },
                    )
                    TogglePill(
                        label = "紧急",
                        selected = urgent,
                        activeColor = p.due,
                        onClick = { urgent = !urgent },
                    )
                }
            }

            // Size & Difficulty
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Column(modifier = Modifier.weight(1.3f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("耗时量级", color = p.muted, fontSize = 12.sp)
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf("short" to "分钟级", "medium" to "小时级", "long" to "天级").forEach { (k, label) ->
                            TogglePill(
                                label = label,
                                selected = size == k,
                                activeColor = p.work,
                                onClick = { size = k },
                            )
                        }
                    }
                }
            }

            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("难度", color = p.muted, fontSize = 12.sp)
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    listOf("easy" to "简单", "hard" to "困难").forEach { (k, label) ->
                        TogglePill(
                            label = label,
                            selected = difficulty == k,
                            activeColor = if (k == "hard") p.rest else p.work,
                            onClick = { difficulty = k },
                        )
                    }
                }
            }

            // Repeat selector
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("重复习惯", color = p.muted, fontSize = 12.sp)
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    REPEAT_OPTIONS.forEach { (rule, label) ->
                        TogglePill(
                            label = label,
                            selected = repeatRule == rule,
                            activeColor = p.accent,
                            onClick = { repeatRule = rule },
                        )
                    }
                }
            }

            // Due Date (DDL)
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("截止日期（DDL）", color = p.muted, fontSize = 12.sp)
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    QuickChip("无", dueDateText.isBlank()) {
                        dueDateText = ""
                        dueTimeText = ""
                    }
                    QuickChip("今天", dueDateText == flowDate) {
                        dueDateText = flowDate
                    }
                    val tom = CalxFormatting.addDays(flowDate, 1)
                    QuickChip("明天", dueDateText == tom) {
                        dueDateText = tom
                    }
                    val d3 = CalxFormatting.addDays(flowDate, 3)
                    QuickChip("3 天后", dueDateText == d3) {
                        dueDateText = d3
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = dueDateText,
                        onValueChange = { dueDateText = it },
                        label = { Text("日期 YYYY-MM-DD", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1.25f),
                        colors = fieldColors,
                    )
                    OutlinedTextField(
                        value = dueTimeText,
                        onValueChange = { dueTimeText = it },
                        label = { Text("时间（可选 HH:MM）", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                }
            }

            // Defer (期望处理时间) + live defer-past-DDL gentle warning
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("推迟（期望处理时间，不改截止日期）", color = p.muted, fontSize = 12.sp)
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    QuickChip("不推迟", deferDateText.isBlank()) {
                        deferDateText = ""
                    }
                    QuickChip("今晚 19:00", deferDateText == flowDate && deferTimeText == "19:00") {
                        deferDateText = flowDate
                        deferTimeText = "19:00"
                    }
                    val tom = CalxFormatting.addDays(flowDate, 1)
                    QuickChip("明天 09:00", deferDateText == tom && deferTimeText == "09:00") {
                        deferDateText = tom
                        deferTimeText = "09:00"
                    }
                    val d3 = CalxFormatting.addDays(flowDate, 3)
                    QuickChip("3 天后 09:00", deferDateText == d3 && deferTimeText == "09:00") {
                        deferDateText = d3
                        deferTimeText = "09:00"
                    }
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    OutlinedTextField(
                        value = deferDateText,
                        onValueChange = { deferDateText = it },
                        label = { Text("推迟日期 YYYY-MM-DD", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1.25f),
                        colors = fieldColors,
                    )
                    OutlinedTextField(
                        value = deferTimeText,
                        onValueChange = { deferTimeText = it },
                        label = { Text("时间 HH:MM", fontSize = 11.sp) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                }

                if (deferPastWarning != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(p.warnSoft)
                            .border(1.dp, p.due.copy(alpha = 0.45f), RoundedCornerShape(9.dp))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Rounded.Info, null, tint = p.due, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(7.dp))
                        Text(
                            text = deferPastWarning,
                            color = p.due,
                            fontSize = 12.sp,
                            lineHeight = 17.sp,
                        )
                    }
                }
            }

            // Action Buttons
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                OutlinedButton(
                    onClick = onDismiss,
                    enabled = !state.saving,
                    modifier = Modifier.weight(1f),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    Text("取消", color = p.ink)
                }
                Button(
                    onClick = {
                        onSave(
                            editing,
                            title,
                            notes,
                            important,
                            urgent,
                            size,
                            difficulty,
                            repeatRule,
                            parsedDueDate,
                            parsedDueAtMs,
                            parsedDeferMs,
                        )
                    },
                    enabled = !state.saving && title.isNotBlank(),
                    modifier = Modifier.weight(1.4f),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = p.accent,
                        contentColor = p.accentInk,
                    ),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    if (state.saving) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(16.dp),
                            strokeWidth = 2.dp,
                            color = p.accentInk,
                        )
                        Spacer(Modifier.width(6.dp))
                    }
                    Text(if (editing == null) "添加事项" else "保存修改")
                }
            }
        }
    }
}

@Composable
private fun TogglePill(
    label: String,
    selected: Boolean,
    activeColor: Color,
    onClick: () -> Unit,
) {
    val p = CalxTheme.palette
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(9.dp))
            .background(if (selected) activeColor.copy(alpha = 0.18f) else p.inset)
            .border(
                width = 1.dp,
                color = if (selected) activeColor.copy(alpha = 0.65f) else p.edge,
                shape = RoundedCornerShape(9.dp),
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 7.dp),
    ) {
        Text(
            text = label,
            color = if (selected) activeColor else p.ink,
            fontSize = 13.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
        )
    }
}

@Composable
private fun QuickChip(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
) {
    val p = CalxTheme.palette
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(if (selected) p.accent.copy(alpha = 0.18f) else p.inset)
            .border(
                1.dp,
                if (selected) p.accent.copy(alpha = 0.55f) else p.edge,
                RoundedCornerShape(8.dp),
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 5.dp),
    ) {
        Text(
            text = label,
            color = if (selected) p.accent else p.muted,
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.Medium else FontWeight.Normal,
        )
    }
}
