package main

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Columns are recognized by semantic name. A source cannot quietly replace
// an earlier field by including its translation as a second column.
type csvCalendarField int

const (
	csvUnknown csvCalendarField = iota
	csvSubject
	csvStartDate
	csvStartTime
	csvEndDate
	csvEndTime
	csvAllDay
	csvNote
	csvLocation
	csvPrivate
	csvUID
	csvZone
	csvEndZone
	csvLead
	csvAlarmEnabled
	csvAlarmDate
	csvAlarmTime
	csvRepeat
	csvStatus
)

var csvCalendarLabels = [...]string{
	"未导入", "标题", "开始日期", "开始时间", "结束日期", "结束时间", "全天", "备注", "地点", "私人标注", "原始 UID",
	"时区", "结束时区", "提前分钟", "提醒开关", "提醒日期", "提醒时间", "重复检查", "取消检查",
}

func csvCalendarColumn(name string) csvCalendarField {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	switch key {
	case "subject", "title", "summary", "主题", "主旨", "标题", "名称", "日程标题":
		return csvSubject
	case "startdate", "start", "date", "开始日期", "起始日期", "开始", "日期":
		return csvStartDate
	case "starttime", "开始时间", "开始时刻", "起始时间":
		return csvStartTime
	case "enddate", "end", "结束日期", "终止日期", "结束":
		return csvEndDate
	case "endtime", "结束时间", "结束时刻", "终止时间":
		return csvEndTime
	case "alldayevent", "allday", "全天事件", "全天日程", "全天", "是否全天":
		return csvAllDay
	case "description", "note", "notes", "正文", "描述", "说明", "备注", "详细信息":
		return csvNote
	case "location", "place", "地点", "位置", "场所":
		return csvLocation
	case "private", "isprivate", "私人", "私有", "私密", "是否私人":
		return csvPrivate
	case "uid", "icaluid", "日程uid", "外部uid":
		return csvUID
	case "timezone", "tzid", "starttimezone", "时区", "开始时区":
		return csvZone
	case "endtimezone", "结束时区":
		return csvEndZone
	case "reminderminutes", "reminderminutesbeforestart", "提前分钟", "提醒分钟", "提前提醒分钟", "提前提醒分钟数":
		return csvLead
	case "reminderonoff", "reminderenabled", "reminder", "提醒开关", "启用提醒", "提醒":
		return csvAlarmEnabled
	case "reminderdate", "提醒日期":
		return csvAlarmDate
	case "remindertime", "提醒时间":
		return csvAlarmTime
	case "rrule", "recurrence", "recurrencerule", "recurring", "isrecurring", "重复", "重复规则", "周期性":
		return csvRepeat
	case "status", "meetingstatus", "状态", "会议状态":
		return csvStatus
	}
	return csvUnknown
}

type calendarCSV struct {
	header    []string
	fields    []csvCalendarField
	rows      []csvCalendarRow
	delimiter rune
	outlook   bool
}

type csvCalendarOptions struct {
	zone                string
	dayFirst, exclusive bool
}

type csvCalendarRow struct {
	line  int
	cells []string
}

func calendarCSVSeparator(line []byte) rune {
	quoted := false
	for _, ch := range string(line) {
		switch ch {
		case '"':
			quoted = !quoted
		case ',', ';', '\t':
			if !quoted {
				return ch
			}
		}
	}
	return 0
}

func csvBytes(raw []byte) []byte {
	return bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
}

func looksLikeCalendarCSV(raw []byte) bool {
	line, _, _ := bytes.Cut(csvBytes(raw), []byte{'\n'})
	return calendarCSVSeparator(line) != 0 && !strings.EqualFold(strings.TrimSpace(string(line)), "BEGIN:VCALENDAR")
}

func readCalendarCSV(raw []byte) (*calendarCSV, error) {
	if len(raw) > icalLimit {
		return nil, errors.New("CSV 超过 12 MiB，请分批导出")
	}
	raw = csvBytes(raw)
	if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return nil, errors.New("CSV 需要 UTF-8 编码，请在来源软件中另存为 UTF-8 CSV")
	}
	head, rest, _ := bytes.Cut(raw, []byte{'\n'})
	separator := calendarCSVSeparator(head)
	if separator == 0 {
		return nil, errors.New("CSV 表头请使用逗号、分号或制表符分列")
	}
	offset := 0
	if strings.EqualFold(strings.TrimSpace(string(head)), "sep="+string(separator)) {
		offset = 1
		raw = rest
	}
	r := csv.NewReader(bytes.NewReader(raw))
	r.Comma = separator
	r.FieldsPerRecord = -1
	table := &calendarCSV{delimiter: separator}
	header, err := r.Read()
	if err != nil || len(header) < 2 || len(header) > 128 {
		return nil, errors.New("无法读取 CSV 表头，请提供 2 到 128 列并检查引号")
	}
	seen := make(map[csvCalendarField]string)
	for i, name := range header {
		name = strings.TrimSpace(name)
		if name == "" {
			name = fmt.Sprintf("第 %d 列", i+1)
		}
		key := csvCalendarColumn(name)
		if key != csvUnknown {
			if old := seen[key]; old != "" {
				return nil, fmt.Errorf("「%s」与「%s」都表示%s，请仅保留一列", old, name, csvCalendarLabels[key])
			}
			seen[key] = name
		}
		table.header = append(table.header, name)
		table.fields = append(table.fields, key)
	}
	if seen[csvSubject] == "" || seen[csvStartDate] == "" {
		return nil, errors.New("CSV 缺少标题或开始日期。请将对应列命名为 Subject 和 Start Date，或主题和开始日期")
	}
	table.outlook = seen[csvAlarmEnabled] != "" || seen[csvAlarmDate] != ""
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var issue *csv.ParseError
			if errors.As(err, &issue) {
				return nil, fmt.Errorf("CSV 第 %d 行第 %d 列的引号不完整，请检查字段分隔和双引号", issue.Line+offset, issue.Column)
			}
			return nil, errors.New("无法读取完整 CSV，请检查引号和编码")
		}
		if len(table.rows) >= 20000 {
			return nil, errors.New("CSV 超过 20000 条，请按时间段分批导入")
		}
		n, _ := r.FieldPos(0)
		table.rows = append(table.rows, csvCalendarRow{line: n + offset, cells: record})
	}
	if len(table.rows) == 0 {
		return nil, errors.New("CSV 里只有表头，没有记录")
	}
	return table, nil
}

func (opt csvCalendarOptions) date(raw string) (string, error) {
	v := strings.NewReplacer("年", "/", "月", "/", "日", "", "-", "/", ".", "/").Replace(strings.TrimSpace(raw))
	parts := strings.Split(v, "/")
	if len(parts) != 3 {
		return "", fmt.Errorf("无法识别日期「%s」，请使用 YYYY-MM-DD", raw)
	}
	layout := "2006/1/2"
	if len(parts[0]) != 4 {
		layout = "1/2/2006"
		if opt.dayFirst {
			layout = "2/1/2006"
		}
	}
	t, err := time.Parse(layout, v)
	if err != nil || t.Year() < 1 {
		return "", fmt.Errorf("日期「%s」无效，请确认月日顺序或改用 YYYY-MM-DD", raw)
	}
	return day(t), nil
}

func csvClock(raw string) (string, error) {
	v := strings.ToUpper(strings.TrimSpace(raw))
	v = strings.NewReplacer("：", ":", "上午", "AM", "下午", "PM", " ", "", "\u202f", "", "\u00a0", "").Replace(v)
	if strings.HasPrefix(v, "AM") || strings.HasPrefix(v, "PM") {
		v = v[2:] + v[:2]
	}
	if v == "" {
		return "", nil
	}
	for _, layout := range []string{"15:04", "15:04:05", "3:04PM", "3:04:05PM"} {
		if t, err := time.Parse(layout, v); err == nil {
			if t.Nanosecond() != 0 {
				return "", fmt.Errorf("时刻「%s」含小数秒，请先调整", raw)
			}
			if t.Second() == 0 {
				return t.Format("15:04"), nil
			}
			return t.Format("15:04:05"), nil
		}
	}
	return "", fmt.Errorf("时刻「%s」无效，请使用 24 小时或 AM / PM 格式", raw)
}

func csvBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on", "是", "真", "开", "启用", "全天":
		return true, nil
	case "0", "false", "no", "off", "否", "假", "关", "关闭", "禁用":
		return false, nil
	}
	return false, fmt.Errorf("无法判断「%s」，请填写 True / False 或 是 / 否", raw)
}

func (opt csvCalendarOptions) stamp(date, clock string) (string, string, error) {
	if i := strings.IndexAny(date, "T "); i > 0 {
		if clock != "" {
			return "", "", errors.New("日期和时间两列都包含时刻，请只保留一处")
		}
		clock = strings.TrimSpace(date[i+1:])
		date = date[:i]
	}
	if date != "" {
		value, err := opt.date(date)
		if err != nil {
			return "", "", err
		}
		date = value
	}
	clock, err := csvClock(clock)
	return date, clock, err
}

type csvValues map[csvCalendarField]string

func (v csvValues) endpoints(opt csvCalendarOptions) (string, string, string, error) {
	begin, at, err := opt.stamp(v[csvStartDate], v[csvStartTime])
	if err != nil {
		return "", "", "", fmt.Errorf("开始，%w", err)
	}
	if begin == "" {
		return "", "", "", errors.New("缺少开始日期")
	}
	end, to, err := opt.stamp(v[csvEndDate], v[csvEndTime])
	if err != nil {
		return "", "", "", fmt.Errorf("结束，%w", err)
	}
	all := at == ""
	if raw := v[csvAllDay]; raw != "" {
		if all, err = csvBool(raw); err != nil {
			return "", "", "", fmt.Errorf("全天标记，%w", err)
		}
	}
	if all {
		if at != "" && at != "00:00" || to != "" && to != "00:00" {
			return "", "", "", errors.New("全天记录包含非零时刻，请核对全天标记")
		}
		if end != "" && !opt.exclusive {
			t, _ := time.Parse(dateFormat, end)
			if end < begin || end == "9999-12-31" {
				return "", "", "", errors.New("全天结束日期早于开始或超过支持范围")
			}
			end = day(t.AddDate(0, 0, 1))
		}
		return begin, end, "", nil
	}
	if at == "" {
		return "", "", "", errors.New("定时日程缺少开始时间")
	}
	if end != "" && to == "" {
		return "", "", "", errors.New("填写了结束日期，但没有结束时间")
	}
	if to != "" {
		end = cmp.Or(end, begin) + "T" + to
	}
	zone := cmp.Or(v[csvZone], strings.TrimSpace(opt.zone))
	if endZone := v[csvEndZone]; endZone != "" && endZone != zone {
		return "", "", "", errors.New("起止时区不同，请先统一为同一时区或改用 .ics 文件")
	}
	return begin + "T" + at, end, zone, nil
}

func (v csvValues) alarm(opt csvCalendarOptions, at string, zone string) ([]int, error) {
	on := v[csvAlarmEnabled]
	minutes := v[csvLead]
	date, clock := v[csvAlarmDate], v[csvAlarmTime]
	if on != "" {
		active, err := csvBool(on)
		if err != nil {
			return nil, fmt.Errorf("提醒开关，%w", err)
		}
		if !active {
			if minutes != "" {
				return nil, errors.New("提醒已关闭，但仍有提前分钟数，请核对")
			}
			// Outlook can retain disabled date/time defaults in its export.
			return nil, nil
		}
	}
	if minutes != "" {
		if date != "" || clock != "" {
			return nil, errors.New("同时设置了提前分钟和提醒日期，请保留一种")
		}
		var spec Schedule
		if err := spec.readReminderText(minutes); err != nil {
			return nil, err
		}
		return spec.reminderOffsets(), nil
	}
	if on == "" && date == "" && clock == "" {
		return nil, nil
	}
	date, clock, err := opt.stamp(date, clock)
	if err != nil {
		return nil, fmt.Errorf("提醒，%w", err)
	}
	if date == "" || clock == "" {
		return nil, errors.New("启用提醒后请提供完整提醒日期、时间，或使用提前分钟")
	}
	loc, err := scheduleZone(zone)
	if err != nil {
		return nil, err
	}
	t, err := scheduleParse(date+"T"+clock, loc)
	if err != nil {
		return nil, fmt.Errorf("提醒，%w", err)
	}
	start, err := scheduleParse(at, loc)
	if err != nil {
		return nil, err
	}
	delta := start.Sub(t)
	if delta < 0 || delta%time.Minute != 0 || delta > 30*24*time.Hour {
		return nil, errors.New("提醒需相对开始时刻提前 0 到 43200 个整分钟")
	}
	n := int(delta / time.Minute)
	return []int{n}, nil
}

func (v csvValues) decode(r *icalRecord, opt csvCalendarOptions) error {
	if strings.TrimSpace(v[csvSubject]) == "" {
		return errors.New("标题为空")
	}
	if raw := v[csvRepeat]; raw != "" && !strings.EqualFold(raw, "none") && raw != "不重复" {
		if on, err := csvBool(raw); err != nil || on {
			return errors.New("含重复规则，请改用 .ics 保留系列和例外")
		}
	}
	if x := strings.ToLower(v[csvStatus]); x != "" {
		switch x {
		case "confirmed", "active", "busy", "已确认", "已安排", "0", "1", "未开会", "非会议", "meeting", "nonmeeting", "non-meeting":
		default:
			return errors.New("状态未确认或已取消，不自动写入或删除")
		}
	}
	at, end, zone, err := v.endpoints(opt)
	if err != nil {
		return err
	}
	r.event.At = at
	r.spec.UID, r.spec.End, r.spec.Zone = v[csvUID], end, zone
	r.spec.Location = v[csvLocation]
	r.event.Note = v[csvNote]
	if raw := v[csvPrivate]; raw != "" {
		private, err := csvBool(raw)
		if err != nil {
			return fmt.Errorf("私人标注，%w", err)
		}
		if private {
			r.spec.Class = "PRIVATE"
		}
	}
	offsets, err := v.alarm(opt, at, zone)
	if err != nil {
		return err
	}
	if err := r.spec.setOffsets(offsets); err != nil {
		return err
	}
	if err := r.spec.validate(at); err != nil {
		return err
	}
	if r.spec.UID == "" {
		r.spec.UID = "csv-" + syncFingerprint(r.fingerprints()) + "@desk.aumn.cal"
	}
	return nil
}

func (table *calendarCSV) records(opt csvCalendarOptions) ([]icalRecord, []string, error) {
	if _, err := scheduleZone(strings.TrimSpace(opt.zone)); err != nil {
		return nil, nil, err
	}
	var notices []string
	generated := 0
	known := map[string]int{}
	rows := make([]icalRecord, len(table.rows))
	for i, raw := range table.rows {
		row := &rows[i]
		if len(raw.cells) != len(table.fields) {
			row.problem = fmt.Sprintf("CSV 第 %d 行有 %d 列，表头为 %d 列", raw.line, len(raw.cells), len(table.fields))
			continue
		}
		v := make(csvValues)
		for j, key := range table.fields {
			value := raw.cells[j]
			if key != csvNote && key != csvSubject && key != csvLocation {
				value = strings.TrimSpace(value)
			}
			v[key] = value
		}
		row.event = Entry{Kind: "event", Title: v[csvSubject], Source: "CSV"}
		if err := v.decode(row, opt); err != nil {
			row.problem = fmt.Sprintf("CSV 第 %d 行，%v", raw.line, err)
			continue
		}
		if v[csvUID] == "" {
			generated++
		}
		if first, exists := known[row.spec.UID]; exists {
			previous := &rows[first]
			if firstLine := table.rows[first].line; v[csvUID] == "" && previous.problem == "" {
				row.problem = fmt.Sprintf("第 %d 行与第 %d 行相同，请提供不同 UID 以保留两条", raw.line, firstLine)
			} else {
				msg := fmt.Sprintf("第 %d 行与第 %d 行的 UID 重复，已跳过，请核对原件", raw.line, firstLine)
				row.problem, previous.problem = msg, msg
			}
			continue
		}
		known[row.spec.UID] = i
	}
	if generated > 0 {
		notices = append(notices, fmt.Sprintf("有 %d 行没有 UID，按内容识别重复项。文件中变动的行可能成为新记录。", generated))
	}
	return rows, notices, nil
}
