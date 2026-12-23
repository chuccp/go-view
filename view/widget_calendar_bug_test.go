package view

import (
	"testing"
	"time"
)

func TestCalendarPageKeysClampToTargetMonth(t *testing.T) {
	calendar := NewCalendar(&testContext{})
	var selected []time.Time
	calendar.OnSelect(func(date time.Time) { selected = append(selected, date) })

	calendar.SetSelected(time.Date(2025, time.January, 31, 12, 0, 0, 0, time.Local))
	calendar.HandleKeyDown(calendar.View, &Event{Key: KeyPageDown})
	if len(selected) != 1 {
		t.Fatalf("PageDown selections = %v", selected)
	}
	if got := selected[0]; got.Year() != 2025 || got.Month() != time.February || got.Day() != 28 {
		t.Fatalf("Jan 31 PageDown = %v, want 2025-02-28", got)
	}

	calendar.SetSelected(time.Date(2024, time.March, 31, 12, 0, 0, 0, time.Local))
	calendar.HandleKeyDown(calendar.View, &Event{Key: KeyPageUp})
	if got := selected[1]; got.Year() != 2024 || got.Month() != time.February || got.Day() != 29 {
		t.Fatalf("Mar 31 PageUp = %v, want 2024-02-29", got)
	}
}
