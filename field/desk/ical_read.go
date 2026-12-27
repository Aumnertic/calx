package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const icalLimit = 12 << 20

type icalLine struct {
	number      int
	name, value string
	params      map[string]string
}

func (l icalLine) fail(msg string) error {
	return fmt.Errorf("第 %d 行 %s，%s", l.number, l.name, msg)
}

type icalComponent struct {
	kind   string
	line   int
	props  map[string][]icalLine
	alarms []*icalComponent
}

func (c *icalComponent) get(key string) icalLine {
	if props := c.props[key]; len(props) > 0 {
		return props[0]
	}
	return icalLine{}
}

type icalRaw struct {
	events  []*icalComponent
	notices []string
}

// Unfold before validating UTF-8. Some producers wrap in the middle of a
// multibyte character. A continuation discards exactly one space or tab.
func icalUnfold(raw []byte) ([]icalLine, error) {
	if len(raw) > icalLimit {
		return nil, errors.New("日历文件超过 12 MiB，请分批导出")
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	var lines []icalLine
	var joined bytes.Buffer
	line := 1
	flush := func() error {
		if joined.Len() == 0 {
			return nil
		}
		value := joined.String()
		if !utf8.ValidString(value) || strings.ContainsAny(value, "\r\x00") {
			return fmt.Errorf("第 %d 行，请提供 UTF-8 文本", line)
		}
		prop, err := icalProperty(value, line)
		if err != nil {
			return err
		}
		lines = append(lines, prop)
		joined.Reset()
		return nil
	}
	for n := 1; len(raw) > 0; n++ {
		head, tail, _ := bytes.Cut(raw, []byte{'\n'})
		raw = tail
		head = bytes.TrimSuffix(head, []byte{'\r'})
		if len(head) > 0 && (head[0] == ' ' || head[0] == '\t') {
			if joined.Len() == 0 {
				return nil, fmt.Errorf("第 %d 行，续行缺少前一行", n)
			}
			joined.Write(head[1:])
			continue
		}
		if err := flush(); err != nil {
			return nil, err
		}
		line = n
		joined.Write(head)
		if len(lines) > 200000 {
			return nil, errors.New("日历文件属性过多，请分批导出")
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return lines, nil
}

// Parameters may contain quoted colons, semicolons and URI values.
func icalProperty(text string, n int) (icalLine, error) {
	prop := icalLine{number: n}
	quoted := false
	start := 0
	for i, c := range text {
		if c == '"' {
			quoted = !quoted
		}
		if quoted || c != ':' && c != ';' {
			continue
		}
		key := text[start:i]
		if key == "" {
			return prop, fmt.Errorf("第 %d 行，日历属性名为空", n)
		}
		if start == 0 {
			prop.name = strings.ToUpper(key)
		} else {
			name, value, ok := strings.Cut(key, "=")
			if !ok || name == "" || value == "" {
				return prop, prop.fail("参数应为 名称=值")
			}
			name = strings.ToUpper(name)
			value = strings.Trim(value, "\"")
			if prop.params == nil {
				prop.params = map[string]string{}
			}
			if _, exists := prop.params[name]; exists {
				return prop, prop.fail("重复参数 " + name)
			}
			prop.params[name] = value
		}
		start = i + 1
		if c == ':' {
			prop.value = text[start:]
			return prop, nil
		}
	}
	return prop, fmt.Errorf("第 %d 行，缺少属性分隔符或引号未闭合", n)
}

func icalText(p icalLine) (string, error) {
	if enc := p.params["ENCODING"]; enc != "" && !strings.EqualFold(enc, "8BIT") {
		return "", p.fail("不支持文字编码 " + enc)
	}
	if charset := p.params["CHARSET"]; charset != "" && !strings.EqualFold(charset, "UTF-8") {
		return "", p.fail("请先转换为 UTF-8 编码")
	}
	var b strings.Builder
	escaped := false
	for _, c := range p.value {
		if !escaped {
			if c == '\\' {
				escaped = true
			} else {
				b.WriteRune(c)
			}
			continue
		}
		escaped = false
		switch c {
		case 'n', 'N':
			b.WriteByte('\n')
		case '\\', ',', ';', ':':
			b.WriteRune(c)
		default:
			return "", p.fail("无法识别的文字转义")
		}
	}
	if escaped {
		return "", p.fail("末尾有未完成的转义")
	}
	return b.String(), nil
}

func readICalendar(raw []byte) (icalRaw, error) {
	var doc icalRaw
	lines, err := icalUnfold(raw)
	if err != nil {
		return doc, err
	}
	if len(lines) == 0 {
		return doc, errors.New("日历文件为空")
	}
	var stack []string
	var active, alarm *icalComponent
	seen := map[string]bool{}
	note := func(v string) {
		if !seen[v] {
			seen[v] = true
			doc.notices = append(doc.notices, v)
		}
	}
	version, closed := false, false
	for _, p := range lines {
		if closed {
			return doc, p.fail("一个文件只能包含一个 VCALENDAR")
		}
		parent := ""
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		name := strings.ToUpper(p.value)
		switch p.name {
		case "BEGIN":
			switch parent + "/" + name {
			case "/VCALENDAR":
			case "VCALENDAR/VEVENT", "VCALENDAR/VTODO":
				active = &icalComponent{kind: name, line: p.number, props: map[string][]icalLine{}}
			case "VEVENT/VALARM", "VTODO/VALARM":
				alarm = &icalComponent{line: p.number, props: map[string][]icalLine{}}
			case "VCALENDAR/VTIMEZONE":
				note("使用设备内置 IANA 时区表。自定义时区名会标为不支持。")
			case "VTIMEZONE/DAYLIGHT", "VTIMEZONE/STANDARD":
			default:
				return doc, p.fail("不支持此组件 " + name + "，请仅选择事件导出")
			}
			stack = append(stack, name)
			continue
		case "END":
			if parent == "" || name != parent {
				return doc, p.fail("组件结束标记与开头不一致")
			}
			switch name {
			case "VCALENDAR":
				closed = true
			case "VEVENT", "VTODO":
				doc.events = append(doc.events, active)
				active = nil
			case "VALARM":
				active.alarms = append(active.alarms, alarm)
				alarm = nil
			}
			stack = stack[:len(stack)-1]
			continue
		}
		switch parent {
		case "":
			return doc, p.fail("缺少 BEGIN:VCALENDAR")
		case "VCALENDAR":
			switch p.name {
			case "VERSION":
				if p.value != "2.0" || version {
					return doc, p.fail("只接受 iCalendar 2.0")
				}
				version = true
			case "CALSCALE":
				if name != "GREGORIAN" {
					return doc, p.fail("只接受公历")
				}
			case "METHOD":
				if name != "PUBLISH" {
					return doc, p.fail("不处理会议邀请、更新或撤销请求，请导出静态日历")
				}
			}
		case "VEVENT", "VTODO", "VALARM":
			dst := active
			if parent == "VALARM" {
				dst = alarm
			}
			dst.props[p.name] = append(dst.props[p.name], p)
			switch p.name {
			case "ATTENDEE", "ORGANIZER", "ATTACH", "URL", "CONFERENCE":
				note("邀请人、参会人、外部链接和附件不会导入，也不会访问。")
			}
		}
	}
	if !closed || len(stack) != 0 {
		return doc, errors.New("日历文件不完整，缺少组件结束标记")
	}
	if !version {
		return doc, errors.New("日历文件缺少 VERSION:2.0")
	}
	if len(doc.events) == 0 {
		return doc, errors.New("没有找到 VEVENT 日程或 VTODO 待办")
	}
	return doc, nil
}
