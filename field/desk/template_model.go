package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only the lines preceding {{正文}} participate in the reversible structure.
// Keeping the body opaque lets a note contain arbitrary Markdown, including
// examples of this template language and the same headings as its fields.
const (
	tplTitle    = "{{标题}}"
	tplGroup    = "{{分组}}"
	tplProgress = "{{进度}}"
	tplWhen     = "{{时间}}"
	tplNext     = "{{下一步}}"
	tplReview   = "{{回看日期}}"
	tplInterval = "{{回看间隔}}"
	tplDue      = "{{截止日期}}"
	tplBody     = "{{正文}}"
)

func defaultTemplate(kind string) string {
	switch kind {
	case "track":
		return "# {{标题}}\n\n分组：{{分组}}\n进度：{{进度}}\n下一步：{{下一步}}\n\n{{正文}}"
	case "goal", "todo":
		return "# {{标题}}\n\n截止日期：{{截止日期}}\n下一步：{{下一步}}\n\n{{正文}}"
	case "idea":
		return "# {{标题}}\n\n下一步：{{下一步}}\n\n{{正文}}"
	case "activity", "event":
		return "# {{标题}}\n\n时间：{{时间}}\n下一步：{{下一步}}\n\n{{正文}}"
	default:
		return ""
	}
}

// Keep the picker in display order. Each call returns independent storage.
func templateFields(kind string) []string {
	switch kind {
	case "track":
		return []string{tplTitle, tplGroup, tplProgress, tplNext, tplReview, tplInterval, tplDue, tplBody}
	case "goal", "todo", "idea":
		return []string{tplTitle, tplDue, tplNext, tplReview, tplInterval, tplBody}
	case "event", "activity":
		return []string{tplTitle, tplWhen, tplNext, tplBody}
	default:
		return nil
	}
}

func (f *Field) validateTemplates() error {
	for _, kind := range slices.Sorted(maps.Keys(f.Templates)) {
		if err := checkTemplate(kind, f.Templates[kind]); err != nil {
			if name := names[kind]; name != "" {
				return fmt.Errorf("%s模板，%w", name, err)
			}
			return err
		}
	}
	return f.validateAdditionalTemplates()
}

func checkTemplate(kind, source string) error {
	_, err := parseEntryTemplate(kind, source)
	return err
}

type entryTemplate struct {
	header   []entryTemplateLine
	scaffold string
}

type entryTemplateLine struct {
	prefix, field, suffix string
}

func templateTextError(text string) error {
	if utf8.ValidString(text) && !strings.ContainsRune(text, 0) {
		return nil
	}
	line := 1
	for len(text) > 0 {
		r, n := utf8.DecodeRuneInString(text)
		if r == 0 || r == utf8.RuneError && n == 1 {
			return fmt.Errorf("第 %d 行含有无效字符，请使用 UTF-8 文本", line)
		}
		if r == '\n' {
			line++
		}
		text = text[n:]
	}
	return nil
}

// Cut a single metadata line without normalizing any of the remaining body.
func cutTemplateLine(text string) (line, tail string, more bool) {
	line, tail, more = strings.Cut(text, "\n")
	if more {
		line = strings.TrimSuffix(line, "\r")
	}
	return
}

func parseEntryTemplate(kind, source string) (entryTemplate, error) {
	var tpl entryTemplate
	allowed := templateFields(kind)
	if len(allowed) == 0 {
		return tpl, fmt.Errorf("第 1 行，未知条目类型 %q", kind)
	}
	if err := templateTextError(source); err != nil {
		return tpl, err
	}
	seen := map[string]int{}
	for n := 1; ; n++ {
		line, rest, more := cutTemplateLine(source)
		if strings.ContainsRune(line, '\r') {
			return tpl, fmt.Errorf("第 %d 行含有孤立的回车，请检查换行", n)
		}
		before, tail, open := strings.Cut(line, "{{")
		col := entryTemplateLine{prefix: before}
		if strings.Contains(before, "}}") {
			return tpl, fmt.Errorf("第 %d 行缺少左侧的 {{", n)
		}
		if open {
			key, after, end := strings.Cut(tail, "}}")
			if !end || strings.ContainsAny(key, "{}") {
				return tpl, fmt.Errorf("第 %d 行的占位符没有正确闭合", n)
			}
			if strings.Contains(after, "{{") || strings.Contains(after, "}}") {
				return tpl, fmt.Errorf("第 %d 行只能放一个占位符", n)
			}
			col.field = "{{" + key + "}}"
			col.suffix = after
			if !slices.Contains(allowed, col.field) {
				return tpl, fmt.Errorf("第 %d 行，%s模板不支持 %s", n, names[kind], col.field)
			}
			if first := seen[col.field]; first != 0 {
				return tpl, fmt.Errorf("第 %d 行重复使用了第 %d 行的 %s", n, first, col.field)
			}
			seen[col.field] = n
			if col.field == tplBody {
				if strings.TrimSpace(line) != tplBody {
					return tpl, fmt.Errorf("第 %d 行，%s 需要独占一行", n, tplBody)
				}
				if seen[tplTitle] == 0 {
					return tpl, fmt.Errorf("第 %d 行，请在 %s 前添加 %s", n, tplBody, tplTitle)
				}
				tpl.scaffold = rest
				return tpl, nil
			}
		}
		tpl.header = append(tpl.header, col)
		if !more {
			return tpl, fmt.Errorf("第 %d 行，模板末尾缺少 %s", n, tplBody)
		}
		source = rest
	}
}

func templateValue(field string, e Entry) string {
	switch field {
	case tplTitle:
		return e.Title
	case tplNext:
		return e.Next
	case tplProgress:
		return e.Progress
	case tplGroup:
		for _, key := range groups {
			if e.Group == key {
				return groupNames[key]
			}
		}
		return e.Group
	case tplReview:
		return e.Review
	case tplDue:
		return e.Due
	case tplInterval:
		if e.ReviewEvery != 0 {
			return strconv.Itoa(e.ReviewEvery)
		}
	case tplWhen:
		return strings.Replace(e.At, "T", " ", 1)
	}
	return ""
}

func renderTemplate(kind, source string, e Entry, creating bool) (string, error) {
	return renderTemplateAt(kind, source, e, creating, time.Now())
}
func renderTemplateAt(kind, source string, e Entry, creating bool, today time.Time) (string, error) {
	tpl, err := parseEntryTemplate(kind, source)
	if err != nil {
		return "", err
	}
	if e.Kind != "" && e.Kind != kind {
		return "", fmt.Errorf("第 1 行，%s模板与条目类型不符", names[kind])
	}
	var out strings.Builder
	for i, col := range tpl.header {
		value := templateValue(col.field, e)
		if strings.ContainsAny(value, "\r\n") {
			return "", fmt.Errorf("第 %d 行，%s 的值有换行，请将多行文字放进正文", i+1, col.field)
		}
		out.WriteString(col.prefix)
		out.WriteString(value)
		out.WriteString(col.suffix)
		out.WriteByte('\n')
	}
	if creating && e.Note == "" {
		out.WriteString(entityStarter(e, tpl.scaffold, today))
	} else {
		out.WriteString(e.Note)
	}
	return out.String(), nil
}

// Try exact delimiters first. Editors frequently trim trailing spaces on an
// empty line such as "进度： ". A relaxed match only removes whitespace next
// to the slot, retaining the actual labels and any Markdown punctuation.
func (col entryTemplateLine) extract(line string) (string, bool) {
	strip := func(left, right string) (string, bool) {
		text, ok := strings.CutPrefix(line, left)
		if !ok {
			return "", false
		}
		return strings.CutSuffix(text, right)
	}
	if value, ok := strip(col.prefix, col.suffix); ok {
		return value, true
	}
	line = strings.TrimRightFunc(line, unicode.IsSpace)
	return strip(strings.TrimRightFunc(col.prefix, unicode.IsSpace), strings.TrimSpace(col.suffix))
}

func templateTime(value string) (string, error) {
	canonical := strings.Replace(value, " ", "T", 1)
	// Like the form, accept seconds with an optional fractional part.
	// time.Parse accepts a one-digit hour even with layout 15. Require HH so
	// lexicographic ordering and the list's HH:mm slice remain correct.
	if len(canonical) == len(dateFormat) || len(canonical) >= 16 && canonical[13] == ':' {
		for _, layout := range []string{dateFormat, "2006-01-02T15:04", "2006-01-02T15:04:05", time.RFC3339Nano} {
			if _, err := time.Parse(layout, canonical); err == nil {
				return canonical, nil
			}
		}
	}
	return "", fmt.Errorf("时间无效，请填写 YYYY-MM-DD 或 YYYY-MM-DD HH:mm")
}

func applyTemplateValue(e *Entry, field, raw string) error {
	v := strings.TrimSpace(raw)
	if field == tplTitle && v == "" {
		return fmt.Errorf("标题不能为空")
	}
	// Preserve even an unrecognized imported group or a precise timestamp if
	// the editor didn't change it. Do not remap unchanged free-text values.
	if raw == templateValue(field, *e) {
		switch field {
		case tplTitle, tplProgress, tplNext, tplGroup:
			return nil
		}
	}
	switch field {
	case tplTitle:
		e.Title = v
	case tplProgress:
		e.Progress = v
	case tplNext:
		e.Next = v
	case tplGroup:
		if v == "" {
			e.Group = ""
			return nil
		}
		for _, key := range groups {
			if v == key || v == groupNames[key] {
				e.Group = key
				return nil
			}
		}
		return fmt.Errorf("分组只能填学习、开源、个人项目或留空")
	case tplWhen:
		stamp, err := templateTime(v)
		if err != nil {
			return err
		}
		if raw != templateValue(field, *e) {
			e.At = stamp
		}
	case tplDue, tplReview:
		if v != "" {
			if _, err := time.Parse(dateFormat, v); err != nil {
				return fmt.Errorf("%s 需要有效的 YYYY-MM-DD 日期", field)
			}
		}
		if field == tplDue {
			e.Due = v
		} else {
			e.Review = v
		}
	case tplInterval:
		if v == "" {
			e.ReviewEvery = 0
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3660 {
			return fmt.Errorf("回看间隔需要填写 1 到 3660 的整数天数，留空可取消")
		}
		e.ReviewEvery = n
	}
	return nil
}

func readTemplate(kind, source, text string, base Entry) (Entry, error) {
	tpl, err := parseEntryTemplate(kind, source)
	if err != nil {
		return base, err
	}
	if base.Kind != "" && base.Kind != kind {
		return base, fmt.Errorf("第 1 行，%s模板与条目类型不符", names[kind])
	}
	if err := templateTextError(text); err != nil {
		return base, err
	}
	result := base
	result.Kind = kind
	present := true
	for i, col := range tpl.header {
		n := i + 1
		if !present && col.field != "" {
			return base, fmt.Errorf("第 %d 行，缺少 %s 所在的字段行", n, col.field)
		}
		line, tail, more := cutTemplateLine(text)
		present = more
		if strings.ContainsRune(line, '\r') {
			return base, fmt.Errorf("第 %d 行，字段中不能包含回车", n)
		}
		if col.field == "" {
			if strings.TrimRightFunc(line, unicode.IsSpace) != strings.TrimRightFunc(col.prefix, unicode.IsSpace) {
				return base, fmt.Errorf("第 %d 行，请保留模板的固定文本或换行", n)
			}
		} else {
			value, ok := col.extract(line)
			if !ok {
				return base, fmt.Errorf("第 %d 行，请保留 %s 的前后标记", n, col.field)
			}
			if err := applyTemplateValue(&result, col.field, value); err != nil {
				return base, fmt.Errorf("第 %d 行，%w", n, err)
			}
		}
		text = tail
	}
	result.Note = text
	return result, nil
}
