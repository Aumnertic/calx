package main

// This fictional starter workspace is used only on first launch or explicit reset.
// Existing workspaces are loaded from their saved data.
func personal() Field {
	f := empty()
	add := func(id, k, title, note, group string) {
		f.Board.Entries = append(f.Board.Entries, Entry{ID: id, Kind: k, Title: title, Note: note, At: "2026-12-26", Source: "入门示例", Group: group})
	}
	add("mini", "track", "Mini-KV", "做一个小型键值存储，给图书条目建索引。", "study")
	add("os", "track", "OS101", "用小实验观察文件读写和缓存。", "study")
	add("course", "track", "LAB 12-345", "跟着课程设计书目表和借阅记录。", "study")
	add("rust", "track", "Rust", "用迭代器统计每类图书的数量。", "study")
	add("eng", "track", "英语", "听一段图书馆的英文导览，整理常用表达。", "study")
	add("indexer", "track", "开源索引库", "为示例索引库添加搜索用例。", "oss")
	add("catalog", "track", "开放书目", "为开放书目补齐分类标签。", "oss")
	add("guide", "track", "文档共写营", "和志愿者一起校对新手指南。", "oss")
	add("commons", "track", "开源导览", "收集开源工具的使用示例。", "oss")
	add("cal", "track", "calx", "按周观察主线、目标、活动和想法。", "project")
	add("blog", "track", "Blog", "持续写作，积累文章和选题。", "project")
	add("exchange", "track", "社区换书市集", "在社区图书馆设置换书摊位，收集参与者推荐的旧书。", "project")
	add("sketch", "track", "水彩练习", "备好画材后继续课程里的调色练习。", "study")
	f.entry("sketch").Status = "paused"
	f.entry("exchange").Review = "2026-12-28"
	add("direction", "goal", "按周回顾，给下一周定方向", "计划作为参考，每天怎么安排可以灵活调整。", "")
	add("restart", "goal", "办好第一次换书会", "让每位参与者都能带走一本想读的书。", "")
	add("exchange-list", "todo", "整理换书清单", "把书名和作者抄到分类卡上。", "")
	add("exchange-room", "todo", "核对场地预约", "请图书馆确认场地和桌椅数量。", "")
	add("views", "idea", "把同类书目收进动态集合", "同一组条目在不同视图选择不同的字段和排序。", "")
	add("focus", "idea", "在探索中固定想对照的条目", "每次聚焦显示一跳关联，沿途固定的资料一直在手边。", "")
	add("agent", "idea", "由 Agent 整理活动记录", "让 Agent 收集与归档，浏览、取舍和决定下一步留给自己。", "")
	add("review-lines", "activity", "整理读书笔记和活动清单", "把读书笔记按主题归类，给换书活动列了一份清单。", "")
	add("review-goals", "activity", "写下本周回顾", "记录本周收集到的书目，列出还缺的材料。", "")
	add("review-ui", "activity", "试用 calx 的关联视图", "单击卡片展开，点侧栏图标预览，组合键聚焦。集合可以保存和复用。", "")
	for _, l := range []Link{
		{From: "mini", To: "rust", Rel: "related"}, {From: "mini", To: "course", Rel: "related"},
		{From: "catalog", To: "commons", Rel: "related"}, {From: "guide", To: "commons", Rel: "related"},
		{From: "exchange-list", To: "exchange", Rel: "part"}, {From: "exchange-room", To: "exchange", Rel: "part"},
		{From: "exchange", To: "restart", Rel: "supports"}, {From: "restart", To: "direction", Rel: "related"},
		{From: "views", To: "cal", Rel: "part"}, {From: "focus", To: "cal", Rel: "part"},
		{From: "agent", To: "cal", Rel: "related"}, {From: "agent", To: "direction", Rel: "supports"},
		{From: "review-lines", To: "direction", Rel: "progress"}, {From: "review-goals", To: "direction", Rel: "progress"},
		{From: "review-ui", To: "cal", Rel: "progress"}, {From: "review-ui", To: "focus", Rel: "related"}, {From: "review-ui", To: "views", Rel: "related"},
	} {
		f.Board.Links = append(f.Board.Links, l)
	}
	f.Board.Periods["week/2026-12-28"] = Journal{Outlook: "为社区换书市集准备书目标签，向图书馆确认桌椅数量。"}
	f.Source = "本地工作区"
	return f
}
