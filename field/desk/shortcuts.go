package main

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type gesture struct {
	group, action, keys string
}

func gestures() []gesture {
	list := []gesture{
		{"浏览", "前往相邻条目", "方向键"},
		{"浏览", "依次浏览条目", "Tab / ⇧ Tab"},
		{"浏览", "翻页", "Page Up / Page Down"},
		{"浏览", "打开侧栏预览", "侧栏图标 / ⇧ Enter"},
		{"浏览", "展开集合或条目", "单击卡片 / Enter"},
		{"浏览", "展开一层关联", "] 或点击关联数量"},
		{"浏览", "收起最深一层关联", "["},
		{"浏览", "返回上一个位置", "Backspace / ⌘ ["},
		{"浏览", "前进", "⌘ ]"},
		{"浏览", "回到原野", "⌘ 0 / Home"},
		{"浏览", "切换原野与列表", "⌘ L"},
		{"浏览", "聚焦一跳关系", "F / ⌥ 单击 / ⌥ Enter"},
		{"浏览", "在聚焦中固定或取下", "P"},
		{"浏览", "收起当前层或退出聚焦", "Esc"},
		{"检索", "搜索条目和集合", "/ 或 ⌘ K"},
		{"检索", "显示全部命令", ">"},
		{"检索", "浏览筛选字段", "$"},
		{"检索", "反选已有条件", "⌥ 单击条件"},
		{"检索", "切换候选项", "↑ / ↓ / Tab"},
		{"检索", "保存为动态集合", "⇧ ⌘ Enter"},
		{"整理", "逐个选择", "⌘ 单击 / 空格"},
		{"整理", "连续选择", "⇧ 单击 / ⇧ 方向键"},
		{"整理", "选择当前视图条目", "⌘ A"},
		{"整理", "暂存或取出", "T"},
		{"整理", "移动集合内的条目", "⌥ 方向键"},
		{"整理", "交换卡片位置", "拖动集合卡片"},
		{"整理", "加入集合或暂存", "拖动条目到目标"},
		{"整理", "移到回收站或还原", "Delete / ⌘ Backspace"},
		{"编辑", "新建条目", "⌘ N"},
		{"编辑", "新建集合", "⇧ ⌘ N"},
		{"编辑", "打开条目或集合文件", "E"},
		{"编辑", "工作区文件", "⇧ ⌘ O"},
		{"编辑", "定位或添加文件字段", "⌘ J"},
		{"编辑", "撤销与重做", "⌘ Z / ⇧ ⌘ Z"},
		{"编辑", "在书桌打开所选条目", "⌘ Enter"},
		{"关联", "展开或管理关联", "L"},
		{"关联", "切换查找、已关联与待确认", "⌥ ← / →"},
		{"关联", "选择候选条目", "↑ / ↓"},
		{"关联", "切换关系", "Tab / ⇧ Tab"},
		{"关联", "反转方向", "⇧ Enter"},
		{"关联", "确认当前关系", "Enter"},
		{"关联", "新建并关联", "⌘ Enter"},
		{"关联", "解除或忽略", "⇧ ⌘ Backspace"},
		{"书桌", "切换文稿", "⌘ P"},
		{"书桌", "选择器中并排打开", "⇧ Enter"},
		{"书桌", "查找所有打开文稿", "⌘ F"},
		{"书桌", "下一处或上一处", "⌘ G / ⇧ ⌘ G"},
		{"书桌", "专注写作", "⇧ ⌘ F"},
		{"书桌", "文稿大纲", "⇧ ⌘ O"},
		{"书桌", "阅读预览", "⇧ ⌘ R"},
		{"书桌", "切换分栏", "⌘ \\"},
		{"书桌", "关闭当前文稿", "⌘ W"},
		{"书桌", "上一篇或下一篇", "⇧ ⌘ [ / ⇧ ⌘ ]"},
		{"书桌", "在书桌正文保存全部", "⌘ S"},
		{"编辑", "在书桌正文加粗或倾斜", "⌘ B / ⌘ I"},
		{"其他", "设置", "⌘ ,"},
		{"编辑", "打开书写页", "写作 / ⇧ E"},
		{"编辑", "正文段落命令", "空行输入 /"},
		{"编辑", "显示或收起选区浮条", "⌘ /"},
		{"编辑", "写作时并排预览", "⇧ ⌘ P"},
		{"编辑", "打字机模式", "⇧ ⌘ T"},
		{"编辑", "保存文本或模板", "⌘ S"},
		{"其他", "查找快捷键", "⌘ /"},
	}
	if runtime.GOOS != "js" {
		list = append(list, gesture{"桌面", "复制选中条目", "⌘ D"}, gesture{"桌面", "编辑当前集合", "⌘ R"})
	}
	return append(list, calendarGestures()...)
}

func matchesGesture(g gesture, filter string) bool {
	normalize := strings.NewReplacer("option", "⌥", "alt", "⌥", "ctrl", "⌘", "command", "⌘", "cmd", "⌘", "shift", "⇧", " ", "")
	haystack := normalize.Replace(strings.ToLower(g.group + g.action + g.keys))
	for _, token := range strings.Fields(strings.ToLower(filter)) {
		if !strings.Contains(haystack, normalize.Replace(token)) {
			return false
		}
	}
	return true
}

func (a *state) showKeys(title func(string)) {
	title("快捷键与手势")
	ui.TextInput(a.filter).Placeholder("搜索操作或按键，例如聚焦、Alt、Enter").Label("查找快捷键").Style(textField()).Focus()
	sub("⌘ 在其他平台对应 Ctrl，⌥ 对应 Alt，⇧ 对应 Shift。")
	items := gestures()
	ui.Dynamic(func() {
		q := a.filter.Get()
		prev := ""
		for _, g := range items {
			if !matchesGesture(g, q) {
				continue
			}
			if g.group != prev {
				prev = g.group
				ui.Text(prev).Style(s.TextColor(violet), s.FontSize(13), s.FontWeight(s.Semibold), s.MarginTop(7))
			}
			row(func() {
				ui.Text(g.action).Style(s.TextColor(ink), s.FontSize(14))
				spacer()
				ui.Text(g.keys).Style(s.TextColor(body), s.FontSize(13), s.Background(paper), s.Radius(5), s.Padding(4, 8))
			})
		}
		if prev == "" {
			sub("没有匹配的快捷键。")
		}
	})
}
