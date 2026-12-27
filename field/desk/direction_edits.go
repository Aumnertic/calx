package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Copy only the edited parts of the board. Even on a large archive, a
// reordering step retains the map and one small ID slice, not a second
// copy of all of the user's journal entries and activity text.
type directionEdit struct{ Field }
type directionVersion struct {
	model                   Field
	action, subject, digest string
}

func (e *directionEdit) revise(id string, fn func(*Entry)) error {
	if directionRecord(&e.Field, id) == nil {
		return errors.New("这条方向已移除")
	}
	e.Board.Entries = slices.Clone(e.Board.Entries)
	fn(e.entry(id))
	return nil
}
func (e *directionEdit) add(entry Entry) error {
	if entry.ID == "" || e.entry(entry.ID) != nil {
		return errors.New("请重新添加这条记录")
	}
	if strings.TrimSpace(entry.Title) == "" {
		return errors.New("请填写标题")
	}
	if date, _ := calendarStamp(entry.At); date == "" {
		return errors.New("请填写有效日期")
	}
	e.Board.Entries = append(slices.Clip(e.Board.Entries), entry)
	e.byID = nil
	return nil
}
func nextDirectionID(f *Field, kind string) string {
	for id := time.Now().UnixNano(); ; id++ {
		v := fmt.Sprintf("%s-%d", kind, id)
		if f.entry(v) == nil {
			return v
		}
	}
}
func (e *directionEdit) record(id string, entry Entry) error {
	if directionRecord(&e.Field, id) == nil {
		return errors.New("找不到需要关联的方向")
	}
	if entry.Kind != "activity" && entry.Kind != "idea" {
		return errors.New("只支持活动和想法")
	}
	if err := e.add(entry); err != nil {
		return err
	}
	e.Board.Links = slices.Clip(e.Board.Links)
	rel := "progress"
	if entry.Kind == "idea" {
		rel = "related"
	}
	if !e.link(entry.ID, id, rel) {
		return errors.New("关联失败，内容仍在草稿中")
	}
	return nil
}

func (e *directionEdit) choose(week time.Time, ids []string) error {
	key := weekKey(week)
	var clean []string
	for _, id := range ids {
		if slices.Contains(clean, id) {
			continue
		}
		if directionRecord(&e.Field, id) == nil && !slices.Contains(e.Directions[key], id) {
			return errors.New("方向已移除")
		}
		clean = append(clean, id)
	}
	e.Directions = maps.Clone(e.Directions)
	if len(clean) == 0 {
		delete(e.Directions, key)
		return nil
	}
	if e.Directions == nil {
		e.Directions = map[string][]string{}
	}
	e.Directions[key] = clean
	return nil
}
func (e *directionEdit) toggleChoice(week time.Time, id string) error {
	item := directionRecord(&e.Field, id)
	if item == nil {
		return errors.New("找不到这个方向")
	}
	list := slices.Clone(e.Directions[weekKey(week)])
	if !slices.Contains(list, id) && item.Status != "" {
		return errors.New("恢复为进行中后再加入本周")
	}
	return e.choose(week, toggle(list, id))
}
func (e *directionEdit) shiftChoice(week time.Time, id string, step int) error {
	list := slices.Clone(e.Directions[weekKey(week)])
	i := slices.Index(list, id)
	if i < 0 || step != 1 && step != -1 {
		return nil
	}
	for j := i + step; j >= 0 && j < len(list); j += step {
		if directionRecord(&e.Field, list[j]) != nil {
			list[i], list[j] = list[j], list[i]
			return e.choose(week, list)
		}
	}
	return nil
}

// The UI may start at either end. A support edge has exactly one
// orientation. Dependencies keep the order chosen by the user.
func (e *directionEdit) connect(from, to, rel string) error {
	a, b := directionRecord(&e.Field, from), directionRecord(&e.Field, to)
	if a == nil || b == nil || from == to {
		return errors.New("请选择另一条方向")
	}
	switch rel {
	case "supports":
		if a.Kind == "goal" && b.Kind == "track" {
			from, to = to, from
		}
		if a.Kind == b.Kind {
			return errors.New("请关联一条主线和一个目标")
		}
	case "requires":
	default:
		return errors.New("不支持这种关系")
	}
	for _, l := range e.Board.Links {
		if l.From == from && l.To == to && (l.Rel == rel || rel == "supports" && l.Rel == "progress") {
			if l.Proposed {
				return errors.New("这条关系尚待确认，请先在原野处理建议")
			}
			return errors.New("已经有这条关联")
		}
	}
	e.Board.Links = slices.Clip(e.Board.Links)
	if !e.link(from, to, rel) {
		return errors.New("无法建立循环依赖")
	}
	return nil
}
func (e *directionEdit) detach(edge directionPeer) error {
	i := edge.slot
	if i < 0 || i >= len(e.Board.Links) || e.Board.Links[i] != edge.link || edge.link.Proposed {
		return errors.New("关联已改变，请重新选择")
	}
	if edge.link.Rel != "supports" && edge.link.Rel != "requires" {
		return errors.New("仅能在这里解除支持和依赖关系")
	}
	if directionRecord(&e.Field, edge.link.From) == nil || directionRecord(&e.Field, edge.link.To) == nil {
		return errors.New("请从条目中编辑这条关联")
	}
	e.Board.Links = slices.Delete(slices.Clone(e.Board.Links), i, i+1)
	return nil
}

func (e *directionEdit) addToOutlook(date time.Time, id string) error {
	item := directionRecord(&e.Field, id)
	if item == nil {
		return errors.New("找不到这个方向")
	}
	key := weekKey(date)
	j := e.Board.Periods[key]
	line := "- " + strings.TrimSpace(item.Title)
	if next := strings.TrimSpace(item.Next); next != "" {
		line += " · " + next
	}
	if reviewLines(j.Outlook)[line] {
		return nil
	}
	if j.Outlook != "" && !strings.HasSuffix(j.Outlook, "\n") {
		j.Outlook += "\n"
	}
	j.Outlook += line
	e.setDirectionJournal(key, j)
	return nil
}
func (e *directionEdit) setDirectionJournal(key string, j Journal) {
	if e.Board.Periods[key] == j {
		return
	}
	e.Board.Periods = maps.Clone(e.Board.Periods)
	if e.Board.Periods == nil {
		e.Board.Periods = map[string]Journal{}
	}
	e.Board.Periods[key] = j
}
func (e *directionEdit) acknowledge(id string, today time.Time) error {
	return e.revise(id, func(v *Entry) {
		v.ReviewedAt = day(today)
		if v.Review != "" && v.Review <= day(today) {
			v.Review = ""
		}
	})
}

func directionDate(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	t, err := time.ParseInLocation(dateFormat, v, time.Local)
	if err != nil || t.IsZero() || day(t) != v {
		return "", errors.New("日期请使用 YYYY-MM-DD")
	}
	return v, nil
}
