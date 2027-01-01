package com.aumnertic.calx.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.PlayCircleOutline
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.viewmodel.compose.viewModel
import com.aumnertic.calx.ui.components.DeferSheet
import com.aumnertic.calx.ui.screens.FlowScreen
import com.aumnertic.calx.ui.screens.HelpDialog
import com.aumnertic.calx.ui.screens.SettingsScreen
import com.aumnertic.calx.ui.screens.TaskEditorSheet
import com.aumnertic.calx.ui.screens.TimelineScreen
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting

@Composable
fun CalxApp(
    viewModel: CalxViewModel = viewModel(),
    onRequestNotificationPermission: (() -> Unit)? = null,
    onRequestBatteryWhitelist: (() -> Unit)? = null,
    onOpenAutoStartSettings: (() -> Unit)? = null,
) {
    val uiState by viewModel.uiState.collectAsState()

    CalxTheme(themeMode = uiState.themeMode) {
        val p = CalxTheme.palette
        val snackbarHostState = remember { SnackbarHostState() }

        LaunchedEffect(uiState.toastMessage) {
            val msg = uiState.toastMessage ?: return@LaunchedEffect
            snackbarHostState.showSnackbar(msg, duration = SnackbarDuration.Short)
            viewModel.consumeToast()
        }

        BackHandler(enabled = uiState.activeTab != MainTab.FOCUS) {
            viewModel.selectTab(MainTab.FOCUS)
        }

        Scaffold(
            containerColor = p.paper,
            snackbarHost = {
                SnackbarHost(hostState = snackbarHostState) { data ->
                    Snackbar(
                        snackbarData = data,
                        containerColor = p.elevated,
                        contentColor = p.title,
                        shape = RoundedCornerShape(11.dp),
                    )
                }
            },
            bottomBar = {
                Column {
                    HorizontalDivider(color = p.edge)
                    NavigationBar(
                        containerColor = p.page,
                        contentColor = p.ink,
                        tonalElevation = 0.dp,
                    ) {
                        val itemColors = NavigationBarItemDefaults.colors(
                            selectedIconColor = p.accent,
                            selectedTextColor = p.title,
                            indicatorColor = p.accent.copy(alpha = 0.16f),
                            unselectedIconColor = p.muted,
                            unselectedTextColor = p.muted,
                        )
                        NavigationBarItem(
                            selected = uiState.activeTab == MainTab.FOCUS,
                            onClick = { viewModel.selectTab(MainTab.FOCUS) },
                            icon = { Icon(Icons.Rounded.PlayCircleOutline, contentDescription = "专注") },
                            label = { Text("专注", fontSize = 11.5.sp) },
                            colors = itemColors,
                        )
                        NavigationBarItem(
                            selected = uiState.activeTab == MainTab.TIMELINE,
                            onClick = { viewModel.selectTab(MainTab.TIMELINE) },
                            icon = { Icon(Icons.Rounded.Schedule, contentDescription = "时间线") },
                            label = { Text("时间线", fontSize = 11.5.sp) },
                            colors = itemColors,
                        )
                        NavigationBarItem(
                            selected = uiState.activeTab == MainTab.SETTINGS,
                            onClick = { viewModel.selectTab(MainTab.SETTINGS) },
                            icon = { Icon(Icons.Rounded.Settings, contentDescription = "设置") },
                            label = { Text("设置", fontSize = 11.5.sp) },
                            colors = itemColors,
                        )
                    }
                }
            },
        ) { innerPadding ->
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(bottom = innerPadding.calculateBottomPadding()),
            ) {
                when (uiState.activeTab) {
                    MainTab.FOCUS -> FlowScreen(
                        uiState = uiState,
                        onRefresh = { viewModel.refresh(initial = false) },
                        onOpenHelp = { viewModel.openHelp() },
                        onOpenCreateTask = { viewModel.openCreateTask() },
                        onOpenSettings = { viewModel.selectTab(MainTab.SETTINGS) },
                        onStartFocus = { todoId, eventId -> viewModel.startFocus(todoId = todoId, eventId = eventId) },
                        onStartRest = { secs -> viewModel.startRest(secs) },
                        onSwitchToFree = { viewModel.switchToFree() },
                        onCompleteTodo = { todo -> viewModel.completeTodo(todo) },
                        onReopenTodo = { todo -> viewModel.reopenTodo(todo) },
                        onMarkHabitDone = { todo, done -> viewModel.markHabitDone(todo, done) },
                        onMarkHabitSkip = { todo, skip -> viewModel.markHabitSkip(todo, skip) },
                        onEditTodo = { todo -> viewModel.openEditTask(todo) },
                        onDeferTodo = { todo -> viewModel.openDeferSheet(todo) },
                        onDeleteTodo = { todo -> viewModel.deleteTodo(todo) },
                    )

                    MainTab.TIMELINE -> TimelineScreen(
                        uiState = uiState,
                        onRefresh = { viewModel.refresh(initial = false) },
                        onLoadEarlierDay = { viewModel.loadEarlierDay() },
                        onEditFocusSession = { sessionId, startMs, endMs, onDone ->
                            viewModel.editFocusSession(sessionId, startMs, endMs, onDone)
                        },
                        onEditSleepSession = { sleepId, startMs, wakeMs, onDone ->
                            viewModel.editSleepSession(sleepId, startMs, wakeMs, onDone)
                        },
                    )

                    MainTab.SETTINGS -> SettingsScreen(
                        uiState = uiState,
                        onSaveConnection = { url, token -> viewModel.saveConnection(url, token) },
                        onTestConnection = { url, token -> viewModel.testConnection(url, token) },
                        onSaveAutomation = { settings -> viewModel.saveAutomationSettings(settings) },
                        onThemeChange = { mode -> viewModel.setThemeMode(mode) },
                        onToggleSleepService = { enabled ->
                            if (enabled) onRequestNotificationPermission?.invoke()
                            viewModel.toggleSleepService(enabled)
                        },
                        onSyncSleepNow = { viewModel.syncSleepNow() },
                        onRecordTestSleep = { viewModel.recordTestSleep() },
                        onRequestNotificationPermission = { onRequestNotificationPermission?.invoke() },
                        onRequestBatteryWhitelist = { onRequestBatteryWhitelist?.invoke() },
                        onOpenAutoStartSettings = { onOpenAutoStartSettings?.invoke() },
                    )
                }
            }
        }

        if (uiState.showHelp) {
            HelpDialog(onDismiss = { viewModel.closeHelp() })
        }

        val editor = uiState.editorState
        if (editor != null) {
            val flowDate = uiState.flow?.date ?: CalxFormatting.todayDateString()
            val tz = uiState.flow?.timezone
            TaskEditorSheet(
                state = editor,
                flowDate = flowDate,
                tzId = tz,
                onSave = { editingTodo, title, notes, important, urgent, size, difficulty, repeatRule, dueDate, dueAtMs, deferredUntilMs ->
                    viewModel.saveTask(
                        editingTodo = editingTodo,
                        title = title,
                        notes = notes,
                        important = important,
                        urgent = urgent,
                        size = size,
                        difficulty = difficulty,
                        repeatRule = repeatRule,
                        dueDate = dueDate,
                        dueAtMs = dueAtMs,
                        deferredUntilMs = deferredUntilMs,
                    )
                },
                onDismiss = { viewModel.closeTaskEditor() },
            )
        }

        val deferTarget = uiState.deferTarget
        if (deferTarget != null) {
            val flowDate = uiState.flow?.date ?: CalxFormatting.todayDateString()
            val tz = uiState.flow?.timezone
            DeferSheet(
                taskTitle = deferTarget.title,
                dueDate = deferTarget.dueDate,
                dueAtMs = deferTarget.dueAtMs,
                deferredUntilMs = deferTarget.deferredUntilMs,
                flowDate = flowDate,
                nowMs = uiState.nowMs,
                tzId = tz,
                onSelect = { untilMs -> viewModel.deferTodo(deferTarget, untilMs) },
                onDismiss = { viewModel.closeDeferSheet() },
            )
        }
    }
}
