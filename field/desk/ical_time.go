package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const icalDate = "20060102"
const icalTime = "20060102T150405"

type icalMoment struct {
	t    time.Time
	zone string
	date bool
}

func (p icalLine) moment() (icalMoment, error) {
	var m icalMoment
	value := strings.ToUpper(p.params["VALUE"])
	if value != "" && value != "DATE" && value != "DATE-TIME" {
		return m, p.fail("不支持时间类型 " + value)
	}
	m.date = value == "DATE" || value == "" && len(p.value) == 8
	m.zone = p.params["TZID"]
	src := strings.TrimSuffix(p.value, "Z")
	if src != p.value {
		if m.zone != "" || m.date {
			return m, p.fail("UTC 时刻不能同时指定 TZID 或全天日期")
		}
		m.zone = "UTC"
	}
	if m.date && m.zone != "" {
		return m, p.fail("全天日期不应附带时区")
	}
	if m.zone == "Local" {
		return m, p.fail("请使用 IANA 时区名，或移除 TZID 以使用浮动时间")
	}
	layout := icalTime
	if m.date {
		layout = icalDate
	}
	t, err := time.Parse(layout, src)
	if err != nil || t.Year() < 1 {
		return m, p.fail("无效日期或时刻 " + p.value)
	}
	zone, err := scheduleZone(m.zone)
	if err != nil {
		return m, p.fail("不支持时区 " + m.zone + "，请先转为 IANA 时区或 UTC")
	}
	m.t, err = scheduleParse(scheduleStamp(t, m.date), zone)
	if err != nil {
		return m, p.fail(err.Error())
	}
	return m, nil
}

func (p icalLine) inZone(seed icalMoment) (time.Time, error) {
	value, err := p.moment()
	if err != nil {
		return time.Time{}, err
	}
	if value.date != seed.date {
		return time.Time{}, p.fail("日期和时刻类型必须与 DTSTART 一致")
	}
	if (seed.zone == "") != (value.zone == "") {
		return time.Time{}, p.fail("带时区时刻与浮动时刻不能混用")
	}
	t := value.t.In(seed.t.Location())
	// During a fall-back two instants can have one wall clock value.
	// Refuse to collapse the later one onto the earlier occurrence.
	round, err := scheduleParse(scheduleStamp(t, value.date), seed.t.Location())
	if err != nil || !round.Equal(t) {
		return time.Time{}, p.fail("夏令时切换时刻有歧义，请改为统一的 UTC 事件")
	}
	return t, nil
}

var icalDurationPattern = regexp.MustCompile(`^P(?:(\d+)W|(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?)$`)

func icalDuration(p icalLine) (days int, duration time.Duration, err error) {
	raw := strings.TrimPrefix(p.value, "+")
	fields := icalDurationPattern.FindStringSubmatch(raw)
	if fields == nil || raw == "P" || strings.HasSuffix(raw, "T") {
		return 0, 0, p.fail("无效的 iCalendar 时长")
	}
	for i, digits := range fields[1:] {
		if digits == "" {
			continue
		}
		n, e := strconv.ParseUint(digits, 10, 32)
		unit := [...]uint64{7, 1, 3600, 60, 1}[i]
		v := unit * n
		if e != nil || i < 2 && v > 366000 || i >= 2 && v > 10*365*86400 {
			return 0, 0, p.fail("时长超出支持范围")
		}
		if i < 2 {
			days = int(v)
		} else {
			duration += time.Duration(v) * time.Second
		}
	}
	return days, duration, nil
}

func icalEnd(c *icalComponent, start icalMoment) (string, error) {
	end, duration := c.get("DTEND"), c.get("DURATION")
	if end.number != 0 && duration.number != 0 {
		return "", end.fail("DTEND 和 DURATION 不能同时出现")
	}
	if end.number != 0 {
		t, err := end.inZone(start)
		if err != nil {
			return "", err
		}
		if !t.After(start.t) {
			return "", end.fail("结束时间必须晚于开始时间")
		}
		return scheduleStamp(t, start.date), nil
	}
	if duration.number == 0 {
		return "", nil
	}
	days, d, err := icalDuration(duration)
	if err != nil {
		return "", err
	}
	if days == 0 && d == 0 {
		return "", duration.fail("时长必须为正数")
	}
	if start.date && strings.Contains(duration.value, "T") {
		return "", duration.fail("全天日程的时长必须按天或周表示")
	}
	if !start.date && days > 0 && c.get("RRULE").number > 0 {
		return "", duration.fail("重复定时日程请提供明确的 DTEND，避免跨夏令时时长失真")
	}
	to := start.t.AddDate(0, 0, days).Add(d)
	return scheduleStamp(to, start.date), nil
}

func (s *Schedule) readICalAlarms(c *icalComponent) error {
	if len(c.alarms) > maxScheduleReminders {
		return fmt.Errorf("第 %d 行，每条记录最多设置 %d 个提醒", c.line, maxScheduleReminders)
	}
	offsets := make([]int, 0, len(c.alarms))
	for i, alarm := range c.alarms {
		lead, err := icalAlarmMinutes(c, alarm)
		if err != nil {
			return err
		}
		if task := s.Task; task != nil {
			due := strings.EqualFold(alarm.get("TRIGGER").params["RELATED"], "END")
			if i > 0 && due != task.DueAlarm {
				return alarm.get("TRIGGER").fail("同一待办的提醒应统一按开始或截止计算")
			}
			task.DueAlarm = due
		}
		offsets = append(offsets, *lead)
	}
	return s.setOffsets(offsets)
}

func icalAlarmMinutes(c, alarm *icalComponent) (*int, error) {
	if len(alarm.props["ACTION"]) != 1 || !strings.EqualFold(alarm.get("ACTION").value, "DISPLAY") {
		return nil, fmt.Errorf("第 %d 行，仅支持 DISPLAY 窗口提醒", alarm.line)
	}
	if len(alarm.props["TRIGGER"]) != 1 || alarm.get("REPEAT").number != 0 || alarm.get("DURATION").number != 0 {
		return nil, fmt.Errorf("第 %d 行，仅支持一个相对开始时间的提醒", alarm.line)
	}
	p := alarm.get("TRIGGER")
	if rel := p.params["RELATED"]; rel != "" && !strings.EqualFold(rel, "START") && !(c.kind == "VTODO" && strings.EqualFold(rel, "END")) {
		return nil, p.fail("仅支持相对开始时间的提醒")
	}
	negative := strings.HasPrefix(p.value, "-")
	p.value = strings.TrimPrefix(p.value, "-")
	days, d, err := icalDuration(p)
	if err != nil {
		return nil, err
	}
	if d%time.Minute != 0 {
		return nil, p.fail("提醒提前量需要是完整分钟数")
	}
	n := days*1440 + int(d/time.Minute)
	if n > 0 && !negative {
		return nil, p.fail("不支持在开始之后提醒")
	}
	return &n, nil
}

var icalWeekdays = [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

func icalReadRule(p icalLine, start icalMoment) (ScheduleRule, error) {
	var r ScheduleRule
	if p.number == 0 {
		return r, nil
	}
	r.Interval = 1
	seen := map[string]string{}
	for _, part := range strings.Split(strings.ToUpper(p.value), ";") {
		key, v, ok := strings.Cut(part, "=")
		if !ok || v == "" || seen[key] != "" {
			return r, p.fail("重复规则格式错误或属性重复 " + key)
		}
		seen[key] = v
		switch key {
		case "FREQ":
			r.Frequency = strings.ToLower(v)
		case "WKST", "BYDAY", "BYMONTHDAY", "BYSETPOS", "BYMONTH":
			// Classified after FREQ; properties may appear in any order.
		case "INTERVAL", "COUNT":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return r, p.fail(key + " 需要正整数")
			}
			if key == "COUNT" {
				r.Count = n
			} else {
				r.Interval = n
			}
		case "UNTIL":
			cut := icalLine{number: p.number, name: "UNTIL", value: v}
			until, err := cut.moment()
			if err != nil {
				return r, err
			}
			if start.date != until.date || start.zone != "" && until.zone != "UTC" || start.zone == "" && until.zone != "" {
				return r, p.fail("UNTIL 需与开始类型相符，带时区的规则应使用 UTC 截止时刻")
			}
			limit := until.t.In(start.t.Location())
			if !start.date && limit.Format("150405") < start.t.Format("150405") {
				limit = limit.AddDate(0, 0, -1)
			}
			r.Until = day(limit)
		default:
			return r, p.fail("尚不支持重复参数 " + key)
		}
	}
	if seen["FREQ"] == "" {
		return r, p.fail("重复规则缺少 FREQ")
	}
	if err := icalPattern(&r, seen, start.t); err != "" {
		return r, p.fail(err)
	}
	if err := r.validate(start.t); err != nil {
		return r, p.fail(err.Error())
	}
	return r, nil
}

func icalPattern(r *ScheduleRule, props map[string]string, start time.Time) string {
	if week := props["WKST"]; week != "" {
		if !slices.Contains(icalWeekdays[:], week) {
			return "无效的 WKST"
		}
		if week != "MO" && r.Interval != 1 && r.Frequency == "weekly" {
			return "隔周系列只支持周一起始"
		}
	}
	if token := props["BYMONTH"]; token != "" && (r.Frequency != "yearly" || token != strconv.Itoa(int(start.Month()))) {
		return "暂不支持该 BYMONTH 组合"
	}
	days, position, monthday := props["BYDAY"], props["BYSETPOS"], props["BYMONTHDAY"]
	if monthday != "" {
		switch {
		case days != "" || position != "":
			return "无法同时使用 BYMONTHDAY 及星期筛选"
		case monthday == "-1" && r.Frequency == "monthly":
			r.Monthly = monthLast
		case monthday == strconv.Itoa(start.Day()) && (r.Frequency == "monthly" || r.Frequency == "yearly"):
		default:
			return "暂不支持该 BYMONTHDAY 组合"
		}
	}
	if days == "" {
		if position != "" {
			return "缺少 BYDAY，不能应用 BYSETPOS"
		}
		return ""
	}
	if r.Frequency == "monthly" {
		w := icalWeekdays[start.Weekday()]
		if days == w && position != "" {
			days = position + days
			position = ""
		}
		switch {
		case days == "MO,TU,WE,TH,FR" && position == "-1":
			r.Monthly = monthLastWorkday
		case position != "":
			return "暂不支持该月度 BYSETPOS 组合"
		case days == "-1"+w:
			r.Monthly = monthLastWeekday
		case days == strconv.Itoa((start.Day()-1)/7+1)+w:
			r.Monthly = monthNth
		default:
			return "月度星期规则与首次日期不符，或不在支持范围内"
		}
		return ""
	}
	if r.Frequency == "daily" && r.Interval == 1 {
		r.Frequency = "weekly"
	}
	if r.Frequency != "weekly" || position != "" {
		return "不支持此频率下的 BYDAY 组合"
	}
	for _, token := range strings.Split(days, ",") {
		n := slices.Index(icalWeekdays[:], token)
		if n < 0 {
			return "每周规则中的星期无效"
		}
		r.Weekdays = append(r.Weekdays, time.Weekday(n))
	}
	return ""
}
