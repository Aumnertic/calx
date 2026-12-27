package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Files are a durable, editable projection of the same committed snapshot.
// The desk lock is never held while submitting a mirror refresh. A later
// snapshot supersedes a queued one, leaving the UI free during first export.
type fileSyncQueue struct {
	submit  chan mirrorJob
	stopped bool
	seq     uint64
	pending bool
	hold    bool
	workers sync.WaitGroup
}
type mirrorChoice struct {
	key      entityFileKey
	missing  bool
	original string
	rendered string
}
type mirrorJob struct {
	choices  []mirrorChoice
	version  uint64
	snapshot Field
}

func (a *state) initFileMirror() {
	if !a.persist || runtime.GOOS == "js" || a.readErr != "" {
		return
	}
	queue := &a.mirrorRun
	if a.appearance.runningApp {
		ctx := ui.Current()
		in := make(chan mirrorJob, 1)
		queue.submit = in
		queue.workers.Add(1)
		go func() {
			defer queue.workers.Done()
			for job := range in {
				report, err := job.run()
				ctx.Post(func() {
					if queue.stopped || queue.seq != job.version {
						return
					}
					queue.pending = false
					a.fileMirrorDone(report, err)
				})
			}
		}()
		ui.OnCleanup(func() {
			queue.stopped = true
			queue.submit = nil
			close(in)
			queue.workers.Wait()
		})
	}
	if a.persistedHash != "" {
		a.refreshFileMirror(&a.field)
	}
}

// Explicit decisions travel with the snapshot. Never race a normal
// background refresh against an accepted external edit of the same file.
func (j *mirrorJob) run() (entityMirrorReport, error) {
	var first error
	for _, c := range j.choices {
		src, err := workspaceFileText(&j.snapshot, c.key)
		if err != nil || src != c.rendered {
			continue
		}
		if c.missing {
			err = restoreMissingEntityMirror(c.key, &j.snapshot)
		} else {
			err = acceptEntityMirror(c.key, c.original, &j.snapshot)
		}
		if first == nil {
			first = err
		}
	}
	report, err := syncEntityMirror(&j.snapshot)
	if err == nil {
		err = first
	}
	return report, err
}

func (a *state) refreshFileMirror(f *Field) {
	if !a.mirrorRun.hold {
		a.queueFileMirror(f, nil)
	}
}
func (a *state) queueFileMirror(f *Field, choices []mirrorChoice) {
	q := &a.mirrorRun
	if !a.persist || runtime.GOOS == "js" || q.stopped {
		return
	}
	job := mirrorJob{snapshot: *f, choices: choices}
	if q.submit == nil {
		report, err := job.run()
		a.fileMirrorDone(report, err)
		return
	}
	q.seq++
	q.pending = true
	select {
	case previous := <-q.submit:
		job.choices = append(previous.choices, choices...)
	default:
	}
	job.version = q.seq
	job.snapshot = f.clone()
	q.submit <- job
}
func (a *state) fileMirrorDone(report entityMirrorReport, err error) {
	a.mirrorReport = report
	a.mirrorError = ""
	if err != nil {
		a.mirrorError = err.Error()
	}
	if a.fileBrowser != nil && a.modal != nil && a.modal.Peek() == "files" {
		a.fileBrowser.inspectMirror()
	}
	if a.area.Valid() && a.modal != nil && a.modal.Peek() == "" && (err != nil || len(report.Conflicts) > 0) {
		a.flash("本机文件需核对 · 打开工作区文件查看")
	}
}
func (a *state) workspaceFileStatus() ([]entityFileKey, string) {
	switch {
	case runtime.GOOS == "js":
		return nil, "保存在当前浏览器，可导出 Markdown 文件包。"
	case a.mirrorError != "":
		return a.mirrorReport.Conflicts, "工作区已保存，本机文件同步失败。" + a.mirrorError
	case a.mirrorRun.pending:
		return a.mirrorReport.Conflicts, "正在更新本机文件…"
	case len(a.mirrorReport.Conflicts) > 0:
		return a.mirrorReport.Conflicts, fmt.Sprintf("%d 份文件在设备上变化，打开后可对照。", len(a.mirrorReport.Conflicts))
	case a.persistedHash == "":
		return nil, "首次保存后在本机生成 Markdown 文件。"
	default:
		return nil, fmt.Sprintf("已同步 %d 份文件", a.mirrorReport.Written+a.mirrorReport.Unchanged)
	}
}
func (d *sourceSession) drop(paths []string) {
	if d.composing() {
		return
	}
	if len(paths) != 1 || !strings.EqualFold(filepath.Ext(paths[0]), ".md") {
		d.message.Set("请拖入同一条目的 Markdown 文件")
		return
	}
	raw, err := readDroppedFile(paths[0], workspaceFileLimit)
	if err != nil {
		d.message.Set(err.Error())
		return
	}
	k, err := workspaceFileIdentity(string(raw))
	if err != nil {
		d.message.Set(err.Error())
		return
	}
	if k != d.key {
		d.message.Set("kind 或 id 不一致，请从工作区打开这份文件")
		return
	}
	if d.externalMode.Peek() != "" {
		d.message.Set("请先核对已有的本机文件")
		return
	}
	d.external = string(raw)
	d.externalMode.Set("dropped")
	d.panel.Set("external")
}

// A plain note is still handled by the ordinary Markdown importer. A file
// that clearly carries a calx identity must never fall through as a new idea.
func (a *state) dropWorkspaceFile(paths []string) bool {
	if len(paths) != 1 || !strings.EqualFold(filepath.Ext(paths[0]), ".md") {
		return false
	}
	raw, err := readDroppedFile(paths[0], workspaceFileLimit)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			a.flash(err.Error())
			return true
		}
		return false
	}
	src := string(raw)
	head, _, err := fileParts(src)
	if err != nil {
		if strings.HasPrefix(src, "---") && strings.Contains(src, "\nkind:") && strings.Contains(src, "\nid:") {
			a.flash(err.Error())
			return true
		}
		return false
	}
	if !strings.Contains("\n"+head, "\nkind:") || !strings.Contains("\n"+head, "\nid:") {
		return false
	}
	k, err := workspaceFileIdentity(src)
	if err != nil {
		a.flash(err.Error())
		return true
	}
	current, err := workspaceFileText(&a.field, k)
	if err != nil || (fileIsEntry(k) && a.field.Bin[k.ID] != "") {
		a.flash("未找到同一编号的文件，未改动工作区")
		return true
	}
	d := a.beginFileEditor(k, a.field, src, current, false, nil)
	d.panel.Set("changes")
	return true
}
