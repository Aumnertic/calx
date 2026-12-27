package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

type templateVariant struct {
	id, name string
	doc      *textBuffer
}

type templateLibrary struct {
	app                  *state
	owner                *textSession
	groups               map[string][]*templateVariant
	original             map[string]TemplateSet
	preferred            map[string]string
	revision             *ui.Signal[int]
	panel, name, warning *ui.Signal[string]
}

func (a *state) newTemplateEditor(kind string) *textSession {
	ts := newTextSession(kind, true)
	lib := &templateLibrary{
		owner: ts, app: a, groups: map[string][]*templateVariant{},
		preferred: map[string]string{}, original: map[string]TemplateSet{},
		revision: ui.NewSignal(0), panel: ui.NewSignal(""), name: ui.NewSignal(""), warning: ui.NewSignal(""),
	}
	ts.library = lib
	for _, k := range kinds {
		set := a.field.TemplateSets[k]
		set.Items = slices.Clone(set.Items)
		lib.original[k] = set
		lib.hydrate(k, set, set.Default)
	}
	return ts
}

func (l *templateLibrary) hydrate(kind string, set TemplateSet, active string) {
	base := l.app.field.baseTemplate(kind)
	root := &templateVariant{name: "基础模板", doc: l.app.textBuffer(base, base, -1)}
	l.groups[kind] = []*templateVariant{root}
	l.owner.drafts[kind] = root.doc
	for _, item := range set.Items {
		doc := l.app.textBuffer(item.Source, item.Source, -1)
		l.groups[kind] = append(l.groups[kind], &templateVariant{id: item.ID, name: item.Name, doc: doc})
		if item.ID == active {
			l.owner.drafts[kind] = doc
		}
	}
	l.preferred[kind] = set.Default
}

func (l *templateLibrary) active(kind string) *templateVariant {
	for _, v := range l.groups[kind] {
		if v.doc == l.owner.drafts[kind] {
			return v
		}
	}
	return l.groups[kind][0]
}

func (l *templateLibrary) selectItem(kind string, v *templateVariant) {
	l.owner.drafts[kind] = v.doc
	l.owner.kind.Set(kind)
	l.owner.preview.Set(false)
	l.owner.message.Set("")
	l.owner.copyStatus.Set("")
	l.owner.copyRequest++
	l.panel.Set("")
	l.revision.Set(l.revision.Peek() + 1)
}

func (l *templateLibrary) set(kind string) TemplateSet {
	group := TemplateSet{Default: l.preferred[kind]}
	for _, v := range l.groups[kind][1:] {
		group.Items = append(group.Items, NamedTemplate{v.id, v.name, v.doc.value()})
	}
	return group
}

func (l *templateLibrary) modified(kind string) bool {
	before := l.original[kind]
	now := l.set(kind)
	return before.Default != now.Default || !slices.Equal(before.Items, now.Items)
}

func (l *templateLibrary) dirty() bool {
	for _, k := range kinds {
		root := l.groups[k][0].doc
		if root.st.Buffer.String() != root.original || l.modified(k) {
			return true
		}
	}
	return false
}

func (l *templateLibrary) setName(duplicate bool) {
	kind := l.owner.kind.Peek()
	active := l.active(kind)
	name := strings.TrimSpace(l.name.Peek())
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		l.warning.Set("请填写单行模板名称")
		return
	}
	for _, v := range l.groups[kind] {
		if (duplicate || v != active) && strings.EqualFold(name, v.name) {
			l.warning.Set("这个名称已被当前类型使用")
			return
		}
	}
	if duplicate {
		src := active.doc.value()
		active = &templateVariant{id: draftUniqueID(), name: name, doc: l.app.textBuffer(src, src, -1)}
		l.groups[kind] = append(l.groups[kind], active)
	} else if active.id != "" {
		active.name = name
	} else {
		return
	}
	l.selectItem(kind, active)
}

func (l *templateLibrary) removeActive() {
	k := l.owner.kind.Peek()
	target := l.active(k)
	if target.id == "" {
		return
	}
	l.groups[k] = slices.DeleteFunc(l.groups[k], func(v *templateVariant) bool { return v == target })
	if l.preferred[k] == target.id {
		l.preferred[k] = ""
	}
	l.selectItem(k, l.groups[k][0])
}

// Check all open variants together. A broken hidden variant is selected
// for correction; the remaining valid edits are left as drafts.
func (l *templateLibrary) apply(f *Field) error {
	base := map[string]string{}
	sets := map[string]TemplateSet{}
	for _, kind := range kinds {
		for _, v := range l.groups[kind] {
			if v.doc.st.Composing() {
				return errors.New("请先完成输入法中的文字")
			}
			if err := checkTemplate(kind, v.doc.value()); err != nil {
				l.selectItem(kind, v)
				return fmt.Errorf("%s · %s，%w", names[kind], v.name, err)
			}
		}
		src := l.groups[kind][0].doc.value()
		if src != defaultTemplate(kind) {
			base[kind] = src
		}
		if set := l.set(kind); len(set.Items) > 0 {
			if err := set.validate(kind, false); err != nil {
				return err
			}
			sets[kind] = set
		}
	}
	f.Templates, f.TemplateSets = base, sets
	return nil
}

func (l *templateLibrary) editedSets() map[string]TemplateSet {
	var sets map[string]TemplateSet
	for _, k := range kinds {
		if !l.modified(k) {
			continue
		}
		if sets == nil {
			sets = map[string]TemplateSet{}
		}
		sets[k] = l.set(k)
	}
	return sets
}
