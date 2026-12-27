//go:build !js

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSyncCalDropCalendarAndUndo(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.field = empty()
	h.persist = true
	h.settle()
	row := calTestSeries()
	row.Start, row.End = calMS("2026-12-26T04:00:00Z"), calMS("2026-12-26T05:30:00Z")
	row.Zone = "Asia/Shanghai"
	row.Rule = "FREQ=DAILY;COUNT=4"
	file := syncArchive(0, calTestFile(10, row))
	h.dropImportJSON(syncJSON(t, file))
	if h.modal.Peek() != "sync" || h.field.entry("event/talk") != nil {
		t.Fatal(h.tt.Texts())
	}
	h.shot("sync-calendar-import")
	h.btn("保存副本并合并")
	if h.persistedHash != syncFingerprint(h.field) {
		t.Fatal("calendar not persisted")
	}
	second := time.UnixMilli(*row.Start).Add(24 * time.Hour).In(time.Local)
	h.openAgendaAt(second)
	h.settle()
	h.shot("sync-calendar-day")
	days := h.agenda.visible.days[parseDay(day(second))]
	if !slices.ContainsFunc(days, func(item agendaItem) bool {
		return item.id == "event/talk" && item.event != nil && item.event.original == "2026-12-27"
	}) {
		t.Fatal(days)
	}
	h.key(ui.KeyEscape)
	spec := h.field.Schedules["event/talk"]
	spec.End = "2026-12-26T14:00"
	h.field.Schedules["event/talk"] = spec
	h.flush()
	row.End = calMS("2026-12-26T07:00:00Z")
	row.Updated = 12
	h.dropImportJSON(syncJSON(t, syncArchive(10, calTestFile(13, row))))
	h.btn("下一处冲突")
	h.shot("sync-calendar-conflict")
	if !strings.Contains(strings.Join(h.tt.Texts(), " "), "14:00") {
		t.Fatal(h.tt.Texts())
	}
	h.btn("采用归档")
	h.btn("保存副本并合并")
	if h.field.Schedules["event/talk"].End != "2026-12-26T15:00" {
		t.Fatal(h.field.Schedules, h.tt.Texts())
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if h.field.Schedules["event/talk"].End != spec.End || h.field.Sync.Feeds["cal/main"].Cursor != 10 {
		t.Fatal("time range and cursor did not undo together")
	}
}
