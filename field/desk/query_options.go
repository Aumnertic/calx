package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A value in the picker may use an ID in its expression but a human name in
// the interface. This keeps a saved collection working through renames.
type queryChoice struct {
	key, value, title string
	icon, hint        string
	count             int
}
type queryFragment struct {
	key, partial, before, after string
	negative, valid, editing    bool
}

// Inspect the full token at the cursor and retain both sides of it. A value
// typed inside a Boolean group stays in that group when completed.
func queryAtCaret(text string, runeOffset int) queryFragment {
	f := queryFragment{before: text}
	if text == "" || len(text) > 16384 {
		return f
	}
	caret := len(text)
	if runeOffset >= 0 {
		n := 0
		for i := range text {
			if n == runeOffset {
				caret = i
				break
			}
			n++
		}
	}
	for i, t := range queryTokens(text) {
		if t.first > caret || caret > t.last || t.quoted || t.symbol != 0 {
			continue
		}
		key, val, sep, prefix := queryIdentifier(t.value)
		_, known := querySpecByAlias[key]
		if !prefix && !(known && sep) {
			continue
		}
		f.editing = true
		f.before = text[:t.first]
		f.after = text[t.last:]
		if i > 0 && strings.HasSuffix(f.before, "-") {
			f.before = strings.TrimSuffix(f.before, "-")
			f.negative = true
		}
		f.before = strings.TrimRightFunc(f.before, unicode.IsSpace)
		f.after = strings.TrimLeftFunc(f.after, unicode.IsSpace)
		if known && sep {
			f.key = key
			f.partial = val
			f.valid = !t.unclosed && val != "" && queryCheckValue(key, queryCanonicalValue(key, val)) == ""
		} else {
			f.partial = key
		}
		return f
	}
	return f
}

func (f queryFragment) splice(t string) string {
	parts := []string{}
	if f.before != "" {
		parts = append(parts, f.before)
	}
	if t != "" {
		parts = append(parts, t)
	}
	if f.after != "" {
		parts = append(parts, f.after)
	}
	return strings.Join(parts, " ")
}

func (f queryFragment) inline() bool {
	if f.after != "" {
		return true
	}
	prefix := queryParse(f.before)
	return prefix.problem != "" || prefix.root == nil || prefix.root.op == '|'
}

func (f *Field) queryValueLabel(key, value string) string {
	if key == "in" {
		if c := queryTarget(f, value); c != nil {
			return c.Title
		}
	}
	if queryReference(key) {
		if e := f.entry(strings.TrimPrefix(value, "@")); e != nil {
			return e.Title
		}
		if strings.HasPrefix(value, "@") {
			for _, e := range f.Board.Entries {
				if queryNameMatches(value, e.ID, e.Title) {
					return e.Title
				}
			}
		}
	}
	return queryDisplayValue(key, value)
}

func queryFuzzyChoice(filter string, words ...string) bool {
	needle := queryNorm(strings.TrimSpace(filter))
	if needle == "" {
		return true
	}
	stack := queryNorm(strings.Join(words, " "))
	for _, word := range strings.Fields(needle) {
		if !strings.Contains(stack, word) {
			return false
		}
	}
	return true
}
func queryKeys(partial string) []queryChoice {
	var suggestions []queryChoice
	for _, field := range queryFields {
		if !queryFuzzyChoice(partial, field.key, field.label, field.aliases) {
			continue
		}
		suggestions = append(suggestions, queryChoice{key: field.key, title: field.label, icon: "plus", hint: "$" + field.key, count: -1})
	}
	return suggestions
}
func (r *queryRun) values(key, partial string, rules []queryRule, text string, neg bool) []queryChoice {
	list := queryOptions(key)
	spec := querySpecByAlias[key]
	needle := queryNorm(strings.TrimSpace(partial))
	unique := map[string]bool{}
	var next []queryChoice
	placeholder := func(value, title string) {
		if !queryFuzzyChoice(needle, value, title) {
			return
		}
		val := queryCanonicalValue(key, value)
		if val == "" || unique[val] {
			return
		}
		unique[val] = true
		next = append(next, queryChoice{key: key, title: title, value: val, icon: "plus", count: -1, hint: queryRule{key, val, neg}.string()})
	}
	for _, o := range list {
		placeholder(o.value, o.label)
	}
	switch {
	case key == "in":
		for _, c := range r.f.Collections {
			placeholder("@"+c.ID, c.Title)
		}
	case key == "tag":
		for _, e := range r.f.Board.Entries {
			if r.f.Bin[e.ID] != "" {
				continue
			}
			for _, tag := range queryTags(e) {
				placeholder(tag, tag)
			}
		}
	case key == "source":
		for _, e := range r.f.Board.Entries {
			if r.f.Bin[e.ID] != "" {
				continue
			}
			source := cmp.Or(e.Source, "我")
			placeholder(source, source)
		}
	case queryReference(key):
		for _, e := range r.f.Board.Entries {
			if r.f.Bin[e.ID] != "" {
				continue
			}
			placeholder("@"+e.ID, e.Title)
		}
	}
	if needle != "" && (len(list) == 0 && !queryReference(key) && key != "in" || queryDateKey(key) || key == "count") && queryCheckValue(key, queryCanonicalValue(key, needle)) == "" {
		placeholder(needle, partial)
	}
	if len(next) == 0 {
		return nil
	}
	// The counts are the actual result of taking the choice, not global counts.
	// For graph filters it is cheaper to tally the paired edges once than to
	// execute the same search for every possible destination.
	eligible := slices.DeleteFunc(slices.Clone(rules), func(c queryRule) bool { return c.key == key && spec.single })
	base := queryParse(queryJoin(eligible, text))
	if base.problem != "" {
		return next
	}
	if key != "sort" && key != "bands" {
		targets := map[string]int{}
		if queryReference(key) {
			for i, opt := range next {
				targets[opt.value] = i
			}
		}
		bounded := min(len(next), 80)
		if queryReference(key) {
			bounded = len(next)
		}
		for i := 0; i < bounded; i++ {
			next[i].count = 0
		}
		total := 0
		for _, e := range r.f.Board.Entries {
			if r.f.Bin[e.ID] != "" {
				continue
			}
			ok, _ := r.eval(base, e)
			if !ok {
				continue
			}
			total++
			if queryReference(key) {
				var counted []int
				for _, edge := range r.links(e.ID) {
					if !edge.queryVisible(key) {
						continue
					}
					if i, ok := targets["@"+queryNorm(edge.other)]; ok && !slices.Contains(counted, i) {
						next[i].count++
						counted = append(counted, i)
					}
				}
			} else {
				for i := 0; i < bounded; i++ {
					if r.check(queryRule{key, next[i].value, false}, e) {
						next[i].count++
					}
				}
			}
		}
		if neg {
			for i := 0; i < bounded; i++ {
				next[i].count = total - next[i].count
			}
		}
	}
	slices.SortStableFunc(next, func(x, y queryChoice) int {
		if needle != "" {
			prefix := func(c queryChoice) int {
				title := queryNorm(c.title)
				if title == needle || c.value == needle {
					return 2
				}
				if strings.HasPrefix(title, needle) || strings.HasPrefix(c.value, needle) {
					return 1
				}
				return 0
			}
			if p := cmp.Compare(prefix(y), prefix(x)); p != 0 {
				return p
			}
		}
		if queryReference(key) || key == "tag" || key == "in" || key == "source" {
			return cmp.Compare(y.count, x.count)
		}
		return 0
	})
	return next
}

func (edge queryEdge) queryVisible(key string) bool {
	if edge.proposed {
		return false
	}
	switch key {
	case "related":
		return true
	case "contains":
		return !edge.source && edge.relation == "part"
	default:
		return edge.source && edge.relation == key
	}
}

type queryCommand struct {
	key, label, icon, hint, words string
}

var queryCommands = []queryCommand{
	{"files", "工作区文件", "files", "文件", "工作区文件 实体文件 浏览文件 文件夹 Markdown YAML files"},
	{"themeEdit", "自定义主题", "sliders-horizontal", "外观", "主题配色 CSS 自定义主题 亮色 浅色 颜色 theme"},
	{"themeToggle", "切换主题", "sun", "外观", "切换主题 切换外观 theme toggle"},
	{"lightTheme", "亮色主题", "sun", "外观", "浅色 白天 日间 浅色主题 light"},
	{"darkTheme", "暗色主题", "sun", "外观", "深色 夜间 晚上 黑色 dark"},
	{"lines", "分行整理", "list", "记录", "批量创建 处理清单 多条 多行 paste lines"},
	{"new", "新建条目", "pen", "记录", "new entry 新增"},
	{"carry", "跨周承接", "history", "回顾", "跨周 顺延 放下 回看 遗留"},
	{"export", "导出与迁移", "files", "归档", "导出 Markdown 文稿包 zip JSON export"},
	{"manuscript", "整理成稿", "files", "书写", "素材 摘引 合并 引用 compose"},
	{"draftBox", "打开草稿箱", "archive", "书写", "恢复 未保存 drafts"},
	{"write", "记一笔", "feather", "书写", "新建想法 写作 quick note"},
	{"directions", "本周方向", "goal", "回顾", "目标 追踪 规划 goals"},
	{"agenda", "打开日历", "calendar-days", "日程", "时间轴 日历 agenda calendar"},
	{"calendarSearch", "搜索日历", "search", "日程", "检索日程 查找日程 日历搜索 日期范围 calendar search"},
	{"plans", "本周待安排", "calendar-days", "日程", "周计划 未排期 时长 空档 week plans"},
	{"calendarPlan", "新建日程", "calendar-days", "日程", "安排 预约 event schedule"},
	{"calendarQuick", "快速录入日程", "square-pen", "日程", "自然语言 按文字新建 quick"},
	{"calendarFree", "查找空档", "clock", "日程", "有空的下午 空闲时间 free"},
	{"calendars", "管理日历", "calendar-days", "日程", "来源 显隐 日历待办 截止 local calendars"},
	{"calendarZones", "多时区对照", "clock", "日程", "异地 时区 对照 time zones"},
	{"calendarReminders", "日程提醒", "bell", "日程", "提醒中心 稍后 到期 snooze reminder"},
	{"calendarFiles", "日历文件", "files", "日程", "日历 导入 导出 ics csv iCalendar VTODO VEVENT"},
	{"calendarDay", "打开日视图", "calendar-days", "日程", "日历 单日 时间轴 day"},
	{"calendarWeek", "打开周历", "calendar-days", "日程", "周视图 七天 week"},
	{"calendarMonth", "打开月历", "calendar-days", "日程", "月视图 month"},
	{"calendarYear", "打开年历", "calendar-days", "日程", "年视图 全年 year"},
	{"calendarList", "查看两周日程", "list", "日程", "日程视图 list"},
	{"reviewWeek", "回顾这一周", "notebook-pen", "回顾", "下周 展望 summary"},
	{"idea", "捕捉想法", "idea", "记录", "idea 提醒 灵感"},
	{"activity", "记录活动", "activity", "记录", "log activity 动态"},
	{"goal", "新建目标", "goal", "记录", "goal"},
	{"track", "新建主线", "track", "记录", "track"},
	{"todo", "新建待办", "todo", "记录", "todo"},
	{"collection", "新建集合", "folders", "集合", "new collection"},
	{"week", "查看本周", "calendar", "前往", "this week 周视图"},
	{"journal", "写周报和展望", "write", "书写", "journal 周手记"},
	{"shelf", "浏览全部集合", "library", "前往", "shelf collections"},
	{"stars", "查看收藏", "star", "前往", "star favorite"},
	{"trash", "打开回收站", "archive", "前往", "trash 回收 删除"},
	{"tray", "打开暂存", "tray", "前往", "tray"},
	{"home", "回到原野", "home", "前往", "home field"},
	{"list", "切换原野和列表", "list", "视图", "list view"},
	{"sync", "归档与恢复", "history", "数据", "sync agent import 导入"},
	{"review", "筛选待回看条目", "clock", "查询", "review"},
	{"staged", "筛选暂存条目", "mark", "查询", "tray staging"},
	{"proposal", "查看待确认关联", "link", "查询", "proposal agent"},
	{"query", "筛选条件帮助", "help", "查询", "help filter"},
	{"keys", "快捷键与手势", "help", "帮助", "shortcuts keyboard 按键 键盘"},
	{"desk", "打开书桌", "book-open", "书写", "desk"},
	{"settings", "设置", "settings", "偏好", "settings preferences 显示 外观 首页 布局"},
	{"templates", "实体模板", "files", "编辑", "templates 模板管理"},
	{"help", "操作与备份", "help", "帮助", "help backup"},
	{"undo", "撤销上次修改", "undo", "编辑", "undo"},
	{"redo", "重做", "redo", "编辑", "redo"},
}

func (a *state) commandChoices(filter string) []queryChoice {
	var list []queryChoice
	appendCmd := func(c queryCommand) {
		if !queryFuzzyChoice(filter, c.key, c.label, c.hint, c.words) {
			return
		}
		list = append(list, queryChoice{title: c.label, key: c.key, icon: c.icon, hint: c.hint, count: -1})
	}
	for _, cmd := range queryCommands {
		appendCmd(cmd)
	}
	return list
}
func (a *state) executeQueryCommand(cmd string) {
	a.stopInput()
	if a.v.Page == "search" && len(a.history) > 0 && a.v.Query == "" {
		a.back()
	}
	switch cmd {
	case "files":
		a.openFileBrowser()
	case "themeEdit":
		a.openThemeEditor()
	case "themeToggle":
		a.toggleTheme()
	case "lightTheme":
		a.useTheme(true)
	case "darkTheme":
		a.useTheme(false)
	case "lines":
		a.startCapture("")
		a.openOutline("")
	case "new":
		a.startCapture("")
	case "draftBox":
		a.openDraftBox()
	case "carry":
		a.openCarry("")
	case "export":
		a.openExport("")
	case "manuscript":
		a.openManuscript(a.field.Tray)
	case "write":
		a.writeNew("idea")
	case "reviewWeek":
		a.openReview()
	case "directions":
		a.openDirections("")
	case "agenda":
		a.openAgenda()
	case "calendarSearch":
		a.openCalendarSearch()
	case "plans":
		a.openAgenda()
		a.agenda.panel.Set("plans")
	case "calendarPlan":
		a.planOnCalendar()
	case "calendarQuick":
		a.openAgenda()
		a.openCalendarQuick()
	case "calendarFree":
		a.openAgenda()
		a.agenda.panel.Set("free")
	case "calendars":
		a.openAgenda()
		a.openCalendars()
	case "calendarZones":
		a.openTimeZones()
	case "calendarReminders":
		a.openReminders()
	case "calendarFiles":
		a.openICalendar()
	case "calendarDay", "calendarWeek", "calendarMonth", "calendarYear", "calendarList":
		a.openCalendarMode(strings.ToLower(strings.TrimPrefix(cmd, "calendar")))
	case "activity", "goal", "track", "idea", "todo":
		a.startCapture(cmd)
	case "collection":
		a.collectionForm("")
	case "week", "shelf", "stars", "tray", "trash":
		a.visit(cmd, "")
	case "home":
		a.reset()
	case "journal":
		a.open("week")
	case "list":
		a.toggleList()
	case "sync":
		a.openSync()
	case "keys":
		a.open("keys")
	case "desk":
		a.openDesk(a.selection(a.subject()))
	case "undo", "redo":
		a.restore(cmd == "undo")
	case "settings":
		a.openSettings()
	case "templates":
		a.openTemplates("")
	case "help":
		a.open("help")
	case "review":
		a.launchSearch("$status:review")
	case "staged":
		a.launchSearch("$has:tray")
	case "proposal":
		a.launchSearch("$has:proposal")
	case "query":
		a.launchSearch("$")
	}
}

func queryEnd(text string) int { return utf8.RuneCountInString(text) }
func queryCountLabel(n int) string {
	if n < 0 {
		return ""
	}
	return fmt.Sprint(n)
}
