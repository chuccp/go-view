package material

import (
	"math"

	"github.com/chuccp/go-view/view"
)

// FromSeed creates a deterministic Material-inspired light or dark scheme from
// a seed color. The caller can feed a brand color or a platform wallpaper seed.
func FromSeed(seed view.Color, dark bool) *view.Theme {
	h, s, _ := rgbToHSL(seed)
	if s < 0.25 {
		s = 0.25
	}
	primaryS := math.Min(0.85, s*0.9+0.08)
	secondaryS := math.Min(0.35, s*0.34)
	neutralS := math.Min(0.08, s*0.08)

	var colors view.ColorRoles
	if dark {
		colors = view.ColorRoles{
			Primary:              hsl(h, primaryS, 0.78),
			OnPrimary:            hsl(h, primaryS, 0.18),
			PrimaryContainer:     hsl(h, primaryS, 0.32),
			OnPrimaryContainer:   hsl(h, primaryS*0.8, 0.92),
			Secondary:            hsl(h, secondaryS, 0.78),
			OnSecondary:          hsl(h, secondaryS, 0.18),
			SecondaryContainer:   hsl(h, secondaryS, 0.3),
			OnSecondaryContainer: hsl(h, secondaryS, 0.92),
			Error:                view.Hex("#f2b8b5"),
			OnError:              view.Hex("#601410"),
			ErrorContainer:       view.Hex("#8c1d18"),
			OnErrorContainer:     view.Hex("#f9dedc"),
			Surface:              hsl(h, neutralS, 0.075),
			OnSurface:            hsl(h, neutralS, 0.91),
			SurfaceVariant:       hsl(h, neutralS, 0.29),
			OnSurfaceVariant:     hsl(h, neutralS, 0.8),
			SurfaceContainerLow:  hsl(h, neutralS, 0.11),
			SurfaceContainer:     hsl(h, neutralS, 0.14),
			SurfaceContainerHigh: hsl(h, neutralS, 0.18),
			InverseSurface:       hsl(h, neutralS, 0.91),
			OnInverseSurface:     hsl(h, neutralS, 0.18),
			Outline:              hsl(h, neutralS, 0.6),
			OutlineVariant:       hsl(h, neutralS, 0.3),
			Scrim:                view.RGBA(0, 0, 0, 0.5),
		}
	} else {
		colors = view.ColorRoles{
			Primary:              hsl(h, primaryS, 0.4),
			OnPrimary:            view.Hex("#ffffff"),
			PrimaryContainer:     hsl(h, primaryS*0.65, 0.9),
			OnPrimaryContainer:   hsl(h, primaryS, 0.15),
			Secondary:            hsl(h, secondaryS, 0.42),
			OnSecondary:          view.Hex("#ffffff"),
			SecondaryContainer:   hsl(h, secondaryS*0.6, 0.9),
			OnSecondaryContainer: hsl(h, secondaryS, 0.18),
			Error:                view.Hex("#b3261e"),
			OnError:              view.Hex("#ffffff"),
			ErrorContainer:       view.Hex("#f9dedc"),
			OnErrorContainer:     view.Hex("#410e0b"),
			Surface:              hsl(h, neutralS, 0.985),
			OnSurface:            hsl(h, neutralS, 0.12),
			SurfaceVariant:       hsl(h, neutralS, 0.9),
			OnSurfaceVariant:     hsl(h, neutralS, 0.3),
			SurfaceContainerLow:  hsl(h, neutralS, 0.96),
			SurfaceContainer:     hsl(h, neutralS, 0.94),
			SurfaceContainerHigh: hsl(h, neutralS, 0.91),
			InverseSurface:       hsl(h, neutralS, 0.18),
			OnInverseSurface:     hsl(h, neutralS, 0.93),
			Outline:              hsl(h, neutralS, 0.48),
			OutlineVariant:       hsl(h, neutralS, 0.8),
			Scrim:                view.RGBA(0, 0, 0, 0.32),
		}
	}
	return newThemeWithColors(colors, dark)
}

func rgbToHSL(c view.Color) (h, s, l float64) {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	maximum := math.Max(r, math.Max(g, b))
	minimum := math.Min(r, math.Min(g, b))
	l = (maximum + minimum) / 2
	if maximum == minimum {
		return 0, 0, l
	}
	d := maximum - minimum
	if l > 0.5 {
		s = d / (2 - maximum - minimum)
	} else {
		s = d / (maximum + minimum)
	}
	switch maximum {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h /= 6
	return h, s, l
}

func hsl(h, s, l float64) view.Color {
	h = math.Mod(h, 1)
	if h < 0 {
		h++
	}
	if s <= 0 {
		v := uint8(math.Round(l * 255))
		return view.RGB(v, v, v)
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	channel := func(t float64) uint8 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		var v float64
		switch {
		case t < 1.0/6:
			v = p + (q-p)*6*t
		case t < 0.5:
			v = q
		case t < 2.0/3:
			v = p + (q-p)*(2.0/3-t)*6
		default:
			v = p
		}
		return uint8(math.Round(v * 255))
	}
	return view.RGB(channel(h+1.0/3), channel(h), channel(h-1.0/3))
}
