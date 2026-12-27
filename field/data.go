package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed sample.json
var sample []byte

// Keep the interchange keys used by the board. Views and camera positions are
// separate from the journal, so moving an item never changes its semantics.
type Entry struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Note        string `json:"note"`
	At          string `json:"at"`
	Next        string `json:"next,omitempty"`
	Review      string `json:"review,omitempty"`
	ReviewEvery int    `json:"reviewEvery,omitempty"`
	ReviewedAt  string `json:"reviewedAt,omitempty"`
	Due         string `json:"due,omitempty"`
	Status      string `json:"status,omitempty"`
	Source      string `json:"source,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Tone        string `json:"tone,omitempty"`
	Icon        string `json:"icon,omitempty"`
}
type Link struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Rel      string `json:"rel"`
	By       string `json:"by,omitempty"`
	Proposed bool   `json:"proposed,omitempty"`
}
type Journal struct {
	Outlook    string `json:"outlook"`
	Reflection string `json:"reflection"`
}
type Board struct {
	Entries []Entry            `json:"entries"`
	Links   []Link             `json:"links"`
	Periods map[string]Journal `json:"periods"`
	Pins    []string           `json:"pins"`
}
type Field struct {
	Board  Board
	Placed map[string]Pt
	Tray   []string
	Source string
}

var names = map[string]string{"idea": "想法", "goal": "目标", "todo": "待办", "event": "日程", "track": "主线", "activity": "活动", "week": "展望"}
var verbs = map[string][2]string{
	"related": {"关联", "关联"}, "inspired": {"灵感来自", "启发了"}, "progress": {"推进", "相关进展"},
	"part": {"属于", "包含"}, "requires": {"依赖", "前置条件"}, "supports": {"支持", "依据"},
}

const dateFormat = "2006-01-02"

func day(d time.Time) string { return d.Format(dateFormat) }
func parseDay(s string) time.Time {
	if len(s) > 10 {
		s = s[:10]
	}
	t, _ := time.ParseInLocation(dateFormat, s, time.Local)
	return t
}
func monday(t time.Time) time.Time { return parseDay(day(t)).AddDate(0, 0, -(int(t.Weekday())+6)%7) }
func weekKey(t time.Time) string   { return "week/" + day(monday(t)) }
func weekRange(t time.Time) string {
	d := monday(t)
	return d.Format("01.02") + "  –  " + d.AddDate(0, 0, 6).Format("01.02")
}
func daysBetween(a, b time.Time) int {
	utc := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(utc(b).Sub(utc(a)).Hours() / 24)
}
func empty() Field {
	return Field{Board: Board{Entries: []Entry{}, Links: []Link{}, Periods: map[string]Journal{}, Pins: []string{}}, Placed: map[string]Pt{}, Source: "个人画布"}
}
func importBoard(raw []byte) (Field, error) {
	f := empty()
	b := Board{}
	err := json.Unmarshal(raw, &b)
	if err != nil || b.Entries == nil || b.Links == nil || b.Periods == nil {
		return f, errors.New("请选择 calx Board 导出的 JSON 备份")
	}
	ids := map[string]bool{}
	for _, e := range b.Entries {
		if e.ID == "" || ids[e.ID] || names[e.Kind] == "" || e.Kind == "week" || strings.TrimSpace(e.Title) == "" || parseDay(e.At).IsZero() {
			return f, errors.New("存在无效或重复的记录")
		}
		ids[e.ID] = true
	}
	for _, l := range b.Links {
		if !ids[l.From] || !ids[l.To] || verbs[l.Rel][0] == "" || l.From == l.To {
			return f, errors.New("存在无法解析的关联")
		}
	}
	f.Board = b
	f.Source = "导入副本"
	return f, nil
}
func demo(today time.Time) Field {
	f, err := importBoard(sample)
	if err != nil {
		panic(err)
	}
	origin := parseDay("2026-12-26")
	offset := daysBetween(origin, today)
	move := func(s string) string {
		if s == "" {
			return ""
		}
		return day(parseDay(s).AddDate(0, 0, offset)) + s[10:]
	}
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		e.At = move(e.At)
		e.Review = move(e.Review)
		e.Due = move(e.Due)
	}
	notes := map[string]Journal{}
	for k, p := range f.Board.Periods {
		if strings.HasPrefix(k, "week/") {
			k = weekKey(parseDay(move(k[5:])))
		}
		if strings.HasPrefix(k, "month/") {
			k = "month/" + today.Format("2006-01") + "-01"
		}
		notes[k] = p
	}
	f.Board.Periods = notes
	f.Source = "示例画布"
	return f
}
func (f *Field) entry(id string) *Entry {
	for i := range f.Board.Entries {
		if f.Board.Entries[i].ID == id {
			return &f.Board.Entries[i]
		}
	}
	return nil
}

type Adj struct {
	ID, Label string
	Suggested bool
	Index     int
}

func (f *Field) adjacent(id string) []Adj {
	var result []Adj
	for i, l := range f.Board.Links {
		if l.From == id {
			result = append(result, Adj{l.To, verbs[l.Rel][0], l.Proposed, i})
		}
		if l.To == id {
			result = append(result, Adj{l.From, verbs[l.Rel][1], l.Proposed, i})
		}
	}
	return result
}
func (f *Field) last(id string) string {
	last := ""
	for _, l := range f.Board.Links {
		if !l.Proposed && l.Rel == "progress" && l.To == id {
			if e := f.entry(l.From); e != nil && e.Kind == "activity" && e.At > last {
				last = e.At
			}
		}
	}
	return last
}
func (f *Field) reason(e Entry, d time.Time) string {
	if e.Status != "" {
		return ""
	}
	if e.Due != "" && e.Due <= day(d.AddDate(0, 0, 3)) {
		return parseDay(e.Due).Format("1 月 2 日") + "截止"
	}
	if e.Review != "" {
		if e.Review <= day(d) {
			return "该回看了"
		}
		return ""
	}
	if e.ReviewEvery > 0 {
		last := f.last(e.ID)
		if last == "" {
			last = e.At
		}
		if daysBetween(parseDay(max(last, e.ReviewedAt)), d) >= e.ReviewEvery {
			return fmt.Sprintf("%d 天没有新记录", daysBetween(parseDay(last), d))
		}
	}
	return ""
}
func (f *Field) waiting(d time.Time) []string {
	var ids []string
	for _, e := range f.Board.Entries {
		if f.reason(e, d) != "" {
			ids = append(ids, e.ID)
		}
	}
	return ids
}
func (f *Field) weekIDs(t time.Time) []string {
	start := day(monday(t))
	end := day(monday(t).AddDate(0, 0, 7))
	var ids []string
	for _, e := range f.Board.Entries {
		when := e.At
		if e.Due != "" {
			when = e.Due
		}
		if when >= start && when < end && e.Status != "paused" {
			ids = append(ids, e.ID)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return f.entry(ids[i]).At > f.entry(ids[j]).At })
	return ids
}
func (f *Field) link(from, to, rel string) bool {
	if from == to || f.entry(from) == nil || f.entry(to) == nil || verbs[rel][0] == "" {
		return false
	}
	for _, l := range f.Board.Links {
		if l.Rel == rel && ((l.From == from && l.To == to) || (rel == "related" && l.From == to && l.To == from)) {
			return false
		}
	}
	if rel == "part" || rel == "requires" {
		seen := map[string]bool{}
		queue := []string{to}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			if id == from {
				return false
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			for _, l := range f.Board.Links {
				if !l.Proposed && l.Rel == rel && l.From == id {
					queue = append(queue, l.To)
				}
			}
		}
	}
	f.Board.Links = append(f.Board.Links, Link{From: from, To: to, Rel: rel, By: "我"})
	return true
}
