package main

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	entityHeaderLimit   = 4 << 20
	entityDocumentLimit = 8 << 20
)

type entityFile struct {
	key   entityFileKey
	meta  any
	body  string
	lines map[string]int
}

func (d *entityFile) has(key string) bool { return d.lines[key] > 0 }
func (d *entityFile) problem(key, format string, args ...any) error {
	for key != "" {
		if line := d.lines[key]; line > 0 {
			return entityProblem(line, format, args...)
		}
		i := strings.LastIndexAny(key, ".[")
		if i < 0 {
			break
		}
		key = key[:i]
	}
	return entityProblem(2, format, args...)
}
func entityCheckText(s string) error {
	if len(s) > entityDocumentLimit {
		return entityProblem(1, "文稿不能超过 8 MiB")
	}
	if utf8.ValidString(s) && !strings.ContainsRune(s, 0) {
		return nil
	}
	line := 1
	for i, r := range s {
		if r == 0 {
			return entityProblem(line, "文稿不能含有空字符")
		}
		if r == utf8.RuneError {
			if _, n := utf8.DecodeRuneInString(s[i:]); n == 1 {
				return entityProblem(line, "文稿需要使用 UTF-8")
			}
		}
		if r == '\n' {
			line++
		}
	}
	return nil
}

// Only whole, unindented delimiter lines end the header. In particular the
// body is never scanned by YAML and never passed through a line scanner.
func entitySplit(src string) (string, string, int, error) {
	if err := entityCheckText(src); err != nil {
		return "", "", 0, err
	}
	opening, tail, ok := strings.Cut(strings.TrimPrefix(src, "\ufeff"), "\n")
	if !ok || strings.TrimSuffix(opening, "\r") != "---" {
		return "", "", 0, entityProblem(1, "文稿第一行应为 ---")
	}
	line := 2
	for pos := 0; pos < len(tail); line++ {
		row, body, more := strings.Cut(tail[pos:], "\n")
		if pos+len(row) > entityHeaderLimit {
			return "", "", 0, entityProblem(line, "文件头不能超过 4 MiB")
		}
		switch strings.TrimSuffix(row, "\r") {
		case "---":
			return tail[:pos], body, line + 1, nil
		case "...":
			return "", "", 0, entityProblem(line, "请用 --- 结束文件头")
		}
		if !more {
			break
		}
		pos += len(row) + 1
	}
	return "", "", 0, entityProblem(line, "文件头缺少结束行 ---")
}

var entityYAMLLine = regexp.MustCompile(`line ([0-9]+)`)

func entityYAMLProblem(err error) error {
	line := 1
	if found := entityYAMLLine.FindStringSubmatch(err.Error()); len(found) > 0 {
		line, _ = strconv.Atoi(found[1])
	}
	return entityProblem(line+1, "文件头的 YAML 格式有误，请检查缩进、引号与冒号")
}

func parseEntityFile(src string, expected *entityFileKey) (*entityFile, error) {
	head, body, n, err := entitySplit(src)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(strings.NewReader(head))
	var doc yaml.Node
	if err = dec.Decode(&doc); err != nil {
		return nil, entityYAMLProblem(err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, entityProblem(2, "文件头须为一组字段")
	}
	var extra yaml.Node
	if err = dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, entityYAMLProblem(err)
		}
		return nil, entityProblem(extra.Line+1, "文件头只能包含一个 YAML 对象")
	}
	root := doc.Content[0]
	d := &entityFile{body: body, lines: map[string]int{}}
	for i := 0; i < len(root.Content); i += 2 {
		key, v := root.Content[i], root.Content[i+1]
		switch key.Value {
		case "kind", "id":
			if d.has(key.Value) {
				return nil, entityProblem(key.Line+1, "字段 %s 重复", key.Value)
			}
			d.lines[key.Value] = key.Line + 1
			if v.Kind != yaml.ScalarNode || v.ShortTag() == "!!null" || strings.TrimSpace(v.Value) == "" || strings.ContainsAny(v.Value, "\n\r\x00") {
				return nil, d.problem(key.Value, "字段 %s 需要填写单行文本", key.Value)
			}
			if key.Value == "kind" {
				d.key.Kind = v.Value
			} else {
				d.key.ID = v.Value
			}
		}
	}
	if !d.has("kind") || !d.has("id") {
		return nil, entityProblem(2, "文件头必须保留 kind 和 id")
	}
	if expected != nil && d.key.Kind != expected.Kind {
		return nil, d.problem("kind", "不能更改文稿类型")
	}
	if expected != nil && d.key.ID != expected.ID {
		return nil, d.problem("id", "不能更改文稿编号")
	}
	switch d.key.Kind {
	case "journal":
		if _, err := portablePeriod(d.key.ID); err != nil {
			return nil, d.problem("id", "%v", err)
		}
		d.meta = &entityJournalMeta{}
	case "collection":
		d.meta = &entityCollectionMeta{}
		if strings.TrimSpace(body) != "" {
			return nil, entityProblem(n, "集合只有文件头，不能添加正文")
		}
	default:
		if !slices.Contains(kinds, d.key.Kind) {
			return nil, d.problem("kind", "不支持这种文稿类型")
		}
		d.meta = &entityEntryMeta{}
	}
	if err = d.readEntityYAML(root, reflect.ValueOf(d.meta).Elem(), ""); err != nil {
		return nil, err
	}
	return d, nil
}

// Decode directly against the wire model in a single pass. This keeps the
// grammar small (no aliases, merge keys, arbitrary tags or implicit casts)
// and gives the editor source positions even for semantic errors.
func (d *entityFile) readEntityYAML(n *yaml.Node, dst reflect.Value, path string) error {
	line := n.Line + 1
	if n.Anchor != "" || n.Kind == yaml.AliasNode || n.Style&yaml.TaggedStyle != 0 {
		return entityProblem(line, "文件头不能使用锚点、别名或自定义类型")
	}
	if dst.Kind() == reflect.Pointer {
		if n.ShortTag() == "!!null" {
			if n.Value == "null" {
				return nil
			}
			return entityProblem(line, "清空 %s 请明确写 null", path)
		}
		dst.Set(reflect.New(dst.Type().Elem()))
		dst = dst.Elem()
	}
	t := dst.Type()
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		if n.Kind != yaml.MappingNode {
			return entityProblem(line, "%s 应为一组字段", path)
		}
		if t.Kind() == reflect.Map {
			dst.Set(reflect.MakeMapWithSize(t, len(n.Content)/2))
		}
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			name := k.Value
			if k.Kind != yaml.ScalarNode || k.Anchor != "" || k.Style&yaml.TaggedStyle != 0 || name == "" || name == "<<" || strings.ContainsAny(name, "\r\n\x00") {
				return entityProblem(k.Line+1, "字段名称无效")
			}
			if seen[name] {
				return entityProblem(k.Line+1, "字段 %s 重复", name)
			}
			seen[name] = true
			var child reflect.Value
			if t.Kind() == reflect.Map {
				if !entityValidDay(name) {
					return entityProblem(k.Line+1, "例外的键必须为 YYYY-MM-DD 日期")
				}
				child = reflect.New(t.Elem()).Elem()
			} else {
				for j := 0; j < t.NumField(); j++ {
					field := t.Field(j)
					wire, _ := entityWireName(field)
					if name == wire {
						child = dst.Field(j)
						break
					}
				}
				if !child.IsValid() {
					return entityProblem(k.Line+1, "不支持字段 %s", name)
				}
			}
			full := name
			if path != "" {
				full = path + "." + name
			}
			d.lines[full] = k.Line + 1
			if err := d.readEntityYAML(v, child, full); err != nil {
				return err
			}
			if t.Kind() == reflect.Map {
				dst.SetMapIndex(reflect.ValueOf(name), child)
			}
		}
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode {
			return entityProblem(line, "%s 应为列表", path)
		}
		dst.Set(reflect.MakeSlice(t, len(n.Content), len(n.Content)))
		for i, v := range n.Content {
			full := fmt.Sprintf("%s[%d]", path, i)
			d.lines[full] = v.Line + 1
			if err := d.readEntityYAML(v, dst.Index(i), full); err != nil {
				return err
			}
		}
	case reflect.String:
		if n.Kind != yaml.ScalarNode || n.ShortTag() == "!!null" || strings.ContainsRune(n.Value, 0) {
			return entityProblem(line, "%s 应为文本，清空请写 \"\"", path)
		}
		dst.SetString(n.Value)
	case reflect.Bool:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" || (n.Value != "true" && n.Value != "false") {
			return entityProblem(line, "%s 应为 true 或 false", path)
		}
		dst.SetBool(n.Value == "true")
	case reflect.Int:
		value, err := strconv.Atoi(n.Value)
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" || err != nil || strconv.Itoa(value) != n.Value {
			return entityProblem(line, "%s 应为十进制整数", path)
		}
		dst.SetInt(int64(value))
	default:
		return entityProblem(line, "%s 的类型不受支持", path)
	}
	return nil
}

// Shared types with single-word field names (rules and exceptions) also
// carry omitempty on their JSON tags. They use the same names on disk.
func entityWireName(f reflect.StructField) (string, bool) {
	tag := f.Tag.Get("yaml")
	if tag == "" {
		tag = f.Tag.Get("json")
	}
	name, options, _ := strings.Cut(tag, ",")
	if name == "" {
		name = strings.ToLower(f.Name)
	}
	return name, options == "omitempty"
}

// Assemble the node before the first encode. Node.Encode itself writes and
// reparses YAML, so setting a style afterwards is too late for Markdown
// containing leading tabs or line separators normalized by YAML.
func entityYAMLNode(v reflect.Value) (*yaml.Node, error) {
	n := &yaml.Node{Kind: yaml.ScalarNode}
	pair := func(k string, value reflect.Value) error {
		child, err := entityYAMLNode(value)
		if err != nil {
			return err
		}
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, child)
		return nil
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			n.Value, n.Tag = "null", "!!null"
			break
		}
		return entityYAMLNode(v.Elem())
	case reflect.Struct:
		n.Kind = yaml.MappingNode
		for i := 0; i < v.NumField(); i++ {
			value := v.Field(i)
			name, omit := entityWireName(v.Type().Field(i))
			if omit && (value.IsZero() || (value.Kind() == reflect.Map || value.Kind() == reflect.Slice) && value.Len() == 0) {
				continue
			}
			if err := pair(name, value); err != nil {
				return nil, err
			}
		}
	case reflect.Map:
		n.Kind = yaml.MappingNode
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		for _, k := range keys {
			if err := pair(k.String(), v.MapIndex(k)); err != nil {
				return nil, err
			}
		}
	case reflect.Slice:
		n.Kind = yaml.SequenceNode
		for i := 0; i < v.Len(); i++ {
			child, err := entityYAMLNode(v.Index(i))
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, child)
		}
	case reflect.String:
		s := v.String()
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return nil, entityProblem(2, "文件头含无效字符")
		}
		n.SetString(s)
		if strings.ContainsAny(s, "\t\r\u0085\u2028\u2029") {
			n.Style = yaml.DoubleQuotedStyle
		}
	case reflect.Int:
		n.Tag, n.Value = "!!int", strconv.FormatInt(v.Int(), 10)
	case reflect.Bool:
		n.Tag, n.Value = "!!bool", strconv.FormatBool(v.Bool())
	default:
		return nil, entityProblem(2, "文件头含未支持的字段类型")
	}
	return n, nil
}
