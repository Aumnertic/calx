package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type writingCandidate struct {
	id, title, icon, reason string
	level, offset           int
	edited                  bool
}

// A picker is a transient view. Opening a result never adds an association,
// promotes a proposed link or mutates the collection that led to the desk.
func (a *state) writingCandidates(mode, query string) []writingCandidate {
	w := a.writer
	var rows []writingCandidate
	query = strings.TrimSpace(query)
	if mode == "outline" {
		_, outline := writingMarkup(w.focused.text.Peek())
		for _, h := range outline {
			if query == "" || matches(query, h.title) {
				rows = append(rows, writingCandidate{id: fmt.Sprint(h.offset), title: h.title, icon: "hash", reason: fmt.Sprintf("H%d", h.level), level: h.level, offset: h.offset})
			}
		}
		return rows
	}
	opened := map[string]*sheetDraft{}
	for _, d := range w.docs {
		opened[d.id] = d
	}
	used := map[string]bool{}
	add := func(id, reason string) {
		if used[id] || a.field.Bin[id] != "" || mode == "side" && id == w.focused.id {
			return
		}
		used[id] = true
		entry := a.field.entry(id)
		if entry == nil {
			return
		}
		title, note, edited := entry.Title, entry.Note, false
		if d := opened[id]; d != nil {
			title, note, edited = d.title.Peek(), d.text.Peek(), d.dirty()
		}
		if query != "" && !matches(query, title, note, id, names[entry.Kind], reason, entry.Next, entry.Progress) {
			return
		}
		rows = append(rows, writingCandidate{id: id, title: cmp.Or(title, "无标题"), icon: kindIcons[entry.Kind], reason: cmp.Or(reason, names[entry.Kind]), edited: edited})
	}
	if mode == "pick" {
		for i, d := range w.docs {
			reason := fmt.Sprintf("书桌  %d", i+1)
			if w.focused == d {
				reason = "当前文稿"
			}
			add(d.id, reason)
		}
	}
	for _, near := range a.field.adjacent(w.focused.id) {
		if !near.Suggested {
			add(near.ID, near.Label)
		}
	}
	if mode != "near" {
		for _, id := range a.field.Tray {
			add(id, "暂存")
		}
		for _, id := range a.field.Recent {
			add(id, "最近打开")
		}
		rest := len(rows)
		for _, e := range a.field.Board.Entries {
			add(e.ID, "")
		}
		slices.SortStableFunc(rows[rest:], func(x, y writingCandidate) int {
			return cmp.Compare(a.field.entry(y.id).At, a.field.entry(x.id).At)
		})
	}
	if query != "" {
		q := strings.ToLower(query)
		rank := func(row writingCandidate) int {
			title := strings.ToLower(row.title)
			switch {
			case title == q:
				return 0
			case strings.HasPrefix(title, q):
				return 1
			case strings.Contains(title, q):
				return 2
			}
			return 3
		}
		slices.SortStableFunc(rows, func(x, y writingCandidate) int { return cmp.Compare(rank(x), rank(y)) })
	}
	return rows
}

func (a *state) pickWriting(mode string, row writingCandidate, beside bool) {
	w := a.writer
	w.closePanel()
	switch {
	case mode == "outline":
		w.reveal(slices.Index(w.docs, w.focused), row.offset, row.offset)
	case (mode == "side" || beside) && ui.Current().Size().Peek().Width >= 780 && row.id != w.focused.id:
		a.openBeside(row.id)
	default:
		w.switchTo(a.attachDraft(row.id))
	}
}

func (a *state) writingPanel(mode string, panel ui.Element) {
	w := a.writer
	panel.Style(s.Dynamic(func() s.Attr {
		size := ui.Current().Size().Get()
		return s.Of(s.Width(s.Px(min(536, max(240, size.Width-24)))), s.MaxHeight(s.Px(max(130, size.Height-24))))
	}), s.MinWidth(0), s.BorderWidth(1), s.BorderColor(border),
		s.Radius(14), s.Background(writingRaised(insetColor)), s.Shadow(s.BoxShadow{Y: 16, Blur: 48, Color: writingShadow(.44)}), a.writingMotion())
	if mode == "close" {
		d := w.closing
		if d == nil {
			return
		}
		panel.Style(s.MaxWidth(426), s.Padding(20), s.Gap(17), s.Overflow(s.Scroll))
		ui.Text("保存「"+d.title.Peek()+"」的改动？").Style(s.FontSize(17), s.TextColor(ink), s.FontWeight(s.Semibold), s.MaxLines(3))
		sub("保存全部会一并保存其他文稿。放弃只影响当前这一篇。")
		row(func() {
			button("放弃这篇", func() { a.removeDraft(d) }, false)
			spacer()
			button("取消关闭", w.closePanel, false).Focus()
			button("保存全部并关闭", func() {
				w.closePanel()
				if a.saveDesk(false) {
					a.removeDraft(d)
				}
			}, true)
		})
		return
	}
	panel.Style(s.Height(460), s.Gap(6), s.Padding(10))
	a.writingPicker(mode)
}

func (a *state) writingPicker(mode string) {
	w := a.writer
	query := ui.NewSignal("")
	sel := ui.NewSignal(0)
	rows := a.writingCandidates(mode, "")
	items := ui.NewSignalFunc(rows, nil)
	var list *ui.ListElement[writingCandidate, string]
	move := func(step int) {
		if len(rows) == 0 {
			return
		}
		i := (sel.Peek() + step + len(rows)) % len(rows)
		sel.Set(i)
		list.ScrollTo(i, 0)
	}
	hint := map[string]string{"pick": "标题、正文或条目 ID", "near": "搜索已确认的关联", "side": "选择并排文稿", "outline": "跳到文稿标题"}[mode]
	ui.Row().Style(s.Width(s.Fill), s.Padding(2, 4, 2, 9), s.Gap(9), s.NoShrink(true)).Children(func() {
		writingIcon("search", 17, gray)
		ui.TextInputBase(query).Placeholder(hint).OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyUp:
				move(-1)
			case ui.KeyDown:
				move(1)
			case ui.KeyEnter:
				if sel.Peek() < len(rows) {
					a.pickWriting(mode, rows[sel.Peek()], k.Mods&(ui.Shift|ui.Super|ui.Ctrl) != 0)
				}
			default:
				return false
			}
			return true
		}).Label("搜索文稿").Style(s.Grow(1), s.MinWidth(0), s.Height(35), s.FontSize(16), s.TextColor(ink)).Focus()
		writingButton("关闭选择器", "x", "", "Esc", w.closePanel)
	})
	writingRule(false)
	wide := ui.Current().Size().Peek().Width >= 780
	list = ui.List(items, func(r writingCandidate) string { return r.id }, func(r writingCandidate, line ui.ListRow) {
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 6), s.Radius(7), s.Gap(4),
			s.Dynamic(func() s.Attr {
				if sel.Get() == line.Index() {
					return s.Background(whiteTint(violet, .13))
				}
				return s.Background(writingRaised(insetColor))
			}), s.Hover(s.Background(border))).Children(func() {
			ui.ButtonBase().Label("打开文稿 · "+r.id).KeepFocus().OnClick(func() { a.pickWriting(mode, r, false) }).
				Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 6, 0, 6+float32(max(0, r.level-1))*12), s.Gap(10), s.Cursor(s.CursorPointer)).
				Children(func() {
					writingIcon(r.icon, 15, gray)
					ui.Text(r.title).Style(s.FontSize(14), s.TextColor(ink), s.MaxLines(1), s.MinWidth(0), s.Grow(1))
					if r.edited {
						ui.Text("•").Style(s.TextColor(deep))
					}
					ui.Text(r.reason).Style(s.TextColor(gray), s.FontSize(12), s.MaxLines(1), s.NoShrink(true))
				})
			if wide && mode != "outline" && mode != "side" && w.focused.id != r.id {
				writingButton("并排打开 · "+r.id, "columns-2", "", "⇧ ↵", func() { a.pickWriting(mode, r, true) })
			}
		})
	}).RowHeight(42).RowLabel(func(r writingCandidate) string { return r.title })
	ui.Watch(query.Get, func(q, prev string) {
		if q == prev {
			return
		}
		rows = a.writingCandidates(mode, q)
		items.Set(rows)
		sel.Set(0)
		if len(rows) > 0 {
			list.ScrollTo(0, s.Start)
		}
	})
	list.Label("文稿候选").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		empty := "没有匹配的文稿"
		if mode == "outline" {
			empty = "没有匹配的标题。可以在正文添加 Markdown 标题。"
		}
		if mode == "near" {
			empty = "没有匹配的关联"
		}
		ui.Text(empty).Style(s.Padding(20), s.TextColor(gray), s.LineHeight(1.5), s.FontSize(14))
	})
	writingRule(false)
	ui.Row().Style(s.Width(s.Fill), s.Padding(0, 7), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%d 项", len(items.Get())) }).Style(s.FontSize(12), s.TextColor(gray))
		spacer()
		if mode == "near" || mode == "outline" {
			writingButton("全部文稿", "notebook-tabs", "全部文稿", "", func() { w.panel.Set("pick") })
		} else {
			help := "↑ ↓ 选择    ↵ 打开"
			if wide && mode == "pick" {
				help += "    ⇧ ↵ 并排"
			}
			ui.Text(help).Style(s.FontSize(12), s.TextColor(gray))
		}
	})
}
