package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func captureMeeting(t *testing.T, collection bool) harness {
	t.Helper()
	h := setup(t)
	if collection {
		h.do("open", "learn")
		h.tt.Key(ui.Cmd, ui.KeyN)
		h.settle()
	} else {
		h.do("new", "")
	}
	if !h.tt.Focused("快速新建标题") {
		t.Fatal("capture not focused")
	}
	h.tt.Type("下周三下午3点到5点 开源讨论")
	h.btn("新建日程")
	if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "quick" || !h.tt.Focused("日程语句") || !h.tt.HasText("15:00") {
		t.Fatal("capture not forwarded", h.modal.Peek(), h.tt.Texts())
	}
	return h
}

func TestAgendaCaptureQuickCommit(t *testing.T) {
	h := captureMeeting(t, true)
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "schedule" || h.agenda.editor.title.Peek() != "开源讨论" || !h.tt.Focused("标题") {
		t.Fatal("wrong schedule focus", h.modal.Peek())
	}
	h.btn("保存日程")
	if h.modal.Peek() != "agenda" || len(h.undo) != 1 {
		t.Fatal("expected one edit")
	}
	entry := h.field.Board.Entries[len(h.field.Board.Entries)-1]
	if entry.Title != "开源讨论" || entry.At != "2026-12-30T15:00" || !slices.Contains(h.field.collection("learn").Query.Include, entry.ID) {
		t.Fatal(entry)
	}
	h.key(ui.KeyEscape)
	if h.v.Page != "collection" || h.v.ID != "learn" || h.modal.Peek() != "" || h.work.createIn != "" {
		t.Fatal("capture origin leaked", h.v, h.work.createIn)
	}
}

func TestAgendaCaptureCancellationDoesNotRetainCollection(t *testing.T) {
	for _, step := range []string{"quick", "schedule", "ics"} {
		t.Run(step, func(t *testing.T) {
			h := captureMeeting(t, true)
			before := syncFingerprint(h.field)
			switch step {
			case "schedule":
				h.key(ui.KeyEnter)
				h.key(ui.KeyEscape)
				if h.modal.Peek() == "discard" {
					h.btn("放弃")
				}
			case "quick":
				h.key(ui.KeyEscape)
			case "ics":
				h.btn("日历文件")
				h.key(ui.KeyEscape)
			}
			if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "" || syncFingerprint(h.field) != before {
				t.Fatal("cancellation changed context", h.modal.Peek(), h.agenda.panel.Peek())
			}
			h.key(ui.KeyQ)
			if !h.tt.Focused("日程语句") {
				t.Fatal("calendar keyboard unavailable")
			}
			h.tt.Type("明天 16:30 无关日程")
			h.key(ui.KeyEnter)
			h.btn("保存日程")
			e := h.field.Board.Entries[len(h.field.Board.Entries)-1]
			if e.Title != "无关日程" || slices.Contains(h.field.collection("learn").Query.Include, e.ID) || h.agenda.createIn != "" || h.work.createIn != "" {
				t.Fatal("cancelled collection leaked into next event", h.agenda.createIn, h.work.createIn, e.Title)
			}
		})
	}
}

func TestAgendaReturnThroughICSAndWriting(t *testing.T) {
	h := captureMeeting(t, false)
	h.key(ui.KeyEscape)
	h.btn("日历文件")
	payload := calendarTestText(icalTestEvent("origin", ":20261222T110000", "DURATION:PT2H") + "\n" + taskICalendar("work", "开源清单", "DUE;VALUE=DATE:20261222"))
	h.agenda.exchange.preview(&h.field, payload)
	h.settle()
	h.btn("新建导入日历")
	h.tt.Type("社区")
	h.btn("导入所选日程")
	id := existingICalUIDs(&h.field)["origin"]
	taskID := existingICalUIDs(&h.field)["work"]
	for _, target := range []string{id, taskID} {
		item := h.field.entry(target)
		if item == nil {
			t.Fatal("missing imported record")
		}
		spec := h.field.Schedules[target]
		guard := syncFingerprint(spec)
		title := "2026-12-22 日程 11:00 " + item.Title
		if target == taskID {
			title = "2026-12-22 截止 " + item.Title
		}
		h.btn(title)
		if !h.tt.HasText("社区") {
			t.Fatal("missing source calendar", h.tt.Texts())
		}
		h.btn("进入写作")
		h.tt.Advance(time.Second)
		h.tt.Type("添加跟进说明")
		h.btn("保存条目")
		h.tt.Advance(time.Second)
		if h.modal.Peek() != "agenda" || !strings.Contains(h.field.entry(target).Note, "跟进说明") || guard != syncFingerprint(h.field.Schedules[target]) {
			t.Fatal("writing changed timing or failed to return", h.modal.Peek())
		}
		h.btn("日历文件")
		h.btn("日历文件内容")
		h.tt.Type(string(payload))
		h.btn("预览日历")
		if len(h.agenda.exchange.chosen()) != 0 {
			t.Fatal("unchanged file would replace local writing")
		}
		h.key(ui.KeyEscape)
		h.key(ui.KeyQ)
		if !h.tt.Focused("日程语句") {
			t.Fatal("lost keyboard after canceling ICS")
		}
		h.key(ui.KeyEscape)
	}
	if writes := h.tt.OwnedWrites(); len(writes) > 0 {
		t.Fatal(writes)
	}
}
