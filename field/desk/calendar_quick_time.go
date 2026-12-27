package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	quickAllDay        = regexp.MustCompile("全天|整天")
	quickMissingEnd    = regexp.MustCompile(`^(?:到|至|[-~～—–])(?:\s|$)`)
	quickWrongTime     = regexp.MustCompile(`[:：][0-9０-９]+|[0-9０-９]{1,2}(?:am|pm|AM|PM)\b`)
	quickShortDuration = regexp.MustCompile(`(?:^|\s)(半|` + quickNumber + `)\s*(小时|分钟)(?:\s*(半|` + quickNumber + `\s*分))?(?:\s|$)`)
)

type quickTime struct {
	minute    int
	ambiguous bool
}

func quickReadClock(t quickToken) (quickTime, error) {
	qualifier, hourText, clockMinute, chineseMinute := t.groups[0], t.groups[1], t.groups[2], t.groups[3]
	h, valid := quickInt(hourText)
	if !valid || h > 23 {
		return quickTime{}, fmt.Errorf("「%s」的小时应在 0 到 23 之间", t.raw)
	}
	minute := 0
	if clockMinute != "" {
		minute, valid = quickInt(clockMinute)
		valid = valid && utf8.RuneCountInString(clockMinute) == 2
	} else {
		switch chineseMinute {
		case "半":
			minute = 30
		case "一刻":
			minute = 15
		case "三刻":
			minute = 45
		case "":
		default:
			minute, valid = quickInt(strings.TrimSpace(strings.TrimSuffix(chineseMinute, "分")))
		}
	}
	if !valid || minute >= 60 {
		return quickTime{}, fmt.Errorf("「%s」的分钟应在 00 到 59 之间", t.raw)
	}
	ambiguous := false
	switch qualifier {
	case "凌晨":
		if h == 12 {
			h = 0
		} else if h > 11 {
			valid = false
		}
	case "早上", "早晨", "清晨", "上午":
		if h >= 12 {
			valid = false
		}
	case "中午":
		switch {
		case h == 1 || h == 2:
			h += 12
		case h >= 11 && h <= 14:
		default:
			valid = false
		}
	case "晚上", "夜里":
		if h == 12 {
			h = 0
		} else if h >= 1 && h <= 11 {
			h += 12
		}
	case "下午", "傍晚":
		if h == 0 {
			valid = false
		} else if h < 12 {
			h += 12
		}
	default:
		// Colon notation is an explicit 24-hour clock. Bare Chinese
		// hours below twelve may require choosing AM or PM.
		ambiguous = clockMinute == "" && h >= 1 && h < 12
	}
	if !valid {
		return quickTime{}, fmt.Errorf("「%s」的时段和小时不一致，请使用 24 小时制", t.raw)
	}
	return quickTime{h*60 + minute, ambiguous}, nil
}
func quickWall(date time.Time, minute int) (time.Time, error) {
	t := time.Date(date.Year(), date.Month(), date.Day(), minute/60, minute%60, 0, 0, date.Location())
	if t.Day() != date.Day() || t.Hour()*60+t.Minute() != minute {
		return time.Time{}, errors.New("当地时钟跳过了这个时刻，请选择其他时间")
	}
	return t, nil
}

func quickEndDay(phrase string, today, start time.Time) (time.Time, error) {
	endDates, err := quickDates(phrase, today, start)
	if err != nil {
		return time.Time{}, err
	}
	for _, end := range endDates {
		if !end.Before(start) {
			return end, nil
		}
	}
	if !strings.Contains(phrase, "年") && quickCalendar.MatchString(phrase) {
		end := endDates[0]
		if date, ok := quickCivil(start.Year()+1, end.Month(), end.Day(), start.Location()); ok && end.Month() < start.Month() {
			return date, nil
		}
	}
	return time.Time{}, errors.New("结束日期早于开始日期，请补全年份")
}

func parseCalendarQuick(raw string, today, selected time.Time) quickPreview {
	var result quickPreview
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return result.fail("请写下日期、时间或日程名称")
	}
	if utf8.RuneCountInString(raw) > 1024 {
		return result.fail("输入过长，请先写日期、时间和简短标题")
	}
	today = quickMidnight(today)
	if selected.IsZero() {
		selected = today
	}
	selected = quickMidnight(selected)
	tokens := quickTokens{rest: raw}
	tokens.shorthand()
	var plan quickPlan
	if err := parseQuickReminder(tokens.take(quickReminder, false), &plan); err != nil {
		return result.fail(err.Error())
	}
	if err := quickRepeatInfo(tokens.take(quickRepeat, false), &plan); err != nil {
		return result.fail(err.Error())
	}
	duration := tokens.take(quickDuration, false)
	if duration.raw == "" {
		duration = tokens.take(quickShortDuration, false)
	}
	length := 0
	if duration.raw != "" {
		var err error
		length, err = quickMinutes(duration)
		if err != nil || length <= 0 || length > 365*1440 {
			return result.fail("时长应大于零且不超过一年")
		}
	}
	allDay := tokens.take(quickAllDay, false).raw != ""
	firstDate := tokens.take(quickDate, false)
	lastDate := tokens.take(quickDate, true)
	if lastDate.raw != "" && !lastDate.joined || quickDate.MatchString(tokens.masked()) {
		return result.fail("发现多个日期。跨日请写成“12月30日到1月2日”，标题里的日期可以加引号")
	}
	dates, err := quickDates(firstDate.raw, today, selected)
	if err != nil {
		return result.fail(err.Error())
	}
	tokens.shortRange()
	start := tokens.take(quickClock, false)
	end := tokens.take(quickClock, true)
	if end.raw != "" && !end.joined || quickClock.MatchString(tokens.masked()) {
		return result.fail("发现多个时刻，请用“到”连接起止时间")
	}
	if start.raw != "" && quickMissingEnd.MatchString(tokens.masked()) {
		return result.fail("还需要结束时间，例如 15:00 到 17:00")
	}
	if quickIncomplete.MatchString(tokens.masked()) || quickWrongTime.MatchString(tokens.masked()) {
		return result.fail("日期或时间没有写完整。可以用 12月30日 14:30，标题里有时间请加引号")
	}
	if allDay && start.raw != "" {
		return result.fail("全天和具体时刻不能同时使用")
	}
	if length > 0 && (end.raw != "" || lastDate.raw != "") {
		return result.fail("请保留结束时间和时长中的一项")
	}
	if firstDate.raw == "" && start.raw == "" && !allDay && plan.frequency == "" {
		return result.fail("请加上日期或时间，例如“明天 10:00 开会”")
	}
	if firstDate.raw == "" {
		result.tips = append(result.tips, "从日历选中的 "+selected.Format("2006.01.02")+" 开始")
	}
	plan.title = strings.TrimSpace(strings.Trim(tokens.rest, "，, "))
	if plan.title == "" {
		result.tips = append(result.tips, "标题可在编辑器中补充")
	}
	if start.raw == "" {
		plan.allDay = true
		if !allDay {
			result.tips = append(result.tips, "未写时刻，按全天预览")
		}
		if length%1440 != 0 {
			return result.fail("以小时或分钟计时，需要先写开始时间")
		}
	}
	var firstClock, lastClock quickTime
	if start.raw != "" {
		firstClock, err = quickReadClock(start)
		if err != nil {
			return result.fail(err.Error())
		}
	}
	if end.raw != "" {
		lastClock, err = quickReadClock(end)
		if err != nil {
			return result.fail(err.Error())
		}
	}
	if lastDate.raw != "" && !plan.allDay && end.raw == "" {
		return result.fail("跨日定时日程需要起止两个时刻")
	}
	minutes := []int{firstClock.minute}
	if firstClock.ambiguous {
		minutes = append(minutes, firstClock.minute+720)
	}
	for _, date := range dates {
		first := plan.firstDay(date)
		if !first.Equal(date) && firstDate.raw != "" {
			return result.fail("开始日期与每周重复的星期不一致")
		}
		last := first
		if lastDate.raw != "" {
			last, err = quickEndDay(lastDate.raw, today, first)
			if err != nil {
				return result.fail(err.Error())
			}
		}
		if plan.allDay {
			plan.start = first
			// An inclusive human date range is stored with an exclusive end.
			if length > 0 {
				plan.end = first.AddDate(0, 0, length/1440)
			} else if lastDate.raw != "" {
				plan.end = last.AddDate(0, 0, 1)
			}
			result.choices = append(result.choices, plan)
			continue
		}
		for _, minute := range minutes {
			plan.start, err = quickWall(first, minute)
			if err != nil {
				return result.fail(err.Error())
			}
			if length > 0 {
				plan.end = plan.start.Add(time.Duration(length) * time.Minute)
			} else if end.raw != "" {
				stop := lastClock.minute
				if lastClock.ambiguous && minute >= 720 && minute < 21*60 {
					stop += 720
				}
				if !end.tomorrow && stop <= minute && lastClock.ambiguous && minute >= 21*60 && stop+720 > minute {
					stop += 720
				}
				if stop == minute && first.Equal(last) && !end.tomorrow {
					return result.fail("起止时刻相同，请补充结束日期或写明次日")
				}
				endDate := last
				if end.tomorrow {
					endDate = first.AddDate(0, 0, 1)
				} else if stop < minute && first.Equal(last) {
					result.requireChoice = true
					endDate = first.AddDate(0, 0, 1)
				}
				plan.end, err = quickWall(endDate, stop)
				if err != nil {
					return result.fail(err.Error())
				}
				if !plan.end.After(plan.start) {
					return result.fail("结束时间必须晚于开始时间")
				}
			}
			result.choices = append(result.choices, plan)
		}
	}
	if result.requireChoice {
		result.tips = append(result.tips, "结束早于开始，请确认是否跨到次日")
	}
	if len(result.choices) > 1 {
		result.requireChoice = true
		result.tips = append(result.tips, "请选择具体日期和时刻")
	}
	return result
}
