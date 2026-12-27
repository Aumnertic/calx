package main

import (
	_ "embed"
	"strings"
	"time"
)

//go:embed example.json
var sample []byte

func demo(today time.Time) Field {
	f, err := importBoard(sample)
	if err != nil {
		panic(err)
	}
	origin := parseDay("2026-12-26")
	offset := daysBetween(origin, today)
	move := func(s string) string {
		if s == "" {
			return ""
		}
		return day(parseDay(s).AddDate(0, 0, offset)) + s[10:]
	}
	for i := range f.Board.Entries {
		e := &f.Board.Entries[i]
		e.At = move(e.At)
		e.Review = move(e.Review)
		e.Due = move(e.Due)
	}
	notes := map[string]Journal{}
	for k, p := range f.Board.Periods {
		if strings.HasPrefix(k, "week/") {
			k = weekKey(parseDay(k[5:]).AddDate(0, 0, daysBetween(monday(origin), monday(today))))
		}
		if strings.HasPrefix(k, "month/") {
			k = "month/" + today.Format("2006-01") + "-01"
		}
		notes[k] = p
	}
	f.Board.Periods = notes
	f.Source = "示例数据"
	return f
}
