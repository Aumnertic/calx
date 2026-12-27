package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A parse has no authority to write or navigate. The caller must choose
// one civil start, then the ordinary schedule editor validates it again.
type quickPlan struct {
	start, end                 time.Time
	allDay                     bool
	title, frequency, reminder string
	weekdays                   uint8
}
type quickPreview struct {
	choices       []quickPlan
	tips          []string
	issue         string
	requireChoice bool
}

func (p quickPreview) fail(reason string) quickPreview {
	p.choices = nil
	p.issue = reason
	return p
}

const (
	quickNumber  = "[零〇一二两三四五六七八九十廿0-9０-９]+"
	quickDigits  = "[0-9０-９]+"
	quickWeekday = "[一二三四五六日天1-7]"
	quickPart    = "(?:凌晨|清晨|早上|早晨|上午|中午|下午|傍晚|晚上|夜里)"
)

var (
	// Quoted text is opaque. It may be an event title containing words
	// such as 明天 or literal times, which must stay in the title.
	quickShorthand = regexp.MustCompile(`(?:今|明)(?:早|晚|夜)`)
	quickQuoted    = regexp.MustCompile(`"[^"]*"|「[^」]*」|“[^”]*”`)
	quickReminder  = regexp.MustCompile(`提前\s*(半|` + quickNumber + `)\s*(小时|分钟|分|天)\s*提醒`)
	quickDuration  = regexp.MustCompile(`(?:持续|时长|共)\s*(半|` + quickNumber + `)\s*(小时|分钟|分|天)(?:\s*(半|` + quickNumber + `)\s*(?:分钟|分)?)?`)
	quickRepeat    = regexp.MustCompile(`每(?:周|星期)\s*(` + quickWeekday + `(?:[、,，和]` + quickWeekday + `)*)|每周|每天|每日|每月|每年|每个工作日|工作日`)
	quickDate      = regexp.MustCompile(
		`(?:` + quickNumber + `年\s*)?` + quickNumber + `月\s*` + quickNumber + `(?:日|号)?|` +
			`[0-9０-９]{4}[-/]` + quickDigits + `[-/]` + quickDigits + `|` +
			`[0-9０-９]{1,2}/[0-9０-９]{1,2}|` +
			`(?:上上|下下|本|这|上|下)?(?:周|星期|礼拜)(?:` + quickWeekday + `|末)|` +
			`大后天|后天|明天|明日|今天|今日|昨天|前天|选中日|所选日期|(?:下个?月|本月|这个月|上个月)?` + quickNumber + `[号日]`)
	quickCalendar   = regexp.MustCompile(`^(?:(` + quickNumber + `)年\s*)?(` + quickNumber + `)月\s*(` + quickNumber + `)(?:日|号)?$`)
	quickDayInMonth = regexp.MustCompile(`^(下个?月|本月|这个月|上个月)?(` + quickNumber + `)[号日]$`)
	quickClock      = regexp.MustCompile(`(` + quickPart + `)?\s*(` + quickNumber + `)(?:[:：](` + quickDigits + `)|(?:点钟?|时)(?:\s*(半|一刻|三刻|` + quickNumber + `\s*分))?)`)
	quickShortRange = regexp.MustCompile(`(` + quickPart + `)?(` + quickNumber + `)(\s*(?:到|至|[-~～—–])\s*)(` + quickNumber + `)(点钟?|时)`)
	quickConnector  = regexp.MustCompile(`(?:到|至|[-~～—–])\s*(次日|翌日)?\s*$`)
	quickIncomplete = regexp.MustCompile(quickPart + `|全天|\d+[:：](?:\D|$)|\d+月\d+|\d+[点时]|(?:下|上|本|这)周(?:末|\s|$)`)
)

type quickTokens struct{ rest string }
type quickToken struct {
	raw              string
	groups           []string
	joined, tomorrow bool
}

func (s *quickTokens) masked() string {
	return quickQuoted.ReplaceAllStringFunc(s.rest, func(literal string) string { return strings.Repeat("_", len(literal)) })
}
func (s *quickTokens) take(re *regexp.Regexp, join bool) quickToken {
	masked := s.masked()
	match := re.FindStringSubmatchIndex(masked)
	if len(match) == 0 {
		return quickToken{}
	}
	left, right := match[0], match[1]
	token := quickToken{raw: strings.TrimSpace(s.rest[left:right])}
	for i := 2; i < len(match); i += 2 {
		value := ""
		if match[i] >= 0 {
			value = s.rest[match[i]:match[i+1]]
		}
		token.groups = append(token.groups, strings.TrimSpace(value))
	}
	if join {
		if j := quickConnector.FindStringSubmatchIndex(masked[:left]); j != nil {
			left = j[0]
			token.joined = true
			token.tomorrow = j[2] >= 0
		}
	}
	// Keep words on either side of a removed token separate without
	// modifying whitespace inside the title itself.
	l, r := strings.TrimRight(s.rest[:left], " \t"), strings.TrimLeft(s.rest[right:], " \t")
	s.rest = strings.TrimSpace(l + " " + r)
	return token
}
func (s *quickTokens) shorthand() {
	if at := quickShorthand.FindStringIndex(s.masked()); at != nil {
		phrase := []rune(s.rest[at[0]:at[1]])
		part := "晚上"
		if phrase[1] == '早' {
			part = "早上"
		}
		s.rest = s.rest[:at[0]] + string(phrase[0]) + "天" + part + s.rest[at[1]:]
	}
}
func (s *quickTokens) shortRange() {
	if pos := quickShortRange.FindStringSubmatchIndex(s.masked()); pos != nil {
		if strings.HasSuffix(s.rest[:pos[0]], ":") || strings.HasSuffix(s.rest[:pos[0]], "：") {
			return
		}
		at := pos[5]
		s.rest = s.rest[:at] + "点" + s.rest[at:]
	}
}

func quickInt(raw string) (int, bool) {
	if raw == "" || utf8.RuneCountInString(raw) > 6 {
		return 0, false
	}
	raw = strings.ReplaceAll(raw, "廿", "二十")
	decode := func(digits string) (int, bool) {
		v := 0
		for _, r := range digits {
			var n int
			switch {
			case r >= '0' && r <= '9':
				n = int(r - '0')
			case r >= '０' && r <= '９':
				n = int(r - '０')
			case r == '〇':
				n = 0
			case r == '两':
				n = 2
			default:
				n = strings.IndexRune("零一二三四五六七八九", r)
				if n < 0 {
					return 0, false
				}
				n /= 3
			}
			v = v*10 + n
		}
		return v, true
	}
	if hi, lo, has := strings.Cut(raw, "十"); has {
		if hi == "" {
			hi = "一"
		}
		if utf8.RuneCountInString(hi) > 1 || utf8.RuneCountInString(lo) > 1 {
			return 0, false
		}
		a, ok := decode(hi)
		b, ok2 := decode(lo)
		return a*10 + b, ok && ok2 && a > 0
	}
	return decode(raw)
}

func quickCivil(year int, month time.Month, day int, loc *time.Location) (time.Time, bool) {
	if year < 1 || year > 9999 || month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}
	v := time.Date(year, month, day, 0, 0, 0, 0, loc)
	return v, v.Year() == year && v.Month() == month && v.Day() == day
}
func quickMidnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
func quickMonday(today time.Time) time.Time {
	return quickMidnight(today).AddDate(0, 0, -(int(today.Weekday())+6)%7)
}
func quickWeekIndex(r rune) int {
	switch r {
	case '日', '天':
		return 6
	}
	n, ok := quickInt(string(r))
	if !ok || n < 1 || n > 7 {
		return -1
	}
	return n - 1
}

func quickDates(raw string, today, selected time.Time) ([]time.Time, error) {
	if raw == "" || raw == "选中日" || raw == "所选日期" {
		return []time.Time{selected}, nil
	}
	if offset, ok := map[string]int{"大后天": 3, "后天": 2, "明天": 1, "明日": 1, "今天": 0, "今日": 0, "昨天": -1, "前天": -2}[raw]; ok {
		return []time.Time{today.AddDate(0, 0, offset)}, nil
	}
	if strings.Contains(raw, "周") || strings.Contains(raw, "星期") || strings.Contains(raw, "礼拜") {
		index, _ := utf8.DecodeLastRuneInString(raw)
		offset := 0
		explicit := true
		switch {
		case strings.HasPrefix(raw, "下下"):
			offset = 14
		case strings.HasPrefix(raw, "上上"):
			offset = -14
		case strings.HasPrefix(raw, "下"):
			offset = 7
		case strings.HasPrefix(raw, "上"):
			offset = -7
		case strings.HasPrefix(raw, "本"), strings.HasPrefix(raw, "这"):
		default:
			explicit = false
		}
		week := quickMonday(today).AddDate(0, 0, offset)
		if index == '末' {
			return []time.Time{week.AddDate(0, 0, 5), week.AddDate(0, 0, 6)}, nil
		}
		first := week.AddDate(0, 0, quickWeekIndex(index))
		if !explicit && first.Before(today) {
			return []time.Time{first, first.AddDate(0, 0, 7)}, nil
		}
		return []time.Time{first}, nil
	}
	var y, m, d string
	if match := quickCalendar.FindStringSubmatch(raw); match != nil {
		y, m, d = match[1], match[2], match[3]
	} else if match := quickDayInMonth.FindStringSubmatch(raw); match != nil {
		pivot := time.Date(selected.Year(), selected.Month(), 1, 0, 0, 0, 0, selected.Location())
		if match[1] != "" {
			pivot = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
			delta := map[string]int{"下个月": 1, "下月": 1, "上个月": -1}[match[1]]
			pivot = pivot.AddDate(0, delta, 0)
		}
		y, m, d = pivot.Format("2006"), pivot.Format("1"), match[2]
	} else {
		parts := strings.FieldsFunc(raw, func(r rune) bool { return r == '-' || r == '/' })
		switch len(parts) {
		case 2:
			m, d = parts[0], parts[1]
		case 3:
			y, m, d = parts[0], parts[1], parts[2]
		default:
			return nil, errors.New("请给出有效日期")
		}
	}
	year := selected.Year()
	if y != "" {
		year, _ = quickInt(y)
	}
	month, _ := quickInt(m)
	date, _ := quickInt(d)
	first, ok := quickCivil(year, time.Month(month), date, today.Location())
	if !ok {
		return nil, fmt.Errorf("日期「%s」在 %d 年不存在", raw, year)
	}
	choices := []time.Time{first}
	if y == "" && year == today.Year() && first.Before(today) {
		if later, valid := quickCivil(year+1, time.Month(month), date, today.Location()); valid {
			choices = append(choices, later)
		}
	}
	return choices, nil
}

func quickMinutes(t quickToken) (int, error) {
	amount, unit := t.groups[0], t.groups[1]
	units := map[string]int{"天": 1440, "小时": 60, "分": 1, "分钟": 1}
	n, ok := quickInt(amount)
	if amount == "半" && unit == "小时" {
		return 30, nil
	}
	if !ok {
		return 0, errors.New("请检查时长中的数字")
	}
	duration := n * units[unit]
	if len(t.groups) > 2 && t.groups[2] != "" {
		extra, valid := quickInt(t.groups[2])
		if t.groups[2] == "半" {
			extra, valid = 30, true
		}
		if unit != "小时" || !valid || extra >= 60 {
			return 0, errors.New("请将时长写成 1 小时 30 分钟或 90 分钟")
		}
		duration += extra
	}
	return duration, nil
}

func quickRepeatInfo(token quickToken, p *quickPlan) error {
	switch token.raw {
	case "":
		return nil
	case "每天", "每日":
		p.frequency = "daily"
	case "每月":
		p.frequency = "monthly"
	case "每年":
		p.frequency = "yearly"
	case "每个工作日", "工作日":
		p.frequency = "weekly"
		p.weekdays = 0b0111110
	default:
		p.frequency = "weekly"
		for _, ch := range token.groups[0] {
			if index := quickWeekIndex(ch); index >= 0 {
				p.weekdays |= 1 << ((index + 1) % 7)
			}
		}
	}
	return nil
}

func (p quickPlan) firstDay(start time.Time) time.Time {
	if p.weekdays == 0 {
		return start
	}
	for i := range 7 {
		day := start.AddDate(0, 0, i)
		if p.weekdays&(1<<day.Weekday()) != 0 {
			return day
		}
	}
	return start
}

func parseQuickReminder(t quickToken, p *quickPlan) error {
	if t.raw == "" {
		return nil
	}
	n, err := quickMinutes(t)
	if err != nil || n > 30*1440 {
		return errors.New("提前提醒应在 0 到 30 天内")
	}
	p.reminder = strconv.Itoa(n)
	return nil
}
