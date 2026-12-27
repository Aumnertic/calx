package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLocalCalendarValidation(t *testing.T) {
	f := scheduledField(t, "2026-12-26T10:00", Schedule{End: "2026-12-26T11:00"})
	old := syncJSON(t, f)
	if strings.Contains(string(old), "\"calendars\"") {
		t.Fatal("implicit default changed old data")
	}
	for _, c := range []LocalCalendar{
		{ID: "local", Name: "", Color: "rose"},
		{ID: "x", Name: "本地日历", Color: "rose"},
		{ID: "x", Name: "bad", Color: "unknown"},
		{ID: "+new", Name: "bad", Color: "rose"},
	} {
		w := f.clone()
		if _, err := w.putCalendar(c); err == nil {
			t.Fatal("accepted invalid group", c)
		}
	}
	id, err := f.putCalendar(LocalCalendar{Name: "学习", Color: "amber"})
	if err != nil {
		t.Fatal(err)
	}
	oldSpec := f.Schedules["work"]
	oldSpec.Calendar = id
	f.Schedules["work"] = oldSpec
	round, err := decode(syncJSON(t, f))
	if err != nil || round.localCalendar(id).Name != "学习" {
		t.Fatal(err)
	}
	round.Calendars = nil
	if _, err := decode(syncJSON(t, round)); err == nil {
		t.Fatal("orphaned calendar")
	}
}

func TestLocalCalendarControls(t *testing.T) {
	h := agendaRig(t)
	h.btn("管理日历")
	h.btn("添加日历")
	h.tt.Type("课程")
	h.btn("颜色 松石")
	h.btn("保存日历")
	if len(h.field.Calendars) != 1 || h.field.Calendars[0].Color != "sage" {
		t.Fatal("creation", h.field.Calendars)
	}
	id := h.field.Calendars[0].ID
	h.btn("编辑日历 课程")
	h.tt.Type("课程实验")
	h.btn("颜色 琥珀")
	h.btn("保存日历")
	if h.field.localCalendar(id).Name != "课程实验" {
		t.Fatal(h.field.Calendars)
	}
	h.shot("agenda-calendars")
	h.key(ui.KeyEscape)
	h.btn("新建 2026-12-22 10:00 日程")
	h.tt.Type("操作系统")
	h.btn("归入 课程实验")
	h.btn("重复 · 每周")
	h.btn("保存日程")
	items := h.field.scheduleDays(parseDay("2026-12-22"), parseDay("2026-12-23"))
	if len(items) != 1 || items[0].calendarName(&h.field) != "课程实验" || items[0].calendarColor(&h.field) != h.field.localCalendar(id).tint() {
		t.Fatal("wrong membership", items)
	}
	h.btn("管理日历")
	h.btn("隐藏日历 课程实验")
	if h.field.calendarVisible(items[0].id) || len(h.agenda.visible.days[items[0].date]) != 0 || len(h.agenda.all.days[items[0].date]) == 0 {
		t.Fatal("visibility mutated data")
	}
	h.btn("显示日历 课程实验")
	if !h.field.calendarVisible(items[0].id) {
		t.Fatal("failed to show calendar")
	}
	h.btn("导出日历 课程实验")
	if x := h.agenda.exchange; x == nil || x.exportID != id || len(x.chosen()) != 1 || len(x.rows) != 1 {
		t.Fatal("wrong calendar exported")
	}
	h.key(ui.KeyEscape)
	h.btn("2026-12-22 日程 10:00 操作系统")
	h.btn("编辑整个系列")
	h.btn("归入 本地日历")
	h.btn("保存日程")
	changed := h.field.Schedules[items[0].id]
	if changed.Calendar != "" || changed.Rule.Frequency != "weekly" {
		t.Fatal("lost series on reassignment", changed)
	}
}

func sampleICalUpdate(summary, description string) []byte {
	return calendarTestText("BEGIN:VEVENT\nUID:quarterly@cal\nSUMMARY:" + summary + "\nDESCRIPTION:" + description + "\nDTSTAMP:20261201T000000Z\nDTSTART:20261226T130000\nDTEND:20261226T134500\nRRULE:FREQ=WEEKLY;COUNT=5\nEXDATE:20270102T130000\nEND:VEVENT")
}

func TestICalendarUpdateUsesIndependentBaselines(t *testing.T) {
	f := empty()
	x := newICalExchange()
	x.preview(&f, sampleICalUpdate("实验", "旧的说明"))
	x.destination.Set(newCalendarChoice)
	x.name.Set("社团")
	stored, err := x.candidate(f)
	if err != nil || len(stored.Calendars) != 1 {
		t.Fatal("new owner import", err)
	}
	id := stored.Board.Entries[0].ID
	before := stored.Schedules[id]
	if before.Calendar != stored.Calendars[0].ID || before.UID == "" || len(before.ImportBase) != len(icalColumns) {
		t.Fatal("lost metadata", before)
	}
	stored.entry(id).Title = "我修改的标题"
	x.preview(&stored, sampleICalUpdate("实验", "旧的说明"))
	if x.rows[0].update != nil || len(x.chosen()) != 0 {
		t.Fatal("unchanged file would overwrite local edit")
	}
	x.preview(&stored, sampleICalUpdate("外部修改", "新说明"))
	r := &x.rows[0]
	if r.update == nil || r.selected || len(r.update.fields) != 2 || !r.update.fields[0].conflict || r.update.fields[0].take || !r.update.fields[1].take {
		t.Fatal("wrong review defaults", r)
	}
	r.selected = true
	out, err := x.candidate(stored)
	if err != nil || out.entry(id).Title != "我修改的标题" || out.entry(id).Note != "新说明" {
		t.Fatal(err, out.entry(id))
	}
	after := out.Schedules[id]
	if after.Calendar != before.Calendar || !maps.Equal(after.Exceptions, before.Exceptions) || before.ImportBase["title"] != after.ImportBase["title"] || before.ImportBase["note"] == after.ImportBase["note"] {
		t.Fatal("changed unrelated metadata", after)
	}
	if _, err := x.candidate(out); err == nil {
		t.Fatal("accepted stale preview")
	}
	x.preview(&out, sampleICalUpdate("外部修改", "新说明"))
	if len(x.rows[0].update.fields) != 1 {
		t.Fatal("unselected conflict lost")
	}
}

func TestICalendarReviewRequiresExplicitChoice(t *testing.T) {
	h := agendaRig(t)
	h.btn("日历文件")
	h.agenda.exchange.preview(&h.field, sampleICalUpdate("实验", "原始"))
	h.settle()
	h.btn("新建导入日历")
	h.tt.Type("学习")
	h.shot("calendar-import-calendar")
	h.btn("导入所选日程")
	if len(h.field.Calendars) != 1 {
		t.Fatal("calendar not created")
	}
	id := h.field.Board.Entries[len(h.field.Board.Entries)-1].ID
	h.field.entry(id).Title = "本地标题"
	h.btn("日历文件")
	h.agenda.exchange.preview(&h.field, sampleICalUpdate("外部标题", "更新说明"))
	h.settle()
	h.btn("全选可用日程")
	if len(h.agenda.exchange.chosen()) != 0 {
		t.Fatal("bulk selection included update")
	}
	h.btn("复核日程 外部标题")
	h.shot("calendar-merge")
	h.btn("采用所选字段")
	h.btn("导入所选日程")
	if h.field.entry(id).Title != "本地标题" || h.field.entry(id).Note != "更新说明" {
		t.Fatal(h.field.entry(id))
	}
}
