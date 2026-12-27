package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The client has one field window. Its immediate-mode painter and its
// retained editors consume the same palette. Keep the original dark
// palette immutable, even after several rounds of custom colours.
type themeKey struct {
	light bool
	css   string
}
type appearanceState struct {
	ctx        *ui.Context
	current    themeKey
	revision   *ui.Signal[int]
	runningApp bool
}

var selectedPalette themeKey
var onAccent = hex("#171716")

func isLightPalette() bool { return selectedPalette.light }

func baseTheme(light bool) map[string]col {
	if light {
		return map[string]col{
			"paper": hex("#f7f6f1"), "page": hex("#f1f0e9"), "hover": hex("#e5e3d9"), "inset": hex("#ebe9df"),
			"ink": hex("#292923"), "title": hex("#23241f"), "body": hex("#484a41"), "muted": hex("#696b60"), "dim": hex("#78796d"),
			"border": hex("#d5d3c7"), "edge": hex("#e2e0d6"), "accent": hex("#696289"), "strong": hex("#574e80"), "today": hex("#975419"),
			"iris": hex("#655e86"), "blue": hex("#52647e"), "orange": hex("#955223"), "mint": hex("#366e60"),
			"rose": hex("#914d60"), "sky": hex("#37668b"), "gray": hex("#696b60"), "purple": hex("#685285"),
		}
	}
	return map[string]col{
		"paper": hex("#171716"), "page": hex("#1b1b19"), "hover": hex("#252423"), "inset": hex("#21201f"),
		"ink": hex("#d9d7cd"), "title": hex("#e5e2d7"), "body": hex("#c1bfb3"), "muted": hex("#92918b"), "dim": hex("#73726e"),
		"border": hex("#343330"), "edge": hex("#2c2c2a"), "accent": hex("#a19ec2"), "strong": hex("#b2aed1"), "today": hex("#ddb685"),
		"iris": hex("#a19ec2"), "blue": hex("#a9abb9"), "orange": hex("#bd9976"), "mint": hex("#90a89b"),
		"rose": hex("#bf97a4"), "sky": hex("#a19ec2"), "gray": hex("#92918b"), "purple": hex("#aba4bf"),
	}
}

func (p Preferences) themeKey() themeKey {
	if p.Theme == "light" {
		return themeKey{true, p.LightThemeCSS}
	}
	return themeKey{false, p.ThemeCSS}
}
func (p *Preferences) setCSS(value string) {
	if p.Theme == "light" {
		p.LightThemeCSS = value
	} else {
		p.ThemeCSS = value
	}
}

func themeLuminance(c col) float64 {
	linear := func(b uint8) float64 {
		z := float64(b) / 255
		if z <= .04045 {
			return z / 12.92
		}
		return math.Pow((z+.055)/1.055, 2.4)
	}
	return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
}
func themeContrast(a, b col) float64 {
	x, y := themeLuminance(a), themeLuminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}
func contrastingText(bg col) col {
	dark, light := hex("#161614"), hex("#fffefa")
	if themeContrast(bg, dark) > themeContrast(bg, light) {
		return dark
	}
	return light
}
func checkPalette(p map[string]col) error {
	for _, pair := range [][2]string{{"ink", "paper"}, {"title", "paper"}, {"body", "paper"}, {"ink", "page"}, {"body", "page"}, {"ink", "inset"}, {"body", "hover"}} {
		if v := themeContrast(p[pair[0]], p[pair[1]]); v < 2.8 {
			return fmt.Errorf("--%s 与 --%s 太接近，文字会难以辨认（%.1f∶1）", pair[0], pair[1], v)
		}
	}
	return nil
}

func (k themeKey) palette() (map[string]col, error) {
	p, err := compileThemeCSS(k.css, baseTheme(k.light))
	if err != nil {
		return nil, err
	}
	return p, checkPalette(p)
}

func installPalette(k themeKey, p map[string]col) {
	selectedPalette = k
	paper, page, white, insetColor = p["paper"], p["page"], p["hover"], p["inset"]
	ink, pageInk, body, gray, dim = p["ink"], p["title"], p["body"], p["muted"], p["dim"]
	border, edge, violet, deep, todayInk = p["border"], p["edge"], p["accent"], p["strong"], p["today"]
	onAccent = contrastingText(violet)
	for _, name := range []string{"iris", "blue", "orange", "mint", "rose", "sky", "gray", "purple"} {
		colors[name] = p[name]
	}
	refreshCalendarColors()
}

func currentControlTheme() *ui.Theme {
	t := ui.DarkTheme()
	if isLightPalette() {
		t = ui.LightTheme()
	}
	t.Background = paper
	t.Surface = page
	t.SurfaceHover = white
	t.SurfacePressed = insetColor
	t.Text, t.TextMuted = ink, gray
	t.Border, t.BorderStrong = edge, border
	t.Accent, t.AccentText = violet, onAccent
	t.AccentHover = deep
	t.AccentPressed = violet.Mix(ink, .16)
	t.Focus = violet.Alpha(.74)
	t.Selection = violet.Alpha(.30)
	t.Scrollbar = gray.Alpha(.48)
	t.Warning, t.Danger, t.Success = colors["orange"], colors["rose"], colors["mint"]
	t.Inverse = ink
	t.InverseText = paper
	return t
}
func (a *state) themeStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		a.appearance.revision.Get()
		return s.Of(s.Background(paper), s.TextColor(ink), s.SelectionColor(violet.Alpha(.28)), s.CaretColor(deep), s.PlaceholderColor(gray))
	})
}
func (a *state) applyThemeKey(k themeKey, init bool) {
	p, err := k.palette()
	if err != nil {
		// Invalid overlays cannot make a saved workspace unreadable.
		k.css = ""
		p = baseTheme(k.light)
	}
	if !init && k == a.appearance.current && k == selectedPalette {
		return
	}
	if k != selectedPalette || init {
		installPalette(k, p)
	}
	a.appearance.current = k
	if a.appearance.runningApp {
		target := mygo.ThemeDark
		if k.light {
			target = mygo.ThemeLight
		}
		if mygo.Theme.Source() != target {
			mygo.Theme.SetSource(target)
		}
	}
	a.appearance.ctx.SetTheme(currentControlTheme())
	if init {
		return
	}
	// A display list contains premixed colours. Do not replay dark snapshots
	// over a light background while the next page is being laid out.
	a.work.motion = motion{}
	a.blocksCache = nil
	a.appearance.revision.Set(a.appearance.revision.Peek() + 1)
	a.area.Repaint()
}

func (a *state) initTheme() {
	a.appearance.revision = ui.NewSignal(0)
	a.appearance.ctx = ui.Current()
	original := selectedPalette
	a.applyThemeKey(a.field.Settings.themeKey(), true)
	ui.OnCleanup(func() {
		if selectedPalette != original {
			p, err := original.palette()
			if err == nil {
				installPalette(original, p)
			}
		}
	})
}
func (a *state) syncTheme() {
	if a.appearance.revision != nil && a.field.Settings.themeKey() != a.appearance.current {
		a.applyThemeKey(a.field.Settings.themeKey(), false)
	}
}
func (a *state) useTheme(light bool) {
	next := a.field.clone()
	next.Settings.Theme = ""
	if light {
		next.Settings.Theme = "light"
	}
	if err := a.publishEdit(next); err != nil {
		a.flash(err.Error())
		return
	}
	a.refresh()
}
func (a *state) toggleTheme() { a.useTheme(!a.field.Settings.themeKey().light) }
