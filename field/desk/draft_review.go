package main

import (
	"fmt"
	"slices"
	"strings"
)

// A weekly review owns only last week's reflection and the following
// outlook. Never use a complete journal snapshot to restore those fields.
type draftReviewPayload struct {
	Week      string          `json:"week"`
	Tray      []string        `json:"tray,omitempty"`
	BaseTray  []string        `json:"baseTray,omitempty"`
	Stage     int             `json:"stage,omitempty"`
	Pending   []CarryDecision `json:"pending,omitempty"`
	CarryBase string          `json:"carryBase,omitempty"`
}

func (d draftContent) validReview() bool {
	r := d.Review
	if r == nil || len(d.Sheets) != 2 || r.Stage < reviewReport || r.Stage > reviewRead {
		return false
	}
	anchor := parseDay(strings.TrimPrefix(r.Week, "week/"))
	if anchor.IsZero() || weekKey(anchor) != r.Week {
		return false
	}
	if d.Sheets[0].ID != r.Week || d.Sheets[1].ID != weekKey(anchor.AddDate(0, 0, 7)) {
		return false
	}
	seen := map[string]bool{}
	for _, id := range r.Tray {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (a *state) captureReview() (draftContent, bool) {
	r := a.review
	if r == nil || !r.dirty() {
		return draftContent{}, false
	}
	state := &draftReviewPayload{
		Week: r.data.week.key(), Tray: slices.Clone(r.tray), BaseTray: slices.Clone(a.field.Tray), Stage: r.stage.Peek(),
	}
	state.Pending = r.carryDraft()
	if len(state.Pending) > 0 {
		state.CarryBase = syncFingerprint(a.field.Carry)
	}
	d := draftContent{Mode: "review", Name: r.data.week.label() + " · 周回顾", Review: state}
	for i, title := range []string{"本周周报", "下周展望"} {
		doc := &r.drafts[i]
		doc.rememberCursor()
		text := doc.text.Peek()
		d.Sheets = append(d.Sheets, draftSheet{
			ID: r.period(i).key(), Title: title, Text: text, OldText: r.originals[i], Changed: text != r.originals[i],
			Start: draftCursor(doc.start, text), End: draftCursor(doc.end, text),
		})
	}
	return d, true
}

func (d draftContent) reviewDifferences(f *Field) []draftDifference {
	var rows []draftDifference
	for i, s := range d.Sheets {
		value := f.Board.Periods[s.ID].Reflection
		if i == 1 {
			value = f.Board.Periods[s.ID].Outlook
		}
		rows = append(rows, draftDifference{s.Title, s.Text, value, s.Changed && value != s.OldText && value != s.Text})
	}
	if !slices.Equal(d.Review.BaseTray, d.Review.Tray) {
		describe := func(ids []string) string {
			var titles []string
			for _, id := range ids {
				if e := f.entry(id); e != nil {
					titles = append(titles, e.Title)
				} else {
					titles = append(titles, id+"（已移除）")
				}
			}
			return strings.Join(titles, "\n")
		}
		unsafe := !slices.Equal(f.Tray, d.Review.BaseTray) && !slices.Equal(f.Tray, d.Review.Tray)
		for _, id := range d.Review.Tray {
			if f.entry(id) == nil || f.Bin[id] != "" {
				unsafe = true
			}
		}
		rows = append(rows, draftDifference{"暂存", describe(d.Review.Tray), describe(f.Tray), unsafe})
	}
	if len(d.Review.Pending) > 0 {
		mismatch := syncFingerprint(f.Carry) != d.Review.CarryBase || validateCarryDraft(f, d.Review.Week, d.Review.Pending) != nil
		current := "尚未提交这些决定"
		if mismatch {
			current = "关联条目或承接记录已有变化"
		}
		rows = append(rows, draftDifference{"承接决定", d.Review.decisions(), current, mismatch})
	}
	return rows
}

func (p *draftReviewPayload) decisions() string {
	var lines []string
	for _, decision := range p.Pending {
		item := "- " + decision.label() + " · " + draftName(decision.Subject, decision.EntryID)
		if decision.Reason != "" {
			item += "（" + decision.Reason + "）"
		}
		lines = append(lines, item)
	}
	return strings.Join(lines, "\n")
}

func (a *state) restoreReview(d draftContent) error {
	if !d.validReview() || d.conflict(&a.field) {
		return fmt.Errorf("周回顾关联的数据已变化，请保留副本")
	}
	p := d.Review
	a.openReviewAt(parseDay(strings.TrimPrefix(p.Week, "week/")))
	r := a.review
	for i, s := range d.Sheets {
		if s.Changed {
			r.drafts[i].text.Set(s.Text)
			r.drafts[i].start, r.drafts[i].end = draftCursor(s.Start, s.Text), draftCursor(s.End, s.Text)
		}
	}
	if !slices.Equal(p.Tray, p.BaseTray) {
		r.tray = slices.Clone(p.Tray)
		r.trayRevision.Set(r.trayRevision.Peek() + 1)
	}
	r.restoreCarryDraft(p.Pending)
	r.stage.Set(p.Stage)
	r.edited()
	return nil
}
