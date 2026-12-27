//go:build !js

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAgendaRestartEditingAndExchange(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.flush()
	h.openAgendaAt(parseDay("2026-12-22"))
	h.settle()
	h.btn("日历文件")
	payload := calendarTestText(icalTestEvent("orbit", ":20261222T110000", "DURATION:PT1H\nCLASS:PRIVATE") +
		"\n" + taskICalendar("task", "整理日志", "DUE:20261222T190000\n"+taskAlarm))
	h.agenda.exchange.preview(&h.field, payload)
	h.settle()
	h.btn("新建导入日历")
	h.tt.Type("社区安排")
	h.btn("导入所选日程")
	if h.readErr != "" || len(h.field.Calendars) != 1 {
		t.Fatal("persistent import failed", h.readErr)
	}
	restored := loadWorkspace()
	if restored.readErr != "" || syncFingerprint(restored.field) != syncFingerprint(h.field) {
		t.Fatal("wrong restored content", restored.readErr)
	}
	ids := existingICalUIDs(&restored.field)
	taskID, meeting := ids["task"], ids["orbit"]
	if taskID == "" || meeting == "" {
		t.Fatal(ids)
	}
	second := harness{state: restored, tt: ui.NewTester(restored.mount, 1360, 900), t: t}
	t.Cleanup(second.tt.Close)
	second.settle()
	second.openAgendaAt(parseDay("2026-12-22"))
	second.settle()
	second.btn("管理日历")
	second.btn("编辑日历 社区安排")
	second.tt.Type("开源社区")
	second.key(ui.KeyEnter)
	second.btn("管理日历待办")
	second.btn("管理待办 整理日志")
	second.btn("待办标题")
	second.tt.Key(ui.Cmd, ui.KeyA)
	second.tt.Type("整理正式日志")
	second.btn("15 分")
	second.btn("保存待办日历")
	if second.readErr != "" || second.agenda.panel.Peek() != "" || second.field.entry(taskID).Title != "整理正式日志" {
		t.Fatal("edit failed", second.readErr, second.agenda.panel.Peek())
	}
	second.btn("2026-12-22 日程 11:00 读书会 orbit")
	second.btn("进入写作")
	second.tt.Advance(time.Second)
	second.tt.Type("第二次打开后写下的备注")
	second.btn("保存条目")
	second.tt.Advance(time.Second)
	if second.modal.Peek() != "agenda" {
		t.Fatal("return failed", second.modal.Peek())
	}
	latest := loadWorkspace()
	owner := latest.field.Schedules[taskID].Calendar
	if latest.readErr != "" || latest.field.localCalendar(owner).Name != "开源社区" ||
		latest.field.Schedules[meeting].Calendar != owner || latest.field.Schedules[meeting].Class != "PRIVATE" ||
		latest.field.Schedules[taskID].reminderText() != "30, 15" || latest.field.entry(taskID).Title != "整理正式日志" ||
		!strings.Contains(latest.field.entry(meeting).Note, "第二次打开后") {
		t.Fatal("restart lost calendar metadata", latest.readErr)
	}
	x := newICalExchange()
	x.preview(&latest.field, payload)
	if len(x.chosen()) != 0 || x.rows[0].update != nil || x.rows[1].update != nil {
		t.Fatal("local edits incorrectly identified as remote updates")
	}
}

func TestAgendaCSVFileDropAndCancellation(t *testing.T) {
	syncTestHome(t)
	h := setup(t)
	h.persist = true
	h.flush()
	data := []byte("Subject,Start Date,Start Time,End Time,Time Zone\n研究会,12/26/2026,10:15,12:00,UTC\n")
	file := filepath.Join(t.TempDir(), "event.CSV")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	before, err := loadFile()
	if err != nil {
		t.Fatal(err)
	}
	if !h.tt.DropFiles(ui.Point{X: 320, Y: 220}, file) {
		t.Fatal("drop failed")
	}
	h.settle()
	if h.agenda.exchange == nil || h.agenda.exchange.mode != "mapping" {
		t.Fatal("did not wait for review")
	}
	h.btn("核对 CSV 记录")
	h.btn("新建导入日历")
	h.tt.Type("不应保存")
	h.key(ui.KeyEscape)
	if h.agenda.exchange != nil || len(h.undo) != 0 || len(h.field.Calendars) != 0 {
		t.Fatal("cancelled preview survived")
	}
	h.key(ui.KeyQ)
	if !h.tt.Focused("日程语句") {
		t.Fatal("focus not restored")
	}
	after, err := loadFile()
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("preview changed workspace", err)
	}
	src, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(src, data) {
		t.Fatal("source file altered", err)
	}
}
