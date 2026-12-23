package view

import (
	"fmt"
	"time"
)

// Calendar displays a selectable month grid.
type Calendar struct {
	*View
	month    time.Time
	selected time.Time
	onSelect func(time.Time)
	cellSize float32
}

// NewCalendar creates a calendar for the current month.
func NewCalendar(ctx Context) *Calendar {
	now := time.Now()
	c := &Calendar{
		month:    time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local),
		cellSize: 34,
	}
	c.View = NewCustomView(ctx, c)
	c.SetFocusable(true)
	c.SetClickable(true)
	c.SetAccessibilityRole(AccessibilityGroup)
	return c
}

// SetMonth sets the visible month.
func (c *Calendar) SetMonth(month time.Time) *Calendar {
	if c == nil {
		return nil
	}
	c.month = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())
	c.RequestLayout()
	c.Invalidate()
	return c
}

// Month returns the visible month.
func (c *Calendar) Month() time.Time {
	if c == nil {
		return time.Time{}
	}
	return c.month
}

// SetSelected selects a date.
func (c *Calendar) SetSelected(date time.Time) *Calendar {
	if c == nil {
		return nil
	}
	c.selected = date
	c.month = time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
	c.Invalidate()
	return c
}

// Selected returns the selected date.
func (c *Calendar) Selected() time.Time {
	if c == nil {
		return time.Time{}
	}
	return c.selected
}

// OnSelect installs a date callback.
func (c *Calendar) OnSelect(fn func(time.Time)) *Calendar {
	if c != nil {
		c.onSelect = fn
	}
	return c
}

// SetCellSize changes date cell dimensions.
func (c *Calendar) SetCellSize(size float32) *Calendar {
	if c != nil && size > 0 {
		c.cellSize = size
		c.RequestLayout()
		c.Invalidate()
	}
	return c
}

// MeasureContent implements Measurer.
func (c *Calendar) MeasureContent(_ *View, _ Canvas, _ MeasureSpec, _ MeasureSpec) Size {
	if c == nil {
		return Size{}
	}
	return Size{Width: c.cellSize * 7, Height: c.cellSize*7 + 36}
}

// DrawContent implements Drawer.
func (c *Calendar) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if c == nil || v == nil || canvas == nil {
		return
	}
	theme := v.Theme()
	headerPaint := Paint{Color: v.resolvedTextColor(), TextSize: v.resolvedFontSize(), Bold: true}
	dayPaint := Paint{Color: v.resolvedTextColor(), TextSize: max(10, v.resolvedFontSize()-1)}
	mutedPaint := dayPaint
	mutedPaint.Color = theme.TextMuted
	monthLabel := c.month.Format("January 2006")
	canvas.DrawText(monthLabel, bounds.Left+8, bounds.Top+24, headerPaint)
	canvas.DrawText("‹", bounds.Right-c.cellSize*2.2, bounds.Top+24, headerPaint)
	canvas.DrawText("›", bounds.Right-c.cellSize*0.9, bounds.Top+24, headerPaint)

	weekStart := c.month
	for int(weekStart.Weekday()) != 0 {
		weekStart = weekStart.AddDate(0, 0, -1)
	}
	weekdays := []string{"S", "M", "T", "W", "T", "F", "S"}
	for column, label := range weekdays {
		x := bounds.Left + float32(column)*c.cellSize + c.cellSize/2 - 4
		canvas.DrawText(label, x, bounds.Top+52, mutedPaint)
	}
	for row := 0; row < 6; row++ {
		for column := 0; column < 7; column++ {
			date := weekStart.AddDate(0, 0, row*7+column)
			x := bounds.Left + float32(column)*c.cellSize
			y := bounds.Top + 60 + float32(row)*c.cellSize
			rect := Rect{Left: x + 2, Top: y + 2, Right: x + c.cellSize - 2, Bottom: y + c.cellSize - 2}
			if sameDate(date, c.selected) {
				canvas.DrawRoundRect(rect, 6, Paint{Color: theme.Accent})
			}
			paint := dayPaint
			if date.Month() != c.month.Month() {
				paint.Color = theme.TextMuted
			}
			if sameDate(date, c.selected) {
				paint.Color = theme.AccentText
			}
			label := fmt.Sprintf("%d", date.Day())
			size := canvas.MeasureText(label, paint)
			canvas.DrawText(label, x+(c.cellSize-size.Width)/2, y+c.cellSize*0.68, paint)
		}
	}
}

// OnMouseDown selects a day or changes month.
func (c *Calendar) HandleMouseDown(v *View, ev *Event) {
	if c == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	if ev.OffsetY <= 36 {
		if ev.OffsetX > v.GetWidth()-c.cellSize*1.5 {
			c.SetMonth(c.month.AddDate(0, 1, 0))
		} else if ev.OffsetX > v.GetWidth()-c.cellSize*3 {
			c.SetMonth(c.month.AddDate(0, -1, 0))
		}
		return
	}
	column := int(ev.OffsetX / c.cellSize)
	row := int((ev.OffsetY - 60) / c.cellSize)
	if column < 0 || column > 6 || row < 0 || row > 5 {
		return
	}
	weekStart := c.month
	for int(weekStart.Weekday()) != 0 {
		weekStart = weekStart.AddDate(0, 0, -1)
	}
	c.selectDate(weekStart.AddDate(0, 0, row*7+column))
}

// OnKeyDown navigates dates by day or week.
func (c *Calendar) HandleKeyDown(v *View, ev *Event) {
	if c == nil || ev == nil {
		return
	}
	selected := c.selected
	if selected.IsZero() {
		selected = c.month
	}
	switch ev.Key {
	case KeyLeft:
		selected = selected.AddDate(0, 0, -1)
	case KeyRight:
		selected = selected.AddDate(0, 0, 1)
	case KeyUp:
		selected = selected.AddDate(0, 0, -7)
	case KeyDown:
		selected = selected.AddDate(0, 0, 7)
	case KeyPageUp:
		selected = addCalendarMonths(selected, -1)
	case KeyPageDown:
		selected = addCalendarMonths(selected, 1)
	default:
		return
	}
	c.SetSelected(selected)
	if c.onSelect != nil {
		c.onSelect(selected)
	}
	ev.PreventDefault()
}

func addCalendarMonths(date time.Time, months int) time.Time {
	first := time.Date(
		date.Year(),
		time.Month(int(date.Month())+months),
		1,
		date.Hour(),
		date.Minute(),
		date.Second(),
		date.Nanosecond(),
		date.Location(),
	)
	lastDay := time.Date(
		first.Year(),
		first.Month()+1,
		0,
		0, 0, 0, 0,
		first.Location(),
	).Day()
	return time.Date(
		first.Year(),
		first.Month(),
		min(date.Day(), lastDay),
		date.Hour(),
		date.Minute(),
		date.Second(),
		date.Nanosecond(),
		date.Location(),
	)
}

func (c *Calendar) selectDate(date time.Time) {
	c.selected = date
	if date.Month() != c.month.Month() {
		c.month = time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
	}
	c.Invalidate()
	if c.onSelect != nil {
		c.onSelect(date)
	}
}

func sameDate(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return false
	}
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// SaveViewState stores month and selection.
func (c *Calendar) SaveViewState(_ *View, state StateWriter) {
	if c == nil || state == nil {
		return
	}
	state.PutString("month", c.month.Format("2006-01"))
	if !c.selected.IsZero() {
		state.PutString("selected", c.selected.Format("2006-01-02"))
	}
}

// RestoreViewState restores month and selection.
func (c *Calendar) RestoreViewState(v *View, state StateReader) {
	if c == nil || state == nil {
		return
	}
	if value, ok := state.GetString("month"); ok {
		if parsed, err := time.ParseInLocation("2006-01", value, time.Local); err == nil {
			c.month = parsed
		}
	}
	if value, ok := state.GetString("selected"); ok {
		if parsed, err := time.ParseInLocation("2006-01-02", value, time.Local); err == nil {
			c.selected = parsed
		}
	}
	if v != nil {
		v.Invalidate()
	}
}
