package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

// Only editable Markdown lives in the document tree. The small index binds
// a path to a stable identity and a per-field base digest, so external edits
// can be applied without overwriting local changes to an unrelated field.
// No sync ledger, hidden documents, credentials, drafts, or recovery points
// are exported along with a collection.
const portableVersion = "aumn.markdown.v1"
const portableIndex = "cal-index.json"
const portableCatalog = "目录.md"
const portableFileLimit = 12000

type portableItem struct {
	File      string `json:"file"`
	ID        string `json:"id,omitempty"`
	Kind      string `json:"kind,omitempty"`
	At        string `json:"at,omitempty"`
	Period    string `json:"period,omitempty"`
	Field     string `json:"field,omitempty"`
	TitleHash string `json:"title_hash"`
	BodyHash  string `json:"body_hash"`
}

type portableMap struct {
	Format    string         `json:"format"`
	Documents []portableItem `json:"documents"`
}

type portableDocument struct {
	info        portableItem
	title, body string
}

type portableSelection struct {
	label            string
	entries, periods []string
}

// Limit UTF-8 bytes, not code points. This leaves room for a disambiguator,
// extension and folder even on file systems with short component limits.
func fileStem(s string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) || unicode.IsSpace(r) || unicode.In(r, unicode.Cf) || strings.ContainsRune("/\\:*?\"<>|#[]%()", r) {
			sep = b.Len() > 0
			continue
		}
		if b.Len()+utf8.RuneLen(r)+1 > 110 {
			break
		}
		if sep {
			b.WriteByte(' ')
			sep = false
		}
		b.WriteRune(r)
	}
	name := strings.Trim(b.String(), " .")
	if name == "" {
		return "未命名"
	}
	return name
}

func portableName(e Entry) string {
	title := fileStem(e.Title)
	return path.Join("条目", names[e.Kind], title+"-"+syncFingerprint(e.ID)[:12]+".md")
}

func normalizedMarkdown(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
func markdownDigest(text string) string { return syncFingerprint(normalizedMarkdown(text)) }

func portableArticle(e Entry) (portableDocument, error) {
	if strings.ContainsAny(e.Title, "\n\r\x00") || strings.ContainsRune(e.Note, 0) || strings.TrimSpace(e.Title) == "" {
		return portableDocument{}, errors.New("标题必须占一行且正文不能含有空字符")
	}
	meta := portableItem{File: portableName(e), ID: e.ID, Kind: e.Kind, At: e.At, TitleHash: markdownDigest(e.Title), BodyHash: markdownDigest(e.Note)}
	return portableDocument{meta, e.Title, e.Note}, nil
}

func portablePeriod(key string) (period, error) {
	unit, start, ok := strings.Cut(key, "/")
	if !ok || !slices.Contains([]string{"week", "month", "year"}, unit) || len(start) != 10 || parseDay(start).IsZero() {
		return period{}, errors.New("手记日期无效")
	}
	p := span(unit, parseDay(start))
	if p.key() != key {
		return period{}, errors.New("手记日期不是周期起点")
	}
	return p, nil
}

func portableJournals(key string, j Journal) ([]portableDocument, error) {
	p, err := portablePeriod(key)
	if err != nil {
		return nil, err
	}
	var docs []portableDocument
	for _, col := range []struct{ field, label, raw string }{{"outlook", "展望", j.Outlook}, {"reflection", "回顾", j.Reflection}} {
		if col.raw == "" {
			continue
		}
		label := p.label() + " · " + col.label
		meta := portableItem{File: path.Join("手记", p.name, day(p.start)+"-"+col.label+".md"), Period: key, Field: col.field, TitleHash: markdownDigest(label), BodyHash: markdownDigest(col.raw)}
		docs = append(docs, portableDocument{meta, label, col.raw})
	}
	return docs, nil
}

func (f *Field) portableDocuments(sel portableSelection) ([]portableDocument, error) {
	files := make(map[string]bool)
	var docs []portableDocument
	bytes := 0
	appendDoc := func(d portableDocument) error {
		if len(docs) >= portableFileLimit-2 {
			return errors.New("导出范围过大，请减少勾选的条目")
		}
		if files[d.info.File] {
			return fmt.Errorf("出现重名文档 %s", d.info.File)
		}
		files[d.info.File] = true
		bytes += len(d.title) + len(d.body) + 4
		if bytes > calfeed.Limit {
			return errors.New("文本超过 15 MiB，可以按集合分批导出")
		}
		docs = append(docs, d)
		return nil
	}
	for _, id := range sel.entries {
		e := f.entry(id)
		if e == nil || f.Bin[id] != "" {
			return nil, errors.New("有条目已移到回收站，请重新选择")
		}
		d, err := portableArticle(*e)
		if err != nil {
			return nil, fmt.Errorf("无法导出「%s」，%w", e.Title, err)
		}
		if err := appendDoc(d); err != nil {
			return nil, err
		}
	}
	for _, key := range sel.periods {
		parts, err := portableJournals(key, f.Board.Periods[key])
		if err != nil {
			return nil, err
		}
		for _, d := range parts {
			if err := appendDoc(d); err != nil {
				return nil, err
			}
		}
	}
	if len(docs) == 0 {
		return nil, errors.New("当前范围没有可导出的正文或手记")
	}
	return docs, nil
}

func (d portableDocument) markdown() string {
	return "# " + d.title + "\n\n" + d.body
}

func indexedLink(d portableDocument) string {
	title := strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]").Replace(d.title)
	to := strings.ReplaceAll(d.info.File, " ", "%20")
	return "[" + title + "](" + to + ")"
}

func (f *Field) portableTable(label string, docs []portableDocument) string {
	var out strings.Builder
	byID := map[string]portableDocument{}
	var groups []string
	list := map[string][]portableDocument{}
	for _, doc := range docs {
		name := names[doc.info.Kind]
		if doc.info.Period != "" {
			name = "手记"
		} else {
			byID[doc.info.ID] = doc
		}
		if _, ok := list[name]; !ok {
			groups = append(groups, name)
		}
		list[name] = append(list[name], doc)
	}
	fmt.Fprintf(&out, "# %s\n\n共 %d 篇。可直接编辑各个 Markdown 文件。若需带回 calx，请保留原路径与索引文件。\n", label, len(docs))
	for _, name := range groups {
		fmt.Fprintf(&out, "\n## %s\n\n", name)
		for _, doc := range list[name] {
			fmt.Fprintf(&out, "- %s\n", indexedLink(doc))
		}
	}
	found := false
	for _, edge := range f.Board.Links {
		if edge.Proposed {
			continue
		}
		left, ok := byID[edge.From]
		if !ok {
			continue
		}
		right, ok := byID[edge.To]
		if !ok {
			continue
		}
		if !found {
			out.WriteString("\n## 关联\n\n")
			found = true
		}
		fmt.Fprintf(&out, "- %s  %s  %s\n", indexedLink(left), verbs[edge.Rel][0], indexedLink(right))
	}
	return out.String()
}

func (f *Field) portableZip(sel portableSelection) ([]byte, error) {
	docs, err := f.portableDocuments(sel)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	manifest := portableMap{Format: portableVersion}
	total := 0
	put := func(name, content string) error {
		total += len(content)
		if total > calfeed.Limit {
			return errors.New("导出文件总计超过 15 MiB，请缩小范围")
		}
		header := zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		w, err := archive.CreateHeader(&header)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, content)
		return err
	}
	for _, doc := range docs {
		if err := put(doc.info.File, doc.markdown()); err != nil {
			return nil, err
		}
		manifest.Documents = append(manifest.Documents, doc.info)
	}
	if err := put(portableCatalog, f.portableTable(sel.label, docs)); err != nil {
		return nil, err
	}
	meta, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := put(portableIndex, string(meta)); err != nil {
		return nil, err
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	if out.Len() > calfeed.Limit {
		return nil, errors.New("压缩包超过 15 MiB，请分批导出")
	}
	return out.Bytes(), nil
}

// The archive is read entirely in memory. Nothing is extracted to a user
// directory. Names must still match unambiguously after repacking on macOS.
func portableFiles(blob []byte) (map[string]string, error) {
	if len(blob) > calfeed.Limit {
		return nil, errors.New("文件超过 15 MiB")
	}
	z, err := zip.NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err != nil {
		return nil, errors.New("无法读取 ZIP 文件")
	}
	if len(z.File) > portableFileLimit {
		return nil, errors.New("压缩包文件太多，请分批导入")
	}
	files := make(map[string]string)
	remaining := int64(calfeed.Limit)
	roots := []string{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if !utf8.ValidString(name) || name == "" || strings.ContainsAny(name, "\x00\r\n\\") || strings.HasPrefix(name, "/") || name == ".." || strings.HasPrefix(name, "../") || path.Clean(name) != name {
			return nil, errors.New("压缩包包含无效路径")
		}
		if !f.Mode().IsRegular() {
			return nil, errors.New("只支持普通 Markdown 文件")
		}
		if strings.HasPrefix(name, "__MACOSX/") || path.Base(name) == ".DS_Store" {
			continue
		}
		if path.Base(name) == portableIndex {
			roots = append(roots, path.Dir(name))
		}
		if !strings.EqualFold(path.Ext(name), ".md") && path.Base(name) != portableIndex {
			return nil, fmt.Errorf("未知文件 %s，请只放入 calx 导出的文稿", name)
		}
		if _, ok := files[name]; ok {
			return nil, fmt.Errorf("文件路径重复 %s", name)
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return nil, errors.New("解压后文件超过 15 MiB")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		raw, readErr := io.ReadAll(io.LimitReader(r, remaining+1))
		closeErr := r.Close()
		if readErr != nil || closeErr != nil {
			return nil, fmt.Errorf("文件 %s 读取失败", name)
		}
		remaining -= int64(len(raw))
		if remaining < 0 {
			return nil, errors.New("解压后文件超过 15 MiB")
		}
		if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return nil, fmt.Errorf("%s 需要 UTF-8 文本", name)
		}
		files[name] = strings.TrimPrefix(string(raw), "\uFEFF")
	}
	if len(roots) != 1 {
		return nil, errors.New("需要恰好一份 cal-index.json，普通笔记可以直接拖入 .md 文件")
	}
	if roots[0] == "." {
		return files, nil
	}
	// The Finder's “Compress Folder” adds an enclosing directory.
	plain := make(map[string]string, len(files))
	for k, v := range files {
		name, inside := strings.CutPrefix(k, roots[0]+"/")
		if !inside {
			return nil, errors.New("压缩包包含索引目录以外的文件")
		}
		plain[name] = v
	}
	return plain, nil
}

func splitArticle(text string) (string, string, error) {
	text = strings.TrimPrefix(text, "\uFEFF")
	line, rest, found := cutTemplateLine(text)
	title, ok := strings.CutPrefix(line, "# ")
	if !ok || strings.TrimSpace(title) == "" || strings.ContainsAny(title, "\r\x00") {
		return "", "", errors.New("首行应保留 # 和标题")
	}
	if !found {
		return title, "", nil
	}
	// A single blank line is the conventional separator. Any additional
	// blank lines, including a trailing line ending, belong to the writer.
	if strings.HasPrefix(rest, "\r\n") {
		rest = rest[2:]
	} else {
		rest = strings.TrimPrefix(rest, "\n")
	}
	return title, rest, nil
}

func portableRead(raw []byte) ([]portableDocument, error) {
	files, err := portableFiles(raw)
	if err != nil {
		return nil, err
	}
	var index portableMap
	decoder := json.NewDecoder(strings.NewReader(files[portableIndex]))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&index) != nil || decoder.Decode(&struct{}{}) != io.EOF || index.Format != portableVersion || len(index.Documents) == 0 {
		return nil, errors.New("不支持的 Markdown 索引或空文稿集")
	}
	delete(files, portableIndex)
	delete(files, portableCatalog)
	ids := map[string]bool{}
	out := make([]portableDocument, 0, len(index.Documents))
	for _, item := range index.Documents {
		text, ok := files[item.File]
		if !ok || !strings.HasSuffix(item.File, ".md") {
			return nil, fmt.Errorf("文件缺失或被重命名 %s", item.File)
		}
		delete(files, item.File)
		if len(item.TitleHash) != 64 || len(item.BodyHash) != 64 {
			return nil, errors.New("索引缺少正文或标题的原始版本")
		}
		key := "id/" + item.ID
		if item.Period != "" {
			if _, err := portablePeriod(item.Period); err != nil {
				return nil, err
			}
			if item.ID != "" || item.Kind != "" || item.Field != "outlook" && item.Field != "reflection" {
				return nil, errors.New("手记索引无效")
			}
			key = item.Period + "/" + item.Field
		} else if strings.TrimSpace(item.ID) == "" || !slices.Contains(kinds, item.Kind) || item.Field != "" || parseDay(item.At).IsZero() {
			return nil, errors.New("条目索引缺少类型、时间或标识")
		}
		if ids[key] {
			return nil, errors.New("索引出现重复条目或手记")
		}
		ids[key] = true
		title, body, err := splitArticle(text)
		if err != nil {
			return nil, fmt.Errorf("%s，%w", item.File, err)
		}
		if item.Period != "" && markdownDigest(title) != item.TitleHash {
			return nil, fmt.Errorf("请保留手记的标题 %s", item.File)
		}
		out = append(out, portableDocument{item, title, body})
	}
	if len(files) != 0 {
		return nil, errors.New("压缩包有未列入索引的文稿，请单独导入新增 Markdown")
	}
	return out, nil
}

func (f *Field) portablePlan(blob []byte) (*syncPlan, error) {
	docs, err := portableRead(blob)
	if err != nil {
		return nil, err
	}
	plan := &syncPlan{Initial: syncFingerprint(*f), Origin: "markdown", Label: "Markdown 文稿"}
	for _, doc := range docs {
		info := doc.info
		total := len(plan.Change)
		change := func(label, old, next, base string, apply func(*Field) error) {
			if markdownDigest(old) == markdownDigest(next) || markdownDigest(next) == base {
				return
			}
			plan.Change = append(plan.Change, syncChange{
				Kind: "修改", Target: doc.title, Label: label, Before: old, After: next,
				Conflict: markdownDigest(old) != base, Apply: apply,
			})
		}
		if info.Period != "" {
			j, known := f.Board.Periods[info.Period]
			previous, label := j.Outlook, "展望"
			if info.Field == "reflection" {
				previous, label = j.Reflection, "回顾"
			}
			if !known {
				return nil, fmt.Errorf("找不到原手记 %s，请先打开原工作区", info.Period)
			}
			change(label, previous, doc.body, info.BodyHash, func(next *Field) error {
				v := next.Board.Periods[info.Period]
				if info.Field == "outlook" {
					v.Outlook = doc.body
				} else {
					v.Reflection = doc.body
				}
				next.Board.Periods[info.Period] = v
				return nil
			})
		} else {
			e := f.entry(info.ID)
			if e == nil || e.Kind != info.Kind || f.Bin[info.ID] != "" {
				return nil, fmt.Errorf("原工作区找不到「%s」，请检查来源或先从回收站还原", doc.title)
			}
			change("标题", e.Title, doc.title, info.TitleHash, func(next *Field) error {
				next.entry(info.ID).Title = doc.title
				return nil
			})
			change("正文", e.Note, doc.body, info.BodyHash, func(next *Field) error {
				next.entry(info.ID).Note = doc.body
				return nil
			})
		}
		if len(plan.Change) != total {
			plan.UpdatedCount++
		}
	}
	return plan, nil
}

// Standalone Markdown never updates an existing record. Content identity
// deduplicates an unmodified drop without treating similar titles as equal.
func (f *Field) looseNotes(names []string, contents [][]byte, now time.Time) (*syncPlan, error) {
	if len(names) != len(contents) || len(names) == 0 || len(names) > 400 {
		return nil, errors.New("一次可选择 1 到 400 份笔记")
	}
	p := &syncPlan{Initial: syncFingerprint(*f), Origin: "notes", Label: "Markdown 笔记"}
	seen := map[string]bool{}
	var bytes int
	for i, filename := range names {
		raw := contents[i]
		bytes += len(raw)
		if bytes > calfeed.Limit {
			return nil, errors.New("请分批导入，每批最多 15 MiB")
		}
		if !utf8.Valid(raw) || strings.ContainsRune(string(raw), 0) {
			return nil, fmt.Errorf("%s 需要 UTF-8 文本", filename)
		}
		body := strings.TrimPrefix(string(raw), "\uFEFF")
		title, rest, err := splitArticle(body)
		if err == nil {
			body = rest
		} else {
			title = strings.TrimSpace(strings.TrimSuffix(path.Base(filename), path.Ext(filename)))
		}
		if title == "" || strings.ContainsAny(title, "\r\n") {
			return nil, fmt.Errorf("%s 的标题为空或包含换行", filename)
		}
		key := "md/" + syncFingerprint([]string{title, normalizedMarkdown(body)})[:32]
		if seen[key] {
			continue
		}
		seen[key] = true
		if prev := f.entry(key); prev != nil {
			if f.Bin[key] != "" {
				return nil, fmt.Errorf("「%s」在回收站里，需先还原", title)
			}
			if prev.Title != title || markdownDigest(prev.Note) != markdownDigest(body) {
				return nil, fmt.Errorf("本机已改写过「%s」，请给要导入的副本换一个标题", title)
			}
			continue
		}
		e := Entry{ID: key, Kind: "idea", At: now.Format("2006-01-02T15:04"), Title: title, Note: body, Source: "Markdown"}
		if err := p.upsert(f, e, nil, false); err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (f *Field) portableAll(label string, withJournals bool) portableSelection {
	sel := portableSelection{label: label}
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] == "" {
			sel.entries = append(sel.entries, e.ID)
		}
	}
	if withJournals {
		for k, j := range f.Board.Periods {
			if j.Outlook != "" || j.Reflection != "" {
				sel.periods = append(sel.periods, k)
			}
		}
		sort.Strings(sel.periods)
	}
	return sel
}

func (f *Field) portableWindow(p period) portableSelection {
	sel := portableSelection{label: p.label()}
	for _, e := range f.Board.Entries {
		if f.Bin[e.ID] == "" && (p.contains(e.At) || p.contains(e.Due)) {
			sel.entries = append(sel.entries, e.ID)
		}
	}
	for k, j := range f.Board.Periods {
		if j.Outlook == "" && j.Reflection == "" {
			continue
		}
		if span, err := portablePeriod(k); err == nil && !span.start.Before(p.start) && !span.end.After(p.end) {
			sel.periods = append(sel.periods, k)
		}
	}
	slices.SortFunc(sel.periods, func(a, b string) int { return cmp.Compare(a, b) })
	return sel
}
