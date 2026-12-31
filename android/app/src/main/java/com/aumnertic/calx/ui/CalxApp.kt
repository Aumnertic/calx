package com.aumnertic.calx.ui

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.lifecycle.viewmodel.compose.viewModel
import com.aumnertic.calx.ui.components.DeferSheet
import com.aumnertic.calx.ui.screens.FlowScreen
import com.aumnertic.calx.ui.screens.HelpDialog
import com.aumnertic.calx.ui.screens.SettingsScreen
import com.aumnertic.calx.ui.screens.TaskEditorSheet
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting

@Composable
fun CalxApp(
    viewModel: CalxViewModel = viewModel(),
    onRequestNotificationPermission: (() -> Unit)? = null,
) {
    val uiState by viewModel.uiState.collectAsState()

    CalxTheme(themeMode = uiState.themeMode) {
        if (uiState.showSettings) {
            BackHandler { viewModel.closeSettings() }
            SettingsScreen(
                uiState = uiState,
                onBack = { viewModel.closeSettings() },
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
            )
        } else {
            FlowScreen(
                uiState = uiState,
                onRefresh = { viewModel.refresh(initial = false) },
                onOpenHelp = { viewModel.openHelp() },
                onOpenCreateTask = { viewModel.openCreateTask() },
                onOpenSettings = { viewModel.openSettings() },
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
                onLoadEarlierDay = { viewModel.loadEarlierDay() },
                onConsumeToast = { viewModel.consumeToast() },
            )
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
