package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An index row describes a file, never a second copy of its text. Keep
// the stable key separate from both the title and the mirror's filename.
type fileBrowserRow struct {
	key                entityFileKey
	title, name, match string
}

type fileBrowser struct {
	a                       *state
	index                   []*fileBrowserRow
	counts                  map[string]int
	rows                    *ui.Signal[[]*fileBrowserRow]
	cursor                  *ui.Signal[int]
	query, kind, notice     *ui.Signal[string]
	detail, source, newMenu *ui.Signal[bool]
	search                  *ui.TextInputElement
	list                    *ui.ListElement[*fileBrowserRow, entityFileKey]
	mirror                  *ui.Signal[*fileBrowserMirror]
	last                    *fileBrowserRow
	text                    string
	readErr                 error
	// Commands are separate from rendering, including for the Web build.
	open   func(entityFileKey)
	create func(string)
	export func() (string, error)
}

type fileBrowserMirror struct {
	dir, status string
	conflicts   map[entityFileKey]bool
}

const fileConflict = ":conflicts"

func indexWorkspaceFiles(f *Field) ([]*fileBrowserRow, map[string]int) {
	keys := entityFileKeys(f)
	rows := make([]*fileBrowserRow, 0, len(keys))
	counts := make(map[string]int)
	for _, key := range keys {
		title := cmp.Or(fileTitle(f, key), key.ID)
		name := entityFileName(key)
		match := strings.ToLower(strings.Join([]string{title, fileToken(key), fileKindName(key.Kind), name}, "\n"))
		rows = append(rows, &fileBrowserRow{key: key, title: title, name: name, match: match})
		counts[key.Kind]++
	}
	return rows, counts
}

func (a *state) openFileBrowser() {
	if a.persist && a.persistedHash != "" && !a.mirrorRun.pending && a.readErr == "" {
		a.refreshFileMirror(&a.field)
	}
	var selected entityFileKey
	var query, kind string
	var source bool
	if prev := a.fileBrowser; prev != nil {
		query, kind, source = prev.query.Peek(), prev.kind.Peek(), prev.source.Peek()
		if row := prev.current(); row != nil {
			selected = row.key
		}
	}
	index, counts := indexWorkspaceFiles(&a.field)
	b := &fileBrowser{a: a, index: index, counts: counts, query: ui.NewSignal(query), kind: ui.NewSignal(kind),
		cursor: ui.NewSignal(0), notice: ui.NewSignal(""), source: ui.NewSignal(source), detail: ui.NewSignal(false), newMenu: ui.NewSignal(false),
		mirror: ui.NewSignal(&fileBrowserMirror{}), rows: ui.NewSignalFunc([]*fileBrowserRow(nil), nil),
		open: a.openWorkspaceFile, create: a.createWorkspaceFile, export: a.exportWorkspaceFiles}
	b.inspectMirror()
	if kind == fileConflict && len(b.mirror.Peek().conflicts) == 0 || kind != fileConflict && counts[kind] == 0 {
		b.kind.Set("")
	}
	b.filter(selected)
	a.fileBrowser = b
	a.open("files")
}

func (b *fileBrowser) inspectMirror() {
	m := &fileBrowserMirror{conflicts: map[entityFileKey]bool{}}
	if b.a.persist {
		keys, status := b.a.workspaceFileStatus()
		m.status = status
		for _, key := range keys {
			m.conflicts[key] = true
		}
		dir, err := mirrorDirectory()
		if err == nil {
			m.dir = dir
		} else if m.status == "" {
			m.status = err.Error()
		}
	}
	b.mirror.Set(m)
}

func (b *fileBrowser) current() *fileBrowserRow {
	rows, i := b.rows.Peek(), b.cursor.Peek()
	if i < 0 || i >= len(rows) {
		return nil
	}
	return rows[i]
}

func (b *fileBrowser) selected() *fileBrowserRow {
	b.rows.Get()
	b.cursor.Get()
	return b.current()
}

// Filtering scans small, pre-folded strings in catalog order. Only the
// pointer slice changes. The virtual list keeps rows under their file keys.
func (b *fileBrowser) filter(prefer entityFileKey) {
	words := strings.Fields(strings.ToLower(b.query.Peek()))
	kind := b.kind.Peek()
	conflicts := b.mirror.Peek().conflicts
	results := b.index
	if kind != "" || len(words) > 0 {
		results = make([]*fileBrowserRow, 0, min(256, len(b.index)))
	outer:
		for _, r := range b.index {
			if kind == fileConflict {
				if !conflicts[r.key] {
					continue
				}
			} else if kind != "" && r.key.Kind != kind {
				continue
			}
			for _, w := range words {
				if !strings.Contains(r.match, w) {
					continue outer
				}
			}
			results = append(results, r)
		}
	}
	i := 0
	if prefer.Kind != "" {
		i = max(0, slices.IndexFunc(results, func(r *fileBrowserRow) bool { return r.key == prefer }))
	}
	b.rows.Set(results)
	b.cursor.Set(i)
	b.notice.Set("")
	if b.list != nil && len(results) > 0 {
		b.list.ScrollTo(i, s.Start)
	}
}

func (b *fileBrowser) canAct() bool {
	return b.a.modal.Peek() == "files" && (b.search == nil || !b.search.Composing())
}

func (b *fileBrowser) openSelected() {
	if r := b.current(); r != nil && b.canAct() {
		b.open(r.key)
	}
}

func (b *fileBrowser) move(step int) {
	if n := len(b.rows.Peek()); n > 0 {
		i := (b.cursor.Peek() + step + n) % n
		b.cursor.Set(i)
		b.notice.Set("")
		if b.list != nil {
			b.list.ScrollTo(i, 0)
		}
	}
}

func (b *fileBrowser) focusSearch() {
	b.detail.Set(false)
	if b.search != nil {
		b.search.Focus()
	}
}

func (b *fileBrowser) key(key ui.Key, mods ui.Modifiers) bool {
	if !b.canAct() || b.newMenu.Peek() || mods != 0 {
		return false
	}
	switch key {
	case ui.KeyEnter:
		b.openSelected()
	case ui.KeyUp:
		b.move(-1)
	case ui.KeyDown:
		b.move(1)
	case ui.KeyEscape:
		switch {
		case b.detail.Peek():
			b.focusSearch()
		case b.query.Peek() != "":
			b.query.Set("")
		case b.kind.Peek() != "":
			b.kind.Set("")
		default:
			b.a.cancelModal()
		}
	default:
		return false
	}
	return true
}

func (b *fileBrowser) read(r *fileBrowserRow) (string, error) {
	if b.last != r {
		b.last = r
		b.text, b.readErr = workspaceFileText(&b.a.field, r.key)
	}
	return b.text, b.readErr
}

func (b *fileBrowser) copyPath(name string) {
	dir := b.mirror.Peek().dir
	value, msg := name, "已复制文件名"
	if dir != "" {
		value, msg = filepath.Join(dir, name), "已复制文件路径"
		if name == "" {
			value, msg = dir, "已复制镜像目录"
		}
	}
	if value == "" {
		return
	}
	ui.Current().WriteClipboardThen(value, func(err error) {
		if err != nil {
			msg = "复制失败，请重试"
		}
		b.notice.Set(msg)
	})
}

func (b *fileBrowser) exportZIP() {
	if !b.canAct() {
		return
	}
	msg, err := b.export()
	if err != nil {
		msg = "无法导出 · " + err.Error()
	}
	b.notice.Set(cmp.Or(msg, "已取消导出"))
}

func (b *fileBrowser) countLabel() string {
	n := len(b.rows.Get())
	if n == len(b.index) {
		return fmt.Sprintf("%d 份文件", n)
	}
	return fmt.Sprintf("%d / %d 份文件", n, len(b.index))
}

func fileBrowserIcon(kind string) string {
	if icon := kindIcons[kind]; icon != "" {
		return icon
	}
	switch kind {
	case "journal", "journal-template":
		return "notebook-pen"
	case "collection":
		return "folder"
	case "calendar", "plan":
		return "calendar-days"
	case "calendar-search":
		return "search"
	case "view":
		return "layout-grid"
	case "settings":
		return "settings"
	case "theme":
		return "blend"
	case "directions":
		return "waypoints"
	case "shelf":
		return "inbox"
	}
	return "file-text"
}
