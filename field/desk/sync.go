package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/Aumnertic/calx/field/desk/internal/calfeed"
)

// SyncLedger persists the remote side of each previous merge. It lives alongside
// the graph so undo, restore and export move data and watermarks together.
type SyncLedger struct {
	Feeds map[string]SyncFeed `json:"feeds,omitempty"`
}
type SyncFeed struct {
	Cursor  int64                 `json:"cursor"`
	Digest  string                `json:"digest,omitempty"`
	Records map[string]SyncRecord `json:"records,omitempty"`
	Edges   []Link                `json:"edges,omitempty"`
}
type SyncRecord struct {
	Calendar  *calProjection      `json:"calendar,omitempty"`
	Overrides []calfeed.Exception `json:"overrides,omitempty"`
	Base      Entry               `json:"base"`
	Updated   int64               `json:"updated,omitempty"`
	Status    string              `json:"status,omitempty"`
}
type syncDialogState struct {
	tab                      string
	message                  string
	plan                     *syncPlan
	page, inspect            int
	conflictsOnly, confirmed bool
	backups                  []syncBackup
	selected                 *syncBackup
	detached                 *Field
	skipped                  int
}

func (a *state) openSync() {
	a.syncUI = syncDialogState{tab: "import", inspect: -1}
	a.open("sync")
	a.update()
}

func (a *state) trySyncDrop(raw []byte) bool {
	if a.modal.Peek() != "sync" {
		// Presence matters even if a marker is null or malformed. Let the
		// archive preview report the error without offering replacement.
		var h struct {
			Format json.RawMessage `json:"format"`
			Cursor json.RawMessage `json:"cursor_ms"`
		}
		if json.Unmarshal(raw, &h) != nil || h.Format == nil && h.Cursor == nil {
			return false
		}
		a.openSync()
	}
	a.previewSync(raw)
	return true
}
func (a *state) previewSync(raw []byte) {
	var meta struct{ Format string }
	if json.Unmarshal(raw, &meta) == nil && meta.Format == syncRecoveryFormat {
		next, info, err := syncVerifyBackup(raw)
		if err != nil {
			a.syncUI = syncDialogState{tab: "import", message: err.Error()}
		} else {
			a.syncUI = syncDialogState{tab: "restore", selected: &info, detached: &next}
		}
		a.update()
		return
	}
	p, err := syncPreview(a.field, raw)
	if err != nil {
		a.syncUI = syncDialogState{tab: "import", message: err.Error()}
		a.update()
		return
	}
	st := syncDialogState{plan: p, tab: "diff", inspect: -1}
	if total, _ := p.conflicts(); total > 0 {
		st.conflictsOnly = true
	}
	a.syncUI = st
	a.update()
}

func (a *state) syncError(err error) {
	a.syncUI.message = err.Error()
	if errors.Is(err, errSyncChanged) || errors.Is(err, errSyncReadback) {
		// Stop the normal on-close flush from overwriting a concurrent edit.
		a.readErr = "存档冲突，已暂停本地保存。请重新打开工作区"
	}
	a.update()
}
func (a *state) installSync(next Field, action string, restore bool) {
	if a.readErr != "" {
		a.syncError(errors.New(a.readErr))
		return
	}
	if a.persist {
		if err := syncPersist(a.field, next, action, a.persistedHash); err != nil {
			a.syncError(err)
			return
		}
	}
	if restore {
		a.versionTransition(next, "恢复工作区")
	} else {
		a.versionTransition(next, "外部导入")
	}
	a.remember()
	a.field = next
	if a.persist {
		a.persistedHash = syncFingerprint(next)
		a.refreshFileMirror(&a.field)
	}
	a.syncUI = syncDialogState{}
	a.dismiss()
	if restore {
		a.reset()
	} else {
		a.refresh()
	}
	a.flash(action + "完成，可撤销")
}
func (a *state) acceptSync() {
	d := &a.syncUI
	if d.plan == nil {
		return
	}
	next, err := d.plan.result(a.field, d.confirmed)
	if err != nil {
		a.syncError(err)
		return
	}
	a.installSync(next, "合并 "+d.plan.Label, false)
}

func (a *state) loadSyncBackups() {
	d := &a.syncUI
	d.backups = nil
	d.message = ""
	d.tab = "history"
	d.selected = nil
	d.detached = nil
	if a.persist {
		var err error
		d.backups, d.skipped, err = syncHistory()
		if err != nil {
			a.syncError(err)
			return
		}
	}
	a.update()
}

func (a *state) syncDialog(title func(string)) {
	title("归档与恢复")
	ui.DynamicOn(func() int { return a.revision.Get() }, func(_ int) {
		d := &a.syncUI
		if d.tab != "diff" && d.tab != "restore" {
			row(func() {
				for _, it := range []struct{ id, name string }{{"import", "导入归档"}, {"feeds", "数据来源"}, {"history", "恢复点"}} {
					choice(it.name, func() bool { return d.tab == it.id }, func() {
						d.tab = it.id
						d.message = ""
						if d.tab == "history" {
							a.loadSyncBackups()
						} else {
							a.update()
						}
					})
				}
			})
		}
		if d.message != "" {
			ui.Text(d.message).Style(s.FontSize(13), s.LineHeight(1.48), s.TextColor(deep), s.Width(s.Fill))
		}
		switch d.tab {
		case "diff":
			a.syncReview()
		case "history":
			a.syncBackups()
		case "restore":
			a.syncRestorePrompt()
		case "feeds":
			a.syncFeeds()
		default:
			sub("拖入 calx 快照、Agent 归档、.md 笔记或 Markdown 文稿包，也可以粘贴 JSON。先看差异再合并。")
			ui.TextArea(a.input).Placeholder("粘贴 JSON 文本…").Label("归档内容").Style(textField(), s.Height(136))
			row(func() {
				spacer()
				button("预览改动", func() { a.previewSync([]byte(a.input.Peek())) }, true).Disabled(func() bool { return strings.TrimSpace(a.input.Get()) == "" })
			})
			sub("本机合并不会写回服务端，也不会上传工作区。请勿在此处粘贴令牌。")
		}
	})
}

func (a *state) syncFeeds() {
	feeds := a.field.Sync.Feeds
	if len(feeds) == 0 {
		sub("尚未确认任何归档。首次拉取 calx 时从游标 0 开始。")
	}
	for _, key := range slices.Sorted(maps.Keys(feeds)) {
		feed := feeds[key]
		side := "游标"
		if strings.HasPrefix(key, "agent/") {
			side = "序号"
		}
		text := fmt.Sprint(feed.Cursor)
		row(func() {
			sub(fmt.Sprintf("%s · %d 条 · %s %s", key, len(feed.Records), side, text))
			spacer()
			button("复制"+side, func() { ui.Current().WriteClipboard(text); a.syncUI.message = "已请求复制" + side; a.update() }, false)
		})
		if strings.HasPrefix(key, "cal/") {
			pending := 0
			for _, record := range feed.Records {
				if record.Calendar == nil && (record.Base.Kind == "event" || record.Base.Kind == "todo") {
					pending++
				}
			}
			if pending != 0 {
				sub(fmt.Sprintf("%d 条旧记录可补全日历信息。使用相同来源从游标 0 重新导出后，在这里导入。", pending))
			}
		}
	}
	sub("calx 使用只读 cal-pull 工具。选择同一个来源名，使用上次确认的游标增量导出。Agent 的同一来源从序号 1 起连续递增。")
	sub("待确认的关联不会计入活动统计。已取消、归档、忽略和未确认的 calx 条目保留在工作区，按暂停展示。")
}

func (a *state) syncBackups() {
	d := &a.syncUI
	row(func() {
		sub(fmt.Sprintf("合并或恢复前会保留副本，最多保留 %d 份。", syncRetention))
		spacer()
		button("立即备份", func() {
			if err := syncBackupField(a.field, "手动备份"); err != nil {
				a.syncError(err)
				return
			}
			syncTrimBackups()
			a.loadSyncBackups()
			d.message = "已保存并校验恢复点"
			a.update()
		}, false).Disabled(!a.persist || a.readErr != "")
	})
	if d.skipped > 0 {
		sub(fmt.Sprintf("已跳过 %d 个不可读或校验失败的文件。", d.skipped))
	}
	if len(d.backups) == 0 {
		sub("还没有可恢复的副本。")
	}
	for _, b := range d.backups {
		row(func() {
			sub(b.At.Local().Format("01-02 15:04:05") + "   " + b.Label)
			spacer()
			button("查看副本", func() { d.selected = &b; d.tab = "restore"; d.message = ""; a.update() }, false)
		})
	}
}
func (a *state) syncRestorePrompt() {
	b := a.syncUI.selected
	if b == nil {
		return
	}
	read := func() (Field, error) {
		if a.syncUI.detached != nil {
			return a.syncUI.detached.clone(), nil
		}
		return syncRecover(*b)
	}
	sub(b.At.Local().Format("2006-01-02 15:04:05") + " · " + b.Label)
	sub(fmt.Sprintf("当前工作区有 %d 个条目和 %d 篇手记。这个副本有 %d 个条目和 %d 篇手记。恢复后，集合、关系和归档游标也会一起回退。", len(a.field.Board.Entries), len(a.field.Board.Periods), b.Entries, b.Notes))
	sub("恢复前会先保存当前工作区，可以反向恢复。")
	row(func() {
		button("返回", a.loadSyncBackups, false)
		button("复制副本", func() {
			f, err := read()
			if err != nil {
				a.syncError(err)
				return
			}
			raw, _ := json.Marshal(f)
			ui.Current().WriteClipboard(string(raw))
			a.syncUI.message = "已请求复制工作区 JSON"
			a.update()
		}, false)
		spacer()
		button("确认恢复", func() {
			f, err := read()
			if err != nil {
				a.syncError(err)
				return
			}
			a.installSync(f, "恢复工作区", true)
		}, true).Disabled(a.readErr != "")
	})
}

func (a *state) syncReview() {
	d := &a.syncUI
	p := d.plan
	if p == nil {
		return
	}
	conflicts, left := p.conflicts()
	label := p.Label
	if p.HasCursor {
		unit := "游标"
		if p.Origin == "agent" {
			unit = "序号"
		}
		before := a.field.Sync.Feeds[p.FeedKey].Cursor
		if before != p.Feed.Cursor {
			label += fmt.Sprintf(" · %s %d → %d", unit, before, p.Feed.Cursor)
		} else {
			label += fmt.Sprintf(" · %s %d", unit, p.Feed.Cursor)
		}
	}
	if a.field.Source == "示例数据" && len(p.Change) > 0 {
		label += " · 将保留原有示例"
	}
	sub(label)
	if p.calendarUpgrades != 0 {
		sub(fmt.Sprintf("可补全 %d 条旧记录的日历信息。原有文字和本地调整按字段合并。", p.calendarUpgrades))
	}
	if !p.HasCursor && len(p.Change) == 0 {
		sub("已是最新，没有需要合并的变动。")
		button("返回归档", a.openSync, false)
		return
	}
	sub(fmt.Sprintf("新增 %d 条 · 修改 %d 条 · 共 %d 项改动 · %d 处冲突待决定", p.NewCount, p.UpdatedCount, len(p.Change), left))
	if p.Origin == "agent" {
		sub("新关联将进入待确认状态，审核后才计入活动流。")
	}
	if p.NeedsAttestation {
		msg := "确认这是全量快照，或起点与本地游标一致"
		if d.confirmed {
			msg = "✓ " + msg
		}
		sub("裸快照没有导出起点，若中间缺页请先重新导出。")
		choice(msg, func() bool { return d.confirmed }, func() { d.confirmed = !d.confirmed; a.update() })
	}
	if conflicts > 0 {
		row(func() {
			choice("所有改动", func() bool { return !d.conflictsOnly }, func() { d.conflictsOnly = false; d.page = 0; d.inspect = -1; a.update() })
			choice(fmt.Sprintf("冲突 %d", conflicts), func() bool { return d.conflictsOnly }, func() { d.conflictsOnly = true; d.page = 0; d.inspect = -1; a.update() })
			if left > 0 {
				spacer()
				button("下一处冲突", func() { d.nextConflict(); a.update() }, false)
			}
		})
	}
	indices := d.indices()
	const perPage = 4
	if d.inspect >= 0 && d.inspect < len(p.Change) {
		a.syncCompare(d.inspect)
	} else if len(indices) > 0 {
		d.page = min(d.page, (len(indices)-1)/perPage)
		for _, index := range indices[d.page*perPage : min(len(indices), (d.page+1)*perPage)] {
			c := p.Change[index]
			label := c.Kind
			if c.Conflict {
				label = map[mergeDecision]string{undecided: "待决定", takeLocal: "留本地", takeRemote: "用归档"}[c.Decision]
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Padding(9), s.Background(paper), s.Radius(9), s.Hover(s.Background(whiteTint(violet, .14)))).OnClick(func() { d.inspect = index; a.update() }).Children(func() {
				color := gray
				if c.Conflict && c.Decision == undecided {
					color = deep
				}
				ui.Text(label).Style(s.FontSize(12.5), s.TextColor(color))
				ui.Text(c.Target+"  ·  "+c.Label).Style(s.FontSize(13.5), s.TextColor(ink), s.Grow(1), s.Shrink(1), s.MaxLines(1))
				ui.Text("查看  ›").Style(s.FontSize(12.5), s.TextColor(body))
			})
		}
		if len(indices) > perPage {
			row(func() {
				button("上一页", func() { d.page--; a.update() }, false).Disabled(d.page == 0)
				spacer()
				sub(fmt.Sprintf("%d / %d", d.page+1, (len(indices)+perPage-1)/perPage))
				spacer()
				button("下一页", func() { d.page++; a.update() }, false).Disabled((d.page+1)*perPage >= len(indices))
			})
		}
	}
	if d.inspect < 0 {
		row(func() {
			button("取消合并", a.dismiss, false)
			spacer()
			button("保存副本并合并", a.acceptSync, true).Disabled(left > 0 || p.NeedsAttestation && !d.confirmed || a.readErr != "")
		})
	}
}

func (d *syncDialogState) indices() []int {
	var list []int
	for i, c := range d.plan.Change {
		if !d.conflictsOnly || c.Conflict {
			list = append(list, i)
		}
	}
	return list
}
func (d *syncDialogState) nextConflict() {
	cur := d.inspect
	n := len(d.plan.Change)
	for i := 1; i <= n; i++ {
		k := (cur + i) % n
		c := d.plan.Change[k]
		if c.Conflict && c.Decision == undecided {
			d.inspect = k
			return
		}
	}
	d.inspect = -1
}
func (a *state) syncCompare(i int) {
	d := &a.syncUI
	c := &d.plan.Change[i]
	sub(c.Target + " · " + c.Label)
	content := func(t, v string) {
		ui.Column().Style(s.Background(paper), s.Width(s.Fill), s.Padding(11), s.Gap(6), s.Radius(9)).Children(func() {
			ui.Text(t).Style(s.FontSize(12), s.TextColor(gray))
			ui.Text(cmp.Or(v, "（空）")).Style(s.FontSize(13), s.Width(s.Fill), s.TextColor(ink), s.LineHeight(1.5))
		})
	}
	if c.Conflict && c.Base != "" {
		content("共同版本", c.Base)
	}
	if c.Kind != "新增" && c.Kind != "建议" && c.Kind != "关联" {
		content("当前工作区", c.Before)
	}
	content("归档版本", c.After)
	row(func() {
		button("返回差异", func() { d.inspect = -1; a.update() }, false)
		spacer()
		if c.Conflict {
			button("保留本地", func() { c.Decision = takeLocal; d.nextConflict(); a.update() }, c.Decision == takeLocal)
			button("采用归档", func() { c.Decision = takeRemote; d.nextConflict(); a.update() }, c.Decision == takeRemote)
		}
	})
}
