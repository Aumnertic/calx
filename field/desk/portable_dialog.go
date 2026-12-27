package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

type exportChoice struct {
	title     string
	selection portableSelection
	backup    bool
}
type exportSession struct {
	choices   []exportChoice
	selected  *ui.Signal[int]
	selection map[int]map[string]bool
	revision  *ui.Signal[int]
	status    *ui.Signal[string]
	preview   *ui.Signal[bool]
	filter    *ui.Signal[string]
}

func (a *state) openExport(scope string) {
	f := &a.field
	page := &exportSession{selected: ui.NewSignal(0), selection: map[int]map[string]bool{}, status: ui.NewSignal(""), revision: ui.NewSignal(0),
		preview: ui.NewSignal(false), filter: ui.NewSignal("")}
	add := func(title string, sel portableSelection) {
		if len(sel.entries)+len(sel.periods) == 0 {
			return
		}
		sel.label = title
		page.choices = append(page.choices, exportChoice{title: title, selection: sel})
	}
	if scope != "backup" {
		if len(a.work.picked) > 0 {
			add("已选择", portableSelection{entries: slices.Clone(a.work.picked)})
		}
		id := a.subject()
		if e := f.entry(id); e != nil && f.Bin[id] == "" && !a.directory() {
			add(e.Title, portableSelection{entries: []string{id}})
		}
		if scope == "" && a.v.Page == "collection" {
			scope = a.v.ID
		}
		if col := f.collection(scope); col != nil {
			ref := Card{ID: col.ID}
			if placed := f.card(a.v.FromView, col.ID); placed != nil {
				ref = *placed
			}
			add(col.Title, portableSelection{entries: a.materialize(ref).IDs})
		}
		if a.v.Page == "search" && a.v.Query != "" {
			add("查询结果", portableSelection{entries: a.visibleIDs()})
		}
		if len(f.Tray) > 0 {
			add("暂存", portableSelection{entries: slices.Clone(f.Tray)})
		}
		p := a.period()
		sel := f.portableWindow(p)
		add("所选"+p.name, sel)
		sel = f.portableAll("全部文稿", true)
		add("手记", portableSelection{periods: sel.periods})
		add("全部文稿", sel)
	}
	page.choices = append(page.choices, exportChoice{title: "完整备份", backup: true})
	a.exporter = page
	a.open("export")
}

func (s *exportSession) chosen() exportChoice {
	i := s.selected.Peek()
	c := s.choices[i]
	skip := s.selection[i]
	if len(skip) == 0 {
		return c
	}
	items := c.selection
	items.entries = slices.DeleteFunc(slices.Clone(items.entries), func(id string) bool { return skip["e/"+id] })
	items.periods = slices.DeleteFunc(slices.Clone(items.periods), func(id string) bool { return skip["j/"+id] })
	c.selection = items
	return c
}

func (s *exportSession) hide(key string) {
	i := s.selected.Peek()
	if s.selection[i] == nil {
		s.selection[i] = map[string]bool{}
	}
	if s.selection[i][key] {
		delete(s.selection[i], key)
	} else {
		s.selection[i][key] = true
	}
	s.revision.Set(s.revision.Peek() + 1)
	s.status.Set("")
}

func (a *state) exportSettings(title func(string)) {
	m := a.exporter
	title("导出与迁移")
	row(func() {
		for i, c := range m.choices {
			templateChoice(c.title, func() bool { return m.selected.Get() == i }, func() {
				m.selected.Set(i)
				m.status.Set("")
				m.preview.Set(false)
				m.filter.Set("")
			}, true)
		}
	})
	ui.DynamicOn(m.selected.Get, func(i int) {
		choice := m.choices[i]
		if choice.backup {
			sub("工作区 JSON 包含所有条目、回收站、关联、视图、模板和同步基线。草稿和设备偏好留在本机。")
			sub("备份包含私人内容，请选择可信的存储位置。恢复前会再次确认。")
			row(func() { spacer(); button("保存工作区 JSON", func() { a.exportSave("backup") }, true) })
			return
		}
		sub("Markdown 包含标题和正文。索引用来带回文本修改。完整迁移请选「完整备份」。")
		ui.Dynamic(func() {
			m.revision.Get()
			sel := m.chosen().selection
			preview := m.preview.Get()
			row(func() {
				sub(fmt.Sprintf("%d 条内容  ·  %d 份手记", len(sel.entries), len(sel.periods)))
				spacer()
				text := "选择范围"
				if preview {
					text = "收起"
				}
				button(text, func() { m.preview.Set(!m.preview.Peek()) }, false)
			})
		})
		ui.Show(m.preview.Get, func() {
			ui.TextInput(m.filter).Placeholder("搜索标题和日期").Label("查找导出内容").Style(textField())
			ui.Dynamic(func() {
				filter := strings.TrimSpace(m.filter.Get())
				m.revision.Get()
				list := choice.selection
				shown := 0
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(197), s.MinHeight(40), s.Gap(4)).Children(func() {
					line := func(key, name, info string) {
						if !matches(filter, name, info) {
							return
						}
						shown++
						if shown > 80 {
							return
						}
						enabled := !m.selection[i][key]
						icon := "circle"
						if enabled {
							icon = "circle-check"
						}
						ui.ButtonBase().Role(ui.RoleCheckBox).Label("导出 · "+name).Checked(enabled).OnClick(func() { m.hide(key) }).
							Style(s.Width(s.Fill), s.Padding(7), s.Gap(9), s.NoShrink(true), s.Radius(7), s.Hover(s.Background(border))).Children(func() {
							settingsIcon(icon, 15, body)
							settingsTextLine(name, 13, ink, s.Regular).Style(s.Width(0), s.Grow(1))
							settingsTextLine(info, 11.5, gray, s.Regular)
						})
					}
					for _, id := range list.entries {
						if e := a.field.entry(id); e != nil {
							line("e/"+id, e.Title, parseDay(e.At).Format("2006.01.02"))
						}
					}
					for _, id := range list.periods {
						if span, err := portablePeriod(id); err == nil {
							line("j/"+id, span.label(), span.name+"手记")
						}
					}
					if shown == 0 {
						sub("没有匹配的内容")
					}
					if shown > 80 {
						sub("只显示前 80 条，请继续输入关键词查找。")
					}
				})
				row(func() {
					button("全部选中", func() { delete(m.selection, i); m.revision.Set(m.revision.Peek() + 1) }, false)
					button("全部取消", func() {
						set := map[string]bool{}
						for _, id := range list.entries {
							set["e/"+id] = true
						}
						for _, id := range list.periods {
							set["j/"+id] = true
						}
						m.selection[i] = set
						m.revision.Set(m.revision.Peek() + 1)
					}, false)
				})
			})
		})
		sub("打包后，可以用其他编辑器改写原文，再将 ZIP 拖回这里预览差异。本地和外部都改过的字段需逐项选择。")
		ui.Dynamic(func() {
			m.revision.Get()
			sel := m.chosen().selection
			row(func() {
				if len(sel.entries) == 1 && len(sel.periods) == 0 {
					button("另存 .md", func() { a.exportSave("single") }, false)
				}
				spacer()
				button("导出 Markdown 包", func() { a.exportSave("zip") }, true).Disabled(len(sel.entries)+len(sel.periods) == 0)
			})
		})
	})
	ui.Dynamic(func() {
		if message := m.status.Get(); message != "" {
			ui.Text(message).Style(s.Width(s.Fill), s.FontSize(13), s.TextColor(deep))
		}
	})
}

func (a *state) exportBytes(kind string, selection portableSelection) (name, mime string, raw []byte, err error) {
	switch kind {
	case "single":
		if len(selection.entries) != 1 {
			return "", "", nil, errors.New("请选择单条文稿")
		}
		docs, err := a.field.portableDocuments(selection)
		if err != nil {
			return "", "", nil, err
		}
		return fileStem(docs[0].title) + ".md", "text/markdown;charset=utf-8", []byte(docs[0].markdown()), nil
	case "zip":
		raw, err = a.field.portableZip(selection)
		return "calx-" + fileStem(selection.label) + ".zip", "application/zip", raw, err
	case "backup":
		raw, err = json.Marshal(a.field)
		if err != nil {
			return "", "", nil, err
		}
		if _, err = decode(raw); err != nil {
			return "", "", nil, err
		}
		if len(raw) > calfeed.Limit {
			return "", "", nil, errors.New("工作区已超出可导入大小，请分批导出文稿")
		}
		return "calx-" + time.Now().Format("20060102-150405") + ".json", "application/json", raw, nil
	}
	return "", "", nil, errors.New("请选择导出格式")
}

func (a *state) exportSave(kind string) {
	m := a.exporter
	name, mime, data, err := a.exportBytes(kind, m.chosen().selection)
	if err != nil {
		m.status.Set(err.Error())
		return
	}
	msg, err := saveDocument(name, mime, data)
	if err != nil {
		m.status.Set(err.Error())
		return
	}
	m.status.Set(msg)
}

func readDroppedFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("文件无法读取")
	}
	if info.Size() > limit {
		return nil, errors.New("文件超过大小限制，请缩小此次导入范围")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("文件无法打开")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("读取失败或文件超过大小限制")
	}
	return raw, nil
}

func (a *state) importNotes(paths []string) (*syncPlan, error) {
	if len(paths) == 1 && strings.EqualFold(filepath.Ext(paths[0]), ".zip") {
		raw, err := readDroppedFile(paths[0], calfeed.Limit)
		if err != nil {
			return nil, err
		}
		return a.field.portablePlan(raw)
	}
	if len(paths) == 0 || len(paths) > 400 {
		return nil, errors.New("请一次选择不超过 400 篇 Markdown 笔记")
	}
	var titles []string
	var files [][]byte
	remaining := int64(calfeed.Limit)
	for _, path := range paths {
		if !strings.EqualFold(filepath.Ext(path), ".md") {
			return nil, errors.New("一次只可导入一份 ZIP 或多篇 .md")
		}
		b, err := readDroppedFile(path, remaining)
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(b)) == 0 {
			return nil, fmt.Errorf("空笔记 %s", filepath.Base(path))
		}
		remaining -= int64(len(b))
		titles = append(titles, filepath.Base(path))
		files = append(files, b)
	}
	return a.field.looseNotes(titles, files, a.today)
}

func (a *state) portableDrop(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	ext := strings.ToLower(filepath.Ext(paths[0]))
	if ext != ".md" && ext != ".zip" {
		return false
	}
	p, err := a.importNotes(paths)
	if a.modal.Peek() != "sync" {
		a.openSync()
	}
	if err != nil {
		a.syncUI = syncDialogState{tab: "import", message: err.Error()}
		a.update()
		return true
	}
	d := syncDialogState{tab: "diff", plan: p, inspect: -1}
	if total, left := p.conflicts(); total > 0 && left > 0 {
		d.conflictsOnly = true
	}
	a.syncUI = d
	a.update()
	return true
}
