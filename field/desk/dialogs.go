package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *state) cancelModal() {
	mode := a.modal.Peek()
	if mode == "file" && a.sourceFile != nil {
		a.dirty = a.sourceFile.dirty()
	}
	if mode == "discard" {
		a.modal.Set(a.editing)
		return
	}
	if (mode == "textEntry" || mode == "templates") && a.textEdit != nil {
		a.dirty = a.textEdit.dirty()
	}
	if a.dirty {
		a.editing = mode
		a.modal.Set("discard")
		return
	}
	a.dismiss()
}
func (a *state) dismiss() {
	a.calendarReturnToField()
	a.finishLocalDraft()
	if a.localDraftMode() == "file" || a.textEdit != nil && a.textEdit.fileOrigin != nil {
		a.sourceFile = nil
	}
	if a.leaveText() || a.returnToAgenda() {
		return
	}
	clear(a.versions.recovered)
	a.modal.Set("")
	a.holding = false
	a.dirty = false
	a.area.Focus()
	a.hover = hit{}
	a.repaint()
}
func (a *state) open(which string) {
	if a.relation != nil {
		a.relation.leave()
	}
	a.stopInput()
	a.dirty = false
	a.formError.Set("")

	a.menu = hit{}
	a.input.Set("")
	a.body.Set("")
	a.filter.Set("")
	a.progress.Set("")
	a.next.Set("")
	a.group.Set("study")
	a.when.Set(time.Now().Format("2006-01-02 15:04"))
	switch which {
	case "week":
		j := a.field.Board.Periods[a.period().key()]
		a.input.Set(j.Outlook)
		a.body.Set(j.Reflection)
	case "prepareEntry":
		a.resetReminder(a.field.entry(a.editID))
		if e := a.field.entry(a.editID); e != nil {
			a.input.Set(e.Title)
			a.when.Set(strings.Replace(e.At, "T", " ", 1))
			a.body.Set(e.Note)
			a.group.Set(e.Group)
			a.kind.Set(e.Kind)
			a.next.Set(e.Next)
			a.progress.Set(e.Progress)
		}
	case "collection":
		a.input.Set(a.draft.Title)
		a.body.Set(a.draft.Query.Match)
		a.startCollectionCanvas()
	}
	if which != "prepareEntry" {
		a.modal.Set(which)
	}
}
func (a *state) newEntry() {
	a.linkedActivity = ""
	a.work.createIn = ""
	a.kind.Set("idea")
	a.editID = ""
	a.open("prepareEntry")
}
func (a *state) prepareExisting(id string) {
	a.linkedActivity = ""
	if a.field.entry(id) != nil {
		a.editID = id
		a.open("prepareEntry")
	}
}
func (a *state) touch()   { a.dirty = true }
func (a *state) update()  { a.revision.Set(a.revision.Peek() + 1) }
func (a *state) changed() { a.touch(); a.update() }
func (a *state) saveEntry() {
	t := strings.TrimSpace(a.input.Peek())
	if t == "" {
		return
	}
	if !a.validEntryDate() || !a.reminder.valid() {
		return
	}
	next := a.field.clone()
	e := next.entry(a.editID)
	if e == nil {
		at := time.Now()
		next.Board.Entries = append(next.Board.Entries, Entry{ID: fmt.Sprintf("e%d", at.UnixNano()), Kind: a.kind.Peek(), At: at.Format("2006-01-02T15:04")})
		e = &next.Board.Entries[len(next.Board.Entries)-1]
	}
	if a.editID == "" || a.input.Peek() != e.Title {
		e.Title = t
	}
	e.Note = a.body.Peek()
	e.Next = a.next.Peek()
	a.reminder.apply(e)
	if (e.Kind == "activity" || e.Kind == "event") && (a.editID == "" || a.when.Peek() != strings.Replace(e.At, "T", " ", 1)) {
		e.At = strings.Replace(strings.TrimSpace(a.when.Peek()), " ", "T", 1)
	}
	if a.editID == "" && a.linkedActivity != "" && e.Kind == "activity" {
		next.link(e.ID, a.linkedActivity, "progress")
	}
	if a.editID == "" && !a.attachProseLinks(&next, e.ID) {
		return
	}
	if e.Kind == "track" {
		e.Group = a.group.Peek()
		e.Progress = a.progress.Peek()
	}
	if a.editID == "" && a.work.createIn != "" {
		if c := next.collection(a.work.createIn); c != nil && !next.accepts(c.Query, *e, a.v.Week, a.today) {
			c.Query.Include = append(c.Query.Include, e.ID)
		}
	}
	if !a.publishForm(next) {
		return
	}
	a.work.createIn = ""
	writing := a.textEdit != nil && a.textEdit.prose != nil
	if writing {
		a.work.lastWritten = e.ID
	}
	a.dismiss()
	if (!writing || a.linkedActivity != "" && a.editID == "") && a.modal.Peek() == "" {
		a.preview(e.ID)
	}
	a.flash("条目已保存")
}
func (a *state) saveWeek() {
	next := a.field.clone()
	next.Board.Periods[a.period().key()] = Journal{Outlook: a.input.Peek(), Reflection: a.body.Peek()}
	if !a.publishForm(next) {
		return
	}
	a.dismiss()
	a.flash(a.period().name + "手记已保存")
}
func (a *state) reviewText() string {
	text := a.body.Peek()
	for _, id := range a.field.Tray {
		if e := a.field.entry(id); e != nil && !strings.Contains(text, e.Title) {
			if text != "" {
				text += "\n"
			}
			text += "· " + e.Title
		}
	}
	return text
}
func (a *state) collectionForm(id string) {
	a.edited = id
	if c := a.field.collection(id); c != nil {
		a.draft = *c
		a.draft.Query.Include = slices.Clone(c.Query.Include)
		a.draft.Query.Exclude = slices.Clone(c.Query.Exclude)
		a.draft.Query.Order = slices.Clone(c.Query.Order)
		a.draftHome = a.field.card("field", id) != nil
		a.draftWeek = a.field.card("week", id) != nil
	} else {
		a.draft = Collection{Query: Query{Kind: "track"}, Projection: "简洁", Sort: "默认顺序"}
		a.draftHome = true
		a.draftWeek = a.v.Page == "week"
	}
	a.open("collection")
}
func (a *state) customize(id string) {
	if card := a.field.card(a.v.Page, id); card != nil {
		a.edited = id
		a.draft = Collection{ID: id, Projection: card.Projection, Sort: card.Sort}
		a.open("card")
	}
}
func (a *state) saveCollection() {
	if !a.checkQueryDraft() || a.collectionIssue(a.input.Peek(), a.edited) != "" {
		return
	}
	title := strings.TrimSpace(a.input.Peek())
	if title == "" {
		return
	}
	next := a.field.clone()
	c := a.draft
	c.Title = title
	c.Query.Match = strings.TrimSpace(a.body.Peek())
	prev := next.collection(a.edited)
	if prev == nil || prev.Query.Kind != c.Query.Kind {
		c.Icon = kindIcons[c.Query.Kind]
		c.Tone = kindTones[c.Query.Kind]
	}
	if prev != nil {
		*prev = c
	} else {
		c.ID = fmt.Sprintf("c%d", time.Now().UnixNano())
		next.Collections = append(next.Collections, c)
	}
	next.setCard("field", c.ID, a.draftHome)
	next.setCard("week", c.ID, a.draftWeek)
	if !a.publishForm(next) {
		return
	}
	a.dismiss()
	if prev == nil {
		a.visit("collection", c.ID)
	}
	a.flash("已保存集合「" + title + "」")
}
func (a *state) saveCard() {
	next := a.field.clone()
	if c := next.card(a.v.Page, a.edited); c != nil {
		c.Projection = a.draft.Projection
		c.Sort = a.draft.Sort
		if !a.publishForm(next) {
			return
		}
	}
	a.dismiss()
	a.flash("只更新了当前视图的卡片")
}
func button(name string, action func(), primary bool) ui.Element {
	fg, bg := body, border
	if primary {
		fg, bg = onAccent, violet
	}
	return ui.Button(name).Style(s.Background(bg), s.TextColor(fg), s.BorderWidth(0), s.Radius(9), s.Padding(9, 14), s.FontSize(13), s.FontWeight(s.Medium), s.Hover(s.Background(bg.Mix(ink, .07)))).OnClick(action)
}
func row(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Wrap(true), s.Align(s.Center)).Children(fn)
}
func sub(t string) { ui.Text(t).Style(s.FontSize(13), s.TextColor(body), s.LineHeight(1.55)) }
func spacer()      { ui.Box().Style(s.Grow(1)) }
func choice(text string, yes func() bool, action func()) {
	ui.Button(text).Style(s.FontSize(13), s.Padding(8, 11), s.Radius(9), s.BorderWidth(0), s.Dynamic(func() s.Attr {
		if yes() {
			return s.Of(s.TextColor(deep), s.Background(whiteTint(violet, .14)))
		}
		return s.Of(s.TextColor(body), s.Background(paper))
	}), s.Hover(s.Background(whiteTint(violet, .17)))).OnClick(action)
}
func (a *state) picks(options []string, labels map[string]string, value *string) {
	row(func() {
		for _, key := range options {
			label := cmp.Or(labels[key], key, "跟随集合")
			choice(label, func() bool { a.revision.Get(); return *value == key }, func() {
				*value = key
				if value == &a.draft.Query.Kind && key != "track" {
					a.draft.Query.Group = ""
				}
				a.changed()
			})
		}
	})
}
func textField() s.Attr {
	return s.Of(s.Width(s.Fill), s.FontSize(14), s.Padding(10), s.Background(paper), s.TextColor(ink), s.BorderColor(border), s.Focused(s.BorderColor(violet)), s.Radius(9))
}
func (a *state) dialog() {
	mode := a.modal.Peek()
	switch mode {
	case "files":
		a.fileBrowserPage()
		return
	case "file":
		a.fileEditorPage()
		return
	case "filePack":
		a.filePackPage()
		return
	}
	if mode == "themeEdit" {
		a.themeEditorPage()
		return
	}
	if mode == "outline" {
		a.outlinePage()
		return
	}
	if mode == "capture" || mode == "discard" && a.editing == "capture" {
		a.captureLinePage(mode == "discard")
		return
	}
	// Save also works after moving focus from a text field to the
	// preview, a type tab, or a formatting control.
	var save func()
	switch mode {
	case "week":
		save = a.saveWeek
	case "collection":
		save = a.collectionEdit.save
	case "card":
		save = a.saveCard
	case "textEntry", "templates":
		save = func() { a.applyText(false) }
	}
	if save != nil {
		ui.Shortcut(ui.Super, ui.KeyS, save)
		ui.Shortcut(ui.Ctrl, ui.KeyS, save)
	}
	if mode == "collection" {
		a.collectionEdit.pageView()
		return
	}
	if mode == "directions" {
		a.directionsPage()
		return
	}
	if mode == "manuscript" {
		a.manuscriptPage()
		return
	}
	if mode == "versionHistory" {
		a.versionPage()
		return
	}
	if mode == "draftBox" {
		a.draftBoxPage()
		return
	}
	if mode == "schedule" {
		a.schedulePage()
		return
	}
	if mode == "agenda" {
		a.agendaPage()
		return
	}
	if mode == "review" {
		a.reviewPage()
		return
	}
	if mode == "periodReview" {
		a.periodReviewPage()
		return
	}
	if mode == "week" {
		a.journalPage()
		return
	}
	if mode == "settings" {
		a.settingsPage()
		return
	}
	if mode == "textEntry" || mode == "templates" {
		a.textPage()
		return
	}
	if mode == "desk" {
		a.deskPage()
		return
	}
	width := s.Dynamic(func() s.Attr {
		v := ui.Current().Size().Get()
		return s.Of(s.Width(s.Length(min(533, max(260, v.Width-24)))), s.MaxHeight(s.Length(v.Height-28)))
	})
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(black.Alpha(.57)), s.Align(s.Center), s.Justify(s.Center)).OnFileDrop(a.drop).Children(func() {
		ui.ScrollView().Style(width, s.Padding(23), s.Radius(14), s.Gap(13), s.Background(white), s.Shadow(s.BoxShadow{Y: 14, Blur: 52, Color: black.Alpha(.3)})).Children(func() {
			title := func(t string) {
				row(func() {
					ui.Text(t).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(ink), s.Grow(1))
					button("关闭", a.cancelModal, false)
				})
			}
			ui.Dynamic(func() {
				if e := a.formError.Get(); e != "" {
					ui.Text(e).Style(s.TextColor(colors["orange"]), s.Width(s.Fill), s.FontSize(13))
				}
			})
			switch mode {
			case "export":
				a.exportSettings(title)
			case "keys":
				a.showKeys(title)
			case "sync":
				a.syncDialog(title)
			case "deleteCollection":
				a.deleteCollectionDialog(title)
			case "card":
				c := a.field.collection(a.edited)
				if c == nil {
					return
				}
				title(c.Title + " · 卡片显示")
				sub("仅在当前视图生效。选择「跟随集合」可以恢复默认。")
				sub("显示字段")
				a.picks(append([]string{""}, projections...), nil, &a.draft.Projection)
				sub("排序")
				a.picks(append([]string{""}, ordering...), nil, &a.draft.Sort)
				row(func() { spacer(); button("应用到这张卡", a.saveCard, true) })
			case "discard":
				title("放弃未保存的改动？")
				row(func() { button("放弃", a.dismiss, false); spacer(); button("继续编辑", a.cancelModal, true) })
			case "clear", "import":
				title("替换本地工作区？")
				if mode == "clear" {
					sub("保留预设集合，从空白内容开始。")
				} else {
					sub(fmt.Sprintf("导入 %d 个条目和 %d 个集合。", len(a.pending.Board.Entries), len(a.pending.Collections)))
				}
				sub("替换前会创建本地恢复点，也可在本次会话内撤销。")
				row(func() {
					button("取消", a.dismiss, false)
					spacer()
					button("确认替换", func() {
						next := empty()
						if mode != "clear" {
							next = *a.pending
						}
						if a.persist {
							if err := syncPersist(a.field, next, "替换工作区", a.persistedHash); err != nil {
								a.dismiss()
								a.flash(err.Error())
								return
							}
							a.persistedHash = syncFingerprint(next)
						}
						a.versionTransition(next, "替换工作区")
						a.remember()
						a.field = next
						a.dismiss()
						a.reset()
						a.commit()
					}, true)
				})
			case "help":
				title("calx   ·   操作与备份")
				sub(a.field.Source + " · 仅保存在当前设备，跨设备请用工作区备份。")
				if a.field.Source == "示例数据" {
					button("使用入门示例", func() { next := personal(); a.pending = &next; a.open("import") }, false)
				}
				row(func() {
					button("归档与恢复", a.openSync, false)
					button("书桌", func() { a.dismiss(); a.openDesk(nil) }, false)
					button("快捷键与手势", func() { a.open("keys") }, false)
				})
				sub("点集合或内容卡片向右展开，点卡片右侧图标预览。按住 Option / Alt 点击条目可进入聚焦，按 P 固定当前条目，Esc 回到原处。")
				sub("拖动集合卡片交换位置，拖动画布空白处平移。按住 ⌘ 多选，Shift 连选。拖到暂存或另一个集合时保留原有归属。")
				sub("直接输入搜索，输入 > 打开命令面板\n⌘ N  新建条目　 ⇧ ⌘ N  新建集合　 ⌘ ↵  书桌\nF  聚焦　 L  建立关联　 T  暂存　 0  回原野\n⌘ Z  撤销　 ⇧ ⌘ Z  重做　 Backspace  返回")
				sub("支持拖入工作区或 calx Board 的 JSON 备份。导入前会请你确认。")
				row(func() {
					button("复制工作区 JSON", func() {
						raw, _ := json.MarshalIndent(a.field, "", "  ")
						ui.Current().WriteClipboard(string(raw))
						a.dismiss()
						a.flash("已请求复制本地备份")
					}, true)
					button("空白工作区", func() { a.open("clear") }, false)
				})
			}
		})
	})
}

func (a *state) validEntryDate() bool {
	if a.kind.Peek() != "activity" && a.kind.Peek() != "event" {
		return true
	}
	t := strings.TrimSpace(a.when.Peek())
	for _, layout := range []string{dateFormat, "2006-01-02 15:04", "2006-01-02 15:04:05", time.RFC3339Nano} {
		if _, err := time.ParseInLocation(layout, strings.Replace(t, " ", "T", 1), time.Local); err == nil {
			return true
		}
		if _, err := time.ParseInLocation(layout, t, time.Local); err == nil {
			return true
		}
	}
	return false
}
