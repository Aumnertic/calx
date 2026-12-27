package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const maxScheduleReminders = 32

func (s Schedule) reminderOffsets() []int {
	if s.Reminder == nil {
		return nil
	}
	result := make([]int, 1, len(s.ExtraReminders)+1)
	result[0] = *s.Reminder
	result = append(result, s.ExtraReminders...)
	slices.Sort(result)
	slices.Reverse(result)
	return result
}

func (s Schedule) validateReminders() error {
	if len(s.ExtraReminders) >= maxScheduleReminders {
		return fmt.Errorf("每条记录最多设置 %d 个提醒", maxScheduleReminders)
	}
	if s.Reminder == nil {
		if len(s.ExtraReminders) != 0 {
			return errors.New("附加提醒缺少主提醒")
		}
		return nil
	}
	previous := -1
	for _, lead := range s.reminderOffsets() {
		switch {
		case lead < 0 || lead > 43200:
			return errors.New("提醒提前量应在 0 到 43200 分钟内")
		case previous == lead:
			return fmt.Errorf("提前 %d 分钟的提醒重复了", lead)
		case lead > *s.Reminder:
			return errors.New("主提醒应为最早的提醒")
		}
		previous = lead
	}
	return nil
}

func (s *Schedule) setOffsets(values []int) error {
	if len(values) == 0 {
		s.Reminder = nil
		s.ExtraReminders = nil
		return nil
	}
	values = slices.Clone(values)
	slices.Sort(values)
	slices.Reverse(values)
	candidate := Schedule{Reminder: &values[0]}
	if len(values) > 1 {
		candidate.ExtraReminders = values[1:]
	}
	if err := candidate.validateReminders(); err != nil {
		return err
	}
	s.Reminder, s.ExtraReminders = candidate.Reminder, candidate.ExtraReminders
	return nil
}

func (s Schedule) reminderText() string {
	values := s.reminderOffsets()
	text := make([]string, len(values))
	for i, n := range values {
		text[i] = strconv.Itoa(n)
	}
	return strings.Join(text, ", ")
}

func (s *Schedule) readReminderText(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return s.setOffsets(nil)
	}
	fields := strings.Split(strings.NewReplacer("，", ",", "、", ",", ";", ",", "；", ",").Replace(raw), ",")
	if len(fields) > maxScheduleReminders {
		return fmt.Errorf("每条记录最多设置 %d 个提醒", maxScheduleReminders)
	}
	values := make([]int, len(fields))
	for i, v := range fields {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return errors.New("提醒请填整数分钟，多次提醒用逗号分隔，留空关闭")
		}
		values[i] = n
	}
	return s.setOffsets(values)
}
