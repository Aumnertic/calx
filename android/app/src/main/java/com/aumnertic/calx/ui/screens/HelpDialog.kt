package com.aumnertic.calx.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.aumnertic.calx.ui.theme.CalxTheme

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HelpDialog(
    onDismiss: () -> Unit,
) {
    val p = CalxTheme.palette
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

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
                .padding(horizontal = 20.dp)
                .padding(top = 18.dp, bottom = 28.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "使用说明",
                    color = p.title,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                IconButton(onClick = onDismiss) {
                    Icon(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "关闭",
                        tint = p.muted,
                    )
                }
            }
            HorizontalDivider(color = p.edge, modifier = Modifier.padding(top = 4.dp, bottom = 14.dp))

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(20.dp),
            ) {
                HelpSection(title = "不断流的一天") {
                    Text(
                        text = "时间不会“暂停”，你始终处在一种自然状态里，没有红色警告，也没有强制停止按钮。",
                        color = p.muted,
                        fontSize = 13.sp,
                        lineHeight = 19.sp,
                    )
                    Spacer(Modifier.height(10.dp))
                    StateGuideRow(
                        dotColor = p.work,
                        title = "专注",
                        desc = "正向计时，只记录投入，不设倒计时压迫。轻点大计时器可直接休息 5 分钟。",
                    )
                    StateGuideRow(
                        dotColor = p.rest,
                        title = "休息",
                        desc = "默认 5 分钟柔光倒计时，超时后温和转为 +MM:SS，无闹钟。轻点计时器可回到刚才做的事。",
                    )
                    StateGuideRow(
                        dotColor = p.muted,
                        title = "自由时间",
                        desc = "未安排具体任务时的留白状态；点击列表任意一行即可直接切换开始。",
                    )
                    StateGuideRow(
                        dotColor = p.wall,
                        title = "固定日程",
                        desc = "会议、课程等锁死时间的安排会显示在日程轨上；开始前只温和提示，不强行打断专注。",
                    )
                    StateGuideRow(
                        dotColor = p.sleep,
                        title = "自动睡眠",
                        desc = "后台安静监测夜间息屏时长并减去躺床时间，自动过滤期望睡觉前后的普通息屏与闹钟回笼觉。",
                    )
                }

                HelpSection(title = "标签、自动加急与排序") {
                    Text(
                        text = "系统根据重要 / 紧急、当前时段偏好以及距下一日程的空档长度自动排序。",
                        color = p.muted,
                        fontSize = 13.sp,
                        lineHeight = 19.sp,
                    )
                    Spacer(Modifier.height(10.dp))
                    HelpChipRow(
                        label = "耗时量级",
                        chips = listOf("分钟级", "小时级", "天级"),
                        desc = "只表示大概体量（用于匹配空档、时段与临近截止提前加急），不是倒计时。",
                    )
                    HelpChipRow(
                        label = "难度",
                        chips = listOf("简单", "困难"),
                        desc = "表示推进或起手的阻力——可能是烧脑，也可能是琐碎或心理抗拒。",
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 6.dp),
                        verticalAlignment = Alignment.Top,
                    ) {
                        Text(
                            text = "虚线下划线",
                            color = p.title,
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.width(78.dp),
                        )
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = "分钟级",
                                color = p.muted,
                                fontSize = 12.sp,
                                modifier = Modifier
                                    .padding(bottom = 4.dp)
                                    .drawBehind {
                                        drawLine(
                                            color = p.muted,
                                            start = Offset(0f, size.height),
                                            end = Offset(size.width, size.height),
                                            strokeWidth = 2f,
                                            pathEffect = PathEffect.dashPathEffect(floatArrayOf(5f, 4f)),
                                        )
                                    },
                            )
                            Text(
                                text = "表示由助手根据任务描述自动推测的属性；编辑确认或修改后，虚线会自动消失。",
                                color = p.body,
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                            )
                        }
                    }
                    Spacer(Modifier.height(8.dp))
                    BulletText(
                        lead = "临近截止自动加急：",
                        body = "默认开启，不同耗时量级可在「设置」中单独调整提前加急小时数（默认分钟级/小时级 24h、天级 48h），仅影响排序不改写手动紧急标记。",
                    )
                }

                HelpSection(title = "推迟、防呆与多日时间线") {
                    BulletText(
                        lead = "推迟（期望处理时间）：",
                        body = "到点前任务会安静退隐至「已推迟」，绝不修改真实截止日期。若所选推迟时间晚于截止日期，系统会温和提醒避免错过 DDL；跨过原定时间后队列会轻声提示「原定某日处理」。",
                    )
                    Spacer(Modifier.height(6.dp))
                    BulletText(
                        lead = "非线性多日时间线：",
                        body = "10 分钟短任务清晰可读，长专注与睡眠块层次分明，长段空闲自动压缩；点击「查看前一天」可回看昨天与更早的专注与睡眠记录。",
                    )
                    Spacer(Modifier.height(6.dp))
                    BulletText(
                        lead = "重复习惯：",
                        body = "支持「今天做过了」（防内疚打卡，打完仍可继续计时）与「今天跳过」。",
                    )
                }
            }
        }
    }
}

@Composable
private fun HelpSection(
    title: String,
    content: @Composable () -> Unit,
) {
    val p = CalxTheme.palette
    Column(modifier = Modifier.fillMaxWidth()) {
        Text(
            text = title,
            color = p.title,
            fontSize = 15.sp,
            fontWeight = FontWeight.SemiBold,
            modifier = Modifier.padding(bottom = 6.dp),
        )
        content()
    }
}

@Composable
private fun StateGuideRow(
    dotColor: Color,
    title: String,
    desc: String,
) {
    val p = CalxTheme.palette
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 4.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            modifier = Modifier
                .padding(top = 6.dp)
                .size(8.dp)
                .clip(CircleShape)
                .background(dotColor),
        )
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                color = p.title,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
            )
            Text(
                text = desc,
                color = p.body,
                fontSize = 12.sp,
                lineHeight = 18.sp,
            )
        }
    }
}

@Composable
private fun HelpChipRow(
    label: String,
    chips: List<String>,
    desc: String,
) {
    val p = CalxTheme.palette
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 5.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Text(
            text = label,
            color = p.title,
            fontSize = 13.sp,
            fontWeight = FontWeight.Medium,
            modifier = Modifier.width(78.dp),
        )
        Column(modifier = Modifier.weight(1f)) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                chips.forEach { chip ->
                    Text(
                        text = chip,
                        color = p.ink,
                        fontSize = 11.sp,
                        modifier = Modifier
                            .clip(RoundedCornerShape(6.dp))
                            .background(p.inset)
                            .border(1.dp, p.edge, RoundedCornerShape(6.dp))
                            .padding(horizontal = 7.dp, vertical = 2.dp),
                    )
                }
            }
            Spacer(Modifier.height(4.dp))
            Text(
                text = desc,
                color = p.body,
                fontSize = 12.sp,
                lineHeight = 18.sp,
            )
        }
    }
}

@Composable
private fun BulletText(lead: String, body: String) {
    val p = CalxTheme.palette
    Column(modifier = Modifier.fillMaxWidth()) {
        Text(
            text = lead + body,
            color = p.body,
            fontSize = 12.5.sp,
            lineHeight = 19.sp,
        )
    }
}
