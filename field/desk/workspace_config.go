package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Settings, views and saved filters are also documents. Keep their schemas
// small and closed: YAML cannot assign to private fields of Field or to
// credentials, synchronization ledgers, undo snapshots or the recycle bin.
type configFront[T any] struct {
	Kind string `yaml:"kind"`
	ID   string `yaml:"id"`
	Data T      `yaml:"data,omitempty"`
}

func configOf[T any](key entityFileKey, v T) configFront[T] {
	return configFront[T]{key.Kind, key.ID, v}
}

type preferenceFile struct {
	Theme       string `yaml:"theme"`
	Calendar    bool   `yaml:"startCalendar"`
	View        string `yaml:"startView"`
	Hour        int    `yaml:"startHour"`
	Minutes     int    `yaml:"eventMinutes"`
	Reduce      bool   `yaml:"reducedMotion"`
	CaretMotion string `yaml:"caretMotion"`
	Compact     bool   `yaml:"compact"`
	HideCounts  bool   `yaml:"hideCounts"`
	HideDate    bool   `yaml:"hideDate"`
}
type variantFile struct {
	Name    string `yaml:"name"`
	Default bool   `yaml:"default"`
}
type periodFile struct {
	Outlook string `yaml:"outlook"`
}
type calendarFile struct {
	Name   string `yaml:"name"`
	Color  string `yaml:"color"`
	Hidden bool   `yaml:"hidden"`
}
type planFile struct {
	Minutes  int    `yaml:"minutes"`
	Window   string `yaml:"window"`
	Weekdays []int  `yaml:"weekdays"`
}
type searchFile struct {
	Name      string   `yaml:"name"`
	Window    string   `yaml:"window"`
	From      string   `yaml:"from,omitempty"`
	Through   string   `yaml:"through,omitempty"`
	Query     string   `yaml:"text"`
	Kinds     []string `yaml:"kinds"`
	Repeating bool     `yaml:"repeating"`
	Done      bool     `yaml:"includeDone"`
}
type viewFile struct {
	Collection string `yaml:"collection"`
	Projection string `yaml:"projection,omitempty"`
	Sort       string `yaml:"sort,omitempty"`
}

var errNoWorkspaceFile = errors.New("找不到这份文件，工作区可能已变化")

func configSource(f *Field, k entityFileKey) (any, string, error) {
	id := k.ID
	switch k.Kind {
	case "settings":
		if id != "workspace" {
			break
		}
		p := f.Settings
		theme := p.Theme
		if theme == "" {
			theme = "dark"
		}
		mode := storedCaretMotion(p.CaretMotion)
		if mode == "" {
			mode = "smooth"
		}
		return configOf(k, preferenceFile{
			Theme: theme, Calendar: p.StartCalendar, View: p.StartView,
			Hour: p.StartHour, Minutes: p.EventMinutes, Reduce: p.ReducedMotion,
			CaretMotion: mode, Compact: p.Compact, HideCounts: p.HideCounts, HideDate: p.HideDate,
		}), "", nil
	case "theme":
		if id == "dark" {
			return configOf(k, struct{}{}), f.Settings.ThemeCSS, nil
		}
		if id == "light" {
			return configOf(k, struct{}{}), f.Settings.LightThemeCSS, nil
		}
	case "calendar":
		if c := f.localCalendar(id); c.ID == id {
			return configOf(k, calendarFile{c.Name, c.Color, c.Hidden}), "", nil
		}
	case "calendar-search":
		if i := calendarFindSaved(f.CalendarSearches, id); i >= 0 {
			q := f.CalendarSearches[i]
			d := searchFile{Name: q.Name, Window: q.Window, From: q.From, Through: q.Through, Query: q.Text, Repeating: q.Repeating, Done: q.IncludeDone}
			for j, item := range agendaKinds {
				if q.Kinds&(1<<j) != 0 {
					d.Kinds = append(d.Kinds, item.label)
				}
			}
			return configOf(k, d), "", nil
		}
	case "template":
		kind, variant, _ := strings.Cut(id, "/")
		if v, ok := fileVariant(f, kind, variant); ok {
			return configOf(k, variantFile{v.Name, f.TemplateSets[kind].Default == variant}), v.Source, nil
		}
	case "journal-template":
		if id == "week" || id == "month" || id == "year" {
			j := f.journalTemplate(id)
			return configOf(k, periodFile{j.Outlook}), j.Reflection, nil
		}
	case "directions":
		if ids, ok := f.Directions[id]; ok {
			return configOf(k, ids), "", nil
		}
	case "view":
		if cards, ok := f.Views[id]; ok {
			rows := make([]viewFile, len(cards))
			for i, card := range cards {
				rows[i] = viewFile{card.ID, card.Projection, card.Sort}
			}
			return configOf(k, rows), "", nil
		}
	case "plan":
		for _, p := range f.WeekPlans {
			if p.Week+"/"+p.Subject != id {
				continue
			}
			prefs := planFile{Minutes: p.Minutes, Window: p.Window}
			for day := 1; day <= 7; day++ {
				if p.Weekdays&(1<<(day-1)) != 0 {
					prefs.Weekdays = append(prefs.Weekdays, day)
				}
			}
			return configOf(k, prefs), p.Note, nil
		}
	case "shelf":
		if id == "pins" {
			return configOf(k, f.Board.Pins), "", nil
		}
		if id == "tray" {
			return configOf(k, f.Tray), "", nil
		}
	}
	return nil, "", errNoWorkspaceFile
}

func readConfig[T any](head string, k entityFileKey, base T) (T, error) {
	record := configFront[T]{Data: base}
	parser := yaml.NewDecoder(strings.NewReader(head))
	parser.KnownFields(true)
	if err := parser.Decode(&record); err != nil {
		return base, yamlFileProblem(err)
	}
	if record.ID != k.ID || record.Kind != k.Kind {
		return base, &fileProblem{2, "请保留文件的 kind 和 id"}
	}
	return record.Data, nil
}

func safeFront(head string) error {
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(head), &root); err != nil {
		return yamlFileProblem(err)
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return &fileProblem{2, "需要一组 YAML 字段"}
	}
	var walk func(*yaml.Node, int) error
	walk = func(n *yaml.Node, level int) error {
		if level > 14 || n.Kind == yaml.AliasNode || n.Anchor != "" || n.Tag == "!!merge" || n.Style&yaml.TaggedStyle != 0 {
			return &fileProblem{n.Line + 1, "不支持标签、锚点或过深嵌套"}
		}
		for _, part := range n.Content {
			if err := walk(part, level+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(&root, 0)
}

func parseConfigFile(f *Field, k entityFileKey, src string) (Field, error) {
	orig, err := canonicalFile(f, k)
	if err != nil {
		return Field{}, err
	}
	if src == orig {
		return f.clone(), nil
	}
	head, body, err := fileParts(src)
	if err != nil {
		return Field{}, err
	}
	if err = safeFront(head); err != nil {
		return Field{}, err
	}
	if body != "" && strings.TrimSpace(body) != "" && k.Kind != "theme" && k.Kind != "template" && k.Kind != "journal-template" && k.Kind != "plan" {
		return Field{}, &fileProblem{strings.Count(head, "\n") + 3, "这份文件只接受 YAML，正文请保留为空"}
	}
	copy := f.clone()
	if err = applyFileConfig(&copy, k, head, body); err != nil {
		return Field{}, err
	}
	if err = copy.validateTemplates(); err != nil {
		return Field{}, err
	}
	if err = copy.validateWeekPlans(); err != nil {
		return Field{}, err
	}
	if err = copy.validateSchedules(); err != nil {
		return Field{}, err
	}
	after, err := canonicalFile(&copy, k)
	if err != nil {
		return Field{}, err
	}
	if orig == after {
		return f.clone(), nil
	}
	return copy, nil
}

func applyFileConfig(f *Field, k entityFileKey, head, body string) error {
	id := k.ID
	data, _, err := configSource(f, k)
	if err != nil {
		return err
	}
	switch k.Kind {
	case "settings":
		d, err := readConfig(head, k, data.(configFront[preferenceFile]).Data)
		if err != nil {
			return err
		}
		if d.Theme != "dark" && d.Theme != "light" {
			return errors.New("theme 只支持 dark 或 light")
		}
		if d.Theme == "dark" {
			d.Theme = ""
		}
		p := &f.Settings
		p.CaretMotion = storedCaretMotion(d.CaretMotion)
		if p.CaretMotion == "" && d.CaretMotion != "smooth" {
			return errors.New("caretMotion 可用 gentle、smooth、fast、instant")
		}
		p.Theme, p.StartCalendar, p.StartView, p.StartHour, p.EventMinutes = d.Theme, d.Calendar, d.View, d.Hour, d.Minutes
		p.ReducedMotion, p.Compact, p.HideCounts, p.HideDate = d.Reduce, d.Compact, d.HideCounts, d.HideDate
		if p.StartView != "" && p.StartView != p.calendarView() {
			return errors.New("startView 可用 year、month、week、day、list")
		}
		if p.StartHour < 0 || p.StartHour > 23 {
			return errors.New("startHour 应为 0 至 23，0 使用默认时间")
		}
		if p.EventMinutes < 0 || p.EventMinutes > 1440 {
			return errors.New("eventMinutes 应为 0 至 1440")
		}
	case "theme":
		if _, err := readConfig(head, k, struct{}{}); err != nil {
			return err
		}
		if _, err := (themeKey{id == "light", body}).palette(); err != nil {
			return err
		}
		if id == "light" {
			f.Settings.LightThemeCSS = body
		} else {
			f.Settings.ThemeCSS = body
		}
	case "calendar":
		d, err := readConfig(head, k, data.(configFront[calendarFile]).Data)
		if err != nil {
			return err
		}
		_, err = f.putCalendar(LocalCalendar{ID: id, Name: d.Name, Color: d.Color, Hidden: d.Hidden})
		return err
	case "template":
		d, err := readConfig(head, k, data.(configFront[variantFile]).Data)
		if err != nil {
			return err
		}
		kind, variant, _ := strings.Cut(id, "/")
		if err = checkTemplate(kind, body); err != nil {
			return err
		}
		set := f.TemplateSets[kind]
		if variant == "" {
			if d.Name != "基础模板" {
				return errors.New("基础模板的名称固定")
			}
			if f.Templates == nil {
				f.Templates = map[string]string{}
			}
			f.Templates[kind] = body
		} else {
			i := slices.IndexFunc(set.Items, func(item NamedTemplate) bool { return item.ID == variant })
			if i < 0 {
				return errNoWorkspaceFile
			}
			set.Items[i].Name = d.Name
			set.Items[i].Source = body
		}
		if d.Default {
			set.Default = variant
		} else if set.Default == variant {
			if variant == "" {
				return errors.New("请先将另一份模板设为默认")
			}
			set.Default = ""
		}
		if len(set.Items) > 0 {
			f.TemplateSets[kind] = set
		}
	case "journal-template":
		d, err := readConfig(head, k, data.(configFront[periodFile]).Data)
		if err != nil {
			return err
		}
		if f.JournalTemplates == nil {
			f.JournalTemplates = map[string]Journal{}
		}
		f.JournalTemplates[id] = Journal{Outlook: d.Outlook, Reflection: body}
	case "shelf", "directions":
		ids, err := readConfig(head, k, data.(configFront[[]string]).Data)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, ref := range ids {
			e := f.entry(ref)
			if e == nil || seen[ref] {
				return fmt.Errorf("条目 %q 不存在或重复", ref)
			}
			if k.Kind == "directions" && e.Kind != "track" && e.Kind != "goal" {
				return fmt.Errorf("方向 %q 需要是主线或目标", ref)
			}
			seen[ref] = true
		}
		if k.Kind == "directions" {
			f.Directions[id] = ids
		} else if id == "pins" {
			f.Board.Pins = ids
		} else {
			f.Tray = ids
		}
	case "view":
		rows, err := readConfig(head, k, data.(configFront[[]viewFile]).Data)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		var cards []Card
		for _, r := range rows {
			if f.collection(r.Collection) == nil || seen[r.Collection] {
				return fmt.Errorf("集合 %q 不存在或重复", r.Collection)
			}
			if r.Projection != "" && !slices.Contains(projections, r.Projection) {
				return fmt.Errorf("无法识别字段样式 %q", r.Projection)
			}
			if r.Sort != "" && !slices.Contains(ordering, r.Sort) {
				return fmt.Errorf("无法识别排序方式 %q", r.Sort)
			}
			seen[r.Collection] = true
			cards = append(cards, Card{ID: r.Collection, Projection: r.Projection, Sort: r.Sort})
		}
		if id == "field" || id == "week" {
			p := makePreferences(f)
			layout := p.view(id == "week")
			out := preferenceOrder(f, cards, nil)
			for i, item := range out {
				if item.shown {
					continue
				}
				if old := layout.find(item.ID); old >= 0 {
					out[i] = layout[old]
					out[i].shown = false
				}
			}
			if id == "week" {
				p.period = out
			} else {
				p.home = out
			}
			p.apply(f)
		} else {
			f.Views[id] = cards
		}
	case "plan":
		p, err := readConfig(head, k, data.(configFront[planFile]).Data)
		if err != nil {
			return err
		}
		mask := uint8(0)
		for _, day := range p.Weekdays {
			if day < 1 || day > 7 || mask&(1<<(day-1)) != 0 {
				return errors.New("weekdays 中每个星期数应为 1 到 7 且不可重复")
			}
			mask |= 1 << (day - 1)
		}
		for i, existing := range f.WeekPlans {
			if existing.Week+"/"+existing.Subject == id {
				existing.Minutes, existing.Window, existing.Weekdays, existing.Note = p.Minutes, p.Window, mask, body
				f.WeekPlans[i] = existing
				return existing.validate()
			}
		}
		return errNoWorkspaceFile
	case "calendar-search":
		d, err := readConfig(head, k, data.(configFront[searchFile]).Data)
		if err != nil {
			return err
		}
		q := CalendarSearch{ID: id, Name: d.Name, Text: d.Query, Window: d.Window, From: d.From, Through: d.Through, Repeating: d.Repeating, IncludeDone: d.Done}
		for _, name := range d.Kinds {
			found := false
			for j, kind := range agendaKinds {
				if name == kind.label {
					q.Kinds |= 1 << j
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("无法识别日历记录类型 %q", name)
			}
		}
		now := time.Now()
		q, err = q.named(f, q.Name, now, now)
		if err != nil {
			return err
		}
		f.CalendarSearches[calendarFindSaved(f.CalendarSearches, id)] = q
	default:
		return errNoWorkspaceFile
	}
	return nil
}
