package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// A dated decision is not an activity. Week is the week being reviewed,
// At the actual time of the choice, and ReviewOn an optional future day.
type CarryDecision struct {
	ID         string `json:"id"`
	EntryID    string `json:"entryId"`
	Week       string `json:"week"`
	At         string `json:"at"`
	Action     string `json:"action"`
	Subject    string `json:"subject,omitempty"`
	Title      string `json:"title,omitempty"`
	Reason     string `json:"reason,omitempty"`
	TaskID     string `json:"taskId,omitempty"`
	ReviewOn   string `json:"reviewOn,omitempty"`
	Focus      bool   `json:"focus,omitempty"`
	Outlook    string `json:"outlook,omitempty"`
	AddedBreak bool   `json:"addedBreak,omitempty"`
	Reverts    string `json:"reverts,omitempty"`
}

var carryNames = map[string]string{
	"follow":  "继续跟进",
	"release": "放下",
	"later":   "下周再看",
	"todo":    "转为待办",
	"revoke":  "撤回决定",
}

func (c CarryDecision) label() string {
	action := carryNames[c.Action]
	switch c.Action {
	case "later":
		return action + "  ·  " + c.ReviewOn
	case "todo":
		return action + "  ·  " + c.Title
	case "revoke":
		return action
	}
	if c.Focus {
		action += "  ·  下周关注"
	}
	return action
}
func (f *Field) carryCount(id string) int {
	if id == "" {
		return 0
	}
	n := 0
	for _, decision := range f.Carry {
		if decision.EntryID == id || decision.TaskID == id {
			n++
		}
	}
	return n
}

// A later, explicit follow-up for an entry supersedes a previous reminder.
// Revoking never silently re-enables an older, superseded reminder.
func latestCarry(history []CarryDecision, through string) map[string]CarryDecision {
	latest := map[string]CarryDecision{}
	revoked := map[string]bool{}
	for _, item := range history {
		if item.Action == "revoke" {
			revoked[item.Reverts] = true
			continue
		}
		if through != "" && item.Week > through {
			continue
		}
		old := latest[item.EntryID]
		if old.Week <= item.Week {
			latest[item.EntryID] = item
		}
	}
	for id, item := range latest {
		if revoked[item.ID] {
			delete(latest, id)
		}
	}
	return latest
}
func (f *Field) carryReminders() map[string]string {
	if len(f.Carry) == 0 {
		return nil
	}
	out := map[string]string{}
	for id, item := range latestCarry(f.Carry, "") {
		if item.Action != "later" || f.Bin[id] != "" {
			continue
		}
		e := f.entry(id)
		if e == nil || e.Status == "paused" || e.Status == "done" && e.Kind != "activity" || e.ReviewedAt >= item.ReviewOn {
			continue
		}
		if when, err := directionDate(item.ReviewOn); err == nil && when != "" {
			out[id] = when
		}
	}
	return out
}

type carrySession struct {
	pending []CarryDecision
	filter  *ui.Signal[string]
	editor  *ui.Signal[*carryEditor]
	related map[string]bool
}

func newCarrySession(f *Field) carrySession {
	c := carrySession{filter: ui.NewSignal("open"), editor: ui.NewSignal[*carryEditor](nil), related: map[string]bool{}}
	for _, l := range f.Board.Links {
		if !l.Proposed && f.Bin[l.From] == "" && f.Bin[l.To] == "" {
			c.related[l.From] = true
			c.related[l.To] = true
		}
	}
	return c
}
func (a *state) openCarry(id string) {
	a.openReview()
	r := a.review
	r.source.Set(reviewCarry)
	if id != "" {
		if a.field.carryCount(id) > 0 {
			r.carry.filter.Set("history")
		}
		r.inspectCarry(id)
	}
}

func (r *reviewSession) carryDraft() []CarryDecision { return slices.Clone(r.carry.pending) }
func (r *reviewSession) restoreCarryDraft(decisions []CarryDecision) {
	r.carry.pending = slices.Clone(decisions)
	r.trayRevision.Set(r.trayRevision.Peek() + 1)
	r.edited()
}

// Validate the proposed transaction again on resume and save. A stale draft
// cannot create a second task under an old ID or follow a removed direction.
func validateCarryDraft(f *Field, key string, decisions []CarryDecision) error {
	if len(decisions) == 0 {
		return nil
	}
	start := parseDay(strings.TrimPrefix(key, "week/"))
	if start.IsZero() || weekKey(start) != key {
		return errors.New("承接周次无效")
	}
	next := span("week", start.AddDate(0, 0, 7))
	known := map[string]CarryDecision{}
	reverted := map[string]bool{}
	for _, item := range f.Carry {
		known[item.ID] = item
		if item.Action == "revoke" {
			reverted[item.Reverts] = true
		}
	}
	seen := map[string]bool{}
	ids := map[string]bool{}
	for _, item := range decisions {
		e := f.entry(item.EntryID)
		if item.Week != key || item.ID == "" || known[item.ID].ID != "" || ids[item.ID] || seen[item.EntryID] || e == nil || f.Bin[item.EntryID] != "" {
			return errors.New("承接素材已改变，请核对这份草稿")
		}
		if date, _ := calendarStamp(item.At); date == "" {
			return errors.New("缺少决定的实际记录时间")
		}
		seen[item.EntryID], ids[item.ID] = true, true
		switch item.Action {
		case "follow":
			if item.Focus && (!directionKind(e.Kind) || e.Status != "") {
				return errors.New("这条方向不能加入下周关注")
			}
		case "release":
		case "later":
			review, err := directionDate(item.ReviewOn)
			if err != nil || !next.contains(review) {
				return errors.New("请选择下一周的回看日期")
			}
		case "todo":
			if item.TaskID == "" || ids[item.TaskID] || f.entry(item.TaskID) != nil || strings.TrimSpace(item.Title) == "" {
				return errors.New("请核对要创建的待办")
			}
			ids[item.TaskID] = true
		case "revoke":
			prior, ok := known[item.Reverts]
			if !ok || prior.EntryID != item.EntryID || prior.Action == "revoke" || reverted[prior.ID] {
				return errors.New("原决定已改变，无法撤回")
			}
		default:
			return errors.New("无法识别的承接方式")
		}
		if item.Focus && item.Action != "follow" || item.TaskID != "" && item.Action != "todo" || item.ReviewOn != "" && item.Action != "later" {
			return errors.New("承接选项与决定不一致")
		}
	}
	return nil
}

// The caller owns a detached workspace. Only explicit effects are applied.
// The outlook itself already contains any requested insertion and can still
// be freely edited before saving. No source field is overwritten.
func (r *reviewSession) applyCarry(next *Field) error {
	if err := validateCarryDraft(next, r.data.week.key(), r.carry.pending); err != nil {
		return err
	}
	for _, item := range r.carry.pending {
		if item.Focus {
			key := r.data.next.key()
			if next.Directions == nil {
				next.Directions = map[string][]string{}
			}
			if !slices.Contains(next.Directions[key], item.EntryID) {
				next.Directions[key] = append(next.Directions[key], item.EntryID)
			}
		}
		if item.Action == "todo" {
			task := Entry{ID: item.TaskID, Kind: "todo", Title: item.Title, Note: item.Reason, At: item.At}
			next.Board.Entries = append(next.Board.Entries, task)
			if !next.link(task.ID, item.EntryID, "related") {
				return errors.New("无法关联新待办，请重新选择来源")
			}
		}
		item.AddedBreak = false
		next.Carry = append(next.Carry, item)
	}
	return nil
}

func (r *reviewSession) pendingCarry(id string) (CarryDecision, bool) {
	for _, item := range r.carry.pending {
		if item.EntryID == id {
			return item, true
		}
	}
	return CarryDecision{}, false
}
func (r *reviewSession) setCarry(item CarryDecision) error {
	pending := slices.Clone(r.carry.pending)
	previous, exists := r.pendingCarry(item.EntryID)
	pending = slices.DeleteFunc(pending, func(v CarryDecision) bool { return v.EntryID == item.EntryID })
	if item.Action != "" {
		if item.ID == "" {
			now := time.Now()
			item.At = now.Format(time.RFC3339Nano)
			item.ID = fmt.Sprintf("carry-%d", now.UnixNano())
			if item.Action == "todo" {
				item.TaskID = nextDirectionID(&r.a.field, "todo")
			}
		}
		pending = append(pending, item)
		if err := validateCarryDraft(&r.a.field, r.data.week.key(), pending); err != nil {
			return err
		}
	}
	if exists && previous.Outlook != "" {
		r.removeCarryLine(previous.Outlook, previous.AddedBreak)
	}
	r.restoreCarryDraft(pending)
	if item.Outlook != "" {
		// A line typed manually or already inserted by a different choice
		// does not belong to this decision and must survive a later undo.
		if reviewLines(r.drafts[reviewPlan].text.Peek())[item.Outlook] {
			r.carry.pending[len(pending)-1].Outlook = ""
		} else {
			before := r.drafts[reviewPlan].text.Peek()
			r.carry.pending[len(pending)-1].AddedBreak = before != "" && !strings.HasSuffix(before, "\n")
			r.insert(reviewPlan, item.Outlook)
		}
	}
	r.message.Set("已加入周回顾，保存后生效")
	if item.Action == "" {
		r.message.Set("已取消本次决定")
	}
	return nil
}

func (r *reviewSession) removeCarryLine(line string, addedBreak bool) {
	d := &r.drafts[reviewPlan]
	text := d.text.Peek()
	if d.editor == nil || line == "" {
		return
	}
	rows := strings.Split(text, "\n")
	pos := slices.Index(rows, line)
	if pos < 0 || slices.Contains(rows[pos+1:], line) {
		return
	}
	at := 0
	for _, row := range rows[:pos] {
		at += len([]rune(row)) + 1
	}
	end := at + len([]rune(line))
	if pos+1 < len(rows) {
		end++
	} else if pos > 0 && addedBreak {
		at--
	}
	d.editor.ReplaceText(at, end, "")
}
