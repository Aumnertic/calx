package main

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (c *proseComposer) chosenLinks() []proseLink {
	if c.ts.kind.Peek() == "activity" && c.a.linkedActivity != "" {
		primary := proseLink{Other: c.a.linkedActivity, Rel: "progress"}
		if !slices.Contains(c.links, primary) {
			return append([]proseLink{primary}, c.links...)
		}
	}
	return c.links
}

func (c *proseComposer) linkLabel(l proseLink) string {
	title := "已移除的条目"
	if e := c.a.field.entry(l.Other); e != nil && c.a.field.Bin[e.ID] == "" {
		title = e.Title
	}
	return l.verb() + "  " + title
}

func (c *proseComposer) linkChips() {
	ui.Dynamic(func() {
		c.revision.Get()
		links := c.chosenLinks()
		if len(links) == 0 {
			return
		}
		proseLine(func() {
			for _, link := range links {
				proseOption("移除"+link.verb()+" · "+link.Other, c.linkLabel(link), "x", true, func() {
					if link.Other == c.a.linkedActivity && !link.Incoming && link.Rel == "progress" {
						c.a.linkedActivity = ""
					}
					c.links = slices.DeleteFunc(c.links, func(v proseLink) bool { return v == link })
					c.bump()
				})
			}
		})
	})
}

// References in the text stay literal. These choices are the explicit
// request to add graph edges when the new entry is eventually saved.
func (c *proseComposer) destinations(section, q string) []writingCandidate {
	var rows []writingCandidate
	q = strings.TrimSpace(q)
	if section == "collection" {
		for _, col := range c.a.field.Collections {
			if q == "" || matches(q, col.Title, col.ID) {
				reason := ""
				if c.a.work.createIn == col.ID {
					reason = "已选"
				}
				rows = append(rows, writingCandidate{id: col.ID, title: col.Title, icon: "folder", reason: reason})
			}
		}
		return rows
	}
	seen := map[string]bool{}
	add := func(id, reason string) {
		e := c.a.field.entry(id)
		if e == nil || c.a.field.Bin[id] != "" || seen[id] {
			return
		}
		seen[id] = true
		if q != "" && !matches(q, id, e.Title, e.Note, names[e.Kind]) {
			return
		}
		if reason != "" {
			reason += " · "
		}
		rows = append(rows, writingCandidate{id: id, title: e.Title, icon: kindIcons[e.Kind], reason: reason + names[e.Kind]})
	}
	for _, id := range c.a.field.Tray {
		add(id, "暂存")
	}
	for _, id := range c.a.field.Recent {
		add(id, "最近")
	}
	for _, e := range c.a.field.Board.Entries {
		add(e.ID, "")
	}
	return rows
}

func (c *proseComposer) destination(section string, l proseLayout) {
	label, hint := "找关联条目", "搜索标题、正文或 ID"
	if section == "collection" {
		label, hint = "找收录集合", "按名称查找集合"
	}
	selected := ui.NewSignal(0)
	rows := c.destinations(section, c.search.Peek())
	var list *ui.ListElement[writingCandidate, string]
	pick := func(id string) {
		if c.ts.composing() {
			return
		}
		if section == "collection" {
			c.a.work.createIn = id
			c.bump()
		} else {
			c.a.queueProseLink(id, c.relation.Peek(), c.incoming.Peek())
		}
		c.closePanel()
	}
	if section == "link" {
		ui.Dynamic(func() {
			current := c.relation.Get()
			incoming := c.incoming.Get()
			proseLine(func() {
				if current != "related" {
					text := "本条 →"
					if incoming {
						text = "→ 本条"
					}
					proseOption("切换关联方向", text, "", false, func() { c.incoming.Set(!incoming) })
				}
				for _, rel := range []string{"related", "progress", "part", "requires", "supports", "inspired"} {
					title := verbs[rel][0]
					proseOption("关系 · "+title, title, "", current == rel, func() {
						c.relation.Set(rel)
						if rel == "related" {
							c.incoming.Set(false)
						}
					})
				}
			})
		})
	}
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(5), s.Align(s.Center)).Children(func() {
		writingButton("返回详情", "arrow-left", "", "", func() { c.openPanel("details") })
		input := ui.TextInputBase(c.search).Placeholder(hint).OnChange(func() { selected.Set(0) }).OnTextKey(func(k ui.TextKey) bool {
			if len(rows) == 0 || k.Mods != 0 || c.ts.composing() {
				return false
			}
			switch k.Key {
			case ui.KeyDown, ui.KeyUp:
				step := 1
				if k.Key == ui.KeyUp {
					step = -1
				}
				i := (selected.Peek() + step + len(rows)) % len(rows)
				selected.Set(i)
				if list != nil {
					list.ScrollTo(i, 0)
				}
			case ui.KeyEnter:
				pick(rows[min(selected.Peek(), len(rows)-1)].id)
			default:
				return false
			}
			return true
		})
		input.Label(label).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.Height(32), s.FontSize(15), s.TextColor(ink))
		c.focusInput(input)
		if section == "collection" && c.a.work.createIn != "" {
			writingButton("取消指定集合", "x", "取消指定", "", func() { pick("") })
		}
	})
	ui.DynamicOn(c.search.Get, func(q string) {
		rows = c.destinations(section, q)
		if len(rows) == 0 {
			proseHint("没有找到匹配项")
			return
		}
		height := float32(102)
		if l.short {
			height = 68
		}
		list = ui.List(rows, func(v writingCandidate) string { return v.id }, func(v writingCandidate, line ui.ListRow) {
			ui.ButtonBase().Label(label+" · "+v.id).KeepFocus().OnClick(func() { pick(v.id) }).Style(
				s.Height(32), s.Width(s.Fill), s.Padding(0, 7), s.Gap(7), s.Radius(6), s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if selected.Get() == line.Index() {
						return s.Background(insetColor)
					}
					return s.Background(paper)
				}), s.Hover(s.Background(white)),
			).Children(func() {
				writingIcon(v.icon, 14, gray)
				ui.Text(v.title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1), s.FontSize(13), s.TextColor(body)).TooltipTruncated()
				ui.Text(v.reason).Style(s.FontSize(12), s.TextColor(gray), s.NoShrink(true))
			})
		}).RowHeight(34)
		list.Label("关联候选").Style(s.Height(s.Px(height)), s.Width(s.Fill), s.NoShrink(true))
	})
	if section == "link" {
		c.linkChips()
	}
}
