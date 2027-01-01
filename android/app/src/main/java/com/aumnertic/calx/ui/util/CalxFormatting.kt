package com.aumnertic.calx.ui.util

import java.time.DayOfWeek
import java.time.Instant
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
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

    /** Web DayShape-aligned compact heading: "今天 · 1月1日 周五", "昨天 · 12月31日 周四". */
    fun formatTimelineDayHeading(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val compact = "${d.monthValue}月${d.dayOfMonth}日 ${weekdayLabel(dateStr)}"
        return when (dateStr) {
            todayStr -> "今天 · $compact"
            addDays(todayStr, -1) -> "昨天 · $compact"
            addDays(todayStr, -2) -> "前天 · $compact"
            else -> compact
        }
    }

    fun hourTickText(epochMs: Long, dayEndMs: Long, tzId: String?): String =
        if (epochMs >= dayEndMs) "24:00" else hhmm(epochMs, tzId)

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

    private fun isoMonday(d: LocalDate): LocalDate =
        d.minusDays((d.dayOfWeek.value - 1).toLong())

    /** ISO Mon–Sun week offset of [dateStr] relative to [todayStr] (0 = same week, 1 = next week, -1 = last week). */
    fun isoWeekDiff(dateStr: String, todayStr: String): Long {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return 0L
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return 0L
        return ChronoUnit.WEEKS.between(isoMonday(today), isoMonday(d))
    }

    /** Relative weekday label: "周X" (same ISO week), "下周X" (next ISO week), or "上周X" (previous ISO week). */
    fun relativeWeekdayLabel(dateStr: String, todayStr: String): String {
        val base = weekdayLabel(dateStr)
        return when (isoWeekDiff(dateStr, todayStr)) {
            1L -> "下$base"
            -1L -> "上$base"
            else -> base
        }
    }

    fun dateWord(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val days = ChronoUnit.DAYS.between(today, d)
        if (days > 1L) {
            val weekDiff = ChronoUnit.WEEKS.between(isoMonday(today), isoMonday(d))
            return when (weekDiff) {
                0L -> weekdayLabel(dateStr)
                1L -> "下${weekdayLabel(dateStr)}"
                else -> "${d.monthValue} 月 ${d.dayOfMonth} 日"
            }
        }
        return "${d.monthValue} 月 ${d.dayOfMonth} 日"
    }

    fun pastDateWord(dateStr: String, todayStr: String): String {
        val d = runCatching { LocalDate.parse(dateStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val today = runCatching { LocalDate.parse(todayStr, DATE_FMT) }.getOrNull() ?: return dateStr
        val days = ChronoUnit.DAYS.between(d, today)
        return when {
            days <= 0L -> "今天"
            days == 1L -> "昨天"
            days == 2L -> "前天"
            else -> {
                val weekDiff = ChronoUnit.WEEKS.between(isoMonday(today), isoMonday(d))
                when (weekDiff) {
                    0L -> weekdayLabel(dateStr)
                    -1L -> "上${weekdayLabel(dateStr)}"
                    else -> "${d.monthValue} 月 ${d.dayOfMonth} 日"
                }
            }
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
     * Unified strictly monotonic concave height curve (in dp) matching Web `dayScale.ts` 1:1:
     * - ALL real elapsed intervals (`active`, `sleep`, `free`):
     *     `16 * min(1, dt / 2) + 5.2 * dt^0.55`
     *     (5m ≈ 28.6dp, 10m ≈ 34.4dp, 30m ≈ 49.8dp, 1h ≈ 65.4dp, 3h ≈ 106.4dp, 8h ≈ 171.1dp, 14h47m ≈ 233.3dp)
     * - Future empty placeholder (`"之后都空着"`):
     *     `min(76, 16 * min(1, dt / 5) + 18 * (dt / 30)^0.45)`
     */
    fun intervalHeightDp(dtMins: Double, isFuture: Boolean = false): Float {
        if (dtMins <= 0.0) return 0f
        if (isFuture) {
            val ramp = min(1.0, dtMins / 5.0)
            return max(0.5, min(76.0, 16.0 * ramp + 18.0 * (dtMins / 30.0).pow(0.45))).toFloat()
        }
        val ramp = min(1.0, dtMins / 2.0)
        return max(0.5, 16.0 * ramp + 5.2 * dtMins.pow(0.55)).toFloat()
    }

    fun nonlinearHeightDp(durationMins: Float, isIdle: Boolean = false): Float =
        intervalHeightDp(durationMins.toDouble(), isFuture = isIdle)
}
