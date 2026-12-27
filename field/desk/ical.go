package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
	"github.com/egoist/mygo/ui"
)

type icalExchange struct {
	destination, name, color *ui.Signal[string]
	exportID                 string
	review                   int
	text, query, status      *ui.Signal[string]
	version                  *ui.Signal[int]
	mode                     string
	rows                     []icalRecord
	notices                  []string
	page                     int
	picking                  bool
	table                    *calendarCSV
	csvPrefs                 csvCalendarOptions
}

func newICalExchange() *icalExchange {
	return &icalExchange{text: ui.NewSignal(""), query: ui.NewSignal(""), status: ui.NewSignal(""), version: ui.NewSignal(0), mode: "input",
		destination: ui.NewSignal(homeCalendarID), name: ui.NewSignal(""), color: ui.NewSignal("blue")}
}
func (x *icalExchange) changed() { x.version.Set(x.version.Peek() + 1) }

func (a *state) openICalendar() {
	if a.modal.Peek() == "" {
		a.openAgenda()
	}
	if a.modal.Peek() != "agenda" || a.agenda == nil {
		return
	}
	m := a.agenda
	if m.panel.Peek() != "ical" || m.exchange == nil {
		m.exchange = newICalExchange()
	}
	m.panel.Set("ical")
}

func readICalFile(name string) ([]byte, error) {
	if item, err := os.Stat(name); err != nil || !item.Mode().IsRegular() {
		return nil, errors.New("请选择普通 .ics 或 .csv 文件")
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, errors.New("无法打开所选文件，请检查文件权限")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通 .ics 或 .csv 文件")
	}
	data, err := io.ReadAll(io.LimitReader(file, icalLimit+1))
	if err != nil {
		return nil, errors.New("未能读取完整文件")
	}
	if len(data) > icalLimit {
		return nil, errors.New("文件超过 12 MiB，请先分批导出")
	}
	return data, nil
}

func (a *state) icalDrop(paths []string) bool {
	if !slices.ContainsFunc(paths, func(p string) bool {
		ext := filepath.Ext(p)
		return strings.EqualFold(ext, ".ics") || strings.EqualFold(ext, ".csv")
	}) {
		return false
	}
	if a.modal.Peek() != "" && a.modal.Peek() != "agenda" {
		return true
	}
	a.openICalendar()
	if a.agenda == nil || a.agenda.exchange == nil {
		return true
	}
	x := a.agenda.exchange
	if len(paths) != 1 {
		x.fail("请每次拖入一份 .ics 或 .csv 文件")
		return true
	}
	data, err := readICalFile(paths[0])
	if err != nil {
		x.fail(err.Error())
		return true
	}
	x.preview(&a.field, data)
	return true
}

func (x *icalExchange) fail(reason string) {
	x.table = nil
	x.review = 0
	x.mode, x.rows, x.notices, x.page = "input", nil, nil, 0
	x.status.Set(reason)
	x.changed()
}

func existingICalUIDs(f *Field) map[string]string {
	found := make(map[string]string)
	for _, e := range f.Board.Entries {
		if e.Kind == "event" || e.Kind == "todo" {
			found[calendarUID(e, f.Schedules[e.ID])] = e.ID
		}
	}
	return found
}

func (x *icalExchange) preview(f *Field, data []byte) {
	x.review = 0
	x.table = nil
	if looksLikeCalendarCSV(data) {
		table, err := readCalendarCSV(data)
		if err != nil {
			x.fail(err.Error())
			return
		}
		x.table = table
		x.csvPrefs = csvCalendarOptions{exclusive: table.outlook}
		x.mode, x.rows, x.notices, x.page = "mapping", nil, nil, 0
		x.status.Set("")
		x.changed()
		return
	}
	rows, notices, err := icalReadRows(data)
	if err != nil {
		x.fail(err.Error())
		return
	}
	x.stage(f, rows, notices)
}

func (x *icalExchange) stage(f *Field, rows []icalRecord, notices []string) {
	existing := existingICalUIDs(f)
	for i := range rows {
		row := &rows[i]
		if row.problem != "" {
			continue
		}
		if id := existing[row.spec.UID]; id != "" {
			row.compare(f, id)
			continue
		}
		row.selected = true
	}
	if advisory := checkImportTimes(f, rows); advisory != "" {
		notices = append(notices, advisory)
	}
	x.mode, x.rows, x.notices, x.page = "import", rows, notices, 0
	x.status.Set("")
	x.query.Set("")
	x.changed()
}

func (x *icalExchange) exportRows(f *Field, visible map[string]bool) {
	x.table = nil
	x.exportID = ""
	x.review = 0
	x.mode, x.rows, x.notices, x.page = "export", nil, nil, 0
	x.status.Set("")
	x.query.Set("")
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] != "" || !(e.Kind == "event" && e.Status == "") && !(e.Kind == "todo" && (e.Status == "" || e.Status == "done")) {
			continue
		}
		r := icalRecord{event: e, spec: f.Schedules[e.ID], selected: visible[e.ID]}
		switch {
		case e.Kind == "todo":
			r.spec = r.taskSpec()
			if err := r.spec.validateTask(e); err != nil {
				r.problem = err.Error()
			}
		case r.spec.Rule.Frequency == "" && strings.HasPrefix(e.Next, "系列模板 · "):
			r.problem = "快照只有系列摘要，请先设置本地重复规则"
		case r.spec.End == "" && (strings.Contains(e.Note, "结束于 ") || strings.Contains(e.Note, "全天，至 ")) && f.fromCalFeed(e.ID):
			r.problem = "快照只在备注中保留结束信息，请先补充结束时间"
		default:
			if err := r.spec.validate(e.At); err != nil {
				r.problem = err.Error()
			}
		}
		if r.problem != "" {
			r.selected = false
		}
		x.rows = append(x.rows, r)
	}
	slices.SortStableFunc(x.rows, func(a, b icalRecord) int { return cmp.Compare(a.event.At, b.event.At) })
	x.changed()
}

func (f *Field) fromCalFeed(id string) bool {
	for key, feed := range f.Sync.Feeds {
		if _, ok := feed.Records[id]; ok && strings.HasPrefix(key, "cal/") {
			return true
		}
	}
	return false
}

func (x *icalExchange) chosen() []icalRecord {
	var result []icalRecord
	for _, r := range x.rows {
		if r.selected && r.problem == "" {
			result = append(result, r)
		}
	}
	return result
}

func (x *icalExchange) candidate(f Field) (Field, error) {
	if x.mode != "import" {
		return Field{}, errors.New("请先预览日历文件")
	}
	rows := x.chosen()
	if len(rows) == 0 {
		return Field{}, errors.New("请选择至少一条可导入的日程")
	}
	next := f.clone()
	owner := x.destination.Peek()
	if owner == newCalendarChoice && slices.ContainsFunc(rows, func(r icalRecord) bool { return r.update == nil }) {
		id, err := next.putCalendar(LocalCalendar{Name: x.name.Peek(), Color: x.color.Peek()})
		if err != nil {
			return Field{}, err
		}
		owner = id
	}
	if owner == homeCalendarID {
		owner = ""
	}
	existing := existingICalUIDs(&next)
	prefix := next.newEventID()
	ids := make(map[string]bool, len(next.Board.Entries))
	for _, e := range next.Board.Entries {
		ids[e.ID] = true
	}
	for i, r := range rows {
		if r.update != nil {
			if err := r.applyUpdate(&next); err != nil {
				return Field{}, err
			}
			continue
		}
		if r.spec.UID == "" || existing[r.spec.UID] != "" {
			return Field{}, errors.New("工作区已有同一 UID，请重新预览")
		}
		e := r.event
		e.ID = fmt.Sprintf("%s-%d", prefix, i)
		if ids[e.ID] {
			return Field{}, errors.New("工作区条目标识已变化，请重新预览")
		}
		existing[r.spec.UID] = e.ID
		next.Board.Entries = append(next.Board.Entries, e)
		r.spec.Calendar = owner
		r.spec.ImportBase = r.fingerprints()
		next.storeSchedule(e.ID, r.spec)
	}
	raw, err := json.Marshal(next)
	if err != nil || len(raw) > calfeed.Limit {
		return Field{}, errors.New("导入后工作区超过可恢复的大小限制，请减少选择")
	}
	return decode(raw)
}

func (a *state) confirmICalendar(x *icalExchange) {
	rows := x.chosen()
	if len(rows) == 0 {
		x.status.Set("请先选择一条日程")
		return
	}
	if x.mode == "export" {
		now := time.Now()
		data, err := encodeICalendar(rows, now)
		if err != nil {
			x.status.Set(err.Error())
			return
		}
		result, err := saveDocument("calx-"+now.Format("2006-01-02-150405")+".ics", "text/calendar;charset=utf-8", data)
		if err != nil {
			x.status.Set(err.Error())
			return
		}
		x.status.Set(cmp.Or(result, "已取消导出"))
		return
	}
	next, err := x.candidate(a.field)
	if err == nil {
		err = a.publishEditAs(next, "日历导入")
	}
	if err != nil {
		x.status.Set(err.Error())
		return
	}
	m := a.agenda
	m.reload(&a.field)
	m.refresh()
	m.exchange = nil
	a.flash(fmt.Sprintf("已应用 %d 条日历记录，可撤销", len(rows)))
}

func (x *icalExchange) exportCalendar(f *Field, id string) {
	selected := map[string]bool{}
	for _, e := range f.Board.Entries {
		if localCalendarID(f.Schedules[e.ID].Calendar) == id {
			selected[e.ID] = true
		}
	}
	x.exportRows(f, selected)
	x.exportID = id
	x.rows = slices.DeleteFunc(x.rows, func(r icalRecord) bool { return localCalendarID(r.spec.Calendar) != id })
	x.changed()
}
