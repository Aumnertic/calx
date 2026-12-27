package main

import (
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type icalRecord struct {
	update   *icalUpdate
	event    Entry
	spec     Schedule
	problem  string
	conflict string
	selected bool
}

func calendarUID(e Entry, s Schedule) string {
	if s.UID != "" {
		return s.UID
	}
	// Identical local events keep the same UID across exports, including
	// after a title or time change. The containing file name is irrelevant.
	return base64.RawURLEncoding.EncodeToString([]byte(e.ID)) + "@desk.aumn.cal"
}

func (c *icalComponent) supported() error {
	for _, key := range []string{"UID", "SUMMARY", "DESCRIPTION", "LOCATION", "DTSTART", "DTEND", "DURATION", "RRULE", "RECURRENCE-ID", "STATUS"} {
		if props := c.props[key]; len(props) > 1 {
			return props[1].fail("同一事件的此属性重复")
		}
	}
	for _, key := range []string{"EXRULE", "RDATE", "X-MOZ-SNOOZE-TIME"} {
		if p := c.get(key); p.number != 0 {
			return p.fail("暂不支持，未导入该系列")
		}
	}
	if p := c.get("STATUS"); p.number != 0 {
		switch strings.ToUpper(p.value) {
		case "CONFIRMED":
		case "CANCELLED":
			if c.get("RECURRENCE-ID").number == 0 {
				return p.fail("事件已取消，不会删除本地内容")
			}
		default:
			return p.fail("未确认的事件不会作为已安排的日程导入")
		}
	}
	if p := c.get("RECURRENCE-ID"); p.params["RANGE"] != "" {
		return p.fail("请先将此次及以后拆为独立系列")
	}
	return nil
}

func (c *icalComponent) classification() (string, error) {
	if len(c.props["CLASS"]) > 1 {
		return "", c.get("CLASS").fail("重复的公开范围")
	}
	p := c.get("CLASS")
	switch v := strings.ToUpper(p.value); v {
	case "", "PUBLIC":
		return "", nil
	case "PRIVATE", "CONFIDENTIAL":
		return v, nil
	default:
		return "", p.fail("无法识别公开范围，请核对源日历")
	}
}

func icalOriginal(p icalLine, start icalMoment) (string, error) {
	t, err := p.inZone(start)
	if err != nil {
		return "", err
	}
	if t.Format("150405") != start.t.Format("150405") {
		return "", p.fail("例外时间与系列原始开始时刻不一致")
	}
	return day(t), nil
}

func icalException(c *icalComponent, start icalMoment, base icalRecord) (string, ScheduleException, error) {
	var x ScheduleException
	if err := c.supported(); err != nil {
		return "", x, err
	}
	key, err := icalOriginal(c.get("RECURRENCE-ID"), start)
	if err != nil {
		return "", x, err
	}
	if c.get("RRULE").number != 0 || c.get("EXDATE").number != 0 {
		return "", x, fmt.Errorf("第 %d 行，单次调整不能另设重复规则", c.line)
	}
	if strings.EqualFold(c.get("STATUS").value, "CANCELLED") {
		x.Canceled = true
		return key, x, nil
	}
	if c.get("DTSTART").number == 0 {
		return "", x, fmt.Errorf("第 %d 行，调整后的日程缺少 DTSTART", c.line)
	}
	at, err := c.get("DTSTART").moment()
	if err != nil {
		return "", x, err
	}
	if !at.date && at.zone != start.zone {
		if start.date {
			return "", x, c.get("DTSTART").fail("全天系列中的单次时刻需为浮动时间")
		}
		at.t, err = c.get("DTSTART").inZone(start)
		if err != nil {
			return "", x, err
		}
		at.zone = start.zone
	}
	x.At = scheduleStamp(at.t, at.date)
	if x.End, err = icalEnd(c, at); err != nil {
		return "", x, err
	}
	if text, err := icalText(c.get("SUMMARY")); err != nil {
		return "", x, err
	} else if text != base.event.Title {
		x.Title = text
	}
	if c.get("DESCRIPTION").number > 0 {
		note, err := icalText(c.get("DESCRIPTION"))
		if err != nil {
			return "", x, err
		}
		if note != base.event.Note {
			x.Note = &note
		}
	}
	if p := c.get("LOCATION"); p.number != 0 {
		if location, err := icalText(p); err != nil || location != base.spec.Location {
			return "", x, p.fail("暂不支持单次改变地点")
		}
	}
	if p := c.get("CLASS"); p.number != 0 {
		if class, err := c.classification(); err != nil || class != base.spec.Class {
			return "", x, p.fail("暂不支持单次改变公开范围")
		}
	}
	if len(c.alarms) > 0 {
		var alerts Schedule
		if err := alerts.readICalAlarms(c); err != nil {
			return "", x, err
		}
		if !slices.Equal(base.spec.reminderOffsets(), alerts.reminderOffsets()) {
			return "", x, fmt.Errorf("第 %d 行，暂不支持单次改变提醒", c.line)
		}
	}
	return key, x, nil
}

func decodeICalGroup(uid string, components []*icalComponent) (icalRecord, error) {
	var main *icalComponent
	var result icalRecord
	for _, c := range components {
		if c.kind == "VTODO" {
			if len(components) != 1 {
				return result, c.get("UID").fail("同一 UID 出现多条待办或与日程重复")
			}
			return decodeICalTask(uid, c)
		}
	}
	for _, c := range components {
		if c.get("RECURRENCE-ID").number != 0 {
			continue
		}
		if main != nil {
			return result, c.get("UID").fail("同一 UID 存在多个主事件，已跳过")
		}
		main = c
	}
	if main == nil {
		return result, errors.New("只有单次调整，缺少系列主事件")
	}
	if err := main.supported(); err != nil {
		return result, err
	}
	if main.get("DTSTART").number == 0 {
		return result, fmt.Errorf("第 %d 行，事件缺少 DTSTART", main.line)
	}
	at, err := main.get("DTSTART").moment()
	if err != nil {
		return result, err
	}
	title, err := icalText(main.get("SUMMARY"))
	if err != nil {
		return result, err
	}
	if strings.TrimSpace(title) == "" {
		title = "未命名日程"
	}
	note, err := icalText(main.get("DESCRIPTION"))
	if err != nil {
		return result, err
	}
	result.event = Entry{Title: title, Note: note, At: scheduleStamp(at.t, at.date), Kind: "event", Source: "iCalendar"}
	spec := &result.spec
	spec.UID, spec.Zone = uid, at.zone
	if spec.Class, err = main.classification(); err != nil {
		return result, err
	}
	if spec.Location, err = icalText(main.get("LOCATION")); err != nil {
		return result, err
	}
	if spec.End, err = icalEnd(main, at); err != nil {
		return result, err
	}
	if spec.Rule, err = icalReadRule(main.get("RRULE"), at); err != nil {
		return result, err
	}
	if err = spec.readICalAlarms(main); err != nil {
		return result, err
	}
	if len(components) > 1 || len(main.props["EXDATE"]) > 0 {
		spec.Exceptions = map[string]ScheduleException{}
	}
	for _, p := range main.props["EXDATE"] {
		for _, value := range strings.Split(p.value, ",") {
			p.value = value
			original, err := icalOriginal(p, at)
			if err != nil {
				return result, err
			}
			spec.Exceptions[original] = ScheduleException{Canceled: true}
		}
	}
	for _, c := range components {
		if c == main {
			continue
		}
		original, x, err := icalException(c, at, result)
		if err != nil {
			return result, err
		}
		if existing, ok := spec.Exceptions[original]; ok && (!existing.Canceled || !x.Canceled) {
			return result, c.get("RECURRENCE-ID").fail("同一日期存在互相冲突的例外")
		}
		spec.Exceptions[original] = x
	}
	return result, spec.validate(result.event.At)
}

func icalReadRows(data []byte) ([]icalRecord, []string, error) {
	raw, err := readICalendar(data)
	if err != nil {
		return nil, nil, err
	}
	var records []icalRecord
	var keys []string
	groups := map[string][]*icalComponent{}
	for _, c := range raw.events {
		uid, err := icalText(c.get("UID"))
		if err != nil || strings.TrimSpace(uid) == "" || strings.ContainsAny(uid, "\n\r\x00") {
			records = append(records, icalRecord{problem: fmt.Sprintf("第 %d 行，UID 缺失或无效", c.line)})
			continue
		}
		if groups[uid] == nil {
			keys = append(keys, uid)
		}
		groups[uid] = append(groups[uid], c)
	}
	for _, uid := range keys {
		r, err := decodeICalGroup(uid, groups[uid])
		if err != nil {
			r.problem = err.Error()
			r.event.Title = cmp.Or(r.event.Title, "UID "+shortAgendaText(uid, 40))
		}
		records = append(records, r)
	}
	return records, raw.notices, nil
}

func icalUntil(r ScheduleRule, start time.Time, allDay bool, zone string) string {
	date, _ := time.Parse(dateFormat, r.Until)
	if allDay {
		return date.Format(icalDate)
	}
	// The local rule includes every valid start on this calendar day.
	// Convert the end of that civil day to UTC for a zoned DTSTART.
	cut := time.Date(date.Year(), date.Month(), date.Day()+1, 0, 0, 0, 0, start.Location()).Add(-time.Second)
	if zone != "" {
		return cut.UTC().Format(icalTime + "Z")
	}
	return cut.Format(icalTime)
}
