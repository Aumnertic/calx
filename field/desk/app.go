package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type Pt struct{ X, Y float32 }
type hit struct {
	rect          box
	cmd, id, hint string
}

func inside(r box, p Pt) bool { return p.X >= r.X && p.X < r.X+r.W && p.Y >= r.Y && p.Y < r.Y+r.H }

type location struct {
	Trail                     *trailRoute
	Calendar                  *calendarBookmark
	Period, Day               string
	FromView                  string
	Pivot                     time.Time
	Page, ID, Selected, Query string
	Week                      time.Time
	Scroll, Detail            float32
	Pan                       Pt
	Fold, HideActivity        bool
}
type state struct {
	filePack       *filePackSession
	fileBrowser    *fileBrowser
	sourceFile     *sourceSession
	mirrorReport   entityMirrorReport
	mirrorError    string
	mirrorRun      fileSyncQueue
	paletteEdit    *paletteDraft
	appearance     appearanceState
	outline        *outlineSession
	collectionEdit *collectionCanvas
	relationExit   *relationPicker
	relation       *relationPicker
	capture        *captureLine
	minuteClock    *ui.Signal[time.Time]
	alerts         *scheduleAlertCenter
	exporter       *exportSession
	versions       versionHistoryState
	draftBox       draftBoxState
	manuscript     *manuscriptSession
	directions     *directionSession
	review         *reviewSession
	periodReview   *periodReviewSession
	scene          *writingScene
	agenda         *agendaState
	formError      *ui.Signal[string]
	reminder       reminderForm
	settings       preferenceState
	textEdit       *textSession
	when           *ui.Signal[string]
	linkedActivity string
	persistedHash  string
	writer         *writingRoom
	query          queryUI
	syncUI         syncDialogState
	work           workplace
	clock          func() time.Time

	cardFrames map[string]box
	field      Field
	today      time.Time
	v          location
	history    []location
	// Focus is transient. Its origin, history and pins never enter journal data.
	origin      *location
	trail, pins []string
	chipStart   int

	size                        Pt
	hits                        []hit
	onRelease                   hit
	hover, press, click         hit
	start, last                 Pt
	dragging, holding, sortable bool
	clickedAt, hoverAt          time.Time
	maxScroll, maxDetail        float32
	pane                        box
	clip                        box
	menu                        hit
	blocksCache                 []block
	shapeCache                  map[fontKey]*ui.TextLayout

	area                                   ui.Element
	cursor                                 *ui.Signal[s.CursorShape]
	modal, input, body, kind, filter, find *ui.Signal[string]
	group, progress, next                  *ui.Signal[string]
	typing                                 *ui.Signal[bool]
	revision                               *ui.Signal[int]

	draft                       Collection
	edited, editID, editing     string
	draftHome, draftWeek, dirty bool

	pending *Field

	undo, redo     []Field
	persist        bool
	readErr, toast string
	toastEnd       time.Time
}

func fresh(t time.Time) *state {
	return &state{field: personal(), today: t, v: location{Page: "field", Week: monday(t)}, shapeCache: map[fontKey]*ui.TextLayout{}}
}
func loadWorkspace() *state {
	a := fresh(time.Now())
	a.persist = true
	data, err := loadFile()
	if err == nil {
		if f, err := decode(data); err == nil {
			a.field = f
			a.persistedHash = syncFingerprint(f)
		} else {
			a.readErr = "存档无法读取，已暂停本地保存"
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		a.readErr = "本地存储不可用，已暂停本地保存"
	}
	return a
}

// Intercept an ordinary window close even if the user is currently
// editing the template of an unsaved entity. No draft is auto-published.
func (a *state) hasDraft() bool {
	if a.modal == nil || a.modal.Peek() == "" {
		return false
	}
	if a.dirty {
		return true
	}
	for s := a.textEdit; s != nil; s = s.parent {
		if s.dirty() {
			return true
		}
	}
	return false
}
func decode(raw []byte) (Field, error) {
	var f Field
	if json.Unmarshal(raw, &f) != nil || f.Views == nil || f.Collections == nil || f.Board.Periods == nil {
		return Field{}, errors.New("无效的工作区")
	}
	if err := f.validateTemplates(); err != nil {
		return Field{}, err
	}
	if err := f.validateWeekPlans(); err != nil {
		return Field{}, err
	}
	if err := f.validateSchedules(); err != nil {
		return Field{}, err
	}
	b, _ := json.Marshal(f.Board)
	if _, err := importBoard(b); err != nil {
		return Field{}, err
	}
	ids := map[string]bool{}
	for _, c := range f.Collections {
		if c.ID == "" || ids[c.ID] || c.Title == "" {
			return Field{}, errors.New("集合无效")
		}
		ids[c.ID] = true
	}
	for _, rows := range f.Views {
		shown := make(map[string]bool, len(rows))
		for _, c := range rows {
			if !ids[c.ID] {
				return Field{}, errors.New("缺少集合")
			}
			if shown[c.ID] {
				return Field{}, fmt.Errorf("同一视图中重复放置了集合 %s", c.ID)
			}
			shown[c.ID] = true
		}
	}
	for _, id := range f.Tray {
		if f.entry(id) == nil {
			return Field{}, errors.New("找不到暂存的条目")
		}
	}
	return f, nil
}
func (a *state) mount() { a.mountWithWallClock(time.Now) }

// Civil time drives reminders and relative dates. Animation time continues
// to come from the window, including in an isolated test window.
func (a *state) mountWithWallClock(wallClock func() time.Time) {
	a.clock = ui.Current().Now
	a.minuteClock = ui.NewSignal(a.today.Truncate(time.Minute))
	a.formError = ui.NewSignal("")
	a.modal = ui.NewSignal("")
	a.input = ui.NewSignal("")
	a.body = ui.NewSignal("")
	a.kind = ui.NewSignal("idea")
	a.find = ui.NewSignal("")
	a.filter = ui.NewSignal("")
	a.group = ui.NewSignal("")
	a.next = ui.NewSignal("")
	a.progress = ui.NewSignal("")
	a.revision = ui.NewSignal(0)
	a.when = ui.NewSignal("")
	a.typing = ui.NewSignal(false)
	a.cursor = ui.NewSignal(s.CursorDefault)
	a.initTheme()
	a.scene = newWritingScene(a)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), a.themeStyle()).Children(func() {
		a.area = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(a.cursor), ui.LivePose(a.scene.fieldPose)).
			IgnoreInput(a.scene.covered).AccessHidden(a.scene.covered).Focusable().FocusRing(false).Label("calx 原野").
			TextInputClient(a.fieldTypeahead()).OnPointer(a.point).OnPointerMove(a.mouse).OnScroll(a.scroll).OnKey(a.key).OnKeyUp(func(e ui.KeyEvent) bool {
			if a.relation != nil || a.modal.Peek() != "" || a.typing.Peek() || e.Mods&(ui.Ctrl|ui.Super|ui.Alt) != 0 {
				return false
			}
			// A browser may deliver beforeinput after keydown even for a
			// handled printable key. Change the text client only on keyup.
			if e.Key == ui.KeyE || e.Key == ui.KeyL {
				pending := a.onRelease
				a.onRelease = hit{}
				if pending.cmd == "collectionFile" {
					a.act(pending)
					return true
				}
				if pending.id == "" || a.field.entry(pending.id) == nil {
					return false
				}
				a.act(pending)
				return true
			}
			if e.Key == ui.KeySlash {
				a.search()
				return true
			}
			return false
		}).OnFileDrop(a.drop).Draw(a.paint)
		a.area.Focus()
		ui.DynamicOn(func() bool { return a.typing.Get() }, func(active bool) {
			if active {
				a.searchInput()
			}
		})
		a.relationInput()
		a.scene.mount(a)
		a.scheduleAlerts(wallClock)
	})
	a.initFileMirror()
	a.initDraftBox()
	a.initVersionHistory()
	a.calendarLaunch()
	ui.Shortcut(0, ui.KeyEscape, a.escape)
	ui.OnCleanup(func() { a.query.discardTimer() })
}

func (a *state) repaint() {
	if a.clock != nil {
		a.work.motion.request(a.clock())
	}
	a.area.Repaint()
}
func (a *state) refresh() { a.blocksCache = nil; a.hover = hit{}; a.menu = hit{}; a.repaint() }
func (a *state) animate() {
	a.work.revealTrail = ""
	a.work.motion.cancelWheel()
	a.work.flyout = ""
	a.work.chosen = ""
	a.work.picked = nil
	a.work.anchor = ""
	a.refresh()
}
func (a *state) flash(t string) {
	a.toast = t
	a.toastEnd = ui.Current().Now().Add(2000 * time.Millisecond)
	a.repaint()
}

// Persist a candidate before replacing the live model. Editors can leave
// their draft open and untouched on a stale writer, disk or quota error.
func (a *state) persistCandidate(next Field) error {
	if a.readErr != "" {
		return errors.New(a.readErr)
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err = decode(raw); err != nil {
		return fmt.Errorf("工作区验证失败，%w", err)
	}
	if !a.persist {
		return nil
	}
	digest := syncFingerprint(next)
	err = withWorkspaceLock(func() error {
		disk, read := loadFile()
		if read == nil {
			prev, e := decode(disk)
			if e != nil {
				return errSyncChanged
			}
			actual := syncFingerprint(prev)
			if actual == digest {
				return nil
			}
			if actual != a.persistedHash {
				return errSyncChanged
			}
		} else if !errors.Is(read, os.ErrNotExist) || a.persistedHash != "" {
			return errSyncChanged
		}
		if err := writeFile(raw); err != nil {
			return err
		}
		stored, err := loadFile()
		if err != nil || !bytes.Equal(stored, raw) {
			return errSyncChanged
		}
		return nil
	})
	if err != nil {
		a.readErr = "保存失败，" + err.Error()
		if errors.Is(err, errSyncChanged) {
			a.readErr = "其他窗口已修改存档。请先复制当前草稿，再重新打开工作区。"
		}
		a.repaint()
		return errors.New(a.readErr)
	}
	a.persistedHash = digest
	a.refreshFileMirror(&next)
	return nil
}

func (a *state) flush() {
	if a.persist && a.readErr == "" {
		if err := a.persistCandidate(a.field); err != nil {
			a.readErr = err.Error()
			a.repaint()
		}
	}
}

func (a *state) publishEdit(next Field) error { return a.publishEditAs(next, "手动编辑") }
func (a *state) publishEditAs(next Field, source string) error {
	if err := next.reconcileSchedules(a.field); err != nil {
		return err
	}
	if err := a.persistCandidate(next); err != nil {
		return err
	}
	if syncFingerprint(a.field) == syncFingerprint(next) {
		return nil
	}
	a.versionTransition(next, source)
	a.remember()
	a.field = next
	a.refreshModel()
	return nil
}

func (a *state) publishForm(next Field) bool {
	if err := a.publishEdit(next); err != nil {
		if a.textEdit != nil {
			a.textEdit.message.Set(err.Error())
		}
		if a.formError != nil {
			a.formError.Set(err.Error())
		}
		return false
	}
	return true
}
func (a *state) commit() { a.refreshModel(); a.flush() }
func (a *state) refreshModel() {
	a.syncTheme()
	if !a.valid(a.v) {
		a.reset()
	} else if a.field.entry(a.v.Selected) == nil {
		a.v.Selected = ""
	}
	a.pins = slices.DeleteFunc(a.pins, func(id string) bool { return a.field.entry(id) == nil })
	a.refresh()
}
func (a *state) valid(l location) bool {
	switch l.Page {
	case "entity", "focus":
		return a.field.entry(l.ID) != nil
	case "collection":
		return a.field.collection(l.ID) != nil
	}
	return true
}
func (f Field) clone() Field {
	raw, _ := json.Marshal(f)
	var out Field
	_ = json.Unmarshal(raw, &out)
	return out
}
func (a *state) remember() {
	if len(a.undo) >= 40 {
		a.undo = slices.Clone(a.undo[1:])
	}
	a.undo = append(a.undo, a.field.clone())
	a.redo = nil
}
func (a *state) restore(back bool) {
	src, dst := &a.redo, &a.undo
	if back {
		src, dst = &a.undo, &a.redo
	}
	if len(*src) == 0 {
		a.flash("没有更多历史记录")
		return
	}
	next := (*src)[len(*src)-1]
	if err := a.persistCandidate(next); err != nil {
		a.flash(err.Error())
		return
	}
	if back {
		a.versionTransition(next, "撤销")
	} else {
		a.versionTransition(next, "重做")
	}
	*dst = append(*dst, a.field.clone())
	a.field = next
	*src = (*src)[:len(*src)-1]
	a.refreshModel()
	if back {
		a.flash("已撤销")
	} else {
		a.flash("已重做")
	}
}

func (a *state) reset() {
	a.syncTheme()
	a.origin = nil
	a.pins = nil
	a.trail = nil
	a.history = nil
	a.work.forward = nil
	a.v = location{Page: "field", Week: monday(a.today)}
	a.typing.Set(false)
	a.area.Focus()
	a.animate()
}
func (a *state) visit(page, id string) {
	if a.origin != nil {
		a.exitFocus()
	}
	l := location{Page: page, ID: id, Week: a.v.Week}
	if page == "collection" {
		l.FromView = a.v.Page
	}
	if !a.valid(l) {
		return
	}

	if page == "week" || page == "field" || page == "stars" || page == "shelf" {
		l.Week = monday(a.today)
	}
	if a.v.Page != page || a.v.ID != id {
		a.work.forward = nil
		a.history = append(a.history, a.v)
		if len(a.history) > 64 {
			a.history = a.history[1:]
		}
	}
	a.v = l
	a.animate()
}
func (a *state) preview(id string) {
	if a.field.entry(id) == nil {
		return
	}
	if a.origin != nil {
		a.focus(id)
		return
	}
	a.v.Selected = id
	a.v.Detail = 0
	a.v.HideActivity = false
	a.menu = hit{}
	a.hover = hit{}
	a.repaint()
}
func (a *state) enter(id string) {
	if a.origin != nil {
		a.focus(id)
		return
	}
	if a.v.Page == "entity" && id == a.v.ID {
		a.preview(id)
		return
	}
	a.visit("entity", id)
}
func (a *state) focus(id string) {
	if a.field.entry(id) == nil {
		return
	}
	if a.origin == nil {
		saved := a.v
		a.origin = &saved
		a.trail = nil
		a.pins = nil
		a.chipStart = 0
	}
	if a.v.ID != id || a.v.Page != "focus" {
		a.trail = append(a.trail, id)
	}
	a.v = location{Page: "focus", ID: id, Week: a.v.Week}
	a.animate()
}
func (a *state) exitFocus() {
	if a.origin == nil {
		return
	}
	a.v = *a.origin
	a.origin = nil
	a.trail = nil
	a.pins = nil
	if !a.valid(a.v) {
		a.reset()
		return
	}
	if a.field.entry(a.v.Selected) == nil {
		a.v.Selected = ""
	}
	a.animate()
}
func (a *state) back() {
	if a.origin != nil {
		if len(a.trail) < 2 {
			a.exitFocus()
			return
		}
		a.trail = a.trail[:len(a.trail)-1]
		a.v.ID = a.trail[len(a.trail)-1]
		if !a.valid(a.v) {
			a.exitFocus()
			return
		}
		a.v.Scroll = 0
		a.v.Fold = false
		a.animate()
		return
	}
	if len(a.history) > 0 {
		a.work.forward = append(a.work.forward, a.v)
	}
	for len(a.history) > 0 {
		a.v = a.history[len(a.history)-1]
		a.history = a.history[:len(a.history)-1]
		if !a.valid(a.v) {
			continue
		}
		if a.field.entry(a.v.Selected) == nil {
			a.v.Selected = ""
		}
		a.animate()
		a.resumeCalendar()
		return
	}
	a.reset()
}
func (a *state) escape() {
	if a.modal.Peek() == "file" && a.sourceFile != nil {
		a.sourceFile.back()
		return
	}
	if p := a.relation; p != nil {
		p.escape()
		return
	}
	if a.collectionEscape() || a.proseEscape() || a.calendarEscape() || a.writerEscape() {
		return
	}
	if a.modal.Peek() == "" && a.queryEscape() {
		return
	}
	switch {
	case a.modal.Peek() != "":
		a.cancelModal()
	case a.work.flyout != "":
		a.toggleShelf("", false)
	case len(a.work.picked) > 0:
		a.clearPicked()
	case a.holding && (a.sortable || a.work.dragRow):
		a.work.dragRow = false
		a.holding = false
		a.sortable = false
		a.cursor.Set(s.CursorDefault)
	case a.menu.cmd != "":
		a.menu = hit{}
	case a.origin != nil:
		a.exitFocus()
	case a.typing.Peek():
		a.stopInput()
		if a.v.Page == "search" {
			a.back()
		}
	case a.v.Selected != "":
		a.closePane()
	case a.v.Page == "field" && a.v.Day != "":
		a.chooseDate("")
	case len(a.history) > 0:
		a.back()
	default:
		a.v.Selected = ""
	}
	a.repaint()
}
func (a *state) closePane() {
	a.v.Selected = ""
	a.repaint()
}
func toggle(ids []string, id string) []string {
	if i := slices.Index(ids, id); i >= 0 {
		return slices.Delete(ids, i, i+1)
	}
	return append(ids, id)
}
func (a *state) stage(id string) {
	if a.field.entry(id) == nil {
		return
	}
	next := a.field.clone()
	next.Tray = toggle(next.Tray, id)
	if !a.publishForm(next) {
		return
	}
	if slices.Contains(a.field.Tray, id) {
		a.flash("已暂存，可以带入周报")
	} else {
		a.flash("已从暂存中取出")
	}
}
func (a *state) togglePin(id string) {
	if a.origin == nil || a.field.entry(id) == nil {
		return
	}
	a.pins = toggle(a.pins, id)
	a.chipStart = max(0, len(a.pins)-1)
	a.refresh()
}
func (a *state) at(p Pt) hit {
	for i := len(a.hits) - 1; i >= 0; i-- {
		if inside(a.hits[i].rect, p) {
			return a.hits[i]
		}
	}
	return hit{}
}
func (a *state) mouse(x, y float32) {
	h := a.at(Pt{x, y})
	a.movePointer(Pt{x, y}, h)
	if h.cmd != "" && h.cmd != "block" {
		a.cursor.Set(s.CursorPointer)
	} else {
		a.cursor.Set(s.CursorDefault)
	}
	if a.hover.cmd != h.cmd || a.hover.id != h.id || a.hover.rect != h.rect {
		a.hover = h
		a.hoverAt = ui.Current().Now()
		a.repaint()
	}
}
func (a *state) shift(p Pt, dy float32) {
	if a.menu.cmd != "" {
		a.menu = hit{}
	}
	if a.work.flyout != "" && inside(a.work.flyBox, p) {
		step := 1
		if dy < 0 {
			step = -1
		}
		a.work.flyOffset = max(0, min(a.work.flyOffset+step, max(len(a.field.Tray), len(a.field.Collections))-1))
		a.repaint()
		return
	}
	if a.pane.W > 0 && inside(a.pane, p) {
		a.v.Detail = max(0, min(a.maxDetail, a.v.Detail+dy))
	} else {
		a.v.Scroll = max(a.work.layout.floor, min(a.maxScroll, a.v.Scroll+dy))
	}
	a.hover = hit{}
	a.repaint()
}
func (a *state) scroll(e ui.ScrollEvent) bool {
	if p := a.relation; p != nil {
		p.scroll(e.DY, e.Precise)
		return true
	}
	if a.modal.Peek() != "" {
		return false
	}
	before := a.v.Scroll
	a.shift(Pt{e.X, e.Y}, e.DY)
	if !e.Precise && !e.Momentum {
		a.work.motion.wheel(ui.Current().Now(), a.v.Scroll-before)
	} else {
		a.work.motion.cancelWheel()
	}
	return true
}
func (a *state) point(e ui.PointerEvent) {
	if p := a.relation; p != nil {
		p.point(e)
		return
	}
	if a.modal.Peek() != "" {
		return
	}
	p := Pt{e.X, e.Y}
	switch e.Kind {
	case ui.PointerPress:
		if a.queryPress(p) {
			return
		}
		a.stopInput()
		a.sortable = false
		h := a.at(p)
		if a.inCanvas() && e.Clicks == 2 && h.cmd == "" && a.click.cmd == "" {
			a.v.Pan = Pt{}
			a.v.Scroll = 0
			a.repaint()
			return
		}
		// A preview can open or move a pane before the second click lands.
		// Keep the first press's target for a double-click at the same position.
		if e.Clicks == 2 && a.click.cmd == "row" && ui.Current().Now().Sub(a.clickedAt) < 650*time.Millisecond && math.Hypot(float64(p.X-a.start.X), float64(p.Y-a.start.Y)) < 8 {
			a.holding = false
			if a.v.Page != "entity" || a.v.ID != a.click.id {
				a.enter(a.click.id)
			}
			a.click = hit{}
			return
		}
		if h.cmd == "row" && e.Mods&ui.Alt != 0 {
			a.focus(h.id)
			a.click = hit{}
			return
		}
		if h.cmd == "row" && e.Mods&(ui.Super|ui.Ctrl|ui.Shift) != 0 {
			a.pick(h.id, e.Mods&ui.Shift != 0)
			a.click = hit{}
			return
		}
		if e.Button == 1 && h.cmd == "open" && a.field.collection(h.id) != nil {
			a.menu = hit{rect: b(p.X, p.Y, 1, 1), cmd: "menu", id: h.id}
			a.repaint()
			return
		}
		if e.Button == 1 && h.cmd == "row" {
			a.work.contextCard = a.cardUnder(p)
			a.menu = hit{rect: b(p.X, p.Y, 1, 1), cmd: "rowMenu", id: h.id}
			a.repaint()
			return
		}
		a.work.draggingFrom = a.cardUnder(p)
		a.work.dragRow = h.cmd == "row" && a.origin == nil && a.v.Page != "trash" && e.Pointer != ui.PointerTouch
		a.press = h
		a.last = p
		a.start = p
		a.dragging = false
		a.holding = true
		a.sortable = e.Pointer != ui.PointerTouch && h.cmd == "open" && a.field.card(a.v.Page, h.id) != nil && inside(a.cardFrames[h.id], p) && (a.directory() || p.Y <= a.cardFrames[h.id].Y+56)
	case ui.PointerMove:
		if !a.holding {
			return
		}
		if !a.dragging && math.Hypot(float64(p.X-a.start.X), float64(p.Y-a.start.Y)) < 5 {
			return
		}
		a.dragging = true
		if a.sortable || a.work.dragRow {
			a.cursor.Set(s.CursorGrabbing)
			a.repaint()
		} else {
			if a.inCanvas() && !a.listed() && a.press.cmd == "" {
				a.panBy(p.X-a.last.X, p.Y-a.last.Y)
			} else {
				a.work.motion.cancelWheel()
				a.shift(a.start, a.last.Y-p.Y)
			}
		}
		a.last = p
	case ui.PointerCancel:
		a.holding = false
		a.sortable = false
		a.repaint()
	case ui.PointerRelease:
		if !a.holding {
			return
		}
		a.holding = false
		if a.dragging {
			if a.work.dragRow {
				a.work.dragRow = false
				a.cursor.Set(s.CursorDefault)
				a.handleRowRelease(p)
				a.repaint()
				return
			}
			if a.sortable && a.work.flyout == "stars" && inside(a.work.flyBox, p) {
				a.sortable = false
				a.cursor.Set(s.CursorDefault)
				next := a.field.clone()
				if c := next.collection(a.press.id); c != nil && !c.Star {

					c.Star = true
					a.publishForm(next)
				}
				a.toggleShelf("", false)
				a.repaint()
				return
			}
			if a.sortable {
				a.sortable = false
				a.cursor.Set(s.CursorDefault)
				for id, r := range a.cardFrames {
					if !inside(r, p) || a.press.id == id {
						continue
					}
					next := a.field.clone()
					left, right := next.card(a.v.Page, a.press.id), next.card(a.v.Page, id)
					if left != nil && right != nil {

						*left, *right = *right, *left
						a.publishForm(next)
						break
					}
				}
				a.repaint()
			}
			return
		}
		a.work.dragRow = false
		a.sortable = false
		a.click = a.press
		a.clickedAt = ui.Current().Now()
		a.act(a.press)
	}
}
func (a *state) key(e ui.KeyEvent) bool {
	if p := a.relation; p != nil {
		return p.handleKey(e.Key, e.Mods)
	}
	if a.modal.Peek() != "" || a.typing.Peek() {
		return false
	}
	return a.queryShortcut(e)
}
func (a *state) act(h hit) {
	id := h.id
	a.menu = hit{}
	if h.cmd != "shelf" {
		a.work.flyout = ""
	}
	if a.trailAction(h.cmd, h.id) || a.almanacAction(h) || a.action(h) {
		return
	}
	switch h.cmd {
	case "row":
		a.clearPicked()
		if a.inCanvas() && !(a.v.Page == "entity" && id == a.v.ID) {
			a.enter(id)
		} else {
			a.preview(id)
		}
	case "peek":
		a.clearPicked()
		a.preview(id)
	case "paneClose":
		a.closePane()
	case "back":
		a.back()
	case "view":
		a.visit(id, "")
	case "home":
		a.reset()
	case "enter":
		a.enter(id)
	case "focus":
		a.focus(id)
	case "pin":
		a.togglePin(id)
	case "exit":
		a.exitFocus()
	case "pinPrev":
		a.chipStart = max(0, a.chipStart-1)
	case "pinNext":
		a.chipStart = min(len(a.pins)-1, a.chipStart+1)

	case "open":
		a.visit("collection", id)
	case "star":
		next := a.field.clone()
		if c := next.collection(id); c != nil {

			c.Star = !c.Star
			if !a.publishForm(next) {
				return
			}
		}
	case "new":
		a.startCapture("")
	case "menu":
		a.menu = h
	case "create":
		a.collectionForm(id)
	case "collectPicked":
		a.composeSelection()
	case "custom":
		a.customize(id)
	case "assign":
		next := a.field.clone()
		v, ref, _ := strings.Cut(id, "/")

		next.setCard(v, ref, next.card(v, ref) == nil)
		if !a.publishForm(next) {
			return
		}
	case "add":
		a.startCapture("")
	case "edit":
		a.openRecordedFile(id)
	case "collectionFile":
		a.openWorkspaceFile(entityFileKey{"collection", id})
	case "link":
		a.beginRelation(id, relationAdd, "")
	case "search":
		a.search()
	case "week":
		a.open("week")
	case "reviewWeek":
		a.openReview()
	case "help":
		a.openSettings()
	case "backup":
		a.open("help")
	case "templates":
		a.openTemplates("")
	case "textEdit":
		a.writeEntry(id)
	case "stage":
		a.stage(id)
	case "fold":
		a.v.Fold = !a.v.Fold
		a.refresh()
	case "detailFold":
		a.v.HideActivity = !a.v.HideActivity
		a.repaint()
	case "prev", "next", "today":
		a.changePeriod(h.cmd)
		return
	case "snooze":
		next := a.field.clone()
		if e := next.entry(id); e != nil {

			e.Review = day(monday(a.today).AddDate(0, 0, 7))
			if !a.publishForm(next) {
				return
			}
			a.flash("下周一回看，进展日期保持不变")
		}
	case "proposal":
		a.beginRelation(a.v.ID, relationSuggestions, id)
	case "":
		a.clearPicked()
		if a.v.Selected != "" && a.v.Page != "entity" {
			a.closePane()
		}
	}
	a.repaint()
}

// A Board export is flat. Choose its decoder by shape, never by retrying a
// failed workspace decode. Otherwise a broken workspace with a second set of
// top-level entries could replace the graph and silently lose its settings.
func decodeWorkspaceImport(raw []byte) (Field, error) {
	if !utf8.Valid(raw) {
		return Field{}, errors.New("请使用 UTF-8 编码的 JSON")
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil || keys == nil {
		return Field{}, errors.New("JSON 无法解析，请检查文件完整性")
	}
	flat, entries := true, false
	for key := range keys {
		switch strings.ToLower(key) {
		case "format", "cursor_ms":
			return Field{}, errors.New("归档标记或游标无效")
		case "entries":
			entries = true
		case "links", "pins", "periods":
		default:
			flat = false
		}
	}
	if flat && entries {
		return importBoard(raw)
	}
	return decode(raw)
}

func (a *state) drop(paths []string) {
	if a.icalDrop(paths) {
		return
	}
	if a.modal.Peek() != "" && a.modal.Peek() != "sync" {
		return
	}
	a.pending = nil
	if a.modal.Peek() == "" && (a.dropWorkspaceFile(paths) || a.dropFilePack(paths)) {
		return
	}
	if a.portableDrop(paths) {
		return
	}
	if len(paths) != 1 || !strings.HasSuffix(strings.ToLower(paths[0]), ".json") {
		a.flash("请拖入 JSON 备份、Markdown 或 calx 文稿包")
		return
	}
	info, err := os.Stat(paths[0])
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		a.flash("仅接收 16 MB 以内的 JSON")
		return
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		a.flash("文件不可读")
		return
	}
	if a.trySyncDrop(raw) {
		return
	}
	f, err := decodeWorkspaceImport(raw)
	if err != nil {
		a.flash(err.Error())
		return
	}
	f.Source = "导入副本"
	a.pending = &f
	a.open("import")
}
func (a *state) weekLabel() string {
	t := a.v.Week
	_, n := t.ISOWeek()
	return fmt.Sprintf("W%02d   ·   %s", n, weekRange(t))
}
