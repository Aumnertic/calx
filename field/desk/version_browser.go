package main

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
)

type versionBrowser struct {
	a                      *state
	target                 versionTarget
	catalog                *versionCatalog
	key                    string
	index                  int
	prior                  versionPoint
	live                   versionDocument
	exists                 bool
	conflict               error
	patches                []versionPatch
	selected               map[int]bool
	changes                *ui.Signal[int]
	notice, query, confirm *ui.Signal[string]
	selection              *ui.Signal[int]
	full                   *ui.Signal[bool]
	backups                bool
	listOnly               bool
	undo                   *versionDocument
	close                  func()
}

func (a *state) newVersionBrowser(target versionTarget, close func()) *versionBrowser {
	b := &versionBrowser{a: a, target: target, key: target.key, index: -1, close: close,
		changes: ui.NewSignal(0), selection: ui.NewSignal(0), notice: ui.NewSignal(""), query: ui.NewSignal(""),
		confirm: ui.NewSignal(""), full: ui.NewSignal(false)}
	b.refresh()
	return b
}

func (b *versionBrowser) refresh() {
	b.catalog = b.a.loadVersionCatalog(b.target.key, b.backups)
	if b.target.key == "" && len(b.catalog.points[b.key]) == 0 {
		b.key = ""
	}
	b.selectSubject(b.key)
}

func (b *versionBrowser) selectSubject(key string) {
	b.key = key
	b.prior = versionPoint{}
	b.live, b.exists, b.conflict = b.target.current(b.a, key)
	b.index = -1
	b.listOnly = key != "" && b.target.key == ""
	for i, p := range b.catalog.points[key] {
		if b.index < 0 {
			b.index = i
		}
		if p.Doc != b.live {
			b.index = i
			break
		}
	}
	b.updateComparison()
}

func (b *versionBrowser) updateComparison() {
	b.patches = nil
	b.selected = map[int]bool{}
	b.selection.Set(0)
	b.notice.Set("")
	points := b.catalog.points[b.key]
	if b.index >= 0 && b.index < len(points) {
		b.prior = points[b.index]
		b.patches = diffVersion(b.live, b.prior.Doc)
	}
	b.full.Set(len(b.patches) == 0 || b.conflict != nil)
	b.changes.Set(b.changes.Peek() + 1)
}

func (b *versionBrowser) toggle(i int) {
	if b.selected[i] {
		delete(b.selected, i)
	} else {
		b.selected[i] = true
	}
	b.selection.Set(len(b.selected))
}

func (b *versionBrowser) canRestore() bool {
	if b.conflict != nil || len(b.selected) == 0 {
		return false
	}
	for i := range b.selected {
		if !b.target.allowed(b.live, b.patches[i].key) {
			return false
		}
	}
	return true
}

func (b *versionBrowser) missing() bool {
	return b.live.entryID() != "" && (!b.exists || b.live.Archived)
}

func (b *versionBrowser) copy(selected bool) {
	text := b.prior.Doc.markdown()
	if selected {
		text = copyVersionParts(b.patches, b.selected)
		if text == "" {
			b.notice.Set("所选历史片段为空")
			return
		}
	}
	ui.Current().WriteClipboardThen(text, func(err error) {
		if err != nil {
			b.notice.Set("复制失败，请检查剪贴板权限")
			return
		}
		b.notice.Set("已复制所选历史内容")
	})
}

func (b *versionBrowser) restore() {
	b.confirm.Set("")
	if !b.canRestore() {
		return
	}
	next, err := restoreVersionParts(b.live, b.patches, b.selected)
	if err == nil {
		err = b.target.install(b.a, b.live, next)
	}
	if err != nil {
		b.notice.Set(err.Error())
		return
	}
	if b.target.standalone() {
		return
	}
	previous := b.live
	b.undo = &previous
	b.live = next
	b.updateComparison()
	b.notice.Set("已放入草稿，尚未保存")
}

func (b *versionBrowser) undoRestore() {
	if b.undo == nil {
		return
	}
	if err := b.target.install(b.a, b.live, *b.undo); err != nil {
		b.notice.Set(err.Error())
		return
	}
	b.live = *b.undo
	b.undo = nil
	delete(b.a.versions.recovered, b.key)
	b.updateComparison()
	b.notice.Set("已还原编辑前的草稿")
}

func (b *versionBrowser) asCopy() {
	if !b.target.standalone() {
		return
	}
	a := b.a
	a.newEntry()
	a.input.Set(b.prior.Doc.title() + " · 历史副本")
	a.body.Set(b.prior.Doc.markdown())
	a.dirty = true
	a.beginProse()
}

func (b *versionBrowser) caption() string {
	if msg := b.notice.Get(); msg != "" {
		return msg
	}
	if b.catalog.warning != "" {
		return b.catalog.warning
	}
	if issue := b.a.versions.warning.Get(); issue != "" {
		return issue
	}
	if b.conflict != nil {
		return b.conflict.Error()
	}
	if b.catalog.skipped > 0 {
		return fmt.Sprintf("已跳过 %d 份无法验证的记录", b.catalog.skipped)
	}
	if !b.a.versions.pref.Enabled {
		return "自动记录已关闭。可查看以前的版本，或按需载入已有恢复点。"
	}
	return "仅保存在本机。恢复只更改草稿，保存后才会更新正式内容。"
}

func (b *versionBrowser) identity(key string) string {
	if current, ok := versionAt(&b.a.field, key); ok {
		return current.title()
	}
	if pts := b.catalog.points[key]; len(pts) > 0 {
		return pts[0].Doc.title() + " · 已移除"
	}
	return cmp.Or(b.live.title(), key)
}

func (b *versionBrowser) chooseAll() {
	b.selected = map[int]bool{}
	for i, patch := range b.patches {
		if b.target.allowed(b.live, patch.key) {
			b.selected[i] = true
		}
	}
	b.selection.Set(len(b.selected))
}

func (b *versionBrowser) timelineIDs() []int {
	ids := make([]int, len(b.catalog.points[b.key]))
	for i := range ids {
		ids[i] = i
	}
	return ids
}

func (b *versionBrowser) manage(action string) {
	v := &b.a.versions
	b.confirm.Set("")
	if action == "clear" {
		if err := withWorkspaceLock(func() error { return v.trim(true) }); err != nil {
			b.notice.Set(err.Error())
			return
		}
		b.refresh()
		b.notice.Set("已清理本机版本，工作区和恢复点保持不变")
		return
	}
	for _, choice := range versionCapacities {
		if choice.name == action {
			if err := b.a.saveVersionPreference(v.pref.Enabled, choice.bytes); err != nil {
				b.notice.Set(err.Error())
				return
			}
			b.refresh()
			b.notice.Set("容量已更新")
			return
		}
	}
}

var versionCapacities = []struct {
	name  string
	bytes int
}{
	{"256 KiB", 256 * 1024}, {"1 MiB", 1024 * 1024}, {"4 MiB", 4 * 1024 * 1024}, {"16 MiB", 16 * 1024 * 1024},
}

func versionCapacityName(bytes int) string {
	if i := slices.IndexFunc(versionCapacities, func(c struct {
		name  string
		bytes int
	}) bool {
		return c.bytes == bytes
	}); i >= 0 {
		return versionCapacities[i].name
	}
	return versionBytes(bytes)
}
