package main

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"go.yaml.in/yaml/v3"
)

// The document key belongs to the caller, not to the editor text. In
// particular a journal key is a complete Board.Periods key, including unit.
type entityFileKey struct{ Kind, ID string }

type entityFileError struct {
	line    int
	message string
}

func (e *entityFileError) Error() string { return fmt.Sprintf("第 %d 行，%s", e.line, e.message) }
func entityErrorLine(err error) int {
	var e *entityFileError
	if errors.As(err, &e) {
		return e.line
	}
	return 0
}
func entityProblem(line int, format string, args ...any) error {
	return &entityFileError{max(1, line), fmt.Sprintf(format, args...)}
}

// These are deliberately separate from the storage types. Adding a property
// to a stored entry, link or schedule must not accidentally make it writable.
type entityFileLink struct{ To, Rel string }

type entityEntryMeta struct {
	Kind, ID, Title, At string
	Status              string              `yaml:",omitempty"`
	Group               string              `yaml:",omitempty"`
	Progress            string              `yaml:",omitempty"`
	Next                string              `yaml:",omitempty"`
	Due                 string              `yaml:",omitempty"`
	Review              string              `yaml:",omitempty"`
	ReviewEvery         int                 `yaml:"reviewEvery,omitempty"`
	ReviewedAt          string              `yaml:"reviewedAt,omitempty"`
	Tone                string              `yaml:",omitempty"`
	Icon                string              `yaml:",omitempty"`
	Source              string              `yaml:",omitempty"`
	Ref                 string              `yaml:",omitempty"`
	Links               []entityFileLink    `yaml:",omitempty"`
	Schedule            *entityScheduleMeta `yaml:",omitempty"`
}

type entityScheduleMeta struct {
	Calendar       string                       `yaml:",omitempty"`
	Class          string                       `yaml:",omitempty"`
	Location       string                       `yaml:",omitempty"`
	Zone           string                       `yaml:",omitempty"`
	End            string                       `yaml:",omitempty"`
	Reminder       *int                         `yaml:",omitempty"`
	ExtraReminders []int                        `yaml:"extraReminders,omitempty"`
	Rule           ScheduleRule                 `yaml:",omitempty"`
	Exceptions     map[string]ScheduleException `yaml:",omitempty"`
	Task           *entityTaskMeta              `yaml:",omitempty"`
}
type entityTaskMeta struct {
	Start      string `yaml:",omitempty"`
	Due        string `yaml:",omitempty"`
	Completed  string `yaml:",omitempty"`
	Progress   *int   `yaml:",omitempty"`
	InProgress bool   `yaml:"inProgress,omitempty"`
	DueAlarm   bool   `yaml:"dueAlarm,omitempty"`
	Priority   int    `yaml:",omitempty"`
}

func entityScheduleFields(s Schedule) *entityScheduleMeta {
	return &entityScheduleMeta{
		Calendar: s.Calendar, Class: s.Class, Location: s.Location, Zone: s.Zone, End: s.End,
		Reminder: s.Reminder, ExtraReminders: s.ExtraReminders, Rule: s.Rule, Exceptions: s.Exceptions,
		Task: (*entityTaskMeta)(s.Task),
	}
}
func (m *entityScheduleMeta) schedule(old Schedule) Schedule {
	s := Schedule{UID: old.UID, ImportBase: old.ImportBase}
	if m != nil {
		s.Calendar, s.Class, s.Location, s.Zone, s.End = m.Calendar, m.Class, m.Location, m.Zone, m.End
		s.Reminder, s.ExtraReminders, s.Rule, s.Exceptions = m.Reminder, m.ExtraReminders, m.Rule, m.Exceptions
		s.Task = (*CalendarTask)(m.Task)
	}
	return s
}

type entityCollectionMeta struct {
	Kind, ID, Title string
	Icon            string `yaml:",omitempty"`
	Tone            string `yaml:",omitempty"`
	Query           entityQueryMeta
	Projection      string `yaml:",omitempty"`
	Sort            string `yaml:",omitempty"`
	Star            bool   `yaml:",omitempty"`
}
type entityQueryMeta struct {
	Order      []string `yaml:",omitempty"`
	Expression string   `yaml:",omitempty"`
	Kind       string   `yaml:",omitempty"`
	Group      string   `yaml:",omitempty"`
	Scope      string   `yaml:",omitempty"`
	Match      string   `yaml:",omitempty"`
	Include    []string `yaml:",omitempty"`
	Exclude    []string `yaml:",omitempty"`
}
type entityJournalMeta struct {
	Kind, ID, Outlook string
}

func entityMetaFor(f *Field, k entityFileKey) (any, string, error) {
	if f == nil {
		return nil, "", entityProblem(1, "无法读取工作区")
	}
	switch k.Kind {
	case "journal":
		if _, err := portablePeriod(k.ID); err != nil {
			return nil, "", entityProblem(3, "%v", err)
		}
		if j, ok := f.Board.Periods[k.ID]; ok {
			return &entityJournalMeta{k.Kind, k.ID, j.Outlook}, j.Reflection, nil
		}
	case "collection":
		if c := f.collection(k.ID); c != nil {
			m := &entityCollectionMeta{k.Kind, k.ID, c.Title, c.Icon, c.Tone, entityQueryMeta(c.Query), c.Projection, c.Sort, c.Star}
			return m, "", nil
		}
	default:
		if !slices.Contains(kinds, k.Kind) {
			return nil, "", entityProblem(2, "不支持这种文稿类型")
		}
		// entry populates a transient index. A read must not mutate its input.
		view := *f
		if e := view.entry(k.ID); e != nil && e.Kind == k.Kind {
			m := &entityEntryMeta{
				Kind: k.Kind, ID: k.ID, Title: e.Title, At: e.At, Status: e.Status, Group: e.Group, Progress: e.Progress,
				Next: e.Next, Due: e.Due, Review: e.Review, ReviewEvery: e.ReviewEvery, ReviewedAt: e.ReviewedAt,
				Tone: e.Tone, Icon: e.Icon, Source: e.Source, Ref: e.Ref,
			}
			for _, l := range f.Board.Links {
				if l.From == k.ID && !l.Proposed {
					m.Links = append(m.Links, entityFileLink{l.To, l.Rel})
				}
			}
			if s, ok := f.Schedules[k.ID]; ok {
				m.Schedule = entityScheduleFields(s)
			}
			return m, e.Note, nil
		}
	}
	return nil, "", entityProblem(3, "找不到指定类型和编号的文稿")
}

func entityDocument(f *Field, k entityFileKey) (string, error) {
	meta, body, err := entityMetaFor(f, k)
	if err != nil {
		return "", err
	}
	doc, err := entityYAMLNode(reflect.ValueOf(meta))
	if err != nil {
		return "", err
	}
	var data bytes.Buffer
	data.WriteString("---\n")
	enc := yaml.NewEncoder(&data)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return "", entityProblem(2, "无法写入文件头，%v", err)
	}
	if err := enc.Close(); err != nil {
		return "", entityProblem(2, "无法完成文件头，%v", err)
	}
	if data.Len() > entityHeaderLimit {
		return "", entityProblem(2, "文件头不能超过 4 MiB")
	}
	data.WriteString("---\n")
	data.WriteString(body)
	src := data.String()
	if err := entityCheckText(src); err != nil {
		return "", err
	}
	return src, nil
}

func entityFileIdentity(src string) (entityFileKey, error) {
	d, err := parseEntityFile(src, nil)
	if err != nil {
		return entityFileKey{}, err
	}
	return d.key, nil
}

// Work only on an independent snapshot. Nothing is published by the codec,
// including on partial failures after validating or building several links.
func applyEntityDocument(f *Field, k entityFileKey, src string) (Field, error) {
	d, err := parseEntityFile(src, &k)
	if err != nil {
		return Field{}, err
	}
	if f == nil {
		return Field{}, entityProblem(1, "无法读取工作区")
	}
	next := f.clone()
	// A mirror can apply multiple files before a single publishEdit. The
	// JSON clone intentionally omits transaction flags, so carry the
	// explicit endpoint marker forward across edits in the same batch.
	for id, prior := range f.Schedules {
		if prior.explicit {
			s := next.Schedules[id]
			s.explicit = true
			next.Schedules[id] = s
		}
	}
	if err = d.applyTo(&next); err != nil {
		return Field{}, err
	}
	return next, nil
}

// applyTo consumes a parsed document and writes to a disposable draft.
// Batch callers must discard the whole draft if any document fails.
func (d *entityFile) applyTo(next *Field) error {
	k := d.key
	switch m := d.meta.(type) {
	case *entityJournalMeta:
		j, ok := next.Board.Periods[k.ID]
		if !ok {
			return d.problem("id", "找不到对应的手记")
		}
		if d.has("outlook") {
			j.Outlook = m.Outlook
		}
		j.Reflection = d.body
		next.Board.Periods[k.ID] = j
		return nil
	case *entityCollectionMeta:
		return d.applyCollection(next, m)
	case *entityEntryMeta:
		return d.applyEntry(next, m)
	}
	return d.problem("kind", "不支持这种文稿类型")
}
