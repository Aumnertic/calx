package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// The original templates map remains the editable base variant. A named
// variant has a stable ID, so renaming it cannot change the default or an
// editor already using a frozen copy of its source.
type NamedTemplate struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

type TemplateSet struct {
	Default string          `json:"default,omitempty"`
	Items   []NamedTemplate `json:"items,omitempty"`
}

func (f *Field) baseTemplate(kind string) string {
	if src, ok := f.Templates[kind]; ok {
		return src
	}
	return defaultTemplate(kind)
}

func (f *Field) templateVariants(kind string) []NamedTemplate {
	return append([]NamedTemplate{{Name: "基础模板", Source: f.baseTemplate(kind)}}, f.TemplateSets[kind].Items...)
}

func (f *Field) templateFor(kind string) string {
	group := f.TemplateSets[kind]
	if group.Default != "" {
		for _, v := range group.Items {
			if v.ID == group.Default {
				return v.Source
			}
		}
	}
	return f.baseTemplate(kind)
}

func (set TemplateSet) validate(kind string, source bool) error {
	if !slices.Contains(kinds, kind) {
		return errors.New("未知的模板类型")
	}
	ids := map[string]bool{"": true}
	labels := map[string]bool{"基础模板": true}
	for _, item := range set.Items {
		if ids[item.ID] || strings.TrimSpace(item.ID) == "" || strings.ContainsAny(item.ID, "\r\n\x00") {
			return errors.New("命名模板标识为空或重复")
		}
		key := strings.ToLower(strings.TrimSpace(item.Name))
		if key == "" || labels[key] || strings.ContainsAny(item.Name, "\r\n\x00") {
			return errors.New("请为每份模板填写不同的单行名称")
		}
		ids[item.ID] = true
		labels[key] = true
		if source {
			if err := checkTemplate(kind, item.Source); err != nil {
				return fmt.Errorf("「%s」%w", item.Name, err)
			}
		}
	}
	if !ids[set.Default] {
		return errors.New("默认模板不存在")
	}
	return nil
}

func (f *Field) validateAdditionalTemplates() error {
	for _, k := range slices.Sorted(maps.Keys(f.TemplateSets)) {
		if err := f.TemplateSets[k].validate(k, true); err != nil {
			return fmt.Errorf("%s模板，%w", names[k], err)
		}
	}
	for _, unit := range slices.Sorted(maps.Keys(f.JournalTemplates)) {
		if unit != "week" && unit != "month" && unit != "year" {
			return errors.New("手记模板的周期无效")
		}
		j := f.JournalTemplates[unit]
		if templateTextError(j.Outlook) != nil || templateTextError(j.Reflection) != nil {
			return errors.New("手记模板包含无效字符")
		}
	}
	return nil
}

// Variables are a single, nonrecursive expansion in starter prose only.
// Field labels still belong to the reversible template parser. Unknown
// markers and examples in existing documents remain literal.
type templateContext struct {
	reference time.Time
	today     time.Time
	unit      string
	kind      string
	title     string
}

var starterFields = []string{"{{日期}}", "{{今天}}", "{{星期}}", "{{周次}}", "{{月份}}", "{{年份}}", "{{周期}}", "{{周期开始}}", "{{周期结束}}", "{{类型}}", "{{当前标题}}"}

func (ctx templateContext) expand(src string) string {
	if !strings.Contains(src, "{{") {
		return src
	}
	t, now := ctx.reference, ctx.today
	if now.IsZero() {
		now = time.Now()
	}
	if t.IsZero() {
		t = now
	}
	p := span(ctx.unit, t)
	label, _ := journalHeading(p)
	_, week := t.ISOWeek()
	kind := names[ctx.kind]
	if kind == "" {
		kind = p.name + "手记"
	}
	values := map[string]string{
		"{{日期}}": day(t), "{{今天}}": day(now), "{{星期}}": "周" + agendaWeekday(t),
		"{{周次}}": fmt.Sprintf("W%02d", week), "{{月份}}": t.Format("2006-01"), "{{年份}}": t.Format("2006"),
		"{{周期}}": label, "{{周期开始}}": day(p.start), "{{周期结束}}": day(p.end.AddDate(0, 0, -1)),
		"{{类型}}": kind, "{{当前标题}}": ctx.title,
	}
	var text strings.Builder
	for len(src) > 0 {
		at := strings.Index(src, "{{")
		if at < 0 {
			text.WriteString(src)
			break
		}
		close := strings.Index(src[at+2:], "}}")
		if close < 0 {
			text.WriteString(src)
			break
		}
		end := at + close + 4
		key := src[at:end]
		value, known := values[key]
		if known && at > 0 && src[at-1] == '\\' {
			text.WriteString(src[:at-1])
			text.WriteString(key)
		} else if known {
			text.WriteString(src[:at])
			text.WriteString(value)
		} else {
			text.WriteString(src[:end])
		}
		src = src[end:]
	}
	return text.String()
}

func entityStarter(e Entry, src string, today time.Time) string {
	return (templateContext{reference: parseDay(e.At), today: today, unit: "week", kind: e.Kind, title: e.Title}).expand(src)
}

func journalTemplateDefault(unit string) Journal {
	switch unit {
	case "year":
		return Journal{Outlook: "## {{年份}} 年的方向\n\n- 希望长期投入的事\n- 愿意留白的时间\n", Reflection: "## 留给明年的经验\n\n- 真正改变我的事\n- 想继续或放下的事\n"}
	case "month":
		return Journal{Outlook: "## {{月份}} 想推进的事\n\n- 最值得投入的方向\n- 需要回看的节点\n", Reflection: "## 本月发生了什么\n\n- 做出的选择\n- 下个月想调整的地方\n"}
	default:
		return Journal{Outlook: "## {{周次}} 的方向\n\n- 想推进的事\n- 想留出的一段时间\n", Reflection: "## {{周期开始}} 至 {{周期结束}}\n\n- 有哪些进展\n- 有什么容易遗漏\n"}
	}
}

func (f *Field) journalTemplate(unit string) Journal {
	if j, ok := f.JournalTemplates[unit]; ok {
		return j
	}
	return journalTemplateDefault(unit)
}
