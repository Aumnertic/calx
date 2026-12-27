//go:build !js

package main

import "github.com/egoist/mygo"

func (a *state) guardWindow(w *mygo.Window) {
	ending, asking := false, false
	w.OnBlur(func() { _ = a.flushLocalDrafts() })
	remove := mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		ending = e.SessionEnding
		_ = a.flushLocalDrafts()
	})
	w.OnClosed(remove)
	w.OnClose(func(e *mygo.CloseEvent) {
		// OS shutdown cannot be canceled and must never wait on a sheet.
		kept := a.checkpointForClose()
		if ending || !a.hasDraft() {
			return
		}
		if asking {
			e.PreventDefault()
			return
		}
		asking = true
		detail, action := "继续编辑可以回到当前草稿。若直接关闭，这些改动会丢失。", "放弃并关闭"
		destructive := []int{1}
		if kept {
			detail, action = "未保存的文稿已写入本机草稿箱，重新打开后可以继续编辑。", "保留草稿并关闭"
			destructive = nil
		}
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: w, Type: mygo.MessageWarning, Title: "calx",
			Message: "还有未保存的修改", Detail: detail,
			Buttons: []string{"继续编辑", action}, DefaultButton: 0, CancelButton: 0,
			DestructiveButtons: destructive,
		})
		asking = false
		if err != nil || result.Button != 1 {
			e.PreventDefault()
		}
	})
}
