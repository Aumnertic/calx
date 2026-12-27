// Package calfeed is the read-only subset of calx's /v1/sync wire format.
// Projection intentionally ignores unrelated server fields (e.g. sync metadata).
package calfeed

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	Format   = "aumn.cal.v1"
	Limit    = 15 << 20
	MaxPages = 128
)

var identifier = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$")

func ValidSource(s string) bool { return identifier.MatchString(s) }

type Row struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Created     int64       `json:"created_at_ms"`
	Updated     int64       `json:"updated_at_ms"`
	State       string      `json:"current_state,omitempty"`
	Background  string      `json:"background,omitempty"`
	Description string      `json:"description,omitempty"`
	Notes       string      `json:"notes,omitempty"`
	Summary     string      `json:"summary,omitempty"`
	Status      string      `json:"status,omitempty"`
	Source      string      `json:"source,omitempty"`
	SourceKind  string      `json:"source_kind,omitempty"`
	Ref         string      `json:"source_ref,omitempty"`
	Location    string      `json:"location,omitempty"`
	UID         string      `json:"ics_uid,omitempty"`
	EventKind   string      `json:"event_kind,omitempty"`
	Reminders   []int       `json:"reminders,omitempty"`
	Completed   *int64      `json:"completed_at_ms,omitempty"`
	Effective   *int64      `json:"effective_at_ms,omitempty"`
	Start       *int64      `json:"start_at_ms,omitempty"`
	End         *int64      `json:"end_at_ms,omitempty"`
	AllDay      bool        `json:"all_day,omitempty"`
	StartDay    string      `json:"start_date,omitempty"`
	EndDay      string      `json:"end_date,omitempty"`
	Zone        string      `json:"timezone,omitempty"`
	Rule        string      `json:"rrule,omitempty"`
	Due         string      `json:"due_date,omitempty"`
	DueMs       *int64      `json:"due_at_ms,omitempty"`
	Target      string      `json:"target_date,omitempty"`
	Goal        string      `json:"goal_id,omitempty"`
	Item        string      `json:"item_id,omitempty"`
	Track       string      `json:"tracked_item_id,omitempty"`
	Todo        string      `json:"todo_id,omitempty"`
	Parent      string      `json:"parent_id,omitempty"`
	Event       string      `json:"event_id,omitempty"`
	Scheduled   string      `json:"scheduled_event_id,omitempty"`
	Stats       *Stats      `json:"stats,omitempty"`
	Milestones  []Milestone `json:"milestones,omitempty"`
}

type Stats struct {
	Computed int `json:"computed_progress_pct"`
}
type Milestone struct {
	Title  string `json:"title"`
	Target string `json:"target_date,omitempty"`
	Done   bool   `json:"done"`
}
type Exception struct {
	Original int64  `json:"original_at_ms"`
	Event    string `json:"event_id,omitempty"`
}

type Page struct {
	Cursor     *int64                 `json:"cursor_ms"`
	More       bool                   `json:"has_more,omitempty"`
	Events     []Row                  `json:"events"`
	Todos      []Row                  `json:"todos"`
	Goals      []Row                  `json:"goals"`
	Tracks     []Row                  `json:"tracked_items"`
	Activities []Row                  `json:"tracked_updates"`
	Exceptions map[string][]Exception `json:"recurrence_overrides,omitempty"`
}

func (p Page) Walk(fn func(string, Row) error) error {
	for _, pair := range []struct {
		kind string
		rows []Row
	}{
		{"track", p.Tracks}, {"goal", p.Goals}, {"todo", p.Todos}, {"event", p.Events}, {"activity", p.Activities},
	} {
		if pair.rows == nil {
			return fmt.Errorf("快照缺少 %s 列表", pair.kind)
		}
		for _, r := range pair.rows {
			if err := fn(pair.kind, r); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p Page) Validate(after int64) error {
	if p.Cursor == nil || after < 0 || *p.Cursor < after || (p.More && *p.Cursor == after) {
		return errors.New("calx 游标无效或未向前推进")
	}
	seen := map[string]bool{}
	err := p.Walk(func(k string, r Row) error {
		key := k + "/" + r.ID
		if strings.TrimSpace(r.ID) == "" || strings.TrimSpace(r.Title) == "" || strings.ContainsAny(r.ID, "\x00\r\n/") || seen[key] {
			return fmt.Errorf("%s 条目为空或 ID 重复", k)
		}
		seen[key] = true
		if r.Updated <= after || r.Updated > *p.Cursor {
			return fmt.Errorf("%s 超出游标区间", key)
		}
		if strings.ContainsAny(r.Ref, "\r\n\x00") {
			return errors.New("无效的来源引用")
		}
		switch k {
		case "activity":
			if r.Effective == nil || r.Item == "" {
				return errors.New("活动缺少生效时间或主线")
			}
		case "event":
			if r.Start == nil && (!r.AllDay || r.StartDay == "") {
				return errors.New("日程缺少开始时间")
			}
			if len(r.Rule) > 8192 || len(r.Reminders) > 32 || strings.ContainsAny(r.UID, "\r\n\x00") {
				return fmt.Errorf("%s 的重复规则、提醒数量或日历 ID 无效", key)
			}
			for _, offset := range r.Reminders {
				if offset < 0 || offset > 40320 {
					return fmt.Errorf("%s 的提醒应在开始前 28 天内", key)
				}
			}
		case "todo":
			if r.DueMs != nil && r.Due != "" {
				return fmt.Errorf("%s 不能同时有日期和精确截止时间", key)
			}
		case "goal":
			if r.Stats != nil && (r.Stats.Computed < 0 || r.Stats.Computed > 100) {
				return errors.New("目标进度无效")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// A key names a series delivered on this page. Its detached children
	// may arrive in another page or already exist in an earlier archive.
	for id, overrides := range p.Exceptions {
		if !seen["event/"+id] {
			return fmt.Errorf("例外列表找不到相应的日程 %s", id)
		}
		dates := make(map[int64]bool)
		for _, x := range overrides {
			if dates[x.Original] || x.Event == id || strings.ContainsAny(x.Event, "\x00\r\n/") {
				return fmt.Errorf("日程 %s 存在重复或无效的单次调整", id)
			}
			dates[x.Original] = true
		}
	}
	return nil
}

// Archive records the lower bound absent from a raw server response. All pages
// are verified together before the UI advances its persisted cursor.
type Archive struct {
	Format string `json:"format"`
	Source string `json:"source"`
	Since  int64  `json:"since_ms"`
	Pages  []Page `json:"pages"`
}

func (a Archive) Validate() error {
	if a.Format != Format || !ValidSource(a.Source) || len(a.Pages) < 1 || len(a.Pages) > MaxPages {
		return errors.New("无效的 calx 快照包或来源名")
	}
	after := a.Since
	for i, p := range a.Pages {
		if err := p.Validate(after); err != nil {
			return fmt.Errorf("第 %d 批数据无效：%w", i+1, err)
		}
		if p.More != (i+1 < len(a.Pages)) {
			return errors.New("快照分批标记与实际数量不符")
		}
		after = *p.Cursor
	}
	return nil
}

func Parse(raw []byte) (Archive, bool, error) {
	var a Archive
	if err := json.Unmarshal(raw, &a); err != nil {
		return a, false, errors.New("无法解析 calx 快照")
	}
	bare := a.Format == ""
	if bare {
		var p Page
		if err := json.Unmarshal(raw, &p); err != nil {
			return a, true, errors.New("快照字段类型无效")
		}
		a = Archive{Format: Format, Source: "main", Pages: []Page{p}}
	}
	return a, bare, a.Validate()
}
