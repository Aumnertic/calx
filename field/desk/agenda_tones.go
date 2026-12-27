package main

// Event captions and swatches have different jobs. Keep the identifying
// color on the strip or icon, but increase text contrast over the colored
// background, including when the pointer is hovering over it.
type calendarCardTones struct {
	bg, hover, caption col
}

func calendarCard(tint, stroke col, compact bool) calendarCardTones {
	base, hot := float32(.14), float32(.21)
	if isLightPalette() {
		base, hot = .10, .16
	}
	if compact {
		base -= .025
		hot -= .02
	}
	bg, hover := paper.Mix(tint, base), paper.Mix(tint, hot)
	return calendarCardTones{bg, hover, calendarReadable(calendarCaption(stroke), hover)}
}

// A custom stylesheet may give two otherwise distinct accents nearly
// identical luminance. Preserve their hue where possible and vary just
// the foreground. The stripe and its source swatch still match exactly.
func calendarReadable(preferred, background col) col {
	if themeContrast(preferred, background) >= 4.5 {
		return preferred
	}
	fallback := contrastingText(background)
	if adjusted := preferred.Mix(fallback, .35); themeContrast(adjusted, background) >= 4.5 {
		return adjusted
	}
	return fallback
}

func calendarCaption(tone col) col {
	if isLightPalette() {
		return tone.Mix(ink, .24)
	}
	return tone.Mix(ink, .20)
}

func calendarQuietText() col {
	return calendarText.quiet
}

func calendarAccentText() col {
	return calendarText.accent
}

type yearDayTone struct{ fill, label col }
type calendarTextPalette struct {
	quiet, accent col
	today         yearDayTone
	heat          [5]yearDayTone
}

var calendarText = makeCalendarText()

// The year view can mount 366 labels at once. Resolve the five density
// levels once on theme changes instead of recomputing contrast per cell.
func makeCalendarText() calendarTextPalette {
	var out calendarTextPalette
	muted, emphasis := gray, todayInk
	if isLightPalette() {
		muted = gray.Mix(body, .35)
		emphasis = todayInk.Mix(ink, .22)
	}
	out.quiet = calendarReadable(muted, insetColor)
	out.accent = calendarReadable(emphasis, paper.Mix(todayInk, .17))
	out.today = yearDayTone{todayInk, calendarReadable(onAccent, todayInk)}
	for i, n := range [...]int{0, 1, 2, 4, 8} {
		fill, fg := yearHeat(n), body
		if n > 0 {
			fg = ink
		}
		if n >= 8 || n >= 4 && !isLightPalette() {
			fg = onAccent
		}
		out.heat[i] = yearDayTone{fill, calendarReadable(fg, fill)}
	}
	return out
}
