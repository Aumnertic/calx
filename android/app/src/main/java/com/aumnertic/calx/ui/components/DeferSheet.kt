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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CalendarToday
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.Info
import androidx.compose.material.icons.rounded.Replay
import androidx.compose.material.icons.rounded.Schedule
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting
import kotlin.math.ceil

data class DeferPreset(
    val label: String,
    val hint: String,
    val targetMs: Long,
    val warning: String?,
)

fun buildDeferPresets(
    flowDate: String,
    nowMs: Long,
    tzId: String?,
    dueDate: String?,
    dueAtMs: Long?,
): List<DeferPreset> {
    val out = mutableListOf<DeferPreset>()
    val localMinute = CalxFormatting.localMinuteOfDay(nowMs, tzId)

    // 1. +1 hour (rounded up to whole minute)
    val in1h = (ceil((nowMs + 3_600_000.0) / 60_000.0).toLong()) * 60_000L
    out += DeferPreset(
        label = "1 小时后",
        hint = CalxFormatting.hhmm(in1h, tzId),
        targetMs = in1h,
        warning = CalxFormatting.deferPastDdlWarning(in1h, dueDate, dueAtMs, flowDate, tzId),
    )

    // 2. Tonight 19:00 (only before 18:00)
    if (localMinute < 18 * 60) {
        val tonight = CalxFormatting.localDateTimeToMs(flowDate, "19:00", tzId)
        if (tonight != null && tonight > nowMs + 15 * 60_000L) {
            out += DeferPreset(
                label = "今晚",
                hint = "19:00",
                targetMs = tonight,
                warning = CalxFormatting.deferPastDdlWarning(tonight, dueDate, dueAtMs, flowDate, tzId),
            )
        }
    }

    // 3. Tomorrow 09:00
    val tomorrowDate = CalxFormatting.addDays(flowDate, 1)
    val tomorrowMs = CalxFormatting.localDateTimeToMs(tomorrowDate, "09:00", tzId)
    if (tomorrowMs != null && tomorrowMs > nowMs) {
        out += DeferPreset(
            label = "明天",
            hint = "${CalxFormatting.relativeWeekdayLabel(tomorrowDate, flowDate)} 09:00",
            targetMs = tomorrowMs,
            warning = CalxFormatting.deferPastDdlWarning(tomorrowMs, dueDate, dueAtMs, flowDate, tzId),
        )
    }

    // 4. Weekend (Sat 09:00) if Mon-Thu, else Next Monday 09:00
    val wd = CalxFormatting.weekdayIndexZeroBased(flowDate) // 0=Mon..6=Sun
    if (wd <= 3) {
        val satDate = CalxFormatting.addDays(flowDate, (5 - wd).toLong())
        val satMs = CalxFormatting.localDateTimeToMs(satDate, "09:00", tzId)
        if (satMs != null && satMs > nowMs) {
            out += DeferPreset(
                label = "本周末",
                hint = "${satDate.substring(5).replace('-', '/')} 09:00",
                targetMs = satMs,
                warning = CalxFormatting.deferPastDdlWarning(satMs, dueDate, dueAtMs, flowDate, tzId),
            )
        }
    } else {
        val nextMonDate = CalxFormatting.addDays(flowDate, (7 - wd).toLong())
        val nextMonMs = CalxFormatting.localDateTimeToMs(nextMonDate, "09:00", tzId)
        if (nextMonMs != null && nextMonMs > nowMs) {
            out += DeferPreset(
                label = "下周一",
                hint = "${nextMonDate.substring(5).replace('-', '/')} 09:00",
                targetMs = nextMonMs,
                warning = CalxFormatting.deferPastDdlWarning(nextMonMs, dueDate, dueAtMs, flowDate, tzId),
            )
        }
    }

    // 5. In 3 days 09:00
    val plus3Date = CalxFormatting.addDays(flowDate, 3)
    val plus3Ms = CalxFormatting.localDateTimeToMs(plus3Date, "09:00", tzId)
    if (plus3Ms != null && plus3Ms > nowMs) {
        out += DeferPreset(
            label = "3 天后",
            hint = "${CalxFormatting.relativeWeekdayLabel(plus3Date, flowDate)} 09:00",
            targetMs = plus3Ms,
            warning = CalxFormatting.deferPastDdlWarning(plus3Ms, dueDate, dueAtMs, flowDate, tzId),
        )
    }

    return out
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DeferSheet(
    taskTitle: String,
    dueDate: String?,
    dueAtMs: Long?,
    deferredUntilMs: Long?,
    flowDate: String,
    nowMs: Long,
    tzId: String?,
    onSelect: (Long?) -> Unit,
    onDismiss: () -> Unit,
) {
    val p = CalxTheme.palette
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    val presets = remember(flowDate, nowMs / 60_000L, tzId, dueDate, dueAtMs) {
        buildDeferPresets(flowDate, nowMs, tzId, dueDate, dueAtMs)
    }

    val defaultDate = remember(deferredUntilMs, flowDate, tzId) {
        if (deferredUntilMs != null && deferredUntilMs > nowMs) {
            CalxFormatting.localDateString(deferredUntilMs, tzId)
        } else {
            CalxFormatting.addDays(flowDate, 1)
        }
    }
    val defaultTime = remember(deferredUntilMs, tzId) {
        if (deferredUntilMs != null && deferredUntilMs > nowMs) {
            CalxFormatting.hhmm(deferredUntilMs, tzId)
        } else {
            "09:00"
        }
    }

    var showCustom by remember { mutableStateOf(false) }
    var customDate by remember { mutableStateOf(defaultDate) }
    var customTime by remember { mutableStateOf(defaultTime) }
    var pendingConfirmTarget by remember { mutableStateOf<Pair<Long, String>?>(null) }

    val customParsedMs = remember(customDate, customTime, tzId) {
        CalxFormatting.localDateTimeToMs(customDate, customTime, tzId)
    }
    val customWarning = remember(customParsedMs, dueDate, dueAtMs, flowDate, tzId) {
        CalxFormatting.deferPastDdlWarning(customParsedMs, dueDate, dueAtMs, flowDate, tzId)
    }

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
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "推迟到",
                        color = p.title,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(
                        text = taskTitle,
                        color = p.muted,
                        fontSize = 12.sp,
                        maxLines = 1,
                    )
                }
                IconButton(onClick = onDismiss) {
                    Icon(Icons.Rounded.Close, contentDescription = "关闭", tint = p.muted)
                }
            }

            if (dueDate != null || dueAtMs != null) {
                val ddlText = if (dueAtMs != null) {
                    "${CalxFormatting.localDateString(dueAtMs, tzId)} ${CalxFormatting.hhmm(dueAtMs, tzId)}"
                } else {
                    dueDate ?: ""
                }
                Text(
                    text = "当前截止：$ddlText（推迟不会改动真实截止日期）",
                    color = p.muted,
                    fontSize = 12.sp,
                    modifier = Modifier.padding(top = 4.dp, bottom = 10.dp),
                )
            } else {
                Spacer(Modifier.height(10.dp))
            }

            // Gentle confirmation banner when user picks a time past DDL
            val confirm = pendingConfirmTarget
            if (confirm != null) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(bottom = 12.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .background(p.warnSoft)
                        .border(1.dp, p.due.copy(alpha = 0.45f), RoundedCornerShape(12.dp))
                        .padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(verticalAlignment = Alignment.Top) {
                        Icon(
                            imageVector = Icons.Rounded.Info,
                            contentDescription = null,
                            tint = p.due,
                            modifier = Modifier
                                .padding(top = 2.dp)
                                .size(16.dp),
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = confirm.second,
                            color = p.title,
                            fontSize = 13.sp,
                            lineHeight = 19.sp,
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                    ) {
                        OutlinedButton(
                            onClick = { pendingConfirmTarget = null },
                            shape = RoundedCornerShape(9.dp),
                        ) {
                            Text("换个时间", color = p.ink, fontSize = 13.sp)
                        }
                        Spacer(Modifier.width(8.dp))
                        Button(
                            onClick = {
                                onSelect(confirm.first)
                                onDismiss()
                            },
                            colors = ButtonDefaults.buttonColors(
                                containerColor = p.due,
                                contentColor = p.accentInk,
                            ),
                            shape = RoundedCornerShape(9.dp),
                        ) {
                            Text("仍然推迟", fontSize = 13.sp)
                        }
                    }
                }
            }

            // Presets
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(13.dp))
                    .background(p.inset)
                    .border(1.dp, p.edge, RoundedCornerShape(13.dp)),
            ) {
                presets.forEachIndexed { idx, preset ->
                    if (idx > 0) HorizontalDivider(color = p.edge)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable {
                                if (preset.warning != null) {
                                    pendingConfirmTarget = preset.targetMs to preset.warning
                                } else {
                                    onSelect(preset.targetMs)
                                    onDismiss()
                                }
                            }
                            .padding(horizontal = 14.dp, vertical = 13.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(
                                imageVector = Icons.Rounded.Schedule,
                                contentDescription = null,
                                tint = p.muted,
                                modifier = Modifier.size(16.dp),
                            )
                            Spacer(Modifier.width(10.dp))
                            Text(
                                text = preset.label,
                                color = p.title,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.Medium,
                            )
                            if (preset.warning != null) {
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    text = "晚于截止",
                                    color = p.due,
                                    fontSize = 11.sp,
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(6.dp))
                                        .background(p.warnSoft)
                                        .padding(horizontal = 6.dp, vertical = 2.dp),
                                )
                            }
                        }
                        Text(
                            text = preset.hint,
                            color = p.muted,
                            fontSize = 12.sp,
                        )
                    }
                }

                HorizontalDivider(color = p.edge)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { showCustom = !showCustom }
                        .padding(horizontal = 14.dp, vertical = 13.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.CalendarToday,
                            contentDescription = null,
                            tint = p.accent,
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(Modifier.width(10.dp))
                        Text(
                            text = "自选日期时间…",
                            color = p.title,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                    Text(
                        text = if (showCustom) "收起" else "展开",
                        color = p.muted,
                        fontSize = 12.sp,
                    )
                }
            }

            if (showCustom) {
                Spacer(Modifier.height(12.dp))
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(12.dp))
                        .background(p.inset)
                        .border(1.dp, p.edge, RoundedCornerShape(12.dp))
                        .padding(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        OutlinedTextField(
                            value = customDate,
                            onValueChange = { customDate = it },
                            label = { Text("日期 (YYYY-MM-DD)", fontSize = 11.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1.2f),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedBorderColor = p.accent,
                                unfocusedBorderColor = p.border,
                                focusedTextColor = p.title,
                                unfocusedTextColor = p.ink,
                            ),
                        )
                        OutlinedTextField(
                            value = customTime,
                            onValueChange = { customTime = it },
                            label = { Text("时间 (HH:MM)", fontSize = 11.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(0.9f),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedBorderColor = p.accent,
                                unfocusedBorderColor = p.border,
                                focusedTextColor = p.title,
                                unfocusedTextColor = p.ink,
                            ),
                        )
                    }
                    if (customWarning != null) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(p.warnSoft)
                                .padding(horizontal = 10.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Icon(
                                imageVector = Icons.Rounded.Info,
                                contentDescription = null,
                                tint = p.due,
                                modifier = Modifier.size(15.dp),
                            )
                            Spacer(Modifier.width(6.dp))
                            Text(
                                text = customWarning,
                                color = p.due,
                                fontSize = 12.sp,
                                lineHeight = 17.sp,
                            )
                        }
                    }
                    val validCustom = customParsedMs != null && customParsedMs > nowMs + 60_000L
                    Button(
                        onClick = {
                            if (customParsedMs != null) {
                                onSelect(customParsedMs)
                                onDismiss()
                            }
                        },
                        enabled = validCustom,
                        modifier = Modifier.fillMaxWidth(),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = if (customWarning != null) p.due else p.accent,
                            contentColor = p.accentInk,
                        ),
                        shape = RoundedCornerShape(10.dp),
                    ) {
                        Text(
                            text = if (customWarning != null) "知晓并推迟到此时刻" else "确认推迟",
                            fontSize = 14.sp,
                        )
                    }
                }
            }

            if (deferredUntilMs != null) {
                Spacer(Modifier.height(12.dp))
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(11.dp))
                        .background(p.inset)
                        .border(1.dp, p.edge, RoundedCornerShape(11.dp))
                        .clickable {
                            onSelect(null)
                            onDismiss()
                        }
                        .padding(vertical = 12.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(
                            imageVector = Icons.Rounded.Replay,
                            contentDescription = null,
                            tint = p.ink,
                            modifier = Modifier.size(16.dp),
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = if (deferredUntilMs > nowMs) "放回现在" else "清除原定时间",
                            color = p.title,
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                }
            }
        }
    }
}
