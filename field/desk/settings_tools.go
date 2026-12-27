package main

import (
	"fmt"
	"runtime"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type preferenceLink struct {
	key, title, caption, icon, keywords string
}

var preferenceTools = []preferenceLink{
	{"templates", "实体模板", "编辑新建条目时使用的 Markdown。", "files", "template 新建 编辑"},
	{"collections", "全部集合", "查看集合成员，修改集合的查询规则。", "folders", "collection 成员 筛选"},
	{"keys", "快捷键与手势", "查找常用操作和对应的按键。", "command", "shortcuts keyboard 键盘"},
	{"query", "浏览筛选条件", "在搜索框里选择字段和值。", "list-filter", "查询 检索 filter search $"},
}

// These are real queries. Search opens with the conditions separated into
// editable chips, including the negated condition in the third example.
var preferenceExamples = []preferenceLink{
	{"", "学习主线", "$type:track $group:study", "graduation-cap", "分组"},
	{"", "本周记录的活动", "$type:activity $created:this-week", "activity", "日期 时间"},
	{"", "还没写下一步的想法", "$type:idea -$has:next", "idea", "排除 反选"},
	{"", "需要回看的内容", "$status:review", "clock", "状态"},
	{"", "待确认的关联", "$has:proposal", "link", "建议"},
}

func (a *state) dataLinks() []preferenceLink {
	f := &a.field
	return []preferenceLink{
		{"copy", "复制工作区 JSON", "复制当前工作区，可粘贴到本地文件。", "copy", "导出 备份 clipboard export"},
		{"checkpoint", "立即备份", "保存当前工作区并校验副本。", "save", "恢复点 保存 backup"},
		{"history", "查看恢复点", "预览并恢复之前的工作区。", "history", "备份 历史 还原 history"},
		{"export", "导出与迁移", "保存文稿包、手记或整个工作区。", "files", "导出 Markdown zip JSON export"},
		{"sync", "导入归档", "预览变更、处理冲突后再合并。", "inbox", "同步 导入 agent import"},
		{"feeds", "数据来源", fmt.Sprintf("查看 %d 个来源的同步记录。", len(f.Sync.Feeds)), "git-fork", "同步 归档 agent sync"},
		{"trash", "回收站", fmt.Sprintf("%d 条内容可还原。", len(f.Board.Entries)-a.settings.active), "archive", "删除 恢复 trash"},
		{"help", "操作与备份", "打开使用说明、导入与重置工具。", "help", "帮助 导出 清空 help backup"},
	}
}

func (a *state) preferenceLinkItem(link preferenceLink) {
	key := link.key
	if key == "" {
		key = "find/" + link.caption
	}
	blocked := key == "checkpoint" && (!a.persist || a.readErr != "")
	if blocked {
		link.caption = "本地保存已暂停，可先复制工作区。"
	} else if a.dirty && key == "copy" {
		link.caption = "复制完整工作区，包含当前设置草稿。"
	} else if a.dirty && key == "checkpoint" {
		link.caption = "副本不包含尚未保存的设置。"
	}
	settingsLink(link.title, link.caption, link.icon, func() { a.preferenceAction(key) }).Disabled(blocked)
}

func (a *state) preferenceLinks(title, icon string, links []preferenceLink) {
	if len(links) == 0 {
		return
	}
	settingsGroup(title, icon, func() {
		for _, item := range links {
			a.preferenceLinkItem(item)
		}
	})
}

func (a *state) toolPreferences(d settingsSize) {
	settingsPair(d, func() {
		a.preferenceLinks("常用工具", "sliders-horizontal", preferenceTools)
	}, func() {
		a.preferenceLinks("打开检索示例", "search", preferenceExamples)
	})
}

func (a *state) dataPreferences(d settingsSize) {
	links := a.dataLinks()
	settingsPair(d, func() {
		title := "设备上的工作区"
		if runtime.GOOS == "js" {
			title = "此浏览器中的工作区"
		}
		settingsGroup(title, "db", func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(12, 13), s.Align(s.Center), s.Gap(12)).Children(func() {
				settingsIcon("folder", 18, body)
				settingsLine(a.field.Source, a.settings.storageStatus())
			})
			settingsRule()
			for _, link := range links[:3] {
				a.preferenceLinkItem(link)
			}
		})
	}, func() {
		settingsLink("工作区文件", "打开 Markdown、编辑 YAML 或导出全部文件。", "files", func() { a.preferenceAction("files") })
		a.preferenceLinks("数据管理", "inbox", links[3:])
		a.draftSettings()
		a.versionSettings()
	})
}

func settingsKeyGroup(group string, items []gesture) {
	settingsGroup(group, "command", func() {
		for _, g := range items {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.NoShrink(true), s.Padding(8, 11), s.Gap(6), s.Radius(8), s.Hover(s.Background(insetColor))).Children(func() {
				ui.Text(g.action).Style(s.Width(0), s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(ink))
				ui.Text(g.keys).Style(s.Shrink(1), s.FontSize(12.5), s.LineHeight(1.4), s.TextColor(body), s.Padding(4, 7), s.Background(insetColor), s.Radius(6))
			})
		}
	})
}

func (a *state) keyboardPreferences(d settingsSize) {
	p := &a.settings
	var groups []string
	byGroup := map[string][]gesture{}
	for _, g := range gestures() {
		if len(byGroup[g.group]) == 0 {
			groups = append(groups, g.group)
		}
		byGroup[g.group] = append(byGroup[g.group], g)
	}
	row(func() {
		for _, group := range append([]string{""}, groups...) {
			label := group
			if group == "" {
				label = "全部"
			}
			settingsButton(label, "", func() {
				p.group = group
				p.scroll.ScrollTo(0, 0)
				a.update()
			}, group == p.group)
		}
	})
	if p.group != "" {
		settingsKeyGroup(p.group, byGroup[p.group])
	} else {
		// Keep categories intact while balancing unequal numbers of bindings.
		var columns [2][]string
		var size [2]int
		for _, group := range groups {
			col := 0
			if size[0] > size[1] && !d.column {
				col = 1
			}
			columns[col] = append(columns[col], group)
			size[col] += len(byGroup[group]) + 1
		}
		draw := func(i int) {
			for _, g := range columns[i] {
				settingsKeyGroup(g, byGroup[g])
			}
		}
		settingsPair(d, func() { draw(0) }, func() { draw(1) })
	}
	settingsTextLine("⌘  Command / Ctrl      ⌥  Option / Alt      ⇧  Shift", 12, gray, s.Regular)
}

func (a *state) preferenceResults(filter string) {
	p := &a.settings
	var controls []preferenceControl
	var shortcuts []gesture
	var indices []int
	layout := p.current().view(p.period)
	for _, c := range displayControls {
		if queryFuzzyChoice(filter, "显示", c.id, c.title, c.detail, c.keywords) {
			controls = append(controls, c)
		}
	}
	for i, item := range layout {
		if c := a.field.collection(item.ID); c != nil && queryFuzzyChoice(filter, "集合", c.Title, c.ID) {
			indices = append(indices, i)
		}
	}
	for _, g := range gestures() {
		if matchesGesture(g, filter) {
			shortcuts = append(shortcuts, g)
		}
	}
	matches := func(group string, items []preferenceLink) []preferenceLink {
		return slices.DeleteFunc(slices.Clone(items), func(l preferenceLink) bool {
			return !queryFuzzyChoice(filter, group, l.key, l.title, l.caption, l.keywords)
		})
	}
	tools := matches("工具", preferenceTools)
	data := matches("数据", a.dataLinks())
	examples := matches("检索 示例", preferenceExamples)
	caret := queryFuzzyChoice(filter, "显示", "编辑器 光标 移动 输入 写作 速度 动画 动效 舒缓 平滑 快速 即时 caret cursor caretMotion gentle smooth fast instant")
	if caret {
		a.caretPreferences()
	}
	palette := queryFuzzyChoice(filter, "外观", "亮色 浅色 暗色 深色 切换 主题 编辑配色 css theme light dark")
	if palette {
		a.paletteControls()
	}
	calendar := queryFuzzyChoice(filter, "日历", "启动 首屏 视图 年历 月历 周历 日程 时长 默认 开始 时间 管理日历 日历文件 ICS CSV iCalendar VTODO 时区 待办 calendar")
	if calendar {
		settingsLink("日历", "启动视图、日程时长、管理日历与日历文件。", "calendar-days", func() { a.openPreferenceTab("calendar") })
	}
	if !calendar && !palette && !caret && len(controls)+len(indices)+len(shortcuts)+len(tools)+len(data)+len(examples) == 0 {
		settingsEmpty("没有匹配的设置。试试“间距”、集合名称或按键。")
		return
	}
	if len(controls) > 0 {
		settingsGroup("显示", "monitor", func() {
			for _, c := range controls {
				a.preferenceSwitch(c)
			}
		})
	}
	a.preferenceLinks("工具", "sliders-horizontal", tools)
	a.preferenceLinks("数据", "inbox", data)
	if len(indices) > 0 {
		name := "首页集合"
		if p.period {
			name = "周期视图集合"
		}
		settingsGroup(name, "folders", func() {
			for _, i := range indices {
				a.layoutItem(layout, i)
			}
		})
	}
	if len(shortcuts) > 0 {
		settingsKeyGroup("快捷键", shortcuts)
	}
	a.preferenceLinks("打开检索示例", "search", examples)
}
