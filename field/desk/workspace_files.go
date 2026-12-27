package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// A file key describes a logical document. The ID is stable through a
// rename. A title, a filename and a path on disk never establish identity.
func entityFileKeys(f *Field) []entityFileKey {
	keys := make([]entityFileKey, 0, len(f.Board.Entries)+len(f.Collections)+len(f.Board.Periods)+20)
	appendKey := func(kind, id string) { keys = append(keys, entityFileKey{Kind: kind, ID: id}) }
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] == "" {
			appendKey(e.Kind, e.ID)
		}
	}
	for _, c := range f.Collections {
		appendKey("collection", c.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(f.Board.Periods)) {
		appendKey("journal", id)
	}
	for _, p := range f.WeekPlans {
		appendKey("plan", p.Week+"/"+p.Subject)
	}
	for _, id := range slices.Sorted(maps.Keys(f.Directions)) {
		appendKey("directions", id)
	}
	for _, c := range f.localCalendars() {
		appendKey("calendar", c.ID)
	}
	for _, q := range f.CalendarSearches {
		appendKey("calendar-search", q.ID)
	}
	for _, kind := range kinds {
		appendKey("template", kind)
		for _, item := range f.TemplateSets[kind].Items {
			appendKey("template", kind+"/"+item.ID)
		}
	}
	for _, unit := range []string{"week", "month", "year"} {
		appendKey("journal-template", unit)
	}
	for _, id := range slices.Sorted(maps.Keys(f.Views)) {
		appendKey("view", id)
	}
	appendKey("shelf", "tray")
	appendKey("shelf", "pins")
	appendKey("settings", "workspace")
	appendKey("theme", "dark")
	appendKey("theme", "light")
	return keys
}

var workspaceKinds = map[string]string{
	"collection": "集合", "journal": "手记", "theme": "主题", "settings": "设置",
	"calendar": "日历", "plan": "周计划", "template": "实体模板", "journal-template": "手记模板",
	"view": "视图", "shelf": "条目集", "directions": "方向", "calendar-search": "日历查询",
}

func fileKindName(kind string) string  { return cmp.Or(names[kind], workspaceKinds[kind], kind) }
func fileIsEntry(k entityFileKey) bool { return slices.Contains(kinds, k.Kind) }
func coreFile(k entityFileKey) bool {
	return fileIsEntry(k) || k.Kind == "collection" || k.Kind == "journal"
}
func fileToken(k entityFileKey) string { return k.Kind + "/" + k.ID }
func fileTokenKey(s string) entityFileKey {
	kind, id, _ := strings.Cut(s, "/")
	return entityFileKey{Kind: kind, ID: id}
}
func fileTitle(f *Field, k entityFileKey) string {
	switch k.Kind {
	case "collection":
		if c := f.collection(k.ID); c != nil {
			return c.Title
		}
	case "journal", "directions":
		period, date, _ := strings.Cut(k.ID, "/")
		if d := parseDay(date); !d.IsZero() {
			return span(period, d).label() + " · " + fileKindName(k.Kind)
		}
	case "plan":
		first, subject, _ := strings.Cut(k.ID, "/")
		if e := f.entry(subject); e != nil {
			return e.Title + " · " + first
		}
	case "template":
		kind, id, _ := strings.Cut(k.ID, "/")
		if v, ok := fileVariant(f, kind, id); ok {
			return names[kind] + " · " + v.Name
		}
	case "calendar":
		return f.localCalendar(k.ID).Name
	case "calendar-search":
		if i := calendarFindSaved(f.CalendarSearches, k.ID); i >= 0 {
			return f.CalendarSearches[i].Name
		}
	case "view":
		if k.ID == "field" {
			return "原野的集合与顺序"
		}
		if k.ID == "week" {
			return "周期页的集合与顺序"
		}
	case "theme":
		if k.ID == "light" {
			return "亮色配色"
		}
		return "暗色配色"
	case "settings":
		return "工作区偏好"
	case "journal-template":
		return map[string]string{"week": "周手记", "month": "月手记", "year": "年手记"}[k.ID] + " · 模板"
	case "shelf":
		if k.ID == "pins" {
			return "固定条目"
		}
		return "暂存"
	default:
		if e := f.entry(k.ID); e != nil && e.Kind == k.Kind {
			return cmp.Or(e.Title, "未命名"+names[e.Kind])
		}
	}
	return k.ID
}

func fileVariant(f *Field, kind, id string) (NamedTemplate, bool) {
	if slices.Contains(kinds, kind) {
		for _, item := range f.templateVariants(kind) {
			if item.ID == id {
				return item, true
			}
		}
	}
	return NamedTemplate{}, false
}

const workspaceFileLimit = 8 << 20

type fileProblem struct {
	line    int
	message string
}

func (p *fileProblem) Error() string {
	if p.line < 1 {
		return p.message
	}
	return fmt.Sprintf("第 %d 行，%s", p.line, p.message)
}
func fileLine(err error) int {
	if p, ok := errors.AsType[*fileProblem](err); ok {
		return p.line
	}
	if err != nil {
		return entityErrorLine(err)
	}
	return 0
}
func fileParts(text string) (head, body string, err error) {
	if len(text) > workspaceFileLimit || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return "", "", errors.New("请使用 8 MiB 以内的 UTF-8 文本")
	}
	src := strings.TrimPrefix(text, "\uFEFF")
	begin, rest, ok := strings.Cut(src, "\n")
	if !ok || strings.TrimSuffix(begin, "\r") != "---" {
		return "", "", &fileProblem{1, "第一行需要 ---"}
	}
	for pos := len(src) - len(rest); pos < len(src); {
		line, tail, more := strings.Cut(src[pos:], "\n")
		if strings.TrimSuffix(line, "\r") == "---" {
			return src[len(begin)+1 : pos], tail, nil
		}
		if !more {
			break
		}
		pos = len(src) - len(tail)
	}
	return "", "", &fileProblem{2, "元数据末尾缺少单独一行 ---"}
}

type fileIdentity struct {
	Kind string `yaml:"kind"`
	ID   string `yaml:"id"`
}

func workspaceFileIdentity(text string) (entityFileKey, error) {
	head, _, err := fileParts(text)
	if err != nil {
		return entityFileKey{}, err
	}
	var id fileIdentity
	if err = yaml.Unmarshal([]byte(head), &id); err != nil {
		return entityFileKey{}, yamlFileProblem(err)
	}
	key := entityFileKey{Kind: id.Kind, ID: id.ID}
	if coreFile(key) {
		return entityFileIdentity(text)
	}
	if workspaceKinds[key.Kind] == "" || key.ID == "" {
		return entityFileKey{}, &fileProblem{2, "文件头需要已知的 kind 和非空 id"}
	}
	return key, nil
}

func yamlFileProblem(err error) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	for _, s := range strings.Split(msg, "\n") {
		var line int
		if _, e := fmt.Sscanf(strings.TrimSpace(s), "line %d:", &line); e == nil {
			_, content, _ := strings.Cut(s, ":")
			return &fileProblem{line + 1, "请检查 YAML · " + strings.TrimSpace(content)}
		}
	}
	return &fileProblem{2, "请检查 YAML · " + msg}
}

// Custom source material is kept only for the header. The article body
// always lives in the normal model; a long note is never stored twice.
// The digest binds comments and presentation to the metadata they described.
type fileSpelling struct {
	Header string `json:"header"`
	Base   string `json:"base"`
}

func fileHeader(text string) (string, string) {
	_, body, err := fileParts(text)
	if err != nil {
		return "", text
	}
	return text[:len(text)-len(body)], body
}
func workspaceFileText(f *Field, k entityFileKey) (string, error) {
	doc, err := canonicalFile(f, k)
	if err != nil {
		return "", err
	}
	if s, ok := f.FileHeaders[fileToken(k)]; ok {
		meta, body := fileHeader(doc)
		if meta != "" && syncFingerprint(meta) == s.Base {
			return s.Header + body, nil
		}
	}
	return doc, nil
}

func canonicalFile(f *Field, k entityFileKey) (string, error) {
	if coreFile(k) {
		return entityDocument(f, k)
	}
	data, body, err := configSource(f, k)
	if err != nil {
		return "", err
	}
	var head strings.Builder
	enc := yaml.NewEncoder(&head)
	enc.SetIndent(2)
	if err = enc.Encode(data); err != nil {
		return "", err
	}
	if err = enc.Close(); err != nil {
		return "", err
	}
	return "---\n" + head.String() + "---\n" + body, nil
}

func workspaceFileMatches(f *Field, k entityFileKey, text string) bool {
	now, err := workspaceFileText(f, k)
	if err != nil {
		return false
	}
	if now == text {
		return true
	}
	other, err := parseWorkspaceFile(f, k, text)
	if err != nil {
		return false
	}
	a, err := canonicalFile(f, k)
	if err != nil {
		return false
	}
	b, err := canonicalFile(&other, k)
	return err == nil && a == b
}

// All editors produce one candidate. Validation and the disk-version check
// happen before publication in state.publishEditAs, including after imports.
func parseWorkspaceFile(f *Field, k entityFileKey, text string) (Field, error) {
	if _, _, err := fileParts(text); err != nil {
		return Field{}, err
	}
	if coreFile(k) {
		return applyEntityDocument(f, k, text)
	}
	return parseConfigFile(f, k, text)
}
func stageWorkspaceFile(f *Field, k entityFileKey, text string) (Field, error) {
	out, err := parseWorkspaceFile(f, k, text)
	if err != nil {
		return Field{}, err
	}
	if err = rememberFileHeader(&out, k, text); err != nil {
		return Field{}, err
	}
	return out, nil
}
func rememberFileHeader(out *Field, k entityFileKey, text string) error {
	canonical, err := canonicalFile(out, k)
	if err != nil {
		return err
	}
	desired, _ := fileHeader(text)
	normalized, _ := fileHeader(canonical)
	if desired != "" && desired != normalized {
		if out.FileHeaders == nil {
			out.FileHeaders = map[string]fileSpelling{}
		}
		if !strings.HasSuffix(desired, "\n") {
			desired += "\n"
		}
		out.FileHeaders[fileToken(k)] = fileSpelling{Header: desired, Base: syncFingerprint(normalized)}
	} else {
		delete(out.FileHeaders, fileToken(k))
	}
	return nil
}
