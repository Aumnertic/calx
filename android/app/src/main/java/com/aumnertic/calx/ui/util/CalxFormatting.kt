package com.aumnertic.calx.ui.util

import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import kotlin.math.ln
import kotlin.math.max
import kotlin.math.roundToLong

object CalxFormatting {
    private val HHMM_FMT: DateTimeFormatter = DateTimeFormatter.ofPattern("HH:mm")
    private val DATE_FMT: DateTimeFormatter = DateTimeFormatter.ISO_LOCAL_DATE

    fun zoneOf(tzId: String?): ZoneId =
        runCatching { if (!tzId.isNullOrBlank()) ZoneId.of(tzId) else ZoneId.systemDefault() }
            .getOrElse { ZoneId.systemDefault() }

    /** MM:SS or H:MM:SS tabular timer string. */
    fun fmtTimer(totalSecs: Long): String {
        val s = max(0L, totalSecs)
        val h = s / 3600
        val m = (s % 3600) / 60
        val sec = s % 60
        return if (h > 0) {
            "%d:%02d:%02d".format(h, m, sec)
        } else {
            "%02d:%02d".format(m, sec)
        }
    }

    /** Natural Chinese duration string: "不到 1 分钟", "35 分钟", "1 小时 10 分钟", "6 小时". */
    fun fmtSpan(totalMins: Double): String {
        val mins = max(0L, totalMins.roundToLong())
        if (mins < 1L) return "不到 1 分钟"
        if (mins < 60L) return "${mins} 分钟"
        val h = mins / 60
        val m = mins % 60
        return if (m > 0) "${h} 小时 ${m} 分钟" else "${h} 小时"
    }

    fun fmtSpanMs(durationMs: Long): String = fmtSpan(durationMs / 60_000.0)

    fun fmtHoursHint(mins: Int): String {
        val h = mins / 60.0
        val hText = if (mins % 60 == 0) "${mins / 60} 小时" else String.format("%.1f 小时", h)
        return when {
            mins >= 1440 && mins % 1440 == 0 -> "$hText（${mins / 1440} 天）"
            mins > 1440 -> "$hText（约 ${String.format("%.1f", mins / 1440.0)} 天）"
            else -> hText
        }
    }

    fun fmtMinutesOfDay(minuteOfDay: Int): String {
        val clamped = minuteOfDay.coerceIn(0, 1439)
        return "%02d:%02d".format(clamped / 60, clamped % 60)
    }

    fun parseMinutesOfDay(text: String): Int? {
        val parts = text.trim().split(":")
        if (parts.size != 2) return null
        val h = parts[0].toIntOrNull() ?: return null
        val m = parts[1].toIntOrNull() ?: return null
        if (h !in 0..23 || m !in 0..59) return null
        return h * 60 + m
    }

    fun hhmm(epochMs: Long, tzId: String? = null): String {
        val zdt = Instant.ofEpochMilli(epochMs).atZone(zoneOf(tzId))
        return zdt.format(HHMM_FMT)
    }

    fun localDateString(epochMs: Long, tzId: String? = null): String {
        val zdt = Instant.ofEpochMilli(epochMs).atZone(zoneOf(tzId))
        return zdt.toLocalDate().format(DATE_FMT)
    }

    fun localMinuteOfDay(epochMs: Long, tzId: String? = null): Int {
        val zdt = Instant.ofEpochMilli(epochMs).atZone(zoneOf(tzId))
        return zdt.hour * 60 + zdt.minute
    }

    fun todayDateString(tzId: String? = null): String =
        LocalDate.now(zoneOf(tzId)).format(DATE_FMT)

    fun addDays(dateStr: String, delta: Long): String =
        runCatching { LocalDate.parse(dateStr, DATE_FMT).plusDays(delta).format(DATE_FMT) }
            .getOrDefault(dateStr)

    fun weekdayLabel(dateStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return ""
        return when (d.dayOfWeek) {
            DayOfWeek.MONDAY -> "周一"
            DayOfWeek.TUESDAY -> "周二"
            DayOfWeek.WEDNESDAY -> "周三"
            DayOfWeek.THURSDAY -> "周四"
            DayOfWeek.FRIDAY -> "周五"
            DayOfWeek.SATURDAY -> "周六"
            DayOfWeek.SUNDAY -> "周日"
        }
    }

    fun weekdayIndexZeroBased(dateStr: String): Int {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return 0
        return d.dayOfWeek.value - 1 // 0=Mon .. 6=Sun
    }

    fun formatHeaderDate(dateStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        return "${d.monthValue} 月 ${d.dayOfMonth} 日 · ${weekdayLabel(dateStr)}"
    }

    fun formatDayHeading(dateStr: String, todayStr: String): String {
        if (dateStr == todayStr) return "今天 · ${formatHeaderDate(dateStr)}"
        if (dateStr == addDays(todayStr, -1)) return "昨天 · ${formatHeaderDate(dateStr)}"
        if (dateStr == addDays(todayStr, -2)) return "前天 · ${formatHeaderDate(dateStr)}"
        return formatHeaderDate(dateStr)
    }

    fun dayBoundsMs(dateStr: String, tzId: String?): Pair<Long, Long> {
        val zone = zoneOf(tzId)
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrElse { LocalDate.now(zone) }
        val start = d.atStartOfDay(zone).toInstant().toEpochMilli()
        val end = d.plusDays(1).atStartOfDay(zone).toInstant().toEpochMilli()
        return start to end
    }

    fun localDateTimeToMs(dateStr: String, timeStr: String, tzId: String?): Long? {
        return runCatching {
            val zone = zoneOf(tzId)
            val d = LocalDate.parse(dateStr.trim(), DATE_FMT)
            val parts = timeStr.trim().split(":")
            val h = parts.getOrNull(0)?.toInt() ?: 9
            val m = parts.getOrNull(1)?.toInt() ?: 0
            LocalDateTime.of(d, LocalTime.of(h.coerceIn(0, 23), m.coerceIn(0, 59)))
                .atZone(zone)
                .toInstant()
                .toEpochMilli()
        }.getOrNull()
    }

    fun sizeWord(size: String?): String = when (size) {
        "medium" -> "小时级"
        "long" -> "天级"
        else -> "分钟级"
    }

    fun difficultyWord(difficulty: String?): String = when (difficulty) {
        "hard" -> "困难"
        else -> "简单"
    }

    fun repeatWord(rule: String?): String? {
        if (rule.isNullOrBlank()) return null
        return when (rule) {
            "daily" -> "每天"
            "weekdays" -> "周一至周五"
            "weekends" -> "周末"
            "workdays" -> "工作日"
            "offdays" -> "休息日"
            else -> {
                val nums = Regex("\\d").findAll(rule).mapNotNull { it.value.toIntOrNull() }.toList()
                if (nums.isEmpty()) "重复" else {
                    val names = "一二三四五六日"
                    "每周" + nums.filter { it in 1..7 }.joinToString("") { names[it - 1].toString() }
                }
            }
        }
    }

    fun dateWord(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val days = ChronoUnit.DAYS.between(today, d)
        return when {
            days in 2..6 -> weekdayLabel(dateStr)
            else -> "${d.monthValue} 月 ${d.dayOfMonth} 日"
        }
    }

    fun pastDateWord(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val days = ChronoUnit.DAYS.between(d, today)
        return when {
            days <= 0 -> "今天"
            days == 1L -> "昨天"
            days == 2L -> "前天"
            days < 7L -> weekdayLabel(dateStr)
            else -> "${d.monthValue} 月 ${d.dayOfMonth} 日"
        }
    }

    fun overdueDaysLabel(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return "已过期"
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return "已过期"
        val days = max(1L, ChronoUnit.DAYS.between(d, today))
        return "过期 $days 天"
    }

    fun deferTargetLabel(untilMs: Long, todayStr: String, tzId: String?): String {
        val date = localDateString(untilMs, tzId)
        val time = hhmm(untilMs, tzId)
        return when (date) {
            todayStr -> "今天 $time"
            addDays(todayStr, 1) -> "明天 $time"
            else -> "${dateWord(date, todayStr)} $time"
        }
    }

    fun deferNote(untilMs: Long, todayStr: String, tzId: String?): String =
        "推迟至 ${deferTargetLabel(untilMs, todayStr, tzId)}"

    /**
     * Gentle guard: returns a calm Chinese warning when the chosen defer timestamp
     * goes beyond the task's hard due date / due timestamp.
     */
    fun deferPastDdlWarning(
        deferMs: Long?,
        dueDate: String?,
        dueAtMs: Long?,
        todayStr: String,
        tzId: String?,
    ): String? {
        if (deferMs == null) return null
        if (dueAtMs != null) {
            if (deferMs > dueAtMs) {
                val ddlDate = localDateString(dueAtMs, tzId)
                val ddlTime = hhmm(dueAtMs, tzId)
                val ddlText = when (ddlDate) {
                    todayStr -> "今天 $ddlTime"
                    addDays(todayStr, 1) -> "明天 $ddlTime"
                    else -> "${dateWord(ddlDate, todayStr)} $ddlTime"
                }
                return "推迟时间晚于截止时间（$ddlText），可能会错过 DDL"
            }
            return null
        }
        if (!dueDate.isNullOrBlank()) {
            val deferDate = localDateString(deferMs, tzId)
            if (deferDate > dueDate) {
                val ddlText = when (dueDate) {
                    todayStr -> "今天"
                    addDays(todayStr, 1) -> "明天"
                    else -> dateWord(dueDate, todayStr)
                }
                return "推迟时间晚于截止日期（$ddlText），可能会错过 DDL"
            }
        }
        return null
    }

    /**
     * Nonlinear vertical height mapping (in dp) for the multi-day timeline:
     * - 10m active block -> ~36dp (legible title + span)
     * - 1h active block -> ~86dp
     * - 3h active block -> ~125dp (visibly taller than 1h)
     * - 7.5h sleep block -> ~158dp (substantial yet calm)
     * - Idle / free gaps -> compressed 26dp..52dp
     */
    fun nonlinearHeightDp(durationMins: Float, isIdle: Boolean): Float {
        val m = durationMins.coerceAtLeast(1f)
        if (isIdle) {
            return (26f + 8.5f * ln(1f + m / 25f)).coerceIn(26f, 52f)
        }
        if (m <= 10f) {
            return (28f + m * 0.8f).coerceAtLeast(32f)
        }
        return (36f + 37.5f * ln(1f + (m - 10f) / 18f)).coerceIn(36f, 172f)
    }
}
