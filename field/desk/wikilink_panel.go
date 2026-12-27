package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (h *wikiHost) linkList(narrow bool) {
	all := h.book.outbound(h.doc.id, h.original)
	incoming := h.book.inbound(h.doc.id)
	existing := h.established()
	problems := slices.DeleteFunc(slices.Clone(all), func(r wikiRow) bool { return !r.problem })
	type group struct {
		name, empty string
		rows        []wikiRow
	}
	groups := []group{
		{"引用", "正文里输入 [[ 即可选择要引用的文稿。", all},
		{"反向链接", "尚未发现其他文稿引用这篇。", incoming},
		{"待修复", "没有断链或同名引用。", problems},
		{"实体关联", "还没有确认过的实体关联。", existing},
	}
	active := ui.NewSignal(0)
	query := ui.NewSignal("")
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4), s.Wrap(true)).Children(func() {
		for i, g := range groups {
			label := g.name
			if !narrow {
				label += fmt.Sprintf("  %d", len(g.rows))
			}
			ui.Button(label).Label(g.name).Style(s.FontSize(13), s.Padding(7, 7), s.BorderWidth(0), s.Radius(7), s.Dynamic(func() s.Attr {
				if active.Get() == i {
					return s.Of(s.Background(whiteTint(violet, .15)), s.TextColor(deep))
				}
				return s.Of(s.Background(page), s.TextColor(body))
			}), s.Hover(s.Background(white))).OnClick(func() { active.Set(i); query.Set("") })
		}
	})
	ui.TextInput(query).Placeholder("搜索标题、引用位置或关系").Label("过滤内链").Style(textField(), s.MinWidth(0), s.NoShrink(true))
	ui.Dynamic(func() {
		tab := active.Get()
		g, q := groups[tab], query.Get()
		var visible []wikiRow
		for _, r := range g.rows {
			if q == "" || matches(q, r.title, r.note, r.tag, r.id) {
				visible = append(visible, r)
			}
		}
		if len(visible) == 0 {
			msg := g.empty
			if q != "" {
				msg = "没有匹配的内容。"
			}
			ui.Text(msg).Style(s.TextColor(gray), s.FontSize(14), s.LineHeight(1.6), s.Grow(1), s.Padding(10))
			return
		}
		// Index keys distinguish repeated occurrences and parallel edges.
		ids := make([]int, len(visible))
		for i := range ids {
			ids[i] = i
		}
		ui.List(ids, func(i int) int { return i }, func(i int, row ui.ListRow) {
			r := visible[i]
			h.drawLinkRow(r, tab == 0 || tab == 1, narrow)
		}).RowHeight(60).Label("内链列表").Style(s.Width(s.Fill), s.MinWidth(0), s.Height(0), s.Grow(1), s.MinHeight(0))
	})
	writingRule(false)
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Text(func() string {
			if h.doc.id == "" {
				return "新文稿保存后可建立关联"
			}
			if n := h.selection.Get(); n > 0 {
				return fmt.Sprintf("已选 %d 篇", n)
			}
			if active.Get() == 3 {
				return "这里显示已确认的实体关系。"
			}
			if active.Get() == 2 {
				return "选择一处断链或重名引用进行修复。"
			}
			return "内链不会自动建立实体关联。"
		}).Style(s.Grow(1), s.MinWidth(0), s.TextColor(gray), s.FontSize(12), s.MaxLines(2))
		ui.DynamicOn(func() bool { return h.selection.Get() > 0 }, func(chosen bool) {
			if !chosen {
				return
			}
			writingButton("取消选择", "x", "", "", func() { clear(h.chosen); h.selection.Set(0) })
			templateAction("建立关联", func() { h.show(wikiScreen{mode: "confirm"}) }, true, narrow)
		})
	})
}

func (h *wikiHost) drawLinkRow(r wikiRow, selectable, narrow bool) {
	label := "查看引用 · " + r.id
	if r.problem {
		label = "修复引用 · " + r.title
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(57), s.Radius(8), s.Padding(0, 4), s.Gap(3), s.Hover(s.Background(white))).Children(func() {
		if selectable && h.doc.id != "" && r.id != "" && r.id != h.doc.id && !r.problem {
			ui.DynamicOn(func() bool { h.selection.Get(); return h.chosen[r.id] }, func(picked bool) {
				icon := "square"
				if picked {
					icon = "square-check"
				}
				writingButton("选择文稿 · "+r.id, icon, "", "", func() {
					if h.chosen[r.id] {
						delete(h.chosen, r.id)
					} else {
						h.chosen[r.id] = true
					}
					h.selection.Set(len(h.chosen))
				})
			})
		}
		ui.ButtonBase().Label(label).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(6), s.Padding(0, 5), s.Cursor(s.CursorPointer)).OnClick(func() {
			if r.local {
				h.inspect(h.doc.id, r.ref)
			} else {
				h.show(wikiScreen{mode: "read", id: r.id})
			}
		}).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Gap(4)).Children(func() {
				ui.Text(r.title).Style(s.TextColor(ink), s.FontSize(14), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
				ui.Text(r.note).Style(s.TextColor(gray), s.FontSize(12), s.MaxLines(1), s.MinWidth(0)).TooltipTruncated()
			})
			fg := gray
			if r.problem {
				fg = colors["orange"]
			}
			ui.Text(r.tag).Style(s.TextColor(fg), s.FontSize(12), s.NoShrink(true))
		})
		if r.local {
			writingButton("定位引用 · "+r.title, "focus", "", "", func() { h.locate(r.ref.start, r.ref.end) })
		}
	})
}

func (h *wikiHost) confirmLinks(narrow bool) {
	var ids []string
	for _, id := range h.book.order {
		if h.chosen[id] {
			ids = append(ids, id)
		}
	}
	rel := ui.NewSignal("related")
	ui.Text("从「"+h.doc.title.Peek()+"」建立以下关系").Style(s.TextColor(ink), s.FontSize(15), s.MaxLines(2), s.NoShrink(true))
	row(func() {
		for _, kind := range []string{"related", "requires", "part", "supports"} {
			templateChoice(verbs[kind][0], func() bool { return rel.Get() == kind }, func() { rel.Set(kind); h.message.Set("") }, narrow)
		}
	})
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Gap(5)).Children(func() {
		for _, id := range ids {
			e := h.book.pages[id].entry
			ui.Row().Style(s.Width(s.Fill), s.Padding(9), s.Gap(8), s.NoShrink(true), s.Radius(7), s.Background(insetColor)).Children(func() {
				writingIcon(kindIcons[e.Kind], 15, gray)
				ui.Text(e.Title).Style(s.FontSize(14), s.TextColor(body), s.Grow(1), s.MinWidth(0), s.MaxLines(2))
			})
		}
	})
	sub("确认后立即保存关联。文稿正文仍由你单独保存。")
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(7)).Children(func() {
		templateAction("取消", h.back, false, narrow)
		spacer()
		templateAction("确认建立关联", func() {
			count, err := h.a.publishWikiLinks(h.doc.id, ids, rel.Peek())
			if err != nil {
				h.message.Set(err.Error())
				return
			}
			clear(h.chosen)
			h.selection.Set(0)
			h.back()
			h.message.Set(fmt.Sprintf("已建立 %d 条关联", count))
		}, true, narrow)
	})
}

// One all-or-nothing edit. Confirmed duplicate edges are no-ops. Never
// promote a proposal, create a self edge or leave half a cyclic batch.
func (a *state) publishWikiLinks(source string, targets []string, rel string) (int, error) {
	if source == "" || a.field.entry(source) == nil || a.field.Bin[source] != "" {
		return 0, fmt.Errorf("请先保存来源文稿")
	}
	if !slices.Contains([]string{"related", "requires", "part", "supports"}, rel) {
		return 0, fmt.Errorf("不支持此关系")
	}
	next := a.field.clone()
	created := 0
	for _, id := range targets {
		target := next.entry(id)
		if target == nil || next.Bin[id] != "" || source == id {
			return 0, fmt.Errorf("目标不存在或与来源相同")
		}
		if next.link(source, id, rel) {
			created++
			continue
		}
		found := false
		for _, l := range next.Board.Links {
			if l.Rel == rel && (l.From == source && l.To == id || rel == "related" && l.From == id && l.To == source) {
				if l.Proposed {
					return 0, fmt.Errorf("「%s」的同类关联还待确认", target.Title)
				}
				found = true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("「%s」会形成循环，未保存本批关联", target.Title)
		}
	}
	if created != 0 {
		if err := a.publishEdit(next); err != nil {
			return 0, err
		}
	}
	return created, nil
}
