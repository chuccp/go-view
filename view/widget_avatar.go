package view

import "unicode"

// Avatar displays a circular image or name initials.
type Avatar struct {
	*View
	image  *Image
	name   string
	size   float32
	cache  *Image
	cached float32
}

// NewAvatar creates a 40 DIP avatar.
func NewAvatar(ctx Context, name ...string) *Avatar {
	a := &Avatar{size: 40}
	if len(name) > 0 {
		a.name = name[0]
	}
	a.View = NewCustomView(ctx, a)
	a.SetAccessibilityRole(AccessibilityImage)
	a.SetContentDescription(a.name)
	return a
}

// SetImage sets an avatar bitmap.
func (a *Avatar) SetImage(image *Image) *Avatar {
	if a == nil {
		return nil
	}
	a.image = image
	a.cache = nil
	a.Invalidate()
	return a
}

// SetName sets the initials fallback.
func (a *Avatar) SetName(name string) *Avatar {
	if a == nil {
		return nil
	}
	a.name = name
	a.SetContentDescription(name)
	a.Invalidate()
	return a
}

// SetSize sets the avatar diameter.
func (a *Avatar) SetSize(size float32) *Avatar {
	if a == nil || size <= 0 {
		return a
	}
	a.size = size
	a.SetWidth(size)
	a.SetHeight(size)
	return a
}

func (a *Avatar) MeasureContent(_ *View, _ Canvas, _ MeasureSpec, _ MeasureSpec) Size {
	if a == nil {
		return Size{}
	}
	return Size{Width: a.size, Height: a.size}
}

// DrawContent implements Drawer.
func (a *Avatar) DrawContent(v *View, c Canvas, bounds Rect) {
	if a == nil || v == nil || c == nil {
		return
	}
	diameter := min(bounds.Width(), bounds.Height())
	rect := Rect{Right: diameter, Bottom: diameter}
	if a.image != nil {
		if a.cache == nil || a.cached != diameter {
			a.cache = circularAvatarImage(a.image, int(diameter+0.5))
			a.cached = diameter
		}
		if a.cache != nil {
			c.DrawImage(a.cache, rect, Paint{})
			return
		}
	}
	t := v.Theme()
	c.DrawRoundRect(rect, diameter/2, Paint{Color: t.Accent})
	initials := avatarInitials(a.name)
	if initials != "" {
		p := Paint{
			Color:    t.AccentText,
			TextSize: diameter * 0.38,
			Bold:     true,
		}
		size := c.MeasureText(initials, p)
		c.DrawText(initials, (diameter-size.Width)/2, diameter/2+size.Height*0.3, p)
	}
}

func avatarInitials(name string) string {
	runes := make([]rune, 0, 2)
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			runes = append(runes, unicode.ToUpper(r))
			if len(runes) == 2 {
				break
			}
		}
	}
	return string(runes)
}

func circularAvatarImage(source *Image, size int) *Image {
	if source == nil || size <= 0 || source.Width <= 0 || source.Height <= 0 {
		return nil
	}
	out := NewImage(size, size)
	radius := float64(size) / 2
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) + 0.5 - radius
			dy := float64(y) + 0.5 - radius
			if dx*dx+dy*dy > radius*radius {
				continue
			}
			sx := x * source.Width / size
			sy := y * source.Height / size
			out.Set(x, y, source.At(sx, sy))
		}
	}
	return out
}
