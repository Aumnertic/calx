package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTemplateDefaultRoundTripsBothWorkspaces(t *testing.T) {
	for _, tc := range []struct {
		name string
		f    Field
	}{
		{"personal", personal()},
		{"example", demo(parseDay("2026-12-26"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := syncFingerprint(tc.f)
			for _, e := range tc.f.Board.Entries {
				for _, src := range []string{tc.f.templateFor(e.Kind), strings.Join(templateFields(e.Kind), "\n")} {
					text, err := renderTemplate(e.Kind, src, e, false)
					if err != nil {
						t.Fatalf("%s render: %v", e.ID, err)
					}
					out, err := readTemplate(e.Kind, src, text, e)
					if err != nil || out != e {
						t.Fatalf("%s round trip: %v\nwant %#v\n got %#v", e.ID, err, e, out)
					}
				}
			}
			if syncFingerprint(tc.f) != before {
				t.Fatal("formatting must not modify the workspace")
			}
		})
	}
}

func TestTemplateFieldsAreScopedToTheForm(t *testing.T) {
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			fields := templateFields(kind)
			has := func(field string) bool { return slices.Contains(fields, field) }
			timed := kind == "event" || kind == "activity"
			if !has(tplTitle) || !has(tplBody) || !has(tplNext) || has(tplWhen) != timed {
				t.Fatal(fields)
			}
			if has(tplGroup) != (kind == "track") || has(tplProgress) != (kind == "track") {
				t.Fatal(fields)
			}
			if has(tplReview) == timed || has(tplInterval) == timed || has(tplDue) == timed {
				t.Fatal(fields)
			}
			if err := checkTemplate(kind, defaultTemplate(kind)); err != nil {
				t.Fatal(err)
			}
			if err := checkTemplate(kind, strings.Join(fields, "\n")); err != nil {
				t.Fatal(err)
			}
			fields[0] = "changed"
			if templateFields(kind)[0] != tplTitle {
				t.Fatal("shared list backing array")
			}
		})
	}
	if defaultTemplate("unknown") != "" || templateFields("week") != nil {
		t.Fatal("an unsupported entity received a template")
	}
}

func TestTemplateScaffoldingAppearsOnlyOnEmptyCreation(t *testing.T) {
	const example = "## 来源\n- [ ] \n\n## 代码\n```go\n{{标题}}\n```\n"
	src := "# {{标题}}\n\n{{正文}}\n" + example
	for _, tc := range []struct {
		creating   bool
		body, want string
	}{
		{true, "", example},
		{false, "", ""},
		{false, "\n\n", "\n\n"},
		{true, "不要替我写", "不要替我写"},
		{false, example, example},
		{true, "  ", "  "},
	} {
		e := Entry{Kind: "idea", Title: "一个想法 💡", Note: tc.body}
		text, err := renderTemplate("idea", src, e, tc.creating)
		if err != nil || text != "# 一个想法 💡\n\n"+tc.want {
			t.Fatalf("%+v text %q: %v", tc, text, err)
		}
		out, err := readTemplate("idea", src, text, e)
		if err != nil || out.Note != tc.want {
			t.Fatal(out, err)
		}
		// Removing every character of a scaffold is a valid edit.
		out, err = readTemplate("idea", src, "# 一个想法 💡\n\n", out)
		rewritten, err2 := renderTemplate("idea", src, out, false)
		if err != nil || err2 != nil || rewritten != "# 一个想法 💡\n\n" {
			t.Fatal("removed scaffold reappeared", err, err2)
		}
	}
}

func TestTemplateCustomPrefixSuffixAndNoneditableFields(t *testing.T) {
	src := "---\n# 📌《{{标题}}》\n方向： {{分组}}\n位置：**{{进度}}**\n回顾：每 {{回看间隔}} 天\n下一步：　{{下一步}}\n---\n\n{{正文}}"
	e := Entry{Kind: "track", ID: "cal/main/42", Title: "第一版", Note: "原备注", Progress: "W1D2", Group: "study", Next: "写实验",
		At: "2026-01-26T16:05:21+08:00", ReviewEvery: 7, Review: "2026-12-31", Due: "2027-01-09", ReviewedAt: "2026-12-25", Source: "个人记录", Status: "paused", Ref: "ref", Tone: "sky", Icon: "git"}
	text, err := renderTemplate("track", src, e, false)
	if err != nil || !strings.Contains(text, "方向： 学习\n位置：**W1D2**\n回顾：每 7 天") {
		t.Fatal(text, err)
	}
	body := "### 学习\n- `{{正文}}` 和 {{时间}}\n\n**格式**  \n👩🏽‍💻\n"
	input := "---\n# 📌《中文 / 🐳》\n方向：开源\n位置：**W2D3**\n回顾：每 12 天\n下一步：\n---\n\n" + body
	out, err := readTemplate("track", src, input, e)
	want := e
	want.Title = "中文 / 🐳"
	want.Note = body
	want.Group = "oss"
	want.Progress = "W2D3"
	want.Next = ""
	want.ReviewEvery = 12
	if err != nil || out != want {
		t.Fatalf("read: %v\nwant %#v\n got %#v", err, want, out)
	}
	for _, bad := range []string{
		strings.Replace(input, "位置：**", "位置：", 1),
		strings.Replace(input, "W2D3**", "W2D3", 1),
		strings.Replace(input, "---", "--", 1),
	} {
		if got, err := readTemplate("track", src, bad, e); err == nil || got != e {
			t.Fatalf("corrupt header not rejected atomically: %v %+v", err, got)
		}
	}
}

func TestTemplateOpaqueBodyAndWindowsHeaders(t *testing.T) {
	const src = "# {{标题}}\r\n\r\n{{正文}}\r\n## 强调\r\n"
	body := "\r\n# {{标题}}\r\n\r\n" + strings.Repeat("雨", 50000) + "\r\n🍊\n"
	before := Entry{ID: "orig", Kind: "todo", Title: "👉 {{正文}} {{标题}}", Note: body, Status: "done", Due: "2028-01-01"}
	text, err := renderTemplate("todo", src, before, false)
	if err != nil || text != "# "+before.Title+"\n\n"+body {
		t.Fatal("body changed", err)
	}
	for _, v := range []string{text, "# " + before.Title + "\r\n\r\n" + body} {
		got, err := readTemplate("todo", src, v, before)
		if err != nil || got != before {
			t.Fatal("CRLF or markdown changed", err)
		}
	}
}

func templateLineError(t *testing.T, err error, n int) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("第 %d 行", n)) {
		t.Fatalf("expected error at line %d, got %v", n, err)
	}
}
func TestTemplateBadStructureReportsSourceLine(t *testing.T) {
	for _, tc := range []struct {
		kind, src string
		line      int
	}{
		{"week", "{{标题}}\n{{正文}}", 1},
		{"idea", "", 1},
		{"idea", "{{标题}}", 1},
		{"idea", "标题\n{{正文}}", 2},
		{"track", "{{标题}}\n标题：{{标题}}\n{{正文}}", 2},
		{"track", "{{标题}}\n{{分组}} - {{进度}}\n{{正文}}", 2},
		{"track", "{{标题}}\n{{分组}}\n{{时间}}\n{{正文}}", 3},
		{"goal", "{{标题}}\n{{分组}}\n{{正文}}", 2},
		{"goal", "{{标题}}\n{{状态}}\n{{正文}}", 2},
		{"idea", "{{标题}}\n{{来源}}\n{{正文}}", 2},
		{"event", "{{标题}}\n{{时间}}\n{{截止日期}}\n{{正文}}", 3},
		{"activity", "{{标题}}\n{{回看日期}}\n{{正文}}", 2},
		{"idea", "{{标题}}\n## {{正文}}", 2},
		{"idea", "{{标题}}\n{{正文}}!!", 2},
		{"idea", "{{标题}}\n{{下一步\n{{正文}}", 2},
		{"idea", "{{标题}}\n下一步}}\n{{正文}}", 2},
		{"idea", "{{标题}}\n{{}}\n{{正文}}", 2},
		{"idea", "{{标题}}\n\x00\n{{正文}}", 2},
		{"idea", "{{标题}}\n{{正文}}\n\xff", 3},
	} {
		t.Run(tc.kind+"/"+tc.src, func(t *testing.T) {
			templateLineError(t, checkTemplate(tc.kind, tc.src), tc.line)
			_, err := renderTemplate(tc.kind, tc.src, Entry{}, true)
			templateLineError(t, err, tc.line)
			_, err = readTemplate(tc.kind, tc.src, "", Entry{})
			templateLineError(t, err, tc.line)
		})
	}
}

func TestTemplateDatesAndIntervals(t *testing.T) {
	src := "# {{标题}}\n回看：{{回看日期}}\n间隔：{{回看间隔}}\n截止：{{截止日期}}\n{{正文}}"
	original := Entry{ID: "42", Kind: "todo", Title: "待办", Status: "done", ReviewEvery: 7, Due: "2027-03-02", Review: "2026-12-30"}
	text := "# 新待办\n回看：2028-02-29\n间隔：3660\n截止：2027-03-02\n个人内容"
	out, err := readTemplate("todo", src, text, original)
	if err != nil || out.ReviewEvery != 3660 || out.Review != "2028-02-29" || out.Title != "新待办" || out.Status != "done" {
		t.Fatal(out, err)
	}
	for _, tc := range []struct {
		from, to string
		line     int
	}{
		{"新待办", "  ", 1}, {"2028-02-29", "2027-02-29", 2}, {"2028-02-29", "2026-01-01T09:41", 2},
		{"3660", "0", 3}, {"3660", "3661", 3}, {"3660", "3.2", 3}, {"3660", "-1", 3}, {"3660", "2 周", 3},
		{"2027-03-02", "2027-04-31", 4}, {"2027-03-02", "2027-4-3", 4},
	} {
		got, err := readTemplate("todo", src, strings.Replace(text, tc.from, tc.to, 1), original)
		templateLineError(t, err, tc.line)
		if got != original {
			t.Fatal("invalid edit changed original")
		}
	}
	cleared, err := readTemplate("todo", src, "# 已处理\n回看：\n间隔：\n截止：\n", original)
	if err != nil || cleared.ReviewEvery != 0 || cleared.Due != "" || cleared.Review != "" {
		t.Fatal(cleared, err)
	}
	hidden, err := readTemplate("todo", "# {{标题}}\n{{正文}}", "# 已处理\n", original)
	if err != nil || hidden.ReviewEvery != original.ReviewEvery || hidden.Due != original.Due || hidden.Review != original.Review {
		t.Fatal(hidden, err)
	}
}

func TestTemplateEventAndActivityTimes(t *testing.T) {
	src := "# {{标题}}\n时间：{{时间}}\n{{正文}}"
	for _, kind := range []string{"event", "activity"} {
		for _, at := range []string{"2028-02-29", "2026-12-25 21:08", "2026-12-25T21:08", "2026-12-25T21:08:01", "2026-12-25 21:08:01.614", "2026-12-25T21:08:01.600+08:00", "2026-12-25 21:08:01Z"} {
			got, err := readTemplate(kind, src, "# 观察\n时间："+at+"\n🍂", Entry{Kind: kind, At: "2020-01-01"})
			if err != nil || got.At != strings.Replace(at, " ", "T", 1) {
				t.Fatal(at, got.At, err)
			}
			text, err := renderTemplate(kind, src, got, false)
			if err != nil {
				t.Fatal(err)
			}
			again, err := readTemplate(kind, src, text, got)
			if err != nil || again != got {
				t.Fatal(at, again, err)
			}
		}
		for _, bad := range []string{"", "2026-12-26T25:30", "2026-02-29", "2026-10-09 12:60", "2026-10-09 1:19", "2026-10-09 12:00 PM"} {
			_, err := readTemplate(kind, src, "# 观察\n时间："+bad+"\n", Entry{})
			templateLineError(t, err, 2)
		}
	}
}

func TestTemplateUnsupportedInputsLeaveBaseUntouched(t *testing.T) {
	base := Entry{ID: "42", Kind: "track", Title: "正常", Group: "study", Source: "本地"}
	if _, err := renderTemplate("idea", defaultTemplate("idea"), base, false); err == nil {
		t.Fatal("accepted wrong entity kind")
	}
	if got, err := readTemplate("idea", defaultTemplate("idea"), "# 类型被改了", base); err == nil || got != base {
		t.Fatal(got, err)
	}
	if got, err := readTemplate("track", defaultTemplate("track"), "# 已修改\n\n分组：未知\n进度：\n下一步：\n\n正文", base); err == nil || got != base {
		t.Fatal(got, err)
	}
	base.Next = "两\n行"
	_, err := renderTemplate("track", defaultTemplate("track"), base, false)
	templateLineError(t, err, 5)
	base.Next = ""
	base.Group = "legacy"
	text, err := renderTemplate("track", defaultTemplate("track"), base, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := readTemplate("track", defaultTemplate("track"), text, base); err != nil || got != base {
		t.Fatal(got, err)
	}
}

func TestTemplatePersistence(t *testing.T) {
	f := personal()
	if err := f.validateTemplates(); err != nil {
		t.Fatal(err)
	}
	old, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(old), `"templates"`) {
		t.Fatal("legacy workspace should remain unchanged")
	}
	round, err := decode(old)
	if err != nil || round.templateFor("track") != defaultTemplate("track") {
		t.Fatal(err)
	}
	custom := "# {{标题}}\n{{正文}}\n## 问题\n"
	f.Templates = map[string]string{"idea": custom}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := decode(raw)
	if err != nil || loaded.templateFor("idea") != custom || loaded.templateFor("todo") != defaultTemplate("todo") {
		t.Fatal(loaded.Templates, err)
	}
	copy := loaded.clone()
	copy.Templates["idea"] = "坏模板"
	if loaded.templateFor("idea") != custom {
		t.Fatal("undo copy aliases templates")
	}
	templateLineError(t, copy.validateTemplates(), 1)
	for _, bad := range []map[string]string{{"unknown": custom}, {"goal": ""}, {"activity": "{{标题}}\n{{分组}}\n{{正文}}"}} {
		f.Templates = bad
		if f.validateTemplates() == nil {
			t.Fatalf("accepted malformed templates %#v", bad)
		}
		raw, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decode(raw); err == nil || !strings.Contains(err.Error(), "第 ") {
			t.Fatalf("invalid template accepted on import or missing line number: %v", err)
		}
	}
}

func TestTemplateLabelSpacingAndMissingSlot(t *testing.T) {
	base := Entry{Kind: "track", Title: "灵感", Next: "下一步", ReviewEvery: 7}
	src := "# {{标题}}\n回看： {{回看间隔}} 天  \n下一步：　{{下一步}}  \n{{正文}}"
	out, err := readTemplate("track", src, "# 灵感\n回看：12天\n下一步：\n正文", base)
	if err != nil || out.Next != "" || out.Note != "正文" || out.ReviewEvery != 12 {
		t.Fatal(out, err)
	}
	// A missing line must not be consumed as a deliberately blank optional value.
	got, err := readTemplate("track", "# {{标题}}\n{{下一步}}\n{{正文}}", "# 标题", base)
	templateLineError(t, err, 2)
	if got != base {
		t.Fatal("silently cleared missing field")
	}
}
