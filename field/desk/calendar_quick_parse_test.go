package main

import (
	"fmt"
	"testing"
	"time"
)

func quickTestDates() (time.Time, time.Time) {
	loc := time.FixedZone("Test", 8*3600)
	return time.Date(2026, 12, 26, 20, 0, 0, 0, loc), time.Date(2027, 2, 3, 0, 0, 0, 0, loc)
}
func quickTestRange(p quickPlan) string {
	layout := "2006-01-02 15:04"
	if p.allDay {
		layout = "2006-01-02"
	}
	out := p.start.Format(layout)
	if !p.end.IsZero() {
		out += " → " + p.end.Format(layout)
	}
	return out
}
func TestCalendarQuickLanguage(t *testing.T) {
	today, other := quickTestDates()
	for _, tc := range []struct{ raw, title, want string }{
		{"下周三下午三点到五点 换书", "换书", "2026-12-30 15:00 → 2026-12-30 17:00"},
		{"明天 10:00 开会", "开会", "2026-12-27 10:00"},
		{"12月30日 全天", "", "2026-12-30"},
		{"明天下午两点半到四点一刻 讨论 Mini-KV", "讨论 Mini-KV", "2026-12-27 14:30 → 2026-12-27 16:15"},
		{"下星期天 09：05 至 10：30 开源会议", "开源会议", "2027-01-03 09:05 → 2027-01-03 10:30"},
		{"下周日晚上九点到十一点 读书会", "读书会", "2027-01-03 21:00 → 2027-01-03 23:00"},
		{"明晚 19:00 英语练习", "英语练习", "2026-12-27 19:00"},
		{"下午3-5点 换书", "换书", "2026-12-26 15:00 → 2026-12-26 17:00"},
		{"下午三点到五点 LAB 12-345", "LAB 12-345", "2026-12-26 15:00 → 2026-12-26 17:00"},
		{"2027-01-02 全天 假期", "假期", "2027-01-02"},
		{"2027/1/2 00:00 跨年", "跨年", "2027-01-02 00:00"},
		{"二〇二八年二月二十九日 中午十二点 午餐", "午餐", "2028-02-29 12:00"},
		{"１２月３０日 １４：２０ 预演", "预演", "2026-12-30 14:20"},
		{"2026年12月30日到2027年1月2日 全天 市集", "市集", "2026-12-30 → 2027-01-03"},
		{"12月30日至1月2日 休假", "休假", "2026-12-30 → 2027-01-03"},
		{"12月30号到31号 全天 复盘", "复盘", "2026-12-30 → 2027-01-01"},
		{"今天 23:15 到次日 00:30 值班", "值班", "2026-12-26 23:15 → 2026-12-27 00:30"},
		{"今天 23:15 持续 1 小时 30 分钟 值班", "值班", "2026-12-26 23:15 → 2026-12-27 00:45"},
		{"开会 后天 9:00 持续半小时", "开会", "2026-12-28 09:00 → 2026-12-28 09:30"},
		{"后天 14:00 90分钟 读书会", "读书会", "2026-12-28 14:00 → 2026-12-28 15:30"},
		{"今天「明天十点」 16:00", "「明天十点」", "2026-12-26 16:00"},
		{"本周三 上午十点三刻 看牙", "看牙", "2026-12-23 10:45"},
		{"下个月5号 09:00 提交", "提交", "2027-01-05 09:00"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			p := parseCalendarQuick(tc.raw, today, today)
			if p.issue != "" || p.requireChoice || len(p.choices) != 1 {
				t.Fatalf("choices %+v", p)
			}
			if got := quickTestRange(p.choices[0]); got != tc.want || p.choices[0].title != tc.title {
				t.Fatalf("got %q %q, want %q %q", got, p.choices[0].title, tc.want, tc.title)
			}
		})
	}
	q := parseCalendarQuick("10:00 学习", today, other)
	if len(q.choices) != 1 || quickTestRange(q.choices[0]) != "2027-02-03 10:00" {
		t.Fatal(q)
	}
	q = parseCalendarQuick("明天 10:00 学习", today, other)
	if len(q.choices) != 1 || quickTestRange(q.choices[0]) != "2026-12-27 10:00" {
		t.Fatal("relative day used calendar selection", q)
	}
}

func TestCalendarQuickAmbiguity(t *testing.T) {
	today, _ := quickTestDates()
	for _, tc := range []struct {
		input string
		count int
	}{
		{"周三 10:00 开会", 2}, {"明天三点开会", 2}, {"周末 9:00 学习", 2}, {"明天 22:00-01:00 直播", 1}, {"1月1日 全天 元旦", 2},
	} {
		result := parseCalendarQuick(tc.input, today, today)
		if len(result.choices) != tc.count || !result.requireChoice || result.issue != "" {
			t.Fatal(tc, result)
		}
	}
	for _, input := range []string{"", "只有标题", "明天 25:00 熬夜", "12月32日 全天", "2027-02-29 复盘", "明天 09:67 会议", "明天下午 讨论", "上午15点 开会", "明天 全天 14:00 会议", "今天 12:30 到 12:30 测试", "今天 9:00- 遗漏", "明天 9:00 10:00", "明天 9:00-10:00 持续 1 小时", "明天 后天 整理", "明天提前31天提醒", "今天 持续0小时", "明天 9:00:30 开会"} {
		result := parseCalendarQuick(input, today, today)
		if result.issue == "" || len(result.choices) > 0 {
			t.Errorf("%q should be invalid, got %+v", input, result)
		}
	}
}
func TestCalendarQuickRecurrence(t *testing.T) {
	today, _ := quickTestDates()
	cases := []struct {
		input, date, repeat, remind string
		mask                        uint8
	}{
		{"每周三 10:00 提前15分钟提醒 例会", "2026-12-30 10:00", "weekly", "15", 8},
		{"每周一、三、五 下午三点 运动", "2026-12-28 15:00", "weekly", "", 42},
		{"每个工作日 上午九点 练习", "2026-12-28 09:00", "weekly", "", 62},
		{"每天早上七点提前半小时提醒 跑步", "2026-12-26 07:00", "daily", "30", 0},
	}
	for _, tc := range cases {
		result := parseCalendarQuick(tc.input, today, today)
		if result.issue != "" || len(result.choices) != 1 {
			t.Errorf("%s %+v", tc.input, result)
			continue
		}
		plan := result.choices[0]
		if quickTestRange(plan) != tc.date || plan.frequency != tc.repeat || plan.weekdays != tc.mask || plan.reminder != tc.remind {
			t.Error(fmt.Sprintf("%s %+v", tc.input, plan))
		}
	}
}
