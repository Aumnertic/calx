package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	idleSearchWidth float32 = 404
	facetHeight     float32 = 28
	facetGap        float32 = 6
	facetStep               = facetHeight + facetGap
)

// The same measured flow reserves the horizon and supplies hit geometry.
// Expand only the side of the query bar holding the extra row.
type queryPill struct {
	text, icon, command, id, hint, counter string
	width                                  float32
	applied, active, negative              bool
}
type queryPillRow []queryPill

func (row queryPillRow) width() float32 {
	var w float32
	for i, t := range row {
		if i > 0 {
			w += facetGap
		}
		w += t.width
	}
	return w
}

type querySurround struct {
	upper, lower []queryPillRow
	commands     []queryChoice
	commandStart int
	pages        []int
	issue        string
}

func (p querySurround) extent() (above, below float32) {
	above = float32(len(p.upper)) * facetStep
	below = float32(len(p.lower)) * facetStep
	if len(p.commands) > 0 {
		below += float32(len(p.commands)*36 + 18)
	}
	if p.issue != "" {
		below += facetStep
	}
	return
}
func (g painter) measureQueryPill(p queryPill, maxW float32) queryPill {
	room := float32(24)
	if p.icon != "" {
		room += 16
	}
	if p.counter != "" {
		room += g.shape(p.counter, 11.5, 55, s.Medium, 1).Width + 8
	}
	p.width = min(maxW, room+g.shape(p.text, 12.5, max(20, maxW-room), s.Regular, 1).Width)
	return p
}
func (g painter) querySelections(width float32, rules []queryRule) []queryPillRow {
	if len(rules) == 0 {
		return nil
	}
	row := queryPillRow{}
	var rows []queryPillRow
	for i, c := range rules {
		key := querySpecByAlias[c.key].label
		value := g.a.field.queryValueLabel(c.key, c.value)
		label := key + " · " + value
		if c.negative {
			label = "排除 " + label
		}
		pill := g.measureQueryPill(queryPill{text: label, icon: "minus", command: "query.edit", id: strconv.Itoa(i), hint: "点击更换条件，⌥ 点击反选", applied: true, negative: c.negative}, min(width, 220))
		if len(row) > 0 && row.width()+facetGap+pill.width > width {
			if len(rows) > 0 {
				count := len(rules) - i
				for {
					more := g.measureQueryPill(queryPill{text: fmt.Sprintf("另 %d 项", count), icon: "more", command: "query.expose", hint: "展开完整检索式"}, width)
					if len(row) == 0 || row.width()+facetGap+more.width <= width {
						return append(rows, append(row, more))
					}
					row = row[:len(row)-1]
					count++
				}
			}
			rows = append(rows, row)
			row = nil
		}
		row = append(row, pill)
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return rows
}
func (g painter) queryQuick(width float32, top bool, rules []queryRule) queryPillRow {
	var row queryPillRow
	if !top {
		row = append(row, g.measureQueryPill(queryPill{text: "更多筛选", icon: "down", command: "query.more", hint: "输入 $ 查看全部筛选条件"}, width))
	}
	keys := []string{"updated", "tag"}
	if top {
		keys = []string{"type", "in"}
	}
	for _, k := range keys {
		if slices.ContainsFunc(rules, func(c queryRule) bool { return c.key == k }) {
			continue
		}
		p := g.measureQueryPill(queryPill{text: querySpecByAlias[k].label, icon: "plus", command: "query.key", id: k, hint: "$" + k + "  ·  ⌥ 点击排除"}, width)
		if len(row) == 0 || row.width()+facetGap+p.width <= width {
			row = append(queryPillRow{p}, row...)
		}
	}
	return row
}
func (g painter) queryPage(width float32, all []queryChoice) ([]queryPillRow, []int) {
	// Keep both arrows on one side of a page so the offered values never
	// jump to another row when the user presses Next.
	q := &g.a.query
	capRows := 2
	if g.a.size.Y < 500 {
		capRows = 1
	}
	maxItem := min(float32(250), max(98, width-92))
	current := 0
	page := []queryPillRow{{}}
	offset := []int{0}
	var visible []queryPillRow
	for i, c := range all {
		pill := g.measureQueryPill(queryPill{text: c.title, icon: c.icon, command: "query.select", id: strconv.Itoa(i), hint: c.hint, counter: queryCountLabel(c.count), active: q.picked == i}, maxItem)
		row := page[len(page)-1]
		maxLine := width
		if len(page) == capRows {
			maxLine -= 78
		}
		if len(row) > 0 && row.width()+facetGap+pill.width > maxLine {
			if len(page) == capRows {
				if q.picked >= current && q.picked < i {
					visible = page
				}
				current = i
				offset = append(offset, current)
				page = []queryPillRow{{}}
			} else {
				page = append(page, queryPillRow{})
			}
		}
		page[len(page)-1] = append(page[len(page)-1], pill)
	}
	if visible == nil {
		visible = page
	}
	if len(offset) > 1 {
		at := 0
		for i, x := range offset {
			if x <= q.picked {
				at = i
			}
		}
		prev := (at + len(offset) - 1) % len(offset)
		next := (at + 1) % len(offset)
		last := len(visible) - 1
		visible[last] = append(visible[last],
			queryPill{width: 30, icon: "left", command: "query.page", id: strconv.Itoa(prev), hint: "上一组"},
			queryPill{width: 30, icon: "right", command: "query.page", id: strconv.Itoa(next), hint: "下一组"})
	}
	return visible, offset
}
func (g painter) queryPlan(width float32) querySurround {
	a := g.a
	q := &a.query
	var result querySurround
	if len(a.work.picked) > 0 || (!a.typing.Peek() && a.v.Page != "search") {
		return result
	}
	active := a.typing.Peek()
	var rules []queryRule
	if active {
		rules = q.rules
	} else if a.v.Page == "search" {
		rules, _ = querySeparate(a.v.Query)
	}
	result.upper = g.querySelections(width, rules)
	switch {
	case active && q.panel == "commands":
		if len(q.choices) == 0 {
			result.issue = "没有匹配的命令"
			return result
		}
		size := min(5, max(1, int((a.size.Y-300)/42)))
		start := max(0, q.picked) / size * size
		result.commandStart = start
		result.commands = q.choices[start:min(start+size, len(q.choices))]
		for j := 0; j < len(q.choices); j += size {
			result.pages = append(result.pages, j)
		}
		if len(result.pages) > 1 {
			at := start / size
			result.upper = append(result.upper, queryPillRow{
				{width: 30, command: "query.page", id: strconv.Itoa((at + len(result.pages) - 1) % len(result.pages)), icon: "left", hint: "上一组"},
				{width: 90, text: fmt.Sprintf("命令   %d / %d", at+1, len(result.pages)), command: "query.commands", hint: "退出命令"},
				{width: 30, command: "query.page", id: strconv.Itoa((at + 1) % len(result.pages)), icon: "right", hint: "下一组"},
			})
		}
	case active && q.panel != "":
		if len(q.choices) > 0 {
			result.lower, result.pages = g.queryPage(width, q.choices)
		} else {
			result.issue = q.message
		}
		if len(result.upper) == 0 && q.fragment.key != "" {
			label := querySpecByAlias[q.fragment.key].label
			if q.fragment.negative {
				label = "排除 " + label
			}
			result.upper = []queryPillRow{{g.measureQueryPill(queryPill{text: label, icon: "close", command: "query.close", hint: "取消筛选  Esc", applied: true}, width)}}
		}
	case active && q.message != "":
		result.issue = q.message
	default:
		if len(result.upper) == 0 {
			result.upper = []queryPillRow{g.queryQuick(width, true, rules)}
		}
		if len(rules) == 0 {
			result.lower = []queryPillRow{g.queryQuick(width, false, rules)}
		} else {
			var buttons queryPillRow
			buttons = append(buttons, g.measureQueryPill(queryPill{text: "添加筛选", icon: "plus", command: "query.more", hint: "组合多个条件"}, width))
			if width > 270 {
				buttons = append(buttons, g.measureQueryPill(queryPill{text: "编辑检索式", icon: "edit", command: "query.expose", hint: "编辑全部条件和关键词"}, width))
			}
			buttons = append(buttons, g.measureQueryPill(queryPill{text: "清空", icon: "close", command: "query.clear", hint: "清除全部筛选"}, width))
			result.lower = []queryPillRow{buttons}
		}
	}
	return result
}
func (g painter) queryBand(width float32) (above, below float32) {
	return g.queryPlan(width).extent()
}
func (g painter) facetRow(row queryPillRow, center, y float32) {
	x := center - row.width()/2
	for _, item := range row {
		r := b(x, y, item.width, facetHeight)
		hover := g.over(item.command, item.id)
		text, stroke, bg := body, border, paper
		if item.applied {
			bg = page.Mix(violet, .16)
			stroke = border.Mix(violet, .36)
			text = deep
			if item.negative {
				bg = page.Mix(colors["orange"], .17)
				stroke = border.Mix(colors["orange"], .45)
				text = colors["orange"]
			}
		}
		if hover || item.active {
			bg = insetColor
			stroke = gray
			text = ink
		}
		g.Fill(r, bg, facetHeight/2)
		if item.applied || item.active || hover {
			g.Border(r, stroke, 1, r.H/2)
		} else if item.command != "query.more" {
			g.StrokeDashed(r, stroke, r.H/2, 1)
		}
		g.hit(r, item.command, item.id, item.hint)
		tx := x + 12
		right := x + r.W - 11
		if item.counter != "" {
			c := gray
			if item.active {
				c = deep
			}
			tw := g.shape(item.counter, 11.5, 55, s.Medium, 1).Width
			g.right(item.counter, b(right-tw-1, y, tw+1, r.H), 11.5, c, s.Medium)
			right -= tw + 8
		}
		if item.icon != "" {
			cx := tx + 5
			if item.text == "" {
				cx = mid(r).X
			}
			ic := gray
			if item.applied || hover || item.active {
				ic = text
			}
			g.icon(item.icon, cx-7, y+7, 14, ic)
			tx += 16
			if item.command == "query.edit" {
				remove := b(r.X, r.Y, 26, r.H)
				if g.over("query.remove", item.id) {
					g.Fill(inset(remove, 3), ink.Alpha(.14), 12)
				}
				g.hit(remove, "query.remove", item.id, "移除条件")
			}
		}
		if item.text != "" {
			g.txt(item.text, tx, y+6.3, 12.5, text, s.Regular, right-tx, 1)
		}
		x += r.W + facetGap
	}
}
func (g painter) drawQueryMenu(r box, plan querySurround) {
	rows := plan.commands
	panel := b(r.X, r.Y+r.H+7, r.W, 36*float32(len(rows))+10)
	g.Shadow(panel, 14, 0, 8, 26, 0, black.Alpha(.36))
	g.sheet(panel, 14, page)
	g.hit(panel, "query.menu", "", "")
	for i, c := range rows {
		row := b(panel.X+5, panel.Y+5+float32(i)*36, panel.W-10, 36)
		ix := plan.commandStart + i
		id := strconv.Itoa(ix)
		active := ix == g.a.query.picked || g.over("query.select", id)
		fg := body
		if active {
			g.Fill(row, whiteTint(violet, .105), 9)
			fg = ink
		}
		g.icon(c.icon, row.X+10, row.Y+10, 16, fg)
		g.txt(c.title, row.X+36, row.Y+9, 13.5, fg, s.Medium, row.W-96, 1)
		g.right(c.hint, b(row.X+row.W-66, row.Y, 55, 36), 12, gray, s.Regular)
		g.hit(row, "query.select", id, "")
	}
}
func (g painter) queryBar(r box) {
	a := g.a
	q := &a.query
	q.bar = r
	if len(a.work.picked) > 0 {
		return
	}
	active := a.typing.Peek()
	plan := g.queryPlan(r.W)
	q.paging = plan.pages
	for i, row := range plan.upper {
		g.facetRow(row, mid(r).X, r.Y-float32(i+1)*facetStep)
	}
	for i, row := range plan.lower {
		g.facetRow(row, mid(r).X, r.Y+r.H+facetGap+float32(i)*facetStep)
	}
	if plan.issue != "" {
		g.center(plan.issue, b(r.X, r.Y+r.H+facetGap, r.W, facetHeight), 12.5, gray, s.Medium)
	}
	if len(plan.commands) > 0 {
		g.drawQueryMenu(r, plan)
	}
	bg, stroke := page, border.Mix(gray, .22)
	if active {
		stroke = deep
	}
	stroke = stroke.Mix(body, g.hoverAmount("query.field", ""))
	g.Fill(r, bg, r.H/2)
	g.Border(r, stroke, 1, r.H/2)
	g.hit(r, "query.field", "", "搜索  ⌘ K")
	right := r.X + r.W - 5
	iconButton := func(cmd, name, tip string) {
		d := min(32, r.H-8)
		r := b(right-d, mid(r).Y-d/2, d, d)
		if g.over(cmd, "") {
			g.Fill(r, white, r.H/2)
		}
		c := gray
		if g.over(cmd, "") {
			c = ink
		}
		g.icon(name, mid(r).X-8, mid(r).Y-8, 16, c)
		g.hit(r, cmd, "", tip)
		right -= d
	}
	if a.v.Page == "search" {
		iconButton("query.close", "close", "退出搜索  Esc")
		if strings.TrimSpace(a.v.Query) != "" && q.panel == "" && q.message == "" {
			iconButton("query.save", "bookmark", "保存为动态集合  ⇧ ⌘ Enter")
		}
		if r.W > 280 {
			iconButton("query.commands", "more", "命令面板  >")
		}
	} else {
		iconButton("query.commands", "command", "命令面板  >")
	}
	g.icon("search", r.X+15, mid(r).Y-7.5, 15, gray)
	inputBox := b(r.X+40, r.Y+6, right-r.X-43, r.H-12)
	if active {
		if q.rect.Peek() != inputBox {
			// Layout is computed at paint time; commit the measured hit box on the
			// next UI turn, without mutating reactive state during the drawing pass.
			ui.Current().Post(func() {
				if a.typing.Peek() && q.bar == r {
					q.rect.Set(inputBox)
				}
			})
		}
	} else {
		msg := "搜索条目和集合"
		c := gray
		if a.v.Page == "search" && a.v.Query != "" {
			_, text := querySeparate(a.v.Query)
			msg = "继续筛选"
			if text != "" {
				msg = text
				c = ink
			}
		}
		if q.marked != "" {
			msg = q.marked
			c = deep
		}
		g.txt(msg, inputBox.X, mid(inputBox).Y-9, 14, c, s.Regular, inputBox.W, 1)
	}
}
