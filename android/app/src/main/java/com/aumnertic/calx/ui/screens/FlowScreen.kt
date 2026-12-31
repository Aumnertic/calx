package com.aumnertic.calx.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.HelpOutline
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CloudOff
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.TodoItem
import com.aumnertic.calx.ui.CalxUiState
import com.aumnertic.calx.ui.components.NowPanel
import com.aumnertic.calx.ui.components.QueueSection
import com.aumnertic.calx.ui.components.TimelineSection
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting

@Composable
fun FlowScreen(
    uiState: CalxUiState,
    onRefresh: () -> Unit,
    onOpenHelp: () -> Unit,
    onOpenCreateTask: () -> Unit,
    onOpenSettings: () -> Unit,
    onStartFocus: (todoId: String?, eventId: String?) -> Unit,
    onStartRest: (Long) -> Unit,
    onSwitchToFree: () -> Unit,
    onCompleteTodo: (TodoItem) -> Unit,
    onReopenTodo: (TodoItem) -> Unit,
    onMarkHabitDone: (TodoItem, Boolean) -> Unit,
    onMarkHabitSkip: (TodoItem, Boolean) -> Unit,
    onEditTodo: (TodoItem) -> Unit,
    onDeferTodo: (TodoItem) -> Unit,
    onDeleteTodo: (TodoItem) -> Unit,
    onLoadEarlierDay: () -> Unit,
    onConsumeToast: () -> Unit,
) {
    val p = CalxTheme.palette
    val snackbarHostState = remember { SnackbarHostState() }

    LaunchedEffect(uiState.toastMessage) {
        val msg = uiState.toastMessage ?: return@LaunchedEffect
        snackbarHostState.showSnackbar(msg, duration = SnackbarDuration.Short)
        onConsumeToast()
    }

    val flow = uiState.flow
    val headerDate = remember(flow?.date) {
        CalxFormatting.formatHeaderDate(flow?.date ?: CalxFormatting.todayDateString())
    }
    val dayPillText = remember(flow?.dayStatus) {
        val ds = flow?.dayStatus ?: return@remember null
        when {
            !ds.holidayName.isNullOrBlank() -> ds.holidayName
            ds.isOffDay -> "休息日"
            else -> "工作日"
        }
    }
    val isOffDay = flow?.dayStatus?.isOffDay == true

    Scaffold(
        containerColor = p.paper,
        snackbarHost = {
            SnackbarHost(
                hostState = snackbarHostState,
                modifier = Modifier.navigationBarsPadding(),
            ) { data ->
                Snackbar(
                    snackbarData = data,
                    containerColor = p.elevated,
                    contentColor = p.title,
                    shape = RoundedCornerShape(11.dp),
                )
            }
        },
        topBar = {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(p.paper)
                    .statusBarsPadding()
                    .padding(start = 18.dp, end = 8.dp, top = 12.dp, bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    modifier = Modifier.weight(1f),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = headerDate,
                        color = p.title,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    if (dayPillText != null) {
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = dayPillText,
                            color = if (isOffDay) p.rest else p.muted,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier
                                .clip(RoundedCornerShape(999.dp))
                                .background(if (isOffDay) p.restSoft else p.inset)
                                .border(
                                    1.dp,
                                    if (isOffDay) p.rest.copy(alpha = 0.35f) else p.edge,
                                    RoundedCornerShape(999.dp),
                                )
                                .padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                }

                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = onOpenHelp, modifier = Modifier.size(40.dp)) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Rounded.HelpOutline,
                            contentDescription = "使用说明",
                            tint = p.muted,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                    IconButton(onClick = onOpenCreateTask, modifier = Modifier.size(40.dp)) {
                        Icon(
                            imageVector = Icons.Rounded.Add,
                            contentDescription = "新建事项",
                            tint = p.title,
                            modifier = Modifier.size(22.dp),
                        )
                    }
                    IconButton(onClick = onOpenSettings, modifier = Modifier.size(40.dp)) {
                        Icon(
                            imageVector = Icons.Rounded.Settings,
                            contentDescription = "设置",
                            tint = p.muted,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                }
            }
        },
    ) { innerPadding ->
        when {
            uiState.isLoading && flow == null -> {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(innerPadding),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        CircularProgressIndicator(color = p.accent, strokeWidth = 2.dp)
                        Spacer(Modifier.height(12.dp))
                        Text("正在同步今天的时间流…", color = p.muted, fontSize = 13.sp)
                    }
                }
            }

            flow == null -> {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(innerPadding)
                        .padding(24.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(16.dp))
                            .background(p.page)
                            .border(1.dp, p.edge, RoundedCornerShape(16.dp))
                            .padding(22.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Rounded.CloudOff,
                            contentDescription = null,
                            tint = p.muted,
                            modifier = Modifier.size(34.dp),
                        )
                        Text(
                            text = "尚未连接到 Calx 服务器",
                            color = p.title,
                            fontSize = 16.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = uiState.connectionError
                                ?: "请先在设置中配置 Calx 服务器地址与 Bearer Token。",
                            color = p.muted,
                            fontSize = 13.sp,
                            lineHeight = 19.sp,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            OutlinedButton(
                                onClick = onRefresh,
                                shape = RoundedCornerShape(10.dp),
                            ) {
                                Icon(Icons.Rounded.Refresh, null, tint = p.ink, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(5.dp))
                                Text("重试", color = p.title)
                            }
                            Button(
                                onClick = onOpenSettings,
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = p.accent,
                                    contentColor = p.accentInk,
                                ),
                                shape = RoundedCornerShape(10.dp),
                            ) {
                                Text("前往设置")
                            }
                        }
                    }
                }
            }

            else -> {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(innerPadding),
                    contentPadding = PaddingValues(
                        start = 16.dp,
                        end = 16.dp,
                        top = 6.dp,
                        bottom = 36.dp,
                    ),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    if (uiState.connectionError != null) {
                        item(key = "offline-banner") {
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(11.dp))
                                    .background(p.warnSoft)
                                    .border(1.dp, p.due.copy(alpha = 0.4f), RoundedCornerShape(11.dp))
                                    .clickable(onClick = onRefresh)
                                    .padding(horizontal = 12.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                Text(
                                    text = "同步暂不可用：${uiState.connectionError}",
                                    color = p.due,
                                    fontSize = 12.sp,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                Spacer(Modifier.width(8.dp))
                                Text("点此重试", color = p.title, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                            }
                        }
                    }

                    item(key = "now-panel") {
                        NowPanel(
                            flow = flow,
                            nowMs = uiState.nowMs,
                            busy = uiState.flowBusy,
                            onStartFocus = onStartFocus,
                            onStartRest = onStartRest,
                            onCompleteTodo = onCompleteTodo,
                            onMarkHabitDone = { todo -> onMarkHabitDone(todo, true) },
                            onEditTodo = onEditTodo,
                            onDeferTodo = onDeferTodo,
                            onCreateTask = onOpenCreateTask,
                        )
                    }

                    item(key = "queue-section") {
                        QueueSection(
                            flow = flow,
                            nowMs = uiState.nowMs,
                            busy = uiState.flowBusy,
                            onStartTodo = { todo -> onStartFocus(todo.id, null) },
                            onSwitchToFree = onSwitchToFree,
                            onDeferTodo = onDeferTodo,
                            onEditTodo = onEditTodo,
                            onCompleteTodo = onCompleteTodo,
                            onReopenTodo = onReopenTodo,
                            onMarkHabitDone = onMarkHabitDone,
                            onMarkHabitSkip = onMarkHabitSkip,
                            onDeleteTodo = onDeleteTodo,
                        )
                    }

                    item(key = "timeline-section") {
                        TimelineSection(
                            todayFlow = flow,
                            pastDays = uiState.pastDays,
                            nowMs = uiState.nowMs,
                            loadingPastDay = uiState.loadingPastDay,
                            onLoadEarlierDay = onLoadEarlierDay,
                        )
                    }
                }
            }
        }
    }
}
