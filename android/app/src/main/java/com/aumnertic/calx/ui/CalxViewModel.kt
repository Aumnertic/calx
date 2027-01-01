package com.aumnertic.calx.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.aumnertic.calx.data.CalxRepository
import com.aumnertic.calx.data.FlowSettings
import com.aumnertic.calx.data.FlowSnapshot
import com.aumnertic.calx.data.LocalSleepLog
import com.aumnertic.calx.data.SleepDetectorStatus
import com.aumnertic.calx.data.SleepSession
import com.aumnertic.calx.data.SleepUpload
import com.aumnertic.calx.data.ThemeMode
import com.aumnertic.calx.data.TodoCreateInput
import com.aumnertic.calx.data.TodoItem
import com.aumnertic.calx.data.TodoUpdateInput
import com.aumnertic.calx.sleep.KeepAliveHelper
import com.aumnertic.calx.sleep.SleepMonitorService
import com.aumnertic.calx.ui.util.CalxFormatting
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

enum class MainTab { FOCUS, TIMELINE, SETTINGS }

data class TaskEditorState(
    val editingTodo: TodoItem? = null,
    val saving: Boolean = false,
    val error: String? = null,
)

data class CalxUiState(
    val activeTab: MainTab = MainTab.FOCUS,
    val flow: FlowSnapshot? = null,
    val pastDays: List<FlowSnapshot> = emptyList(),
    val pendingSleepExternalIds: Set<String> = emptySet(),
    val loadingPastDay: Boolean = false,
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val flowBusy: Boolean = false,
    val connectionError: String? = null,
    val toastMessage: String? = null,
    val serverUrl: String = "",
    val authToken: String = "",
    val themeMode: ThemeMode = ThemeMode.SYSTEM,
    val settings: FlowSettings = FlowSettings(),
    val sleepStatus: SleepDetectorStatus = SleepDetectorStatus(),
    val batteryOptimizationIgnored: Boolean = false,
    val notificationPermissionGranted: Boolean = true,
    val savingSettings: Boolean = false,
    val testingConnection: Boolean = false,
    val connectionTestResult: Pair<Boolean, String>? = null,
    val syncingSleep: Boolean = false,
    val showHelp: Boolean = false,
    val editorState: TaskEditorState? = null,
    val deferTarget: TodoItem? = null,
    val nowMs: Long = System.currentTimeMillis(),
)

class CalxViewModel(application: Application) : AndroidViewModel(application) {

    private val repo = CalxRepository.getInstance(application)
    private var clockOffsetMs: Long = 0L

    private val _uiState = MutableStateFlow(buildInitialState(application))
    val uiState: StateFlow<CalxUiState> = _uiState.asStateFlow()

    private fun buildInitialState(app: Application): CalxUiState {
        val status = repo.getSleepDetectorStatus()
        val cachedFlow = repo.getCachedFlow()
        val (hydratedFlow, pendingIds) = if (cachedFlow != null) {
            applyPendingSleepOverlay(cachedFlow, status.recentLogs)
        } else {
            null to status.recentLogs.filter { !it.synced }.map { it.externalId }.toSet()
        }
        return CalxUiState(
            flow = hydratedFlow,
            pendingSleepExternalIds = pendingIds,
            isLoading = hydratedFlow == null,
            serverUrl = repo.getServerUrl(),
            authToken = repo.getAuthToken(),
            themeMode = repo.getThemeMode(),
            settings = hydratedFlow?.settings ?: repo.getCachedSettings(),
            sleepStatus = status,
            batteryOptimizationIgnored = KeepAliveHelper.isIgnoringBatteryOptimizations(app),
            notificationPermissionGranted = KeepAliveHelper.hasNotificationPermission(app),
        )
    }

    init {
        // Live 1-second timer tick using server-aligned clock offset.
        viewModelScope.launch {
            while (isActive) {
                delay(1000L)
                _uiState.update { it.copy(nowMs = System.currentTimeMillis() + clockOffsetMs) }
            }
        }

        // Periodic background refresh every 30s while app is open.
        viewModelScope.launch {
            refresh(initial = true)
            while (isActive) {
                delay(30_000L)
                if (!_uiState.value.flowBusy) {
                    refresh(initial = false, silent = true)
                }
            }
        }

        // Observe live SleepMonitorService state flows.
        viewModelScope.launch {
            combine(
                SleepMonitorService.isRunning,
                SleepMonitorService.detectorPhase,
                SleepMonitorService.candidateScreenOffAtMs,
            ) { _, _, _ -> repo.getSleepDetectorStatus() }
                .collect { status ->
                    _uiState.update { cur ->
                        val baseFlow = cur.flow
                        val (mergedFlow, pendingIds) = if (baseFlow != null) {
                            applyPendingSleepOverlay(baseFlow, status.recentLogs)
                        } else {
                            null to status.recentLogs.filter { !it.synced }.map { it.externalId }.toSet()
                        }
                        cur.copy(
                            flow = mergedFlow,
                            pastDays = cur.pastDays.map { applyPendingSleepOverlay(it, status.recentLogs).first },
                            pendingSleepExternalIds = pendingIds,
                            sleepStatus = status,
                        )
                    }
                }
        }
    }

    /**
     * Overlays any locally recorded unsynced sleep sessions (`!log.synced`) onto a day's
     * [FlowSnapshot.todaySleep] so overnight airplane-mode sleep appears immediately on the Timeline.
     */
    private fun applyPendingSleepOverlay(
        snapshot: FlowSnapshot,
        localLogs: List<LocalSleepLog>,
    ): Pair<FlowSnapshot, Set<String>> {
        val unsynced = localLogs.filter { !it.synced && it.wakeAtMs > it.sleepStartMs }
        val pendingIds = unsynced.map { it.externalId }.toSet()
        // Strip previously overlaid local-pending entries before re-applying cleanly.
        val serverSleep = snapshot.todaySleep.filterNot { it.id.startsWith("local-pending:") }
        if (unsynced.isEmpty()) {
            return snapshot.copy(todaySleep = serverSleep) to emptySet()
        }

        val (dayStart, dayEnd) = CalxFormatting.dayBoundsMs(snapshot.date, snapshot.timezone)
        val existingExtIds = serverSleep.mapNotNull { it.externalId }.toSet()

        val additions = unsynced.filter { log ->
            val overlapsDay = log.wakeAtMs > dayStart && log.sleepStartMs < dayEnd
            val notDuplicate = log.externalId !in existingExtIds &&
                serverSleep.none { s ->
                    s.sleepStartMs == log.sleepStartMs && s.wakeAtMs == log.wakeAtMs
                }
            overlapsDay && notDuplicate
        }.map { log ->
            SleepSession(
                id = "local-pending:${log.externalId}",
                screenOffAtMs = log.screenOffAtMs,
                sleepStartMs = log.sleepStartMs,
                wakeAtMs = log.wakeAtMs,
                lieInBedMins = log.lieInBedMins,
                dismissedAlarmCount = log.dismissedAlarmCount,
                source = "android_auto",
                externalId = log.externalId,
                createdAtMs = log.recordedAtMs,
                updatedAtMs = log.recordedAtMs,
            )
        }

        if (additions.isEmpty()) {
            return snapshot.copy(todaySleep = serverSleep) to pendingIds
        }
        val combined = (serverSleep + additions).sortedBy { it.sleepStartMs }
        return snapshot.copy(todaySleep = combined) to pendingIds
    }

    fun selectTab(tab: MainTab) {
        val prevTab = _uiState.value.activeTab
        _uiState.update { it.copy(activeTab = tab) }
        if (tab == MainTab.SETTINGS) {
            refreshKeepAliveStatus()
            _uiState.update {
                it.copy(
                    serverUrl = repo.getServerUrl(),
                    authToken = repo.getAuthToken(),
                    connectionTestResult = null,
                )
            }
            viewModelScope.launch {
                runCatching { repo.fetchSettings() }.onSuccess { fetched ->
                    _uiState.update {
                        it.copy(
                            settings = fetched,
                            sleepStatus = repo.getSleepDetectorStatus(),
                        )
                    }
                }
            }
        } else if (prevTab == MainTab.SETTINGS) {
            refresh(initial = false, silent = true)
        }
    }

    fun refreshKeepAliveStatus() {
        val app = getApplication<Application>()
        _uiState.update {
            it.copy(
                batteryOptimizationIgnored = KeepAliveHelper.isIgnoringBatteryOptimizations(app),
                notificationPermissionGranted = KeepAliveHelper.hasNotificationPermission(app),
                sleepStatus = repo.getSleepDetectorStatus(),
            )
        }
    }

    fun onAppResumed() {
        refreshKeepAliveStatus()
        viewModelScope.launch {
            val flushed = runCatching { repo.flushPendingSleepUploads() }.getOrDefault(0)
            if (flushed > 0) {
                _uiState.update {
                    it.copy(
                        sleepStatus = repo.getSleepDetectorStatus(),
                        toastMessage = "已自动同步 $flushed 条离线睡眠记录",
                    )
                }
            }
            refresh(initial = false, silent = true)
        }
    }

    fun refresh(initial: Boolean = false, silent: Boolean = false) {
        viewModelScope.launch {
            if (!silent) {
                _uiState.update {
                    it.copy(
                        isLoading = initial && it.flow == null,
                        isRefreshing = !initial,
                    )
                }
            }
            // Opportunistically flush any pending offline sleep uploads when refreshing.
            runCatching {
                if (repo.preferences.getPendingSleepUploads().isNotEmpty()) {
                    repo.flushPendingSleepUploads()
                }
            }

            val result = runCatching { repo.fetchFlow() }
            val app = getApplication<Application>()
            val status = repo.getSleepDetectorStatus()
            val batteryIgnored = KeepAliveHelper.isIgnoringBatteryOptimizations(app)
            val notifGranted = KeepAliveHelper.hasNotificationPermission(app)

            result.onSuccess { snapshot ->
                clockOffsetMs = snapshot.nowMs - System.currentTimeMillis()
                val (mergedFlow, pendingIds) = applyPendingSleepOverlay(snapshot, status.recentLogs)
                _uiState.update { cur ->
                    cur.copy(
                        flow = mergedFlow,
                        pastDays = cur.pastDays.map { applyPendingSleepOverlay(it, status.recentLogs).first },
                        pendingSleepExternalIds = pendingIds,
                        settings = snapshot.settings,
                        sleepStatus = status,
                        batteryOptimizationIgnored = batteryIgnored,
                        notificationPermissionGranted = notifGranted,
                        isLoading = false,
                        isRefreshing = false,
                        connectionError = null,
                        nowMs = snapshot.nowMs,
                    )
                }
            }.onFailure { err ->
                _uiState.update { cur ->
                    val fallbackFlow = cur.flow ?: repo.getCachedFlow()
                    val (mergedFlow, pendingIds) = if (fallbackFlow != null) {
                        applyPendingSleepOverlay(fallbackFlow, status.recentLogs)
                    } else {
                        null to status.recentLogs.filter { !it.synced }.map { it.externalId }.toSet()
                    }
                    cur.copy(
                        flow = mergedFlow,
                        pendingSleepExternalIds = pendingIds,
                        sleepStatus = status,
                        batteryOptimizationIgnored = batteryIgnored,
                        notificationPermissionGranted = notifGranted,
                        isLoading = false,
                        isRefreshing = false,
                        connectionError = err.message ?: "无法连接到 Calx 服务器",
                    )
                }
            }
        }
    }

    fun loadEarlierDay() {
        val state = _uiState.value
        if (state.loadingPastDay) return
        val baseDate = state.pastDays.minOfOrNull { it.date }
            ?: state.flow?.date
            ?: CalxFormatting.todayDateString()
        val targetDate = CalxFormatting.addDays(baseDate, -1)
        if (state.pastDays.any { it.date == targetDate }) return

        viewModelScope.launch {
            _uiState.update { it.copy(loadingPastDay = true) }
            val result = runCatching { repo.fetchFlow(date = targetDate) }
            result.onSuccess { daySnap ->
                val logs = repo.getSleepDetectorStatus().recentLogs
                val (mergedDay, pendingIds) = applyPendingSleepOverlay(daySnap, logs)
                _uiState.update { cur ->
                    val updated = (cur.pastDays + mergedDay)
                        .distinctBy { it.date }
                        .sortedBy { it.date }
                    cur.copy(
                        pastDays = updated,
                        pendingSleepExternalIds = pendingIds,
                        loadingPastDay = false,
                    )
                }
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        loadingPastDay = false,
                        toastMessage = "加载 $targetDate 失败：${err.message ?: "网络异常"}",
                    )
                }
            }
        }
    }

    fun editFocusSession(
        sessionId: String,
        startedAtMs: Long?,
        endedAtMs: Long?,
        onDone: (String?) -> Unit,
    ) {
        viewModelScope.launch {
            val result = runCatching {
                repo.editFocusSession(id = sessionId, startedAtMs = startedAtMs, endedAtMs = endedAtMs)
                reloadTodayAndPastDays()
            }
            result.onSuccess {
                _uiState.update { it.copy(toastMessage = "时间已更新") }
                onDone(null)
            }.onFailure { err ->
                onDone(err.message ?: "修改时间失败")
            }
        }
    }

    fun editSleepSession(
        sleepId: String,
        sleepStartMs: Long?,
        wakeAtMs: Long?,
        onDone: (String?) -> Unit,
    ) {
        viewModelScope.launch {
            val result = runCatching {
                repo.editSleepSession(id = sleepId, sleepStartMs = sleepStartMs, wakeAtMs = wakeAtMs)
                reloadTodayAndPastDays()
            }
            result.onSuccess {
                _uiState.update { it.copy(toastMessage = "时间已更新") }
                onDone(null)
            }.onFailure { err ->
                onDone(err.message ?: "修改睡眠时间失败")
            }
        }
    }

    private suspend fun reloadTodayAndPastDays() {
        val snapshot = repo.fetchFlow()
        val loadedDates = _uiState.value.pastDays.map { it.date }
        val refreshedPast = loadedDates.mapNotNull { d ->
            runCatching { repo.fetchFlow(date = d) }.getOrNull()
        }
        val status = repo.getSleepDetectorStatus()
        clockOffsetMs = snapshot.nowMs - System.currentTimeMillis()
        val (mergedToday, pendingIds) = applyPendingSleepOverlay(snapshot, status.recentLogs)
        val mergedPast = refreshedPast.map { applyPendingSleepOverlay(it, status.recentLogs).first }
            .sortedBy { it.date }
        _uiState.update {
            it.copy(
                flow = mergedToday,
                pastDays = mergedPast,
                pendingSleepExternalIds = pendingIds,
                settings = snapshot.settings,
                sleepStatus = status,
                connectionError = null,
                nowMs = snapshot.nowMs,
            )
        }
    }

    fun startFocus(todoId: String? = null, eventId: String? = null, label: String? = null) {
        runFlowMutation("已切换专注") {
            repo.startFocus(todoId = todoId, eventId = eventId, label = label)
        }
    }

    fun startRest(durationSecs: Long = 300L) {
        runFlowMutation("开始休息 5 分钟") {
            repo.startRest(durationSecs = durationSecs)
        }
    }

    fun switchToFree() {
        runFlowMutation("已切回自由时间") {
            repo.switchToFree()
        }
    }

    fun completeTodo(todo: TodoItem) {
        runFlowMutation("已完成「${todo.title}」") {
            repo.completeTodo(todo.id, todo.version)
        }
    }

    fun reopenTodo(todo: TodoItem) {
        runFlowMutation("已重新打开「${todo.title}」") {
            repo.reopenTodo(todo.id, todo.version)
        }
    }

    fun deleteTodo(todo: TodoItem) {
        runFlowMutation("已删除「${todo.title}」") {
            repo.deleteTodo(todo.id, todo.version)
        }
    }

    fun markHabitDone(todo: TodoItem, done: Boolean = true) {
        val msg = if (done) "已标记今天做过了" else "已撤销今天做过"
        runFlowMutation(msg) {
            repo.dailyDoneTodo(
                id = todo.id,
                version = todo.version,
                done = done,
                date = _uiState.value.flow?.date,
            )
        }
    }

    fun markHabitSkip(todo: TodoItem, skip: Boolean = true) {
        val msg = if (skip) "已跳过今天" else "已放回今天"
        runFlowMutation(msg) {
            repo.dailySkipTodo(
                id = todo.id,
                version = todo.version,
                skip = skip,
                date = _uiState.value.flow?.date,
            )
        }
    }

    fun deferTodo(todo: TodoItem, untilMs: Long?) {
        val today = _uiState.value.flow?.date ?: CalxFormatting.todayDateString()
        val tz = _uiState.value.flow?.timezone
        val msg = if (untilMs != null) {
            CalxFormatting.deferNote(untilMs, today, tz)
        } else {
            "已放回现在"
        }
        runFlowMutation(msg) {
            repo.deferTodo(id = todo.id, version = todo.version, untilMs = untilMs)
        }
    }

    private fun runFlowMutation(successToast: String, block: suspend () -> Any?) {
        viewModelScope.launch {
            _uiState.update { it.copy(flowBusy = true) }
            val result = runCatching {
                block()
                repo.fetchFlow()
            }
            result.onSuccess { snapshot ->
                clockOffsetMs = snapshot.nowMs - System.currentTimeMillis()
                val status = repo.getSleepDetectorStatus()
                val (mergedFlow, pendingIds) = applyPendingSleepOverlay(snapshot, status.recentLogs)
                _uiState.update {
                    it.copy(
                        flow = mergedFlow,
                        pendingSleepExternalIds = pendingIds,
                        settings = snapshot.settings,
                        flowBusy = false,
                        connectionError = null,
                        toastMessage = successToast,
                        nowMs = snapshot.nowMs,
                    )
                }
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        flowBusy = false,
                        toastMessage = err.message ?: "操作失败，请稍后重试",
                    )
                }
            }
        }
    }

    fun openCreateTask() {
        _uiState.update { it.copy(editorState = TaskEditorState(editingTodo = null)) }
    }

    fun openEditTask(todo: TodoItem) {
        _uiState.update { it.copy(editorState = TaskEditorState(editingTodo = todo)) }
    }

    fun closeTaskEditor() {
        _uiState.update { it.copy(editorState = null) }
    }

    fun saveTask(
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
    ) {
        val trimmedTitle = title.trim()
        if (trimmedTitle.isEmpty()) {
            _uiState.update {
                it.copy(editorState = it.editorState?.copy(error = "请输入标题"))
            }
            return
        }
        viewModelScope.launch {
            _uiState.update {
                it.copy(editorState = it.editorState?.copy(saving = true, error = null))
            }
            val result = runCatching {
                if (editingTodo == null) {
                    repo.createTodo(
                        TodoCreateInput(
                            title = trimmedTitle,
                            notes = notes,
                            important = important,
                            urgent = urgent,
                            size = size,
                            difficulty = difficulty,
                            repeatRule = repeatRule,
                            dueDate = if (dueAtMs == null) dueDate else null,
                            dueAtMs = dueAtMs,
                            deferredUntilMs = deferredUntilMs,
                        )
                    )
                } else {
                    repo.updateTodo(
                        id = editingTodo.id,
                        input = TodoUpdateInput(
                            version = editingTodo.version,
                            title = trimmedTitle,
                            notes = notes,
                            important = important,
                            urgent = urgent,
                            size = size,
                            difficulty = difficulty,
                            repeatRule = repeatRule,
                            clearRepeatRule = repeatRule == null && editingTodo.repeatRule != null,
                            dueDate = if (dueAtMs == null) dueDate else null,
                            clearDueDate = dueDate == null && dueAtMs == null && editingTodo.dueDate != null,
                            dueAtMs = dueAtMs,
                            clearDueAtMs = dueAtMs == null && editingTodo.dueAtMs != null,
                            deferredUntilMs = deferredUntilMs,
                            clearDeferredUntilMs = deferredUntilMs == null && editingTodo.deferredUntilMs != null,
                        )
                    )
                }
                repo.fetchFlow()
            }
            result.onSuccess { snapshot ->
                clockOffsetMs = snapshot.nowMs - System.currentTimeMillis()
                val status = repo.getSleepDetectorStatus()
                val (mergedFlow, pendingIds) = applyPendingSleepOverlay(snapshot, status.recentLogs)
                _uiState.update {
                    it.copy(
                        flow = mergedFlow,
                        pendingSleepExternalIds = pendingIds,
                        editorState = null,
                        toastMessage = if (editingTodo == null) "已添加「$trimmedTitle」" else "已更新「$trimmedTitle」",
                        nowMs = snapshot.nowMs,
                    )
                }
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        editorState = it.editorState?.copy(
                            saving = false,
                            error = err.message ?: "保存失败",
                        )
                    )
                }
            }
        }
    }

    fun openDeferSheet(todo: TodoItem) {
        _uiState.update { it.copy(deferTarget = todo) }
    }

    fun closeDeferSheet() {
        _uiState.update { it.copy(deferTarget = null) }
    }

    fun openHelp() {
        _uiState.update { it.copy(showHelp = true) }
    }

    fun closeHelp() {
        _uiState.update { it.copy(showHelp = false) }
    }

    fun setThemeMode(mode: ThemeMode) {
        repo.setThemeMode(mode)
        _uiState.update { it.copy(themeMode = mode) }
    }

    fun saveConnection(url: String, token: String) {
        val cleanUrl = url.trim().trimEnd('/')
        val cleanToken = token.trim()
        repo.setServerUrl(cleanUrl)
        repo.setAuthToken(cleanToken)
        _uiState.update {
            it.copy(
                serverUrl = cleanUrl,
                authToken = cleanToken,
                toastMessage = "已保存服务器连接配置",
            )
        }
        refresh(initial = false, silent = false)
    }

    fun testConnection(url: String, token: String) {
        val cleanUrl = url.trim().trimEnd('/')
        val cleanToken = token.trim()
        viewModelScope.launch {
            _uiState.update { it.copy(testingConnection = true, connectionTestResult = null) }
            val result = repo.testConnection(serverUrl = cleanUrl, authToken = cleanToken)
            result.onSuccess { settings ->
                repo.setServerUrl(cleanUrl)
                repo.setAuthToken(cleanToken)
                _uiState.update {
                    it.copy(
                        serverUrl = cleanUrl,
                        authToken = cleanToken,
                        settings = settings,
                        testingConnection = false,
                        connectionError = null,
                        connectionTestResult = true to "连接成功，已同步设置",
                    )
                }
                refresh(initial = false, silent = true)
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        testingConnection = false,
                        connectionTestResult = false to (err.message ?: "连接失败"),
                    )
                }
            }
        }
    }

    fun saveAutomationSettings(updated: FlowSettings) {
        viewModelScope.launch {
            _uiState.update { it.copy(savingSettings = true) }
            val result = runCatching { repo.saveSettings(updated) }
            result.onSuccess { saved ->
                _uiState.update {
                    it.copy(
                        settings = saved,
                        sleepStatus = repo.getSleepDetectorStatus(),
                        savingSettings = false,
                        toastMessage = "已保存自动化设置",
                    )
                }
                refresh(initial = false, silent = true)
            }.onFailure { err ->
                _uiState.update {
                    it.copy(
                        savingSettings = false,
                        toastMessage = "保存失败：${err.message ?: "网络异常"}",
                    )
                }
            }
        }
    }

    fun toggleSleepService(enabled: Boolean) {
        val ctx = getApplication<Application>()
        if (enabled) {
            SleepMonitorService.start(ctx)
        } else {
            SleepMonitorService.stop(ctx)
        }
        _uiState.update {
            it.copy(
                sleepStatus = repo.getSleepDetectorStatus(),
                toastMessage = if (enabled) "已开启后台睡眠监测" else "已停止后台睡眠监测",
            )
        }
    }

    fun syncSleepNow() {
        val ctx = getApplication<Application>()
        viewModelScope.launch {
            _uiState.update { it.copy(syncingSleep = true) }
            SleepMonitorService.triggerSyncNow(ctx)
            val synced = runCatching { repo.flushPendingSleepUploads() }.getOrDefault(0)
            _uiState.update {
                it.copy(
                    syncingSleep = false,
                    sleepStatus = repo.getSleepDetectorStatus(),
                    toastMessage = if (synced > 0) "已同步 $synced 条睡眠记录" else "已完成同步检查",
                )
            }
            refresh(initial = false, silent = true)
        }
    }

    /** Records a realistic manual test sleep entry to verify POST /v1/sleep & timeline rendering. */
    fun recordTestSleep() {
        viewModelScope.launch {
            _uiState.update { it.copy(syncingSleep = true) }
            val settings = _uiState.value.settings
            val tz = _uiState.value.flow?.timezone
            val today = _uiState.value.flow?.date ?: CalxFormatting.todayDateString(tz)
            val yesterday = CalxFormatting.addDays(today, -1)
            val bedHhmm = CalxFormatting.fmtMinutesOfDay(settings.expectedBedtimeMin)
            val screenOffMs = CalxFormatting.localDateTimeToMs(yesterday, bedHhmm, tz)
                ?: (System.currentTimeMillis() - 8 * 3_600_000L)
            val lieMs = settings.lieInBedMins * 60_000L
            val sleepStartMs = screenOffMs + lieMs
            val wakeAtMs = sleepStartMs + (7 * 60 + 25) * 60_000L

            val upload = SleepUpload(
                screenOffAtMs = screenOffMs,
                sleepStartMs = sleepStartMs,
                wakeAtMs = wakeAtMs,
                lieInBedMins = settings.lieInBedMins,
                dismissedAlarmCount = 1,
                source = "android_manual_test",
                externalId = "android-test-sleep-$yesterday",
            )
            val res = repo.recordSleep(upload)
            val status = repo.getSleepDetectorStatus()
            _uiState.update { cur ->
                val baseFlow = cur.flow
                val (mergedFlow, pendingIds) = if (baseFlow != null) {
                    applyPendingSleepOverlay(baseFlow, status.recentLogs)
                } else {
                    null to status.recentLogs.filter { !it.synced }.map { it.externalId }.toSet()
                }
                cur.copy(
                    flow = mergedFlow,
                    pendingSleepExternalIds = pendingIds,
                    syncingSleep = false,
                    sleepStatus = status,
                    toastMessage = if (res.isSuccess) {
                        "已上传测试睡眠记录（${CalxFormatting.hhmm(sleepStartMs, tz)}–${CalxFormatting.hhmm(wakeAtMs, tz)}）"
                    } else {
                        "已本地缓存，联网后自动同步（${CalxFormatting.hhmm(sleepStartMs, tz)}–${CalxFormatting.hhmm(wakeAtMs, tz)}）"
                    },
                )
            }
            if (res.isSuccess) refresh(initial = false, silent = true)
        }
    }

    fun consumeToast() {
        _uiState.update { it.copy(toastMessage = null) }
    }
}
