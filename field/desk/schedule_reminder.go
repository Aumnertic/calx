package main

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type scheduleAlertID struct {
	id, original string
	at           int64
}

type scheduleAlert struct {
	key    scheduleAlertID
	title  string
	start  time.Time
	allDay bool
}

func (n scheduleAlert) when() string {
	if n.allDay {
		return n.start.Format("1 月 2 日 全天")
	}
	return n.start.Format("1 月 2 日 15:04")
}

func (s Schedule) reminderHits(at string, first, end time.Time, emit func(*scheduleHit)) {
	if s.Task == nil {
		s.occurrences(at, first, end, emit)
		return
	}
	anchor, allDay := s.anchorTask()
	if anchor.IsZero() || anchor.Before(first) || !anchor.Before(end) {
		return
	}
	emit(&scheduleHit{scheduleSpan: scheduleSpan{start: anchor, allDay: allDay}, original: day(anchor)})
}

// Test actual trigger times. A reminder may be due on the prior evening
// or for an event in another zone.
func (f *Field) alertsBetween(first, until time.Time) []scheduleAlert {
	var alerts []scheduleAlert
	for id, spec := range f.Schedules {
		if spec.Reminder == nil || f.Bin[id] != "" {
			continue
		}
		e := f.entry(id)
		if e == nil || e.Status != "" {
			continue
		}
		offsets := f.allReminderOffsets(id)
		if len(offsets) == 0 {
			continue
		}
		lo := time.Duration(offsets[len(offsets)-1]) * time.Minute
		hi := time.Duration(offsets[0]) * time.Minute
		spec.reminderHits(e.At, first.Add(lo), until.Add(hi), func(hit *scheduleHit) {
			for _, minutes := range offsets {
				trigger := hit.start.Add(-time.Duration(minutes) * time.Minute)
				if trigger.Before(first) || !trigger.Before(until) {
					continue
				}
				alerts = append(alerts, scheduleAlert{
					key:   scheduleAlertID{id, hit.original, trigger.Unix()},
					title: cmp.Or(hit.change.Title, e.Title), start: hit.start.In(time.Local), allDay: hit.allDay,
				})
			}
		})
	}
	slices.SortFunc(alerts, func(a, b scheduleAlert) int {
		return cmp.Or(cmp.Compare(a.key.at, b.key.at), cmp.Compare(a.key.id, b.key.id))
	})
	return alerts
}

func (f *Field) dueScheduleAlerts(now time.Time) []scheduleAlert {
	return f.alertsBetween(now.Add(-5*time.Minute), now.Add(time.Nanosecond))
}

// The window owns the queue. Leaving the agenda or opening a writer
// cannot cancel a snooze. No callback can edit or publish a schedule.
type scheduleAlertCenter struct {
	current   *ui.Signal[*scheduleAlert]
	reminders map[scheduleAlertID]scheduleSnooze
	pending   []scheduleAlert
	seen      map[scheduleAlertID]bool
	revision  *ui.Signal[int]
}

type scheduleSnooze struct {
	notice scheduleAlert
	until  time.Time
}

func newScheduleAlerts() *scheduleAlertCenter {
	return &scheduleAlertCenter{
		current:   ui.NewSignal[*scheduleAlert](nil),
		reminders: map[scheduleAlertID]scheduleSnooze{},
		seen:      map[scheduleAlertID]bool{},
		revision:  ui.NewSignal(0),
	}
}

func (c *scheduleAlertCenter) update() {
	if len(c.pending) == 0 {
		c.current.Set(nil)
	} else if active := c.current.Peek(); active == nil || *active != c.pending[0] {
		first := c.pending[0]
		c.current.Set(&first)
	}
	c.revision.Set(c.revision.Peek() + 1)
}

func (c *scheduleAlertCenter) dismiss(k scheduleAlertID) {
	c.pending = slices.DeleteFunc(c.pending, func(n scheduleAlert) bool { return n.key == k })
	delete(c.reminders, k)
	c.update()
}

func (c *scheduleAlertCenter) snooze(n scheduleAlert, when time.Time) {
	c.pending = slices.DeleteFunc(c.pending, func(other scheduleAlert) bool { return other.key == n.key })
	c.reminders[n.key] = scheduleSnooze{n, when}
	c.update()
}

// Revalidate a pending or postponed occurrence at its original trigger,
// so a changed start, canceled date or archived event cannot ring later.
func (f *Field) liveAlert(n *scheduleAlert) bool {
	k := n.key
	spec, ok := f.Schedules[k.id]
	e := f.entry(k.id)
	if !ok || spec.Reminder == nil || e == nil || e.Status != "" || f.Bin[k.id] != "" {
		return false
	}
	at := n.start
	lead := at.Unix() - k.at
	if lead%60 != 0 || !slices.Contains(f.allReminderOffsets(k.id), int(lead/60)) {
		return false
	}
	valid := false
	spec.reminderHits(e.At, at, at.Add(time.Second), func(hit *scheduleHit) {
		if hit.original == k.original && hit.start.Equal(at) && hit.allDay == n.allDay {
			n.title = cmp.Or(hit.change.Title, e.Title)
			valid = true
		}
	})
	return valid
}

func (c *scheduleAlertCenter) tick(f *Field, now time.Time) {
	for k := range c.seen {
		if k.at < now.Add(-6*time.Minute).Unix() {
			delete(c.seen, k)
		}
	}
	keep := c.pending[:0]
	for _, n := range c.pending {
		if f.liveAlert(&n) {
			keep = append(keep, n)
		}
	}
	c.pending = keep
	for _, later := range c.later() {
		if !f.liveAlert(&later.notice) {
			delete(c.reminders, later.notice.key)
			continue
		}
		if !later.until.After(now) {
			c.pending = append(c.pending, later.notice)
			delete(c.reminders, later.notice.key)
		} else {
			c.reminders[later.notice.key] = later
		}
	}
	for _, n := range f.dueScheduleAlerts(now) {
		if c.seen[n.key] {
			continue
		}
		c.seen[n.key] = true
		c.pending = append(c.pending, n)
	}
	c.update()
}

func (c *scheduleAlertCenter) later() []scheduleSnooze {
	var rows []scheduleSnooze
	for _, item := range c.reminders {
		rows = append(rows, item)
	}
	slices.SortFunc(rows, func(a, b scheduleSnooze) int {
		return cmp.Or(a.until.Compare(b.until), cmp.Compare(a.notice.key.id, b.notice.key.id))
	})
	return rows
}

func (a *state) scheduleAlerts(wallClock func() time.Time) {
	c := newScheduleAlerts()
	a.alerts = c
	ctx := ui.Current()
	active := true
	var cancel func()
	var tick func()
	tick = func() {
		if !active {
			return
		}
		now := wallClock()
		a.calendarTick(now)
		c.tick(&a.field, now)
		cancel = ctx.After(now.Truncate(time.Minute).Add(time.Minute).Sub(now), tick)
	}
	// The first poll changes the visible notice and queue revision. Defer
	// it until rendering finishes, just like the subsequent timer ticks.
	ctx.Post(tick)
	ui.OnCleanup(func() {
		active = false
		if cancel != nil {
			cancel()
		}
	})
	ui.DynamicOn(c.current.Get, func(n *scheduleAlert) {
		if n == nil {
			return
		}
		ui.Overlay(func() {
			size := ui.Current().Size()
			ui.Column().Style(s.Position(s.Absolute), s.Right(14), s.Bottom(14), s.Width(func() s.Length { return s.Px(min(340, size.Get().Width-28)) }),
				s.Background(insetColor), s.Padding(13), s.BorderWidth(1), s.BorderColor(border), s.Radius(12), s.Gap(8)).
				Role(ui.RoleStatus).Label("日程提醒").KeepFocus().Children(func() {
				agendaRow(func() {
					settingsIcon("bell", 17, deep)
					agendaLine(n.when(), 12, gray, s.Regular)
					settingsSpacer()
					agendaAction("关闭提醒", "x", "", func() { c.dismiss(n.key) })
				})
				ui.Text(n.title).Style(s.Width(s.Fill), s.FontSize(14), s.TextColor(ink), s.MaxLines(2))
				agendaRow(func() {
					agendaAction("稍后 10 分钟提醒", "clock", "10 分钟后", func() { c.snooze(*n, wallClock().Add(10*time.Minute)) })
					settingsSpacer()
					ui.Show(func() bool { return a.modal.Get() == "" || a.modal.Get() == "agenda" }, func() {
						agendaAction("查看临近提醒", "calendar-days", "查看", a.openReminders)
					})
				})
			})
		})
	})
}

func (a *state) openReminders() {
	if a.modal.Peek() == "" {
		a.openAgenda()
	}
	if a.modal.Peek() == "agenda" && a.agenda != nil {
		a.alerts.tick(&a.field, time.Now())
		a.agenda.panel.Set("reminders")
	}
}

func (a *state) reminderDay(n scheduleAlert) {
	m := a.agenda
	if a.field.Schedules[n.key.id].Task != nil {
		a.showCalendarTask(n.key.id)
		return
	}
	m.panel.Set("")
	m.choose(parseDay(day(n.start)))
	m.switchView("day")
	if !n.allDay {
		m.minute = n.start.Hour()*60 + n.start.Minute()
		m.hours.ScrollTo(0, max(0, float32(m.minute-60)/60*m.hourHeight()))
	}
}

func (a *state) reminderPage() {
	c := a.alerts
	days := ui.NewSignal(1)
	agendaRow(func() {
		for _, n := range []int{1, 7, 30} {
			label := fmt.Sprintf("未来 %d 天", n)
			agendaAction(label, "", label, func() { days.Set(n) }).Style(s.Dynamic(func() s.Attr {
				if days.Get() == n {
					return s.Background(whiteTint(violet, .17))
				}
				return s.Background(page)
			}))
		}
	})
	ui.Dynamic(func() {
		c.revision.Get()
		now := time.Now()
		upcoming := a.field.alertsBetween(now.Add(time.Nanosecond), now.AddDate(0, 0, days.Get()))
		if len(c.pending) > 0 {
			agendaLine("正在提醒", 14, ink, s.Semibold)
			for _, n := range c.pending {
				a.reminderRow(n, time.Time{}, true)
			}
		}
		if len(c.reminders) > 0 {
			agendaLine("稍后提醒", 14, ink, s.Semibold)
			for _, later := range c.later() {
				a.reminderRow(later.notice, later.until, false)
			}
		}
		settingsRule()
		agendaLine("即将提醒", 14, ink, s.Semibold)
		if len(upcoming) == 0 {
			agendaSub("所选时段没有即将触发的提醒。编辑日程时可设置提前分钟数。")
		}
		for _, n := range upcoming {
			a.reminderRow(n, time.Unix(n.key.at, 0), false)
		}
	})
	agendaSub("窗口运行期间按分钟检查。稍后提醒只保留到本次关闭窗口。")
}

func (a *state) reminderRow(n scheduleAlert, trigger time.Time, active bool) {
	c := a.alerts
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(9), s.Background(paper), s.Radius(8), s.NoShrink(true)).Children(func() {
		agendaLine(n.title, 14, ink, s.Medium).Style(s.Width(s.Fill))
		kind := "日程"
		if task := a.field.Schedules[n.key.id].Task; task != nil {
			kind = "待办开始"
			if task.DueAlarm {
				kind = "待办截止"
			}
		}
		agendaSub(kind + "  ·  " + n.when())
		if !trigger.IsZero() {
			agendaSub("提醒  ·  " + trigger.Format("1 月 2 日 15:04"))
		}
		agendaRow(func() {
			agendaAction("查看 "+n.title, "calendar-days", "查看", func() { a.reminderDay(n) })
			_, later := c.reminders[n.key]
			if active || later {
				for _, minutes := range []int{10, 30} {
					label := fmt.Sprintf("%d 分钟后", minutes)
					agendaAction(n.title+" "+label, "", label, func() { c.snooze(n, time.Now().Add(time.Duration(minutes)*time.Minute)) })
				}
				agendaAction("解除提醒 "+n.title, "x", "", func() { c.dismiss(n.key) })
			}
		})
	})
}
