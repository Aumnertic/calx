package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *wikiHost) dialog(route wikiScreen, panel ui.Element) {
	narrow := ui.Current().Size().Peek().Width < 540
	width := float32(576)
	if route.mode == "read" {
		width = 694
	}
	pad := float32(16)
	if narrow {
		pad = 10
	}
	panel.Style(s.Dynamic(func() s.Attr {
		v := ui.Current().Size().Get()
		return s.Of(s.Width(s.Px(max(250, min(width, v.Width-22)))), s.Height(s.Px(max(190, min(580, v.Height-28)))))
	}), s.MinWidth(0), s.MinHeight(0), s.Padding(pad), s.Gap(10), s.Background(page), s.BorderColor(border),
		s.BorderWidth(1), s.Radius(15), s.Shadow(s.BoxShadow{Y: 16, Blur: 44, Color: writingShadow(.46)}), h.a.writingMotion())
	title := map[string]string{"links": "文稿内链", "read": "引用预览", "repair": "修复内链", "inspect": "定位引用", "insert": "插入内链", "confirm": "建立实体关联"}[route.mode]
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		if len(h.trail) > 0 {
			writingButton("内链返回", "arrow-left", "", "", h.back)
		} else {
			writingIcon("link", 16, gray)
		}
		ui.Text(title).Style(s.FontSize(15), s.TextColor(ink), s.FontWeight(s.Semibold), s.MaxLines(1))
		spacer()
		if route.mode == "links" && h.doc.editor != nil {
			writingButton("插入内链", "plus", "插入", "⌘ K", h.insert).Style(s.Background(white))
		}
		writingButton("关闭内链", "x", "", "Esc", h.dismiss)
	})
	switch route.mode {
	case "insert", "repair", "inspect":
		h.picker(route)
	case "read":
		h.readPage(route)
	case "links":
		h.linkList(narrow)
	case "confirm":
		h.confirmLinks(narrow)
	}
	ui.DynamicOn(h.message.Get, func(msg string) {
		if msg != "" {
			ui.Text(msg).Style(s.FontSize(12.5), s.LineHeight(1.45), s.MaxLines(3), s.TextColor(deep), s.NoShrink(true)).TooltipTruncated()
		}
	})
}

func (h *wikiHost) picker(route wikiScreen) {
	r := route.ref
	initial := ""
	ids := h.book.resolve(route.id, r)
	switch {
	case route.mode == "insert":
		initial = wikiEscape(r.alias)
	case len(ids) > 1:
		initial = wikiEscape(r.target)
		sub("有多篇同名文稿。选择具体记录后，用条目 ID 固定引用。")
	case len(ids) == 1 && r.section != "":
		initial = wikiEscape(r.target) + "#"
		sub("这篇文稿中没有「" + r.section + "」，请选择新的小标题。")
	default:
		ui.Text("未找到「"+r.label()+"」，请选择目标文稿。").Style(s.FontSize(13), s.TextColor(body), s.MaxLines(2), s.NoShrink(true))
	}
	choose := func(c wikiCandidate) {
		if route.mode == "inspect" {
			h.show(wikiScreen{mode: "read", id: c.id, ref: wikiRef{section: c.section}})
		} else {
			h.replace(r, c)
		}
	}
	query := ui.NewSignal(initial)
	p := &wikiInline{selected: ui.NewSignal(0)}
	ui.TextInput(query).Placeholder("输入标题、别名或正文，# 后查找小标题").OnTextKey(func(k ui.TextKey) bool {
		n := len(p.items)
		if n == 0 {
			return false
		}
		i := p.selected.Peek()
		switch k.Key {
		case ui.KeyUp:
			i = (i - 1 + n) % n
		case ui.KeyDown:
			i = (i + 1) % n
		case ui.KeyEnter:
			choose(p.items[i])
			return true
		default:
			return false
		}
		p.selected.Set(i)
		p.list.ScrollTo(i, 0)
		return true
	}).Label("搜索内链").Style(textField(), s.MinWidth(0), s.NoShrink(true)).Focus()
	ui.DynamicOn(query.Get, func(q string) {
		p.items = h.book.suggest(q, h.doc.id)
		if q == initial && len(ids) > 1 {
			p.items = slices.DeleteFunc(p.items, func(c wikiCandidate) bool { return !slices.Contains(ids, c.id) })
		}
		p.selected = ui.NewSignal(0)
		for i := range p.items {
			p.items[i].index = i
		}
		if len(p.items) == 0 {
			ui.Text("没有匹配项，试试其他关键词。").Style(s.TextColor(gray), s.FontSize(13), s.Padding(16), s.Grow(1))
			return
		}
		h.candidates(p, choose, false)
	})
	hint := "↑ ↓ 选择    ↵ 确认"
	if route.mode == "inspect" {
		hint = "正在查看其他文稿，只能预览目标"
	}
	ui.Text(hint).Style(s.TextColor(gray), s.FontSize(12), s.NoShrink(true))
}

func (h *wikiHost) candidates(p *wikiInline, choose func(wikiCandidate), inline bool) {
	height := float32(48)
	if inline {
		height = 33
	}
	list := ui.List(p.items, func(c wikiCandidate) int { return c.index }, func(c wikiCandidate, row ui.ListRow) {
		label := "选择内链 · " + c.id
		if c.section != "" {
			label += "#" + c.section
		}
		title := c.title
		if c.section != "" {
			title += "  ›  " + c.section
		}
		note := c.reason
		if len(h.book.titles[wikiKey(c.title)]) > 1 {
			note = names[h.book.pages[c.id].entry.Kind] + " · " + c.id
		}
		ui.ButtonBase().Label(label).KeepFocus().OnClick(func() { choose(c) }).Style(s.Width(s.Fill), s.MinWidth(0), s.Height(s.Px(height-1)),
			s.Padding(0, 9), s.Gap(8), s.Cursor(s.CursorPointer), s.Radius(7), s.Dynamic(func() s.Attr {
				if p.selected.Get() == row.Index() {
					return s.Background(whiteTint(violet, .16))
				}
				return s.Background(page)
			}), s.Hover(s.Background(border))).Children(func() {
			writingIcon(kindIcons[h.book.pages[c.id].entry.Kind], 15, gray)
			ui.Text(title).Style(s.TextColor(ink), s.FontSize(14), s.Grow(1), s.MinWidth(0), s.MaxLines(1)).TooltipTruncated()
			ui.Text(note).Style(s.TextColor(gray), s.FontSize(12), s.MaxWidth(s.Percent(40)), s.MinWidth(0), s.MaxLines(1)).TooltipTruncated()
		})
	}).RowHeight(height).RowLabel(func(c wikiCandidate) string { return c.title })
	p.list = list
	list.Label("内链候选").Style(s.Width(s.Fill), s.MinHeight(0))
	if inline {
		list.Style(s.Dynamic(func() s.Attr {
			count := 3
			if ui.Current().Size().Get().Height < 520 {
				count = 2
			}
			return s.Height(s.Px(height * float32(min(count, len(p.items)))))
		}))
	} else {
		list.Style(s.Height(0), s.Grow(1))
	}
}

func (h *wikiHost) readPage(route wikiScreen) {
	target := h.book.pages[route.id]
	if target == nil {
		return
	}
	e := target.entry
	ui.ScrollView().Label("内链阅读区").Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.MinHeight(0), s.Padding(8), s.Gap(15)).Children(func() {
		caption := names[e.Kind]
		if !h.a.field.Settings.HideDate {
			caption += "   ·   " + parseDay(e.At).Format("2006.01.02")
		}
		ui.Text(caption).Style(s.TextColor(gray), s.FontSize(12.5), s.NoShrink(true))
		ui.Text(e.Title).Style(s.TextColor(ink), s.FontSize(24), s.FontWeight(s.Semibold), s.LineHeight(1.3), s.NoShrink(true))
		if e.Note == "" {
			sub("这篇文稿还没有正文。")
		}
		h.markdown(e.ID, e.Note, route.ref.section, 16, 1.7)
	})
	writingRule(false)
	ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.NoShrink(true)).Children(func() {
		writingButton("返回原文", "arrow-left", "返回原文", "Esc", h.dismiss)
		spacer()
		label := "在书桌对照"
		switch {
		case route.id == h.doc.id:
			label = "定位原文"
		case h.session == nil:
			label = "打开文稿"
		case h.session.creating || h.session.dirty():
			label = "保存并对照"
		}
		button(label, func() { h.compare(route) }, true)
	})
}

func (h *wikiHost) compare(route wikiScreen) {
	a := h.a
	origin := h.doc.id
	target := route.id
	section, hasSection := h.book.pages[target].heading(route.ref.section)
	if origin == target {
		pos := 0
		if hasSection {
			pos = section.offset
		}
		h.locate(pos, pos)
		return
	}
	h.dismiss()
	if h.session != nil {
		if h.session.creating || h.session.dirty() {
			// Only this explicit save action may leave a dirty standalone
			// draft for the desk. Failure leaves the original editor open.
			a.applyText(false)
			if a.modal.Peek() != "" {
				return
			}
			origin = a.work.lastWritten
		} else {
			a.dismiss()
		}
		a.openDesk([]string{origin, target})
		if a.modal.Peek() != "desk" {
			return
		}
	}
	w := a.writer
	i := a.attachDraft(target)
	if i < 0 {
		return
	}
	if ui.Current().Size().Peek().Width >= 780 {
		a.openBeside(target)
	} else {
		w.switchTo(i)
	}
	if hasSection {
		w.reveal(i, section.offset, section.offset)
	}
}

func (h *wikiHost) locate(lo, hi int) {
	d := h.doc
	h.dismiss()
	d.start, d.end = lo, hi
	if h.session != nil {
		p := h.session.prose
		p.titleFocus = false
		p.reading.Set(false)
		if d.editor != nil {
			d.editor.SetTextSelection(lo, hi)
			d.editor.Focus()
		}
	} else {
		w := h.a.writer
		w.reveal(slices.Index(w.docs, d), lo, hi)
	}
}

// UI rows keep the offset of each occurrence; two links to the same
// destination can be repaired independently.
type wikiRow struct {
	id, title, note, tag string
	ref                  wikiRef
	local, problem       bool
}

func (b *wikiBook) outbound(id, text string) []wikiRow {
	var out []wikiRow
	for _, ref := range wikiScan(text) {
		r := wikiRow{title: ref.label(), ref: ref, local: true}
		targets := b.resolve(id, ref)
		switch len(targets) {
		case 0:
			r.problem, r.tag = true, "断链"
		case 1:
			r.id = targets[0]
			page := b.pages[r.id]
			r.note, r.tag = page.entry.Title, names[page.entry.Kind]
			if ref.section != "" {
				if _, ok := page.heading(ref.section); !ok {
					r.problem, r.tag = true, "标题缺失"
				}
			}
		default:
			r.problem, r.tag = true, fmt.Sprintf("%d 篇同名", len(targets))
		}
		if r.note == r.title || r.note == "" {
			r.note = wikiContext(text, ref)
		}
		out = append(out, r)
	}
	return out
}

func wikiContext(text string, r wikiRef) string {
	// A short excerpt around a backlink, preserving Unicode characters.
	start, end := max(0, r.from-88), min(len(text), r.to+88)
	for start < r.from && text[start]&0xc0 == 0x80 {
		start++
	}
	for end < len(text) && text[end]&0xc0 == 0x80 {
		end++
	}
	return strings.Join(strings.Fields(text[start:r.from]+r.label()+text[r.to:end]), " ")
}

func (b *wikiBook) inbound(id string) []wikiRow {
	var rows []wikiRow
	for _, source := range b.order {
		if source == id {
			continue
		}
		p := b.pages[source]
		for _, ref := range p.refs {
			targets := b.resolve(source, ref)
			if len(targets) == 1 && targets[0] == id {
				rows = append(rows, wikiRow{id: source, title: p.entry.Title, note: wikiContext(p.entry.Note, ref), tag: "引用此篇", ref: ref})
			}
		}
	}
	return rows
}

func (h *wikiHost) established() []wikiRow {
	var out []wikiRow
	for _, near := range h.a.field.adjacent(h.doc.id) {
		target := h.book.pages[near.ID]
		if near.Suggested || target == nil {
			continue
		}
		e := target.entry
		out = append(out, wikiRow{id: near.ID, title: e.Title, note: cmp.Or(e.Next, e.Note, names[e.Kind]), tag: near.Label})
	}
	return out
}
