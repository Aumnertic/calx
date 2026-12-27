package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestCalendarResizeInPlace(t *testing.T) {
	h := agendaRig(t)
	h.btn("新建 2026-12-22 10:00 日程")
	h.tt.Type("技术讨论")
	h.btn("时长 2 小时")
	h.btn("保存日程")
	m := h.agenda
	check := func(begin, end string) {
		t.Helper()
		d := m.editor
		if d == nil || d.start.Peek() != begin || d.end.Peek() != end {
			t.Fatal("resize", h.modal.Peek(), d)
		}
	}
	from := calendarPoint(h, "调整结束 2026-12-22 日程 10:00 技术讨论")
	r, ok := h.tt.Find("新建 2026-12-22 14:30 日程")
	if !ok {
		t.Fatal("missing slot")
	}
	to := ui.Point{X: r.X + 1, Y: r.Center().Y}
	h.tt.Drag(from, to)
	h.settle()
	check("2026-12-22 10:00", "2026-12-22 14:30")
	h.btn("保存日程")
	h.key(ui.KeyD)
	from = calendarPoint(h, "调整开始 2026-12-22 日程 10:00 技术讨论")
	r, ok = h.tt.Find("新建 2026-12-22 09:30 日程")
	if !ok {
		t.Fatal("missing slot")
	}
	h.tt.Drag(from, ui.Point{X: r.Center().X, Y: r.Y + 1})
	h.settle()
	check("2026-12-22 09:30", "2026-12-22 14:30")
	h.btn("保存日程")
	if len(h.undo) != 3 {
		t.Fatal("lost undo step")
	}
	if writes := h.tt.OwnedWrites(); len(writes) != 0 {
		t.Error("writes during render", writes)
	}
}
func TestCalendarResizeRightContinuation(t *testing.T) {
	f := scheduledField(t, "2026-12-26T20:00", Schedule{End: "2026-12-27T02:00", Rule: ScheduleRule{Frequency: "weekly", Interval: 1}})
	items := f.scheduleDays(now, now.AddDate(0, 0, 2))
	if len(items) != 2 {
		t.Fatal(items)
	}
	last := appointmentEdge{item: items[1]}
	if !last.editable() || last.scope(&f) != scheduleOne {
		t.Fatal("not editable")
	}
	if (appointmentEdge{item: items[0]}).editable() || (appointmentEdge{item: items[1], start: true}).editable() {
		t.Fatal("editable segment boundary")
	}
	proposal, err := last.proposal(&f, scheduleTarget{date: items[1].date, minute: 180}, 180)
	if err != nil || proposal.end.Sub(proposal.start) != 7*time.Hour {
		t.Fatal(err, proposal)
	}
	if _, err := last.proposal(&f, scheduleTarget{date: now, minute: 60}, 60); err == nil {
		t.Fatal("crossed day")
	}
}
