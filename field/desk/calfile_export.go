package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// The first nine columns use the common Google Calendar event sheet.
// The trailing metadata makes Desk round trips possible. Receiving apps
// that ignore these extra columns should use ICS for precise transport.
var calendarCSVHeader = []string{"Subject", "Start Date", "Start Time", "End Date", "End Time", "All Day Event", "Description", "Location", "Private", "UID", "Time Zone", "Reminder Minutes"}

func csvStamp(t time.Time, allDay bool) (date, clock string) {
	if t.IsZero() {
		return "", ""
	}
	date = t.Format("01/02/2006")
	if allDay {
		return date, ""
	}
	if t.Second() != 0 {
		return date, t.Format("3:04:05 PM")
	}
	return date, t.Format("3:04 PM")
}

func exportCSVRecord(r icalRecord) ([]string, error) {
	e, s := r.event, r.spec
	if e.Kind != "event" || e.Status != "" {
		return nil, errors.New("CSV 仅导出有效日程，待办请改用 .ics")
	}
	if s.Rule.Frequency != "" || len(s.Exceptions) > 0 {
		return nil, errors.New("重复和单次调整需使用 .ics，以免丢失系列")
	}
	if s.Class != "" && s.Class != "PRIVATE" {
		return nil, errors.New("CSV 无法保留机密标注，请改用 .ics")
	}
	if strings.TrimSpace(e.Title) == "" {
		return nil, errors.New("CSV 日程需要标题")
	}
	if err := s.validate(e.At); err != nil {
		return nil, err
	}
	span, err := parseSchedule(e.At, s.End, s.Zone)
	if err != nil {
		return nil, err
	}
	if span.start.Nanosecond() != 0 || span.end.Nanosecond() != 0 {
		return nil, errors.New("CSV 不支持小数秒，请先调整日程时间")
	}
	zone := s.Zone
	if zone == "Local" || span.allDay {
		zone = ""
	}
	if span.allDay && !span.end.IsZero() {
		span.end = span.end.AddDate(0, 0, -1)
	} else if zone == "" {
		if _, err := time.Parse(time.RFC3339Nano, strings.Replace(e.At, " ", "T", 1)); err == nil {
			zone = "UTC"
			span.start = span.start.UTC()
			if !span.end.IsZero() {
				span.end = span.end.UTC()
			}
		}
	}
	date, at := csvStamp(span.start, span.allDay)
	end, to := csvStamp(span.end, span.allDay)
	minutes := s.reminderText()
	status := func(v bool) string {
		if v {
			return "True"
		}
		return "False"
	}
	cells := []string{e.Title, date, at, end, to, status(span.allDay), e.Note, s.Location, status(s.Class == "PRIVATE"), calendarUID(e, s), zone, minutes}
	for i, value := range cells {
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return nil, errors.New("包含 CSV 无法表示的字符")
		}
		// Never allow a title from an untrusted calendar to evaluate as a
		// formula when someone later opens this sheet in a spreadsheet.
		if trimmed := strings.TrimSpace(value); trimmed != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(trimmed)[0]) {
			return nil, fmt.Errorf("%s 列可能被表格软件视为公式，请改用 .ics", calendarCSVHeader[i])
		}
		cells[i] = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(value)
	}
	return cells, nil
}

func encodeCalendarCSV(rows []icalRecord) ([]byte, error) {
	if len(rows) == 0 {
		return nil, errors.New("请先选择日程")
	}
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	writer.UseCRLF = true
	if err := writer.Write(calendarCSVHeader); err != nil {
		return nil, err
	}
	uids := map[string]bool{}
	for _, r := range rows {
		uid := calendarUID(r.event, r.spec)
		if uids[uid] {
			return nil, errors.New("存在重复 UID，无法导出 CSV")
		}
		uids[uid] = true
		record, err := exportCSVRecord(r)
		if err != nil {
			return nil, fmt.Errorf("「%s」，%w", shortAgendaText(r.event.Title, 28), err)
		}
		if err = writer.Write(record); err != nil {
			return nil, err
		}
		if buf.Len() > icalLimit {
			return nil, errors.New("CSV 超过 12 MiB，请分批导出")
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	if buf.Len() > icalLimit {
		return nil, errors.New("CSV 超过 12 MiB，请分批导出")
	}
	return buf.Bytes(), nil
}
