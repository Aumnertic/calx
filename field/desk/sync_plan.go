package main

import (
	"bytes"
	"crypto/sha256"
	encodinghex "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

const (
	agentFormat  = "aumn.agent.v1"
	studioFormat = "aumn.studio.v1"
)

type mergeDecision uint8

const (
	undecided mergeDecision = iota
	takeLocal
	takeRemote
)

// Every pending change carries the exact action shown to the user. Planning only
// reads the input and working copies. No closure is run on the live Field.
type syncChange struct {
	Kind, Target, Label string
	Base, Before, After string
	Conflict            bool
	Decision            mergeDecision
	Apply               func(*Field) error
}

type syncPlan struct {
	Origin, Label    string
	Initial          string
	FeedKey          string
	Feed             SyncFeed
	HasCursor        bool
	NeedsAttestation bool
	NewCount         int
	UpdatedCount     int
	Change           []syncChange
	calendarUIDs     map[string]string
	calendarUpgrades int
}

func syncFingerprint(v any) string {
	data, _ := json.Marshal(v)
	h := sha256.Sum256(data)
	return encodinghex.EncodeToString(h[:])
}

func syncPreview(f Field, data []byte) (*syncPlan, error) {
	if len(data) > calfeed.Limit {
		return nil, errors.New("快照过大，上限为 15 MiB")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("请使用 UTF-8 编码的 JSON")
	}
	var h struct {
		Format string `json:"format"`
		Cursor *int64 `json:"cursor_ms"`
	}
	if json.Unmarshal(data, &h) != nil {
		return nil, errors.New("JSON 无法解析，请检查文件完整性")
	}
	p := &syncPlan{Initial: syncFingerprint(f)}
	var err error
	switch {
	case h.Format == studioFormat:
		err = p.fromStudio(f, data)
	case h.Format == agentFormat:
		err = p.fromAgent(f, data)
	case h.Format == calfeed.Format || (h.Format == "" && h.Cursor != nil):
		err = p.fromCal(f, data)
	case h.Format == "":
		// A pasted workspace and a dropped one must report the same
		// validation failure. Only a valid backup merits a redirect.
		if _, err := decodeWorkspaceImport(data); err != nil {
			return nil, err
		}
		return nil, errors.New("这是工作区备份。若要替换工作区，请退出归档窗口后再拖入文件。")
	default:
		return nil, errors.New("无法识别的归档格式，请检查文件版本")
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (p *syncPlan) conflicts() (int, int) {
	var total, open int
	for _, c := range p.Change {
		if c.Conflict {
			total++
			if c.Decision == undecided {
				open++
			}
		}
	}
	return total, open
}

func (p *syncPlan) result(current Field, confirmed bool) (Field, error) {
	if p.Initial != syncFingerprint(current) {
		return Field{}, errors.New("工作区已更新，请重新载入归档")
	}
	if p.NeedsAttestation && !confirmed {
		return Field{}, errors.New("请先核对手动导出的快照起点")
	}
	if _, n := p.conflicts(); n != 0 {
		return Field{}, fmt.Errorf("还有 %d 处冲突需要决定", n)
	}
	next := current.clone()
	if next.Source == "示例数据" && len(p.Change) > 0 {
		next.Source = "混合数据"
	}
	for _, c := range p.Change {
		if c.Conflict && c.Decision == takeLocal {
			continue
		}
		if err := c.Apply(&next); err != nil {
			return Field{}, err
		}
	}
	if p.HasCursor {
		if next.Sync.Feeds == nil {
			next.Sync.Feeds = make(map[string]SyncFeed)
		}
		next.Sync.Feeds[p.FeedKey] = p.Feed
	}
	if err := next.reconcileSchedules(current); err != nil {
		return Field{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Field{}, err
	}
	if len(raw) > calfeed.Limit {
		return Field{}, errors.New("合并后的工作区超过可恢复的大小限制")
	}
	return decode(raw)
}

func (p *syncPlan) useFeed(f Field, key string) {
	p.FeedKey = key
	// Copy records and links separately to avoid touching shared slice storage
	// while resolving the diff, including deferred Agent suggestions.
	old := f.Sync.Feeds[key]
	p.Feed = old
	p.Feed.Records = make(map[string]SyncRecord, len(old.Records))
	for id, v := range old.Records {
		p.Feed.Records[id] = v
	}
	p.Feed.Edges = slices.Clone(old.Edges)
}

func (p *syncPlan) upsert(f *Field, e Entry, base *Entry, onlyText bool) error {
	old := f.entry(e.ID)
	cal := p.Feed.Records[e.ID].Calendar
	if old == nil {
		if onlyText {
			return fmt.Errorf("工作区找不到 Studio 条目 %s，请先恢复它所属的工作区", e.ID)
		}
		summary := []string{e.Title, e.At, e.Note}
		var spec Schedule
		if cal != nil {
			spec = cal.Spec
			summary[1] = cal.describe(e)
			// calx uses the service's stable row ID for sync, while an iCalendar
			// UID may already belong to a different, independently imported item.
			if spec.UID != "" && !p.calReserveUID(e.ID, spec.UID) {
				spec.UID = ""
				summary = append(summary, "该 UID 已用于其他日历记录，本条保留独立身份")
			}
		}
		if cal != nil && e.Kind == "event" && e.Status == "paused" {
			summary = append(summary, p.Feed.Records[e.ID].pauseReason())
		} else if e.Status != "" && cal == nil {
			summary = append(summary, "状态 "+e.Status)
		}
		p.Change = append(p.Change, syncChange{
			Kind: "新增", Target: e.Title, Label: names[e.Kind], After: strings.Join(summary, "\n"),
			Apply: func(next *Field) error {
				next.Board.Entries = append(next.Board.Entries, e)
				if cal != nil {
					next.storeSchedule(e.ID, spec)
				}
				return nil
			},
		})
		p.NewCount++
		return nil
	}
	if old.Kind != e.Kind || (base != nil && (base.Kind != e.Kind || base.ID != e.ID)) {
		return fmt.Errorf("条目 %s 与原有类型或 ID 不一致", e.ID)
	}
	// Do not claim ownership of a field that predates the first sync. If a
	// local and incoming value disagree, resolution belongs to the user.
	count := len(p.Change)
	for i, column := range syncColumns {
		if onlyText && i >= 2 {
			break
		}
		if cal != nil && (column.name == "状态" || e.Kind == "event" && column.name == "时间" || e.Kind == "todo" && column.name == "截止") {
			continue
		}
		before, after := column.get(*old), column.get(e)
		if before == after {
			continue
		}
		oldRemote := ""
		conflict := true
		if base != nil {
			oldRemote = column.get(*base)
			if oldRemote == after {
				continue
			}
			conflict = before != oldRemote
		} else if after == "" {
			continue
		}
		if _, scheduled := f.Schedules[e.ID]; scheduled && column.name == "时间" {
			// A locally scheduled time also anchors the end, time zone,
			// and possible exceptions. A remote timestamp alone cannot
			// describe how the user wants to move these.
			conflict = true
		}
		p.Change = append(p.Change, syncChange{
			Kind: "修改", Target: old.Title, Label: column.name,
			Base: oldRemote, Before: before, After: after, Conflict: conflict,
			Apply: func(next *Field) error {
				row := next.entry(e.ID)
				if row == nil {
					return errors.New("条目已不存在")
				}
				column.set(row, after)
				return nil
			},
		})
	}
	if cal != nil {
		prior := f.Sync.Feeds[p.FeedKey].Records[e.ID]
		remote := p.Feed.Records[e.ID]
		if e.Kind == "event" {
			p.calEvent(*old, f.Schedules[e.ID], prior, remote)
		} else {
			p.calTask(*old, f.Schedules[e.ID], prior, remote)
		}
	}
	if len(p.Change) > count {
		p.UpdatedCount++
	}
	return nil
}

type syncColumn struct {
	name string
	get  func(Entry) string
	set  func(*Entry, string)
}

func syncText(name string, field func(*Entry) *string) syncColumn {
	return syncColumn{name, func(e Entry) string { return *field(&e) }, func(e *Entry, s string) { *field(e) = s }}
}

var syncColumns = []syncColumn{
	syncText("标题", func(e *Entry) *string { return &e.Title }),
	syncText("内容", func(e *Entry) *string { return &e.Note }),
	syncText("时间", func(e *Entry) *string { return &e.At }),
	syncText("下一步", func(e *Entry) *string { return &e.Next }),
	syncText("回看日期", func(e *Entry) *string { return &e.Review }),
	{"回看间隔", func(e Entry) string {
		if e.ReviewEvery == 0 {
			return ""
		}
		return strconv.Itoa(e.ReviewEvery)
	}, func(e *Entry, s string) { e.ReviewEvery, _ = strconv.Atoi(s) }},
	syncText("上次回看", func(e *Entry) *string { return &e.ReviewedAt }),
	syncText("截止", func(e *Entry) *string { return &e.Due }),
	syncText("状态", func(e *Entry) *string { return &e.Status }),
	syncText("来源", func(e *Entry) *string { return &e.Source }),
	syncText("出处", func(e *Entry) *string { return &e.Ref }),
	syncText("颜色", func(e *Entry) *string { return &e.Tone }),
	syncText("图标", func(e *Entry) *string { return &e.Icon }),
	syncText("分组", func(e *Entry) *string { return &e.Group }),
	syncText("进度", func(e *Entry) *string { return &e.Progress }),
}

type edgeKey struct{ from, to, kind string }

func syncEdgeKey(e Link) edgeKey {
	k := edgeKey{e.From, e.To, e.Rel}
	if k.kind == "related" && k.to < k.from {
		k.from, k.to = k.to, k.from
	}
	return k
}

func (p *syncPlan) relations(f *Field, incoming []Link, replace map[string]bool) error {
	// Only a changed calx source row owns its previous outbound edges. An Agent
	// batch is additive. Remember rejected suggestions so a repeated upload
	// cannot quietly re-propose them after the user dismissed them.
	prior := map[edgeKey]Link{}
	for _, edge := range f.Sync.Feeds[p.FeedKey].Edges {
		prior[syncEdgeKey(edge)] = edge
	}
	existing := map[edgeKey]Link{}
	for _, edge := range f.Board.Links {
		existing[syncEdgeKey(edge)] = edge
	}
	desired := map[edgeKey]bool{}
	title := func(id string) string {
		if e := f.entry(id); e != nil {
			return e.Title
		}
		if e, ok := p.Feed.Records[id]; ok {
			return e.Base.Title
		}
		return ""
	}
	for _, l := range incoming {
		if title(l.From) == "" || title(l.To) == "" || l.From == l.To || verbs[l.Rel][0] == "" {
			return fmt.Errorf("关联无效或缺少目标 %s → %s，请检查来源和同步起点", l.From, l.To)
		}
		desired[syncEdgeKey(l)] = true
	}
	var edges []Link
	for _, l := range p.Feed.Edges {
		k := syncEdgeKey(l)
		if !replace[l.From] || desired[k] {
			edges = append(edges, l)
			continue
		}
		if current, ok := existing[k]; !ok || l != current {
			continue
		}
		p.Change = append(p.Change, syncChange{
			Kind: "取消关联", Target: title(l.From), Label: verbs[l.Rel][0], Before: title(l.To),
			Apply: func(next *Field) error {
				next.Board.Links = slices.DeleteFunc(next.Board.Links, func(old Link) bool { return old == l })
				return nil
			},
		})
	}
	for _, l := range incoming {
		k := syncEdgeKey(l)
		if _, ok := prior[k]; ok {
			continue
		}
		prior[k] = l
		if _, ok := existing[k]; ok {
			continue
		}
		edges = append(edges, l)
		label := "关联"
		if l.Proposed {
			label = "建议"
		}
		p.Change = append(p.Change, syncChange{
			Kind: label, Target: title(l.From), Label: verbs[l.Rel][0], After: title(l.To),
			Apply: func(next *Field) error {
				if !next.link(l.From, l.To, l.Rel) {
					return fmt.Errorf("无法添加 %s → %s，请排查重复关系或循环依赖", l.From, l.To)
				}
				next.Board.Links[len(next.Board.Links)-1] = l
				return nil
			},
		})
	}
	p.Feed.Edges = edges
	return nil
}

func (p *syncPlan) records(f *Field, ids []string) error {
	if p.Origin == "cal" {
		p.calendarUIDs = make(map[string]string)
		for id, spec := range f.Schedules {
			if spec.UID != "" {
				p.calendarUIDs[spec.UID] = id
			}
		}
	}
	// Plan in a stable order so preview decisions remain attached to the same
	// entity across re-imports and identical snapshots are easy to compare.
	sort.Strings(ids)
	for _, id := range slices.Compact(ids) {
		e := p.Feed.Records[id].Base
		if err := syncValidate(e); err != nil {
			return err
		}
		var base *Entry
		if b, ok := f.Sync.Feeds[p.FeedKey].Records[id]; ok {
			if b.Calendar != nil && b.Base.Kind == "event" {
				if err := b.Calendar.Spec.validate(b.Base.At); err != nil {
					return fmt.Errorf("日程 %s 的归档基线无效，%w", id, err)
				}
			}
			base = &b.Base
		}
		if err := p.upsert(f, e, base, false); err != nil {
			return err
		}
	}
	return nil
}

func syncValidate(e Entry) error {
	if names[e.Kind] == "" || e.Kind == "week" || strings.TrimSpace(e.Title) == "" || e.ID == "" || strings.ContainsRune(e.ID, 0) {
		return errors.New("条目需包含有效 ID、名称和类型")
	}
	for _, d := range []string{e.At, e.Due, e.Review, e.ReviewedAt} {
		if d == "" {
			continue
		}
		valid := false
		for _, fmt := range []string{dateFormat, "2006-01-02T15:04", "2006-01-02T15:04:05", time.RFC3339} {
			if _, err := time.Parse(fmt, d); err == nil {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("条目 %s 的日期无效", e.ID)
		}
	}
	if e.At == "" || e.ReviewEvery < 0 || e.ReviewEvery > 365 {
		return fmt.Errorf("条目 %s 的发生时间或回看间隔无效", e.ID)
	}
	if e.Status != "" && e.Status != "done" && e.Status != "paused" {
		return fmt.Errorf("条目 %s 的状态无法识别", e.ID)
	}
	return nil
}

// Non-ASCII IDs may appear in backups. A new agent source name is deliberately
// constrained to a short slug, giving each feed an unambiguous namespace.
func agentRef(source, key string) (string, error) {
	if s, ok := strings.CutPrefix(key, "local:"); ok && s != "" {
		return s, nil
	}
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "/\r\n\x00:") {
		return "", errors.New("请使用不含斜线和冒号的稳定 Agent 条目 ID")
	}
	return "agent/" + source + "/" + key, nil
}

type agentPatch struct {
	Format   string  `json:"format"`
	Source   string  `json:"source"`
	Sequence int64   `json:"sequence"`
	Entries  []Entry `json:"entries"`
	Links    []Link  `json:"links"`
}

func (p *syncPlan) fromAgent(f Field, data []byte) error {
	var batch agentPatch
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&batch); err != nil {
		return fmt.Errorf("Agent 归档字段有误：%w", err)
	}
	if !calfeed.ValidSource(batch.Source) || batch.Sequence < 1 || len(batch.Entries)+len(batch.Links) == 0 {
		return errors.New("Agent 归档需要来源、序号和内容")
	}
	p.Label = "Agent · " + batch.Source
	p.Origin = "agent"
	p.useFeed(f, "agent/"+batch.Source)
	digest := syncFingerprint(batch)
	if batch.Sequence == p.Feed.Cursor && p.Feed.Digest == digest {
		return nil
	}
	if batch.Sequence != p.Feed.Cursor+1 {
		return fmt.Errorf("归档序号不连续或内容变化。应为 %d，收到 %d", p.Feed.Cursor+1, batch.Sequence)
	}
	p.Feed.Cursor, p.Feed.Digest, p.HasCursor = batch.Sequence, digest, true
	var ids []string
	added := map[string]bool{}
	for _, e := range batch.Entries {
		if strings.HasPrefix(e.ID, "local:") {
			return errors.New("Agent 条目不可以覆盖本机 ID")
		}
		key, err := agentRef(batch.Source, e.ID)
		if err != nil {
			return err
		}
		if added[key] {
			return fmt.Errorf("Agent 条目重复：%s", key)
		}
		added[key] = true
		e.ID = key
		e.Source = p.Label
		if t, err := time.Parse(time.RFC3339, e.At); err == nil {
			e.At = t.In(time.Local).Format("2006-01-02T15:04")
		}
		p.Feed.Records[e.ID] = SyncRecord{Base: e, Updated: batch.Sequence}
		ids = append(ids, e.ID)
	}
	if err := p.records(&f, ids); err != nil {
		return err
	}
	var proposed []Link
	for _, l := range batch.Links {
		from, err := agentRef(batch.Source, l.From)
		if err != nil {
			return err
		}
		to, err := agentRef(batch.Source, l.To)
		if err != nil {
			return err
		}
		proposed = append(proposed, Link{From: from, To: to, Rel: l.Rel, By: p.Label, Proposed: true})
	}
	return p.relations(&f, proposed, nil)
}
