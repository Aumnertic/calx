//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestICalendarNativeDrop(t *testing.T) {
	h := setup(t)
	before := syncFingerprint(h.field)
	dir := t.TempDir()
	drop := func(path string, data []byte) {
		t.Helper()
		name := filepath.Join(dir, path)
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		if !h.tt.DropFiles(ui.Point{X: 300, Y: 220}, name) {
			t.Fatal("drop target missing")
		}
		h.settle()
	}
	raw := calendarTestText(icalTestEvent("invite", ":20261225T143000", "DURATION:PT2H"))
	drop("calendar.ICS", raw)
	if h.modal.Peek() != "agenda" || h.agenda.panel.Peek() != "ical" || len(h.agenda.exchange.chosen()) != 1 || syncFingerprint(h.field) != before {
		t.Fatal("drop should only preview", h.modal.Peek())
	}
	h.key(ui.KeyEscape)
	drop("truncated.ics", []byte("BEGIN:VCALENDAR"))
	if !strings.Contains(h.agenda.exchange.status.Peek(), "完整") || len(h.agenda.exchange.chosen()) != 0 {
		t.Fatal("invalid drop did not clear stale selection")
	}
	h.key(ui.KeyEscape)
	drop("valid.ics", raw)
	h.btn("导入所选日程")
	if len(h.undo) != 1 || h.agenda.panel.Peek() != "" {
		t.Fatal("commit")
	}
	drop("duplicate.ics", raw)
	if len(h.agenda.exchange.chosen()) != 0 || h.agenda.exchange.rows[0].problem == "" {
		t.Fatal("identical event offered twice")
	}
	h.key(ui.KeyEscape)
	h.btn("返回原野")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.settle()
	if syncFingerprint(h.field) != before {
		t.Fatal("undo did not restore both the schedule and UID mapping")
	}
}

func TestICalendarFieldCommand(t *testing.T) {
	h := setup(t)
	h.tt.Type(">打开日历")
	h.settle()
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "agenda" {
		t.Fatal("command did not enter calendar", h.modal.Peek(), h.query.panel)
	}
	h.btn("日历文件")
	if h.agenda.panel.Peek() != "ical" {
		t.Fatal("missing file panel")
	}
	h.tt.Resize(350, 600)
	h.settle()
	h.shot("calendar-file-narrow")
	h.key(ui.KeyEscape)
	h.btn("筛选日历")
	h.btn("日历文件")
	if h.agenda.panel.Peek() != "ical" {
		t.Fatal("narrow file entry")
	}
}
