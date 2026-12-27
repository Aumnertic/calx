package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// All zero values match a pre-settings workspace. Keeping that case omitted
// also preserves the hashes of existing verified recovery points.
type Preferences struct {
	Theme         string         `json:"theme,omitempty"`
	ThemeCSS      string         `json:"themeCSS,omitempty"`
	LightThemeCSS string         `json:"lightThemeCSS,omitempty"`
	StartCalendar bool           `json:"startCalendar,omitempty"`
	StartView     string         `json:"startView,omitempty"`
	StartHour     int            `json:"startHour,omitempty"`
	EventMinutes  int            `json:"eventMinutes,omitempty"`
	ReducedMotion bool           `json:"reducedMotion,omitempty"`
	CaretMotion   string         `json:"caretMotion,omitempty"`
	Compact       bool           `json:"compact,omitempty"`
	HideCounts    bool           `json:"hideCounts,omitempty"`
	HideDate      bool           `json:"hideDate,omitempty"`
	Hidden        *hiddenLayouts `json:"hidden,omitempty"`
}

// The zero value is smooth. Unknown modes in a backup should not prevent
// the rest of a workspace from opening.
func storedCaretMotion(mode string) string {
	switch mode {
	case "gentle", "fast", "instant":
		return mode
	}
	return ""
}

func (p *Preferences) UnmarshalJSON(raw []byte) error {
	type fields Preferences
	var decoded struct {
		fields
		Motion json.RawMessage `json:"caretMotion"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*p = Preferences(decoded.fields)
	var mode string
	if len(decoded.Motion) > 0 && json.Unmarshal(decoded.Motion, &mode) == nil {
		p.CaretMotion = storedCaretMotion(mode)
	}
	return nil
}

// Views contain only visible cards. Preserve a hidden card's own settings
// separately, so unrelated renderers and collection queries never see it.
type hiddenLayouts struct {
	Home   []hiddenCard `json:"field,omitempty"`
	Period []hiddenCard `json:"week,omitempty"`
}
type hiddenCard struct {
	ID         string `json:"id,omitempty"`
	At         int    `json:"at,omitempty"`
	Projection string `json:"projection,omitempty"`
	Sort       string `json:"sort,omitempty"`
}

type preferenceCard struct {
	Card
	shown, retained bool
}

type preferenceLayout []preferenceCard

func preferenceOrder(f *Field, cards []Card, hidden []hiddenCard) preferenceLayout {
	rows := make(preferenceLayout, 0, len(f.Collections))
	available := make(map[string]bool, len(f.Collections))
	for _, c := range f.Collections {
		available[c.ID] = true
	}
	for _, c := range cards {
		if available[c.ID] {
			rows = append(rows, preferenceCard{Card: c, shown: true, retained: true})
			delete(available, c.ID)
		}
	}
	// The visible order wins if a card reappeared through a different editor.
	// Ignore orphaned records from a deleted collection or imported workspace.
	if len(hidden) > 0 {
		visible := rows
		rows = make(preferenceLayout, 0, len(f.Collections))
		for _, saved := range hidden {
			if !available[saved.ID] {
				continue
			}
			for len(visible) > 0 && len(rows) < saved.At {
				rows = append(rows, visible[0])
				visible = visible[1:]
			}
			rows = append(rows, preferenceCard{Card: Card{ID: saved.ID, Projection: saved.Projection, Sort: saved.Sort}, retained: true})
			delete(available, saved.ID)
		}
		rows = append(rows, visible...)
	}
	for _, c := range f.Collections {
		if available[c.ID] {
			rows = append(rows, preferenceCard{Card: Card{ID: c.ID}})
		}
	}
	return rows
}

func (p preferenceLayout) hidden() []hiddenCard {
	var rows []hiddenCard
	position := 0
	for _, slot := range p {
		if !slot.shown {
			// A never-shown collection has no local card settings to store.
			if !slot.retained && slot.Projection == "" && slot.Sort == "" {
				continue
			}
			rows = append(rows, hiddenCard{slot.ID, position, slot.Projection, slot.Sort})
		}
		position++
	}
	return rows
}

func (p preferenceLayout) equal(other preferenceLayout) bool {
	return slices.Equal(p.visible(), other.visible()) && slices.Equal(p.hidden(), other.hidden())
}
func (p preferenceLayout) visible() []Card {
	rows := make([]Card, 0, len(p))
	for _, slot := range p {
		if slot.shown {
			rows = append(rows, slot.Card)
		}
	}
	return rows
}

func (p preferenceLayout) find(id string) int {
	return slices.IndexFunc(p, func(c preferenceCard) bool { return c.ID == id })
}
func (p preferenceLayout) neighbor(i, step int) int {
	if i < 0 || i >= len(p) || !p[i].shown || step != 1 && step != -1 {
		return -1
	}
	for j := i + step; j >= 0 && j < len(p); j += step {
		if p[j].shown {
			return j
		}
	}
	return -1
}

// Reordering skips hidden rows so they can return to their previous slots.
func (p preferenceLayout) shift(id string, step int) {
	i := p.find(id)
	j := p.neighbor(i, step)
	if j >= 0 {
		p[i], p[j] = p[j], p[i]
	}
}
func (p preferenceLayout) switchCard(id string) {
	if i := p.find(id); i >= 0 {
		p[i].shown = !p[i].shown
	}
}
func (p preferenceLayout) setOverride(id, projection, order string) {
	if i := p.find(id); i >= 0 {
		p[i].Projection = projection
		p[i].Sort = order
	}
}

type preferenceDraft struct {
	Preferences
	home, period preferenceLayout
}

func makePreferences(f *Field) preferenceDraft {
	display := f.Settings
	var hidden hiddenLayouts
	if display.Hidden != nil {
		hidden = *display.Hidden
		display.Hidden = nil
	}
	return preferenceDraft{display, preferenceOrder(f, f.Views["field"], hidden.Home), preferenceOrder(f, f.Views["week"], hidden.Period)}
}
func (p preferenceDraft) clone() preferenceDraft {
	p.home = slices.Clone(p.home)
	p.period = slices.Clone(p.period)
	return p
}
func (p preferenceDraft) equal(other preferenceDraft) bool {
	return p.Preferences == other.Preferences && p.home.equal(other.home) && p.period.equal(other.period)
}
func (p preferenceDraft) view(period bool) preferenceLayout {
	if period {
		return p.period
	}
	return p.home
}
func (p *preferenceDraft) defaultView(f *Field, period bool) {
	defaults := empty()
	view := "field"
	if period {
		view = "week"
	}
	cards := defaults.Views[view]
	// The legacy Board importer can provide a flat track collection instead
	// of separate learning, community and project groups.
	if f.collection("active") != nil {
		cards = []Card{{ID: "active"}, {ID: "recent"}, {ID: "todos"}, {ID: "goals"}, {ID: "ideas"}, {ID: "check"}}
		if period {
			cards = []Card{{ID: "weeklog"}, {ID: "events"}, {ID: "active", Projection: "本周次数"}, {ID: "todos"}, {ID: "check"}}
		}
	}
	replacement := preferenceOrder(f, cards, nil)
	if period {
		p.period = replacement
	} else {
		p.home = replacement
	}
}
func (p preferenceDraft) apply(f *Field) {
	if f.Views == nil {
		f.Views = map[string][]Card{}
	}
	f.Settings = p.Preferences
	hidden := hiddenLayouts{Home: p.home.hidden(), Period: p.period.hidden()}
	if len(hidden.Home)+len(hidden.Period) > 0 {
		f.Settings.Hidden = &hidden
	}
	for key, layout := range map[string]preferenceLayout{"field": p.home, "week": p.period} {
		cards := layout.visible()
		if !slices.Equal(cards, f.Views[key]) {
			f.Views[key] = cards
		}
	}
}

// The collection editor and card menu must keep the same hidden-card
// semantics as the settings page, even when both are used between saves.
func (f *Field) setPreferenceCard(view, id string, show bool) bool {
	if view != "field" && view != "week" {
		return false
	}
	if f.collection(id) == nil {
		// Deletion removes the collection first. Rebuilding drops both
		// visible and retained cards in each view in one step.
		makePreferences(f).apply(f)
		return true
	}
	if (f.card(view, id) != nil) == show {
		return true
	}
	p := makePreferences(f)
	p.view(view == "week").switchCard(id)
	p.apply(f)
	return true
}

type preferenceState struct {
	preview  caretPreview
	initial  preferenceDraft
	history  []preferenceDraft
	index    int
	category string
	period   bool
	expanded string
	group    string
	pending  string
	notice   string
	sizes    map[string]int
	bytes    int
	active   int
	lookup   ui.Element
	scroll   ui.Element
}

func (s *preferenceState) current() preferenceDraft { return s.history[s.index] }
func (s *preferenceState) dirty() bool              { return !s.current().equal(s.initial) }
func (s *preferenceState) update(edit func(*preferenceDraft)) {
	d := s.current().clone()
	edit(&d)
	if d.equal(s.current()) {
		return
	}
	s.history = append(s.history[:s.index+1], d)
	if len(s.history) > 80 {
		s.history = slices.Clone(s.history[len(s.history)-80:])
	}
	s.index = len(s.history) - 1
	s.pending = ""
	s.notice = ""
}
func (a *state) openSettings() {
	d := makePreferences(&a.field)
	p := preferenceState{initial: d, history: []preferenceDraft{d}, category: "display", sizes: map[string]int{}}
	for _, c := range a.field.Collections {
		p.sizes[c.ID] = len(a.field.run(c.Query, "", a.v.Week, a.today))
	}
	for _, e := range a.field.Board.Entries {
		if a.field.Bin[e.ID] == "" {
			p.active++
		}
	}
	if raw, err := json.Marshal(a.field); err == nil {
		p.bytes = len(raw)
	}
	a.settings = p
	a.open("settings")
}
func (a *state) modifyPreferences(fn func(*preferenceDraft)) {
	a.settings.update(fn)
	a.dirty = a.settings.dirty()
	a.update()
}
func (a *state) editPreferencesBy(step int) {
	p := &a.settings
	j := p.index + step
	if j < 0 || j >= len(p.history) {
		return
	}
	p.index = j
	p.pending = ""
	p.notice = ""
	p.expanded = ""
	a.dirty = p.dirty()
	a.update()
}
func (a *state) resetPreferences() {
	p := &a.settings
	if p.category == "layout" {
		p.expanded = ""
		a.modifyPreferences(func(d *preferenceDraft) { d.defaultView(&a.field, p.period) })
	} else {
		a.modifyPreferences(func(d *preferenceDraft) {
			d.ReducedMotion = false
			d.CaretMotion = ""
			d.Compact = false
			d.HideDate = false
			d.HideCounts = false
			d.Theme = ""
		})
	}
}

func (a *state) openPreferenceTab(category string) {
	p := &a.settings
	p.category = category
	p.expanded = ""
	p.group = ""
	p.pending = ""
	p.notice = ""
	a.filter.Set("")
	p.scroll.ScrollTo(0, 0)
	a.update()
}

func (a *state) savePreferences() {
	p := &a.settings
	dirty := p.dirty()
	jump := p.pending
	if dirty {
		next := a.field.clone()
		p.current().apply(&next)
		if err := a.publishEdit(next); err != nil {
			p.pending = ""
			p.notice = err.Error()
			a.update()
			return
		}
	}
	a.dismiss()
	if jump != "" {
		a.runPreferenceAction(jump)
		return
	}
	if dirty {
		a.flash("设置已保存")
	}
}

func (a *state) preferenceAction(action string) {
	p := &a.settings
	p.pending = ""
	switch action {
	case "copy":
		copyOfField := a.field
		if p.dirty() {
			copyOfField = a.field.clone()
			p.current().apply(&copyOfField)
		}
		raw, err := json.MarshalIndent(copyOfField, "", "  ")
		if err != nil {
			p.notice = "无法导出当前工作区"
		} else {
			p.notice = "正在复制工作区…"
			lookup := p.lookup
			ui.Current().WriteClipboardThen(string(raw), func(err error) {
				if a.modal.Peek() != "settings" || lookup != p.lookup || p.notice != "正在复制工作区…" {
					return
				}
				p.notice = "已复制工作区 JSON"
				if err != nil {
					p.notice = "无法写入剪贴板，请检查复制权限。"
				}
				a.update()
			})
		}
		a.update()
	case "checkpoint":
		if !a.persist || a.readErr != "" {
			p.notice = "本地保存不可用"
			a.update()
			return
		}
		if err := syncBackupField(a.field, "手动备份"); err != nil {
			p.notice = err.Error()
		} else {
			syncTrimBackups()
			p.notice = "已创建并校验本地恢复点"
		}
		a.update()
	default:
		if p.dirty() {
			p.pending = action
			p.notice = ""
			a.update()
			return
		}
		a.dismiss()
		a.runPreferenceAction(action)
	}
}
func (a *state) runPreferenceAction(action string) {
	switch action {
	case "files":
		a.openFileBrowser()
	case "themeEdit":
		a.openThemeEditor()
	case "localCalendars":
		a.openAgenda()
		a.openCalendars()
	case "calendarFiles":
		a.openICalendar()
	case "calendar":
		a.openAgenda()
	case "export":
		a.openExport("")
	case "versionHistory":
		a.openVersionHistory()
	case "draftBox":
		a.openDraftBox()
	case "templates":
		a.openTemplates("")
	case "help", "keys":
		a.open(action)
	case "sync":
		a.openSync()
	case "feeds":
		a.openSync()
		a.syncUI.tab = "feeds"
		a.update()
	case "history":
		a.openSync()
		a.loadSyncBackups()
	case "trash":
		a.visit("trash", "")
	case "collections":
		a.visit("shelf", "")
	case "query":
		a.launchSearch("$")
	default:
		if expression, ok := strings.CutPrefix(action, "find/"); ok {
			a.visit("search", "")
			a.v.Query = expression
			a.refresh()
			a.search()
		}
	}
}

func (p *preferenceState) storageStatus() string {
	amount := fmt.Sprintf("%d B", p.bytes)
	if p.bytes >= 1024 {
		amount = fmt.Sprintf("%.1f KiB", float64(p.bytes)/1024)
	}
	if p.bytes >= 1024*1024 {
		amount = fmt.Sprintf("%.1f MiB", float64(p.bytes)/(1024*1024))
	}
	return fmt.Sprintf("%d 条内容 · %d 个集合 · %s", p.active, len(p.sizes), amount)
}
func (a *state) settingsCaption() string {
	if note := cmp.Or(a.settings.notice, a.readErr); note != "" {
		return note
	}
	if a.dirty {
		return "有未保存的修改"
	}
	return a.field.Source
}
