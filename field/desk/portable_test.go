package main

import (
	"archive/zip"
	"bytes"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func portableArchive(t *testing.T, files map[string]string, root string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for k, body := range files {
		f, err := w.Create(root + k)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func TestPortableUnchangedAndEdited(t *testing.T) {
	f := personal()
	w := weekKey(now)
	f.Board.Periods[w] = Journal{Outlook: "留一个晚上", Reflection: "一\r\n二\r\n"}
	mini := f.entry("mini")
	mini.Note = "\r\n日志\r\n\r\n"
	mini.Next = "明天写"
	before := syncFingerprint(f)
	sel := portableSelection{label: "学习", entries: []string{"mini", "os"}, periods: []string{w}}
	zipBytes, err := f.portableZip(sel)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := f.portablePlan(zipBytes)
	if err != nil || len(plan.Change) != 0 || syncFingerprint(f) != before {
		t.Fatal(err, plan)
	}
	files, err := portableFiles(zipBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 6 || strings.Contains(files[portableCatalog], "开源索引库") {
		t.Fatal("unexpected scope", files)
	}
	for k, s := range files {
		if k == portableName(*mini) {
			files[k] = strings.Replace(s, "日志", "外部改过的日志", 1)
		}
		if strings.Contains(k, "展望.md") {
			files[k] = strings.Replace(s, "一个晚上", "两个晚上", 1)
		}
	}
	mini.Title = "我的 Mini KV"
	changed := portableArchive(t, files, "读写/归档/")
	plan, err = f.portablePlan(changed)
	if err != nil || len(plan.Change) != 2 {
		t.Fatal(err, plan)
	}
	if count, _ := plan.conflicts(); count != 0 {
		t.Fatal("independent fields conflict")
	}
	result, err := plan.result(f, true)
	if err != nil {
		t.Fatal(err)
	}
	got := result.entry("mini")
	if got.Title != mini.Title || got.Next != mini.Next || got.Note != "\r\n外部改过的日志\r\n\r\n" || result.Board.Periods[w].Reflection != f.Board.Periods[w].Reflection || result.Board.Periods[w].Outlook != "留两个晚上" {
		t.Fatal(got, result.Board.Periods[w])
	}
	mini.Note = "另一份"
	if _, err = plan.result(f, true); err == nil {
		t.Fatal("accepted stale edits")
	}
	plan, err = f.portablePlan(changed)
	if err != nil {
		t.Fatal(err)
	}
	if n, left := plan.conflicts(); n != 1 || left != 1 {
		t.Fatal(n, left)
	}
	if _, err = plan.result(f, true); err == nil {
		t.Fatal("applied undecided")
	}
	for i, c := range plan.Change {
		if c.Conflict {
			plan.Change[i].Decision = takeLocal
		}
	}
	kept, err := plan.result(f, true)
	if err != nil || kept.entry("mini").Note != "另一份" || kept.Board.Periods[w].Outlook != "留两个晚上" {
		t.Fatal(err, kept.entry("mini"))
	}
}

func TestPortableRejectPartial(t *testing.T) {
	f := personal()
	sel := f.portableAll("全部", true)
	blob, err := f.portableZip(sel)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := portableRead(blob)
	if err != nil || len(rows) != len(f.Board.Entries)+1 {
		t.Fatal(len(rows), err)
	}
	file := portableName(*f.entry("mini"))
	cases := map[string]func(map[string]string){
		"missing":    func(files map[string]string) { delete(files, file) },
		"stray":      func(files map[string]string) { files["随笔.md"] = "失联" },
		"wrongTitle": func(files map[string]string) { files[file] = "正文\n" },
		"badUTF8":    func(files map[string]string) { files[file] = "\xff" },
		"binary":     func(files map[string]string) { files[file] += "\x00" },
		"index":      func(files map[string]string) { files[portableIndex] += "{}" },
		"outside":    func(files map[string]string) { files["../outside.md"] = "unexpected" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			files, err := portableFiles(blob)
			if err != nil {
				t.Fatal(err)
			}
			edit(files)
			if _, err := portableRead(portableArchive(t, files, "")); err == nil {
				t.Fatal("accepted corrupt package")
			}
		})
	}
	f.Bin = map[string]string{"mini": "2026-12-28"}
	if _, err = f.portablePlan(blob); err == nil {
		t.Fatal("restored archived item")
	}
}
func TestPortablePreviewDrop(t *testing.T) {
	h := setup(t)
	files := []string{"一次实验.md", "不同文件名.md"}
	paths := make([]string, len(files))
	for i, name := range files {
		paths[i] = filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(paths[i], []byte("\ufeff# 一次实验\r\n\r\n第二行 🦀\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := syncFingerprint(h.field)
	h.drop(paths)
	h.settle()
	p := h.syncUI.plan
	if h.modal.Peek() != "sync" || p == nil || p.NewCount != 1 || before != syncFingerprint(h.field) {
		t.Fatal(h.modal.Peek(), h.syncUI.message, p)
	}
	h.shot("markdown-review")
	result, err := p.result(h.field, true)
	if err != nil {
		t.Fatal(err)
	}
	if last := result.Board.Entries[len(result.Board.Entries)-1]; last.Title != "一次实验" || last.Note != "第二行 🦀\r\n" {
		t.Fatal(last)
	}
	h.field = result
	p, err = h.importNotes(paths)
	if err != nil || len(p.Change) > 0 {
		t.Fatal(err, p)
	}
	h.key(ui.KeyEscape)
	h.openExport("learn")
	h.settle()
	h.shot("markdown-export")
	m := h.exporter
	sel := m.chosen().selection
	if len(sel.entries) != 5 {
		t.Fatal(sel)
	}
	m.hide("e/mini")
	if len(m.chosen().selection.entries) != 4 {
		t.Fatal("selection")
	}
	sel.entries = []string{"mini"}
	_, _, blob, err := h.exportBytes("single", sel)
	if err != nil || !bytes.HasPrefix(blob, []byte("# Mini-KV")) {
		t.Fatal(err, string(blob))
	}
	h.tt.Resize(390, 844)
	h.tt.Advance(time.Second)
	h.shot("markdown-export-narrow")
}
