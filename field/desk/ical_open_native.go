//go:build !js

package main

import "github.com/egoist/mygo"

func chooseICalendar(done func([]byte, error)) {
	names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title: "选择日历文件", Parent: mygo.FocusedWindow(),
		Filters: []mygo.FileFilter{{Name: "日历文件", Extensions: []string{"ics", "csv"}}},
	})
	if err != nil || len(names) == 0 {
		done(nil, err)
		return
	}
	data, err := readICalFile(names[0])
	done(data, err)
}
