package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func fileBrowserTestPage(t *testing.T, light bool) (harness, *fileBrowser) {
	t.Helper()
	h := setup(t)
	if light {
		h.field.Settings.Theme = "light"
		h.syncTheme()
	}
	h.field.entry("mini").Note = "## 从一次写入开始\n\n数据先进入 `MemTable`，再由后台线程写入磁盘。\n\n- [x] 画出写入路径\n- [ ] 验证刷盘顺序\n\n> 如果发生断电，日志里有哪些内容可以恢复？"
	h.tt.Resize(1270, 814)
	h.openFileBrowser()
	h.settle()
	b := h.fileBrowser
	if b == nil || !h.tt.Focused("搜索工作区文件") {
		t.Fatal("initial focus", h.tt.Texts())
	}
	return h, b
}

func TestFileBrowserIndexAndReturn(t *testing.T) {
	h, b := fileBrowserTestPage(t, false)
	if len(b.index) != len(entityFileKeys(&h.field)) || b.current() == nil {
		t.Fatal("missing files")
	}
	row := b.current()
	h.shot("files-dark")
	h.tt.Type("主线  MiNi")
	h.settle()
	if b.current() != row || row.key.ID != "mini" || b.last != row {
		t.Fatal("search rebuilt the catalog", b.current())
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("track")
	h.key(ui.KeyDown)
	if b.current().key.ID != "os" {
		t.Fatal("down", b.current())
	}
	h.key(ui.KeyUp)
	var opened entityFileKey
	b.open = func(k entityFileKey) { opened = k }
	h.key(ui.KeyEnter)
	if opened != row.key {
		t.Fatal("enter did not open selected document", opened)
	}
	h.btn("原文")
	h.shot("files-source")
	if _, ok := h.tt.Find("文件原文"); !ok {
		t.Fatal("no source")
	}
	h.btn("复制文件名")
	if h.tt.Clipboard() != row.name {
		t.Fatal("web filename", h.tt.Clipboard())
	}
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type(strings.ToUpper(row.name))
	h.settle()
	if len(b.rows.Peek()) != 1 || b.current() != row {
		t.Fatal("filename filter")
	}
	h.key(ui.KeyEscape)
	if b.query.Peek() != "" || h.modal.Peek() != "files" {
		t.Fatal("first escape should clear search")
	}
	h.tt.Type("主线")
	h.key(ui.KeyDown)
	chosen := b.current().key
	h.dismiss()
	h.settle()
	h.field.entry(chosen.ID).Title = "保存后的标题"
	h.openFileBrowser()
	h.settle()
	b = h.fileBrowser
	if b.current().key != chosen || b.current().title != "保存后的标题" || b.query.Peek() != "主线" || !b.source.Peek() {
		t.Fatal("stale metadata or lost state after save", b.current())
	}
}

func TestFileBrowserMenuPathsAndConflicts(t *testing.T) {
	h, b := fileBrowserTestPage(t, true)
	key := b.current().key
	mirror := &fileBrowserMirror{dir: "/示例/工作区文件", status: "镜像中有 1 份外部修改", conflicts: map[entityFileKey]bool{key: true}}
	b.mirror.Set(mirror)
	h.settle()
	h.shot("files-light")
	h.btn("复制路径")
	if h.tt.Clipboard() != filepath.Join(mirror.dir, b.current().name) {
		t.Fatal("copy path", h.tt.Clipboard())
	}
	h.btn("镜像状态")
	h.shot("files-mirror")
	h.btn("查看冲突")
	if b.kind.Peek() != fileConflict || len(b.rows.Peek()) != 1 || b.current().key != key {
		t.Fatal("conflict filter")
	}
	h.btn("筛选文件类型")
	h.shot("files-filter")
	h.btn("集合")
	if b.kind.Peek() != "collection" || b.current().key.Kind != "collection" {
		t.Fatal("type filter", b.kind.Peek())
	}
	h.shot("files-collection")
	var created string
	b.create = func(kind string) { created = kind }
	h.btn("新建文件")
	h.shot("files-new")
	h.btn("手记")
	if created != "journal" {
		t.Fatal("creation", created)
	}
	b.export = func() (string, error) { return "已导出测试副本", nil }
	h.btn("导出 ZIP")
	if !h.tt.HasText("已导出测试副本") {
		t.Fatal("missing success message")
	}
	b.export = func() (string, error) { return "", errors.New("磁盘空间不足") }
	h.btn("导出 ZIP")
	if !strings.Contains(b.notice.Peek(), "磁盘空间不足") {
		t.Fatal("export error hidden")
	}
}

func TestFileBrowserNarrowAndEmpty(t *testing.T) {
	h, b := fileBrowserTestPage(t, false)
	check := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			r, ok := h.tt.Find(label)
			if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > 321 || r.Y+r.H > 441 {
				t.Fatal("off screen", label, r)
			}
		}
	}
	h.tt.Resize(320, 440)
	h.settle()
	check("关闭工作区文件", "筛选文件类型", "导出 ZIP", "镜像状态", "新建文件", "文件 · track/mini")
	h.shot("files-narrow")
	h.btn("文件 · track/mini")
	check("打开编辑器", "文件内容", "返回文件列表", "复制文件名")
	h.shot("files-narrow-detail")
	h.key(ui.KeyEscape)
	if b.detail.Peek() || !h.tt.Focused("搜索工作区文件") {
		t.Fatal("detail back")
	}
	h.tt.Type("没有这份文件")
	h.settle()
	if b.current() != nil || !h.tt.HasText("没有匹配的文件") {
		t.Fatal("empty filter", h.tt.Texts())
	}
	h.btn("清除文件筛选")
	h.tt.Compose("mu", 2)
	h.key(ui.KeyEnter)
	if h.modal.Peek() != "files" {
		t.Fatal("composition submitted as a command")
	}
	h.tt.Type("目标")
	h.settle()
	if b.current() == nil || b.current().key.Kind != "goal" {
		t.Fatal("Chinese filter", b.query.Peek())
	}
}

func TestFileBrowserVirtualizedCatalog(t *testing.T) {
	h := setup(t)
	h.field.Bin = map[string]string{"mini": "2026-11-18"}
	for i := range 3000 {
		h.field.Board.Entries = append(h.field.Board.Entries, Entry{ID: fmt.Sprintf("testfile-%d", i), Kind: "idea", Title: fmt.Sprintf("临时文稿 %d", i), At: "2026-12-26"})
	}
	before := h.tt.Stats().Made
	h.openFileBrowser()
	h.settle()
	b := h.fileBrowser
	if len(b.index) < 3000 || h.tt.Stats().Made-before > 1600 {
		t.Fatal("catalog was not virtualized", len(b.index), h.tt.Stats().Made-before)
	}
	for _, row := range b.index {
		if row.key.ID == "mini" && fileIsEntry(row.key) {
			t.Fatal("trash included")
		}
	}
	h.tt.Type("testfile-2999")
	h.settle()
	if b.current() == nil || b.current().key.ID != "testfile-2999" {
		t.Fatal("last document not searchable")
	}
}
