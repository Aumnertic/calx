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
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CloudOff
import androidx.compose.material.icons.rounded.History
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material3.CircularProgressIndicator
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.ui.CalxUiState
import com.aumnertic.calx.ui.components.DaySpineCanvas
import com.aumnertic.calx.ui.components.TimelineActualBlock
import com.aumnertic.calx.ui.components.TimelineBlockEditSheet
import com.aumnertic.calx.ui.components.TimelineDayData
import com.aumnertic.calx.ui.components.shapeTimelineDay
import com.aumnertic.calx.ui.theme.CalxTheme
import com.aumnertic.calx.ui.util.CalxFormatting

private fun formatTodayHeaderSummary(d: TimelineDayData): String {
    val parts = buildList {
        add(if (d.focusMs >= 60_000L) "专注 ${CalxFormatting.fmtSpanMs(d.focusMs)}" else "还没开始专注")
        if (d.restMs >= 60_000L) add("休息 ${CalxFormatting.fmtSpanMs(d.restMs)}")
        if (d.sleepMs >= 60_000L) add("睡眠 ${CalxFormatting.fmtSpanMs(d.sleepMs)}")
    }
    return parts.joinToString(" · ")
}

private fun formatPastHeaderSummary(d: TimelineDayData): String = when {
    d.focusMs >= 60_000L && d.sleepMs >= 60_000L ->
        "专注 ${CalxFormatting.fmtSpanMs(d.focusMs)} · 睡眠 ${CalxFormatting.fmtSpanMs(d.sleepMs)}"
    d.focusMs >= 60_000L -> "专注 ${CalxFormatting.fmtSpanMs(d.focusMs)}"
    d.restMs >= 60_000L -> "休息 ${CalxFormatting.fmtSpanMs(d.restMs)}"
    d.sleepMs >= 60_000L -> "睡眠 ${CalxFormatting.fmtSpanMs(d.sleepMs)}"
    d.walls.isNotEmpty() -> "${d.walls.size} 个日程"
    else -> "无记录"
}

@Composable
fun TimelineScreen(
    uiState: CalxUiState,
    onRefresh: () -> Unit,
    onLoadEarlierDay: () -> Unit,
    onEditFocusSession: (sessionId: String, startedAtMs: Long?, endedAtMs: Long?, onDone: (String?) -> Unit) -> Unit,
    onEditSleepSession: (sleepId: String, sleepStartMs: Long?, wakeAtMs: Long?, onDone: (String?) -> Unit) -> Unit,
) {
    val p = CalxTheme.palette
    val flow = uiState.flow
    var editingBlock by remember { mutableStateOf<Pair<TimelineActualBlock, String>?>(null) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(p.paper)
            .statusBarsPadding(),
    ) {
        if (flow == null) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(24.dp),
                contentAlignment = Alignment.Center,
            ) {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    Icon(Icons.Rounded.CloudOff, null, tint = p.muted, modifier = Modifier.size(32.dp))
                    Text("暂无时间线数据", color = p.title, fontSize = 15.sp, fontWeight = FontWeight.Medium)
                    Text(
                        text = uiState.connectionError ?: "连接 Calx 服务器后将展示 24/7 时间流",
                        color = p.muted,
                        fontSize = 12.5.sp,
                    )
                }
            }
        } else {
            val todayBucket = uiState.nowMs / 30_000L
        val todayData = remember(flow, todayBucket, uiState.pendingSleepExternalIds) {
            shapeTimelineDay(
                flow = flow,
                rawNowMs = uiState.nowMs,
                isPastDay = false,
                pendingSleepExternalIds = uiState.pendingSleepExternalIds,
            )
        }
        val pastDayDatas = remember(uiState.pastDays, uiState.pendingSleepExternalIds) {
            uiState.pastDays
                .sortedBy { it.date }
                .map { day ->
                    shapeTimelineDay(
                        flow = day,
                        rawNowMs = uiState.nowMs,
                        isPastDay = true,
                        pendingSleepExternalIds = uiState.pendingSleepExternalIds,
                    )
                }
        }
        val allDays = remember(pastDayDatas, todayData) { pastDayDatas + todayData }
        val hasAnyWalls = allDays.any { it.walls.isNotEmpty() }
        val hasAnySleep = allDays.any { it.hasSleep }

        // Top editorial header matching Web DayShape (`今天` + focus/rest/sleep summary)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 18.dp, end = 8.dp, top = 12.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "今天",
                    color = p.title,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = formatTodayHeaderSummary(todayData),
                    color = p.muted,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            IconButton(onClick = onRefresh, modifier = Modifier.size(38.dp)) {
                Icon(
                    imageVector = Icons.Rounded.Refresh,
                    contentDescription = "刷新时间线",
                    tint = p.muted,
                    modifier = Modifier.size(19.dp),
                )
            }
        }

        // Single-row legend matching Web DayShape
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 18.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                LegendDot(label = "专注", color = if (p.isDark) Color(0xFF5DB893) else Color(0xFF2D8A68))
                LegendDot(label = "休息", color = if (p.isDark) Color(0xFFDFA455) else Color(0xFFCF8224))
                if (hasAnySleep) {
                    LegendDot(label = "睡眠", color = p.sleep)
                }
                LegendDot(label = "自由", color = p.dim)
            }
            if (hasAnyWalls) {
                LegendDot(label = "日程", color = if (p.isDark) Color(0xFF868BE2) else Color(0xFF5056B8))
            }
        }

        HorizontalDivider(color = p.edge, modifier = Modifier.padding(top = 4.dp))

        // Scrollable multi-day canvas
        Column(
            modifier = Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            if (uiState.connectionError != null) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(p.warnSoft)
                        .border(1.dp, p.due.copy(alpha = 0.4f), RoundedCornerShape(10.dp))
                        .clickable(onClick = onRefresh)
                        .padding(horizontal = 12.dp, vertical = 8.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = "离线模式 · 展示本地缓存与待同步记录",
                        color = p.due,
                        fontSize = 12.sp,
                        modifier = Modifier.weight(1f),
                    )
                    Text("重试", color = p.title, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                }
            }

            // Load earlier day pill at top (matching Web's history header)
            Box(
                modifier = Modifier.fillMaxWidth(),
                contentAlignment = Alignment.Center,
            ) {
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .background(p.page)
                        .border(1.dp, p.edge, RoundedCornerShape(999.dp))
                        .clickable(enabled = !uiState.loadingPastDay, onClick = onLoadEarlierDay)
                        .padding(horizontal = 14.dp, vertical = 7.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (uiState.loadingPastDay) {
                        CircularProgressIndicator(
                            modifier = Modifier.size(13.dp),
                            strokeWidth = 1.6.dp,
                            color = p.accent,
                        )
                    } else {
                        Icon(Icons.Rounded.History, null, tint = p.muted, modifier = Modifier.size(14.dp))
                    }
                    Spacer(Modifier.width(6.dp))
                    Text(
                        text = when {
                            uiState.loadingPastDay -> "正在加载历史记录…"
                            pastDayDatas.isEmpty() -> "查看昨天"
                            else -> "加载更早一天"
                        },
                        color = p.ink,
                        fontSize = 12.sp,
                    )
                }
            }

            // Render past days (oldest -> newest) above Today
            pastDayDatas.forEach { past ->
                DaySpineCanvas(
                    data = past,
                    dualLane = hasAnyWalls,
                    heading = CalxFormatting.formatTimelineDayHeading(past.date, flow.date) to
                        formatPastHeaderSummary(past),
                    onBlockClick = { blk -> editingBlock = blk to past.timezone },
                )
            }

            // Render Today
            DaySpineCanvas(
                data = todayData,
                dualLane = hasAnyWalls,
                heading = if (pastDayDatas.isNotEmpty()) {
                    CalxFormatting.formatTimelineDayHeading(todayData.date, flow.date) to
                        formatTodayHeaderSummary(todayData)
                } else null,
                onBlockClick = { blk -> editingBlock = blk to todayData.timezone },
            )

            Text(
                text = "轻点或长按任意专注、休息、睡眠块可调整起止时间",
                color = p.dim,
                fontSize = 11.5.sp,
                modifier = Modifier.padding(top = 4.dp, bottom = 12.dp),
            )
        }
        }
    }

    editingBlock?.let { (blk, tz) ->
        TimelineBlockEditSheet(
            block = blk,
            timezone = tz,
            nowMs = uiState.nowMs,
            onSaveFocus = onEditFocusSession,
            onSaveSleep = onEditSleepSession,
            onDismiss = { editingBlock = null },
        )
    }
}

@Composable
private fun LegendDot(label: String, color: Color) {
    val p = CalxTheme.palette
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(
            modifier = Modifier
                .size(7.dp)
                .clip(CircleShape)
                .background(color),
        )
        Spacer(Modifier.width(4.dp))
        Text(text = label, color = p.muted, fontSize = 11.5.sp)
    }
}
