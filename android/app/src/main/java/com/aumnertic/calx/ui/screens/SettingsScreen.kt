package com.aumnertic.calx.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.AirplanemodeActive
import androidx.compose.material.icons.rounded.Bedtime
import androidx.compose.material.icons.rounded.CheckCircle
import androidx.compose.material.icons.rounded.CloudDone
import androidx.compose.material.icons.rounded.ErrorOutline
import androidx.compose.material.icons.rounded.OpenInNew
import androidx.compose.material.icons.rounded.Sync
import androidx.compose.material.icons.rounded.Visibility
import androidx.compose.material.icons.rounded.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.data.FlowSettings
import com.aumnertic.calx.data.LocalSleepLog
import com.aumnertic.calx.data.ThemeMode
import com.aumnertic.calx.sleep.KeepAliveHelper
import com.aumnertic.calx.ui.CalxUiState
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.theme.TabularLabelStyle
import com.aumnertic.calx.ui.util.CalxFormatting

@Composable
fun SettingsScreen(
    uiState: CalxUiState,
    onSaveConnection: (String, String) -> Unit,
    onTestConnection: (String, String) -> Unit,
    onSaveAutomation: (FlowSettings) -> Unit,
    onThemeChange: (ThemeMode) -> Unit,
    onToggleSleepService: (Boolean) -> Unit,
    onSyncSleepNow: () -> Unit,
    onRecordTestSleep: () -> Unit,
    onRequestNotificationPermission: () -> Unit,
    onRequestBatteryWhitelist: () -> Unit,
    onOpenAutoStartSettings: () -> Unit,
) {
    val p = CalxTheme.palette
    val tz = uiState.flow?.timezone
    val manufacturerName = remember { KeepAliveHelper.manufacturerLabel() }

    // Connection fields
    var urlInput by remember(uiState.serverUrl) { mutableStateOf(uiState.serverUrl) }
    var tokenInput by remember(uiState.authToken) { mutableStateOf(uiState.authToken) }
    var showToken by remember { mutableStateOf(false) }

    // Automation settings fields synced from uiState.settings
    var autoUrgentEnabled by remember { mutableStateOf(uiState.settings.autoUrgentEnabled) }
    var shortHours by remember { mutableStateOf((uiState.settings.autoUrgentShortMins / 60).toString()) }
    var mediumHours by remember { mutableStateOf((uiState.settings.autoUrgentMediumMins / 60).toString()) }
    var longHours by remember { mutableStateOf((uiState.settings.autoUrgentLongMins / 60).toString()) }

    var autoSleepEnabled by remember { mutableStateOf(uiState.settings.autoSleepEnabled) }
    var bedtimeInput by remember { mutableStateOf(CalxFormatting.fmtMinutesOfDay(uiState.settings.expectedBedtimeMin)) }
    var lieInBedInput by remember { mutableStateOf(uiState.settings.lieInBedMins.toString()) }
    var minScreenOffInput by remember { mutableStateOf(uiState.settings.minSleepScreenOffMins.toString()) }
    var snoozeFilterInput by remember { mutableStateOf(uiState.settings.alarmSnoozeFilterMins.toString()) }
    var validationError by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(uiState.settings) {
        val s = uiState.settings
        autoUrgentEnabled = s.autoUrgentEnabled
        shortHours = (s.autoUrgentShortMins / 60).toString()
        mediumHours = (s.autoUrgentMediumMins / 60).toString()
        longHours = (s.autoUrgentLongMins / 60).toString()
        autoSleepEnabled = s.autoSleepEnabled
        bedtimeInput = CalxFormatting.fmtMinutesOfDay(s.expectedBedtimeMin)
        lieInBedInput = s.lieInBedMins.toString()
        minScreenOffInput = s.minSleepScreenOffMins.toString()
        snoozeFilterInput = s.alarmSnoozeFilterMins.toString()
    }

    val fieldColors = OutlinedTextFieldDefaults.colors(
        focusedBorderColor = p.accent,
        unfocusedBorderColor = p.border,
        focusedTextColor = p.title,
        unfocusedTextColor = p.ink,
        focusedLabelColor = p.accent,
        unfocusedLabelColor = p.muted,
    )

    val switchColors = SwitchDefaults.colors(
        checkedThumbColor = p.accentInk,
        checkedTrackColor = p.accent,
        uncheckedThumbColor = p.muted,
        uncheckedTrackColor = p.inset,
        uncheckedBorderColor = p.border,
    )

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.paper)
            .statusBarsPadding(),
    ) {
        // Bottom-tab Top Bar (clean title, no back arrow needed)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "设置",
                color = p.title,
                fontSize = 19.sp,
                fontWeight = FontWeight.SemiBold,
            )
        }
        HorizontalDivider(color = p.edge)

        Column(
            modifier = Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            // 1. Server Connection Card
            SettingsCard(title = "服务器连接", subtitle = "连接自托管的 Calx 3.0 后端服务") {
                OutlinedTextField(
                    value = urlInput,
                    onValueChange = { urlInput = it },
                    label = { Text("服务器地址") },
                    placeholder = { Text("http://192.168.1.10:8080", color = p.dim) },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                    colors = fieldColors,
                )
                OutlinedTextField(
                    value = tokenInput,
                    onValueChange = { tokenInput = it },
                    label = { Text("Bearer Token（人类密钥）") },
                    singleLine = true,
                    visualTransformation = if (showToken) VisualTransformation.None else PasswordVisualTransformation(),
                    trailingIcon = {
                        IconButton(onClick = { showToken = !showToken }) {
                            Icon(
                                imageVector = if (showToken) Icons.Rounded.VisibilityOff else Icons.Rounded.Visibility,
                                contentDescription = "显示或隐藏密钥",
                                tint = p.muted,
                            )
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                    colors = fieldColors,
                )

                val testRes = uiState.connectionTestResult
                if (testRes != null) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(if (testRes.first) p.workSoft else p.dangerSoft)
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            imageVector = if (testRes.first) Icons.Rounded.CheckCircle else Icons.Rounded.ErrorOutline,
                            contentDescription = null,
                            tint = if (testRes.first) p.work else p.over,
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(Modifier.width(7.dp))
                        Text(
                            text = testRes.second,
                            color = if (testRes.first) p.work else p.over,
                            fontSize = 12.5.sp,
                        )
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedButton(
                        onClick = { onTestConnection(urlInput, tokenInput) },
                        enabled = !uiState.testingConnection && urlInput.isNotBlank(),
                        modifier = Modifier.weight(1f),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        if (uiState.testingConnection) {
                            CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp, color = p.accent)
                            Spacer(Modifier.width(6.dp))
                        }
                        Text("测试连接", color = p.title, fontSize = 13.sp)
                    }
                    Button(
                        onClick = { onSaveConnection(urlInput, tokenInput) },
                        enabled = urlInput.isNotBlank(),
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.buttonColors(containerColor = p.accent, contentColor = p.accentInk),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        Text("保存连接", fontSize = 13.sp)
                    }
                }
            }

            // 2. Auto-Urgency Card
            SettingsCard(
                title = "临近截止自动加急",
                subtitle = "按耗时量级在排序时动态提升紧急权重，绝不改写手动紧急标记。",
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text("启用自动加急", color = p.title, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                        Text(
                            text = if (autoUrgentEnabled) "临近截止的事项会自动排到前列" else "仅按手动紧急标记排序",
                            color = p.muted,
                            fontSize = 12.sp,
                        )
                    }
                    Switch(
                        checked = autoUrgentEnabled,
                        onCheckedChange = { autoUrgentEnabled = it },
                        colors = switchColors,
                    )
                }

                if (autoUrgentEnabled) {
                    LeadHoursField(
                        label = "分钟级提前加急（小时）",
                        value = shortHours,
                        onChange = { shortHours = it.filter(Char::isDigit) },
                        fieldColors = fieldColors,
                    )
                    LeadHoursField(
                        label = "小时级提前加急（小时）",
                        value = mediumHours,
                        onChange = { mediumHours = it.filter(Char::isDigit) },
                        fieldColors = fieldColors,
                    )
                    LeadHoursField(
                        label = "天级提前加急（小时）",
                        value = longHours,
                        onChange = { longHours = it.filter(Char::isDigit) },
                        fieldColors = fieldColors,
                    )
                }
            }

            // 3. Auto-Sleep Settings Card
            SettingsCard(
                title = "自动记录睡眠",
                subtitle = "睡眠时长 = 总息屏时长 - 躺床时间；自动过滤期望睡觉前后的正常息屏及闹钟回笼觉。",
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text("启用自动记录睡眠", color = p.title, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                        Text("同步到 Web 端与时间线睡眠块", color = p.muted, fontSize = 12.sp)
                    }
                    Switch(
                        checked = autoSleepEnabled,
                        onCheckedChange = { autoSleepEnabled = it },
                        colors = switchColors,
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedTextField(
                        value = bedtimeInput,
                        onValueChange = { bedtimeInput = it },
                        label = { Text("期望睡觉时间", fontSize = 11.sp) },
                        placeholder = { Text("23:00", color = p.dim) },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                    OutlinedTextField(
                        value = lieInBedInput,
                        onValueChange = { lieInBedInput = it.filter(Char::isDigit) },
                        label = { Text("躺床入睡（分钟）", fontSize = 11.sp) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedTextField(
                        value = minScreenOffInput,
                        onValueChange = { minScreenOffInput = it.filter(Char::isDigit) },
                        label = { Text("最短息屏（分钟）", fontSize = 11.sp) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                    OutlinedTextField(
                        value = snoozeFilterInput,
                        onValueChange = { snoozeFilterInput = it.filter(Char::isDigit) },
                        label = { Text("回笼觉过滤（分钟）", fontSize = 11.sp) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        modifier = Modifier.weight(1f),
                        colors = fieldColors,
                    )
                }

                validationError?.let { err ->
                    Text(
                        text = err,
                        color = p.over,
                        fontSize = 12.sp,
                    )
                }

                Button(
                    onClick = {
                        val sH = shortHours.toIntOrNull()
                        val mH = mediumHours.toIntOrNull()
                        val lH = longHours.toIntOrNull()
                        val bedMin = CalxFormatting.parseMinutesOfDay(bedtimeInput)
                        val lie = lieInBedInput.toIntOrNull()
                        val minOff = minScreenOffInput.toIntOrNull()
                        val snooze = snoozeFilterInput.toIntOrNull()

                        when {
                            sH == null || sH !in 1..720 -> validationError = "分钟级加急提前时间需在 1–720 小时之间"
                            mH == null || mH !in 1..720 -> validationError = "小时级加急提前时间需在 1–720 小时之间"
                            lH == null || lH !in 1..720 -> validationError = "天级加急提前时间需在 1–720 小时之间"
                            bedMin == null -> validationError = "期望睡觉时间格式需为 HH:MM（如 23:00）"
                            lie == null || lie !in 0..120 -> validationError = "躺床入睡时长需在 0–120 分钟之间"
                            minOff == null || minOff !in 15..720 -> validationError = "最短息屏时长需在 15–720 分钟之间"
                            snooze == null || snooze !in 0..120 -> validationError = "回笼觉过滤窗口需在 0–120 分钟之间"
                            else -> {
                                validationError = null
                                onSaveAutomation(
                                    uiState.settings.copy(
                                        autoUrgentEnabled = autoUrgentEnabled,
                                        autoUrgentShortMins = sH * 60,
                                        autoUrgentMediumMins = mH * 60,
                                        autoUrgentLongMins = lH * 60,
                                        autoSleepEnabled = autoSleepEnabled,
                                        expectedBedtimeMin = bedMin,
                                        lieInBedMins = lie,
                                        minSleepScreenOffMins = minOff,
                                        alarmSnoozeFilterMins = snooze,
                                    )
                                )
                            }
                        }
                    },
                    enabled = !uiState.savingSettings,
                    modifier = Modifier.fillMaxWidth(),
                    colors = ButtonDefaults.buttonColors(containerColor = p.accent, contentColor = p.accentInk),
                    shape = RoundedCornerShape(10.dp),
                ) {
                    if (uiState.savingSettings) {
                        CircularProgressIndicator(modifier = Modifier.size(15.dp), strokeWidth = 2.dp, color = p.accentInk)
                        Spacer(Modifier.width(6.dp))
                    }
                    Text("保存自动化设置", fontSize = 14.sp)
                }
            }

            // 4. Keep-Alive & Anti-Kill Protection Card
            SettingsCard(
                title = "后台保活与防误杀",
                subtitle = "开启以下保护后，系统不会在夜间清理睡眠监测进程，且断网状态也能完整记录。",
            ) {
                KeepAliveStatusRow(
                    title = "通知栏保活权限",
                    subtitle = "常驻静默通知确保前台服务稳定存活",
                    granted = uiState.notificationPermissionGranted,
                    grantedText = "已开启",
                    actionText = "去开启",
                    onAction = onRequestNotificationPermission,
                )
                HorizontalDivider(color = p.edge)
                KeepAliveStatusRow(
                    title = "电池优化白名单（免杀）",
                    subtitle = "避免系统省电策略在深夜终止息屏监听",
                    granted = uiState.batteryOptimizationIgnored,
                    grantedText = "已加入",
                    actionText = "一键开启",
                    onAction = onRequestBatteryWhitelist,
                )
                HorizontalDivider(color = p.edge)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 2.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "厂商后台/自启动保护（$manufacturerName）",
                            color = p.title,
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                        )
                        Text(
                            text = "建议允许自启动并设为「无限制」后台运行",
                            color = p.muted,
                            fontSize = 11.5.sp,
                        )
                    }
                    Spacer(Modifier.width(10.dp))
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(8.dp))
                            .background(p.inset)
                            .border(1.dp, p.border, RoundedCornerShape(8.dp))
                            .clickable(onClick = onOpenAutoStartSettings)
                            .padding(horizontal = 10.dp, vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("前往设置", color = p.title, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                        Spacer(Modifier.width(4.dp))
                        Icon(Icons.Rounded.OpenInNew, null, tint = p.muted, modifier = Modifier.size(13.dp))
                    }
                }

                // Airplane mode resilience note
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(p.inset)
                        .border(1.dp, p.edge, RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.Top,
                ) {
                    Icon(
                        imageVector = Icons.Rounded.AirplanemodeActive,
                        contentDescription = null,
                        tint = p.sleep,
                        modifier = Modifier
                            .padding(top = 2.dp)
                            .size(15.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = "夜间开启飞行模式时，睡眠会在本地完整记录并暂存；次日联网后自动静默同步，绝不丢失。",
                        color = p.body,
                        fontSize = 12.sp,
                        lineHeight = 18.sp,
                    )
                }
            }

            // 5. Live Foreground Sleep Monitor Service & Recent Logs Card
            val sleepStatus = uiState.sleepStatus
            SettingsCard(
                title = "手机后台睡眠监测",
                subtitle = "以极低功耗的前台服务监听夜间息屏、亮屏、解锁与闹钟状态。",
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.weight(1f)) {
                        Box(
                            modifier = Modifier
                                .size(9.dp)
                                .clip(CircleShape)
                                .background(if (sleepStatus.serviceRunning) p.sleep else p.dim),
                        )
                        Spacer(Modifier.width(9.dp))
                        Column {
                            Text(
                                text = if (sleepStatus.serviceRunning) "后台监测运行中" else "后台监测未启动",
                                color = p.title,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                            )
                            val phaseLabel = when (sleepStatus.phase) {
                                "SLEEPING" -> "状态：监测到夜间息屏"
                                "PENDING_WAKE" -> "状态：醒来确认中（防闹钟回笼觉）"
                                "VERIFYING_BACK_TO_SLEEP" -> "状态：确认回笼觉中"
                                else -> "状态：静默待命"
                            }
                            val pendingText = if (sleepStatus.pendingSyncCount > 0) " · 待同步 ${sleepStatus.pendingSyncCount} 条" else ""
                            Text(
                                text = "$phaseLabel$pendingText",
                                color = p.muted,
                                fontSize = 12.sp,
                            )
                        }
                    }
                    Switch(
                        checked = sleepStatus.serviceRunning,
                        onCheckedChange = onToggleSleepService,
                        colors = switchColors,
                    )
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    OutlinedButton(
                        onClick = onSyncSleepNow,
                        enabled = !uiState.syncingSleep,
                        modifier = Modifier.weight(1f),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        Icon(Icons.Rounded.Sync, null, tint = p.ink, modifier = Modifier.size(15.dp))
                        Spacer(Modifier.width(5.dp))
                        Text("立即同步", color = p.title, fontSize = 12.5.sp)
                    }
                    OutlinedButton(
                        onClick = onRecordTestSleep,
                        enabled = !uiState.syncingSleep,
                        modifier = Modifier.weight(1f),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        Icon(Icons.Rounded.Bedtime, null, tint = p.sleep, modifier = Modifier.size(15.dp))
                        Spacer(Modifier.width(5.dp))
                        Text("测试上传睡眠", color = p.title, fontSize = 12.5.sp)
                    }
                }

                // Recent detected sleep logs list
                HorizontalDivider(color = p.edge)
                Text(
                    text = "最近检测到的睡眠记录",
                    color = p.muted,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                )
                if (sleepStatus.recentLogs.isEmpty()) {
                    Text(
                        text = "暂无本地检测记录，夜间息屏或点击上方「测试上传睡眠」后将显示在此处。",
                        color = p.dim,
                        fontSize = 12.sp,
                        lineHeight = 18.sp,
                    )
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        sleepStatus.recentLogs.take(6).forEach { log ->
                            RecentSleepLogRow(log = log, tzId = tz)
                        }
                    }
                }
            }

            // 6. Theme Mode Selector Card
            SettingsCard(title = "外观主题", subtitle = "遵循 Calx 静谧编辑室暗纸与暖白配色") {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(11.dp))
                        .background(p.inset)
                        .border(1.dp, p.edge, RoundedCornerShape(11.dp))
                        .padding(4.dp),
                    horizontalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    val modes = listOf(
                        ThemeMode.SYSTEM to "跟随系统",
                        ThemeMode.DARK to "暗色",
                        ThemeMode.LIGHT to "亮色",
                    )
                    modes.forEach { (mode, label) ->
                        val selected = uiState.themeMode == mode
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(8.dp))
                                .background(if (selected) p.page else p.inset)
                                .then(
                                    if (selected) Modifier.border(1.dp, p.border, RoundedCornerShape(8.dp))
                                    else Modifier
                                )
                                .clickable { onThemeChange(mode) }
                                .padding(vertical = 9.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = label,
                                color = if (selected) p.title else p.muted,
                                fontSize = 13.sp,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                            )
                        }
                    }
                }
            }

            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun KeepAliveStatusRow(
    title: String,
    subtitle: String,
    granted: Boolean,
    grantedText: String,
    actionText: String,
    onAction: () -> Unit,
) {
    val p = CalxTheme.palette
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 2.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                color = p.title,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Medium,
            )
            Text(
                text = subtitle,
                color = p.muted,
                fontSize = 11.5.sp,
            )
        }
        Spacer(Modifier.width(10.dp))
        if (granted) {
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .background(p.workSoft)
                    .padding(horizontal = 9.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(Icons.Rounded.CheckCircle, null, tint = p.work, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(4.dp))
                Text(grantedText, color = p.work, fontSize = 12.sp, fontWeight = FontWeight.Medium)
            }
        } else {
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .background(p.warnSoft)
                    .border(1.dp, p.due.copy(alpha = 0.45f), RoundedCornerShape(8.dp))
                    .clickable(onClick = onAction)
                    .padding(horizontal = 10.dp, vertical = 6.dp),
            ) {
                Text(actionText, color = p.due, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            }
        }
    }
}

@Composable
private fun SettingsCard(
    title: String,
    subtitle: String,
    content: @Composable () -> Unit,
) {
    val p = CalxTheme.palette
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(14.dp))
            .background(p.page)
            .border(1.dp, p.edge, RoundedCornerShape(14.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(
                text = title,
                color = p.title,
                fontSize = 15.5.sp,
                fontWeight = FontWeight.SemiBold,
            )
            Text(
                text = subtitle,
                color = p.muted,
                fontSize = 12.sp,
                lineHeight = 17.sp,
            )
        }
        content()
    }
}

@Composable
private fun LeadHoursField(
    label: String,
    value: String,
    onChange: (String) -> Unit,
    fieldColors: androidx.compose.material3.TextFieldColors,
) {
    val p = CalxTheme.palette
    val mins = (value.toIntOrNull() ?: 0) * 60
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        OutlinedTextField(
            value = value,
            onValueChange = onChange,
            label = { Text(label, fontSize = 11.sp) },
            singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            modifier = Modifier.weight(1f),
            colors = fieldColors,
        )
        Text(
            text = if (mins > 0) CalxFormatting.fmtHoursHint(mins) else "—",
            style = TabularLabelStyle,
            color = p.muted,
            modifier = Modifier.width(96.dp),
        )
    }
}

@Composable
private fun RecentSleepLogRow(
    log: LocalSleepLog,
    tzId: String?,
) {
    val p = CalxTheme.palette
    val dateLabel = CalxFormatting.localDateString(log.wakeAtMs, tzId)
    val span = "${CalxFormatting.hhmm(log.sleepStartMs, tzId)}–${CalxFormatting.hhmm(log.wakeAtMs, tzId)}"
    val duration = CalxFormatting.fmtSpan(log.durationMins.toDouble())
    val alarmText = if (log.dismissedAlarmCount > 0) " · 过滤 ${log.dismissedAlarmCount} 次闹钟" else ""

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(p.inset)
            .border(1.dp, p.edge, RoundedCornerShape(10.dp))
            .padding(horizontal = 12.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Rounded.Bedtime, null, tint = p.sleep, modifier = Modifier.size(14.dp))
                Spacer(Modifier.width(6.dp))
                Text(
                    text = "$dateLabel · $duration",
                    color = p.title,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                )
            }
            Text(
                text = "$span（躺床 ${log.lieInBedMins} 分钟$alarmText）",
                style = TabularLabelStyle,
                color = p.muted,
                fontSize = 11.5.sp,
                modifier = Modifier.padding(top = 2.dp),
            )
            if (!log.synced && !log.lastError.isNullOrBlank()) {
                Text(
                    text = log.lastError,
                    color = p.over,
                    fontSize = 11.sp,
                    modifier = Modifier.padding(top = 2.dp),
                )
            }
        }
        Spacer(Modifier.width(8.dp))
        Row(
            modifier = Modifier
                .clip(RoundedCornerShape(6.dp))
                .background(if (log.synced) p.workSoft else p.warnSoft)
                .padding(horizontal = 7.dp, vertical = 3.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (log.synced) {
                Icon(Icons.Rounded.CloudDone, null, tint = p.work, modifier = Modifier.size(12.dp))
                Spacer(Modifier.width(4.dp))
            }
            Text(
                text = if (log.synced) "已同步" else "待同步",
                color = if (log.synced) p.work else p.due,
                fontSize = 11.sp,
            )
        }
    }
}
