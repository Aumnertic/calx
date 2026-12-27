package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
	"strings"
	"time"
)

type reminderForm struct {
	review, due, interval *ui.Signal[string]
}

func (a *state) resetReminder(e *Entry) {
	r := &a.reminder
	r.review = ui.NewSignal("")
	r.due = ui.NewSignal("")
	r.interval = ui.NewSignal("")

	if e != nil {
		r.review.Set(e.Review)
		r.due.Set(e.Due)
		if e.ReviewEvery > 0 {
			r.interval.Set(strconv.Itoa(e.ReviewEvery))
		}

	}
}
func (r *reminderForm) valid() bool {
	if r.review == nil {
		return true
	}
	for _, d := range []string{r.review.Peek(), r.due.Peek()} {
		if d != "" {
			if _, err := time.Parse(dateFormat, d); err != nil {
				return false
			}
		}
	}
	if x := r.interval.Peek(); x != "" {
		n, err := strconv.Atoi(x)
		if err != nil || n <= 0 || n > 3660 {
			return false
		}
	}
	return true
}
func (r *reminderForm) apply(e *Entry) {
	if r.review == nil {
		return
	}
	e.Due = r.due.Peek()
	e.Review = r.review.Peek()
	e.ReviewEvery, _ = strconv.Atoi(r.interval.Peek())
}
func (a *state) collectionIssue(title, edited string) string {
	for _, c := range a.field.Collections {
		if c.ID != edited && strings.EqualFold(strings.TrimSpace(title), c.Title) {
			return "这个名称已被其他集合使用。"
		}
	}
	return ""
}
func customCollection(id string) bool {
	var defaults Field
	defaults.defaults()
	return defaults.collection(id) == nil
}

func (a *state) deleteCollectionDialog(title func(string)) {
	c := a.field.collection(a.edited)
	if c == nil {
		return
	}
	title("移除集合「" + c.Title + "」？")
	for _, other := range a.field.Collections {
		if other.ID == c.ID {
			continue
		}
		for _, ref := range queryParse(other.Query.Expression).refs {
			if queryTarget(&a.field, ref) == c {
				sub(fmt.Sprintf("「%s」仍在使用这个集合，请先调整它的筛选规则。", other.Title))
				return
			}
		}
	}
	sub("会同时移除各视图中的卡片。条目、活动和关联全部保留，可在本次会话中撤销。")
	row(func() {
		button("保留集合", a.dismiss, false)
		spacer()
		button("移除集合", func() {
			id := c.ID
			next := a.field.clone()
			next.Collections = slices.DeleteFunc(next.Collections, func(x Collection) bool { return x.ID == id })
			for page := range next.Views {
				next.setCard(page, id, false)
			}
			if a.publishForm(next) {
				a.dismiss()
			}
		}, true)
	})
}
