package editorkit

import (
	"fmt"
	"math"
	"strconv"
)

const (
	maxChannel = 255
	hexDigits  = 15
	// alphaIndex is the place of the alpha channel in #RRGGBBAA.
	alphaIndex = 3
)

type rgb [3]int

// parse reads #RRGGBB or #RRGGBBAA (the config's schema allows nothing else); alpha comes back separately.
func parse(s string) (rgb, int) {
	channel := func(i int) int {
		if len(s) < 3+2*i {
			return maxChannel
		}

		v, err := strconv.ParseUint(s[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return 0
		}

		return int(v)
	}

	var c rgb
	for i := range c {
		c[i] = channel(i)
	}

	return c, channel(alphaIndex)
}

// blendOver composites the colour fg (with alpha) over the opaque bg.
func blendOver(fg, bg string) rgb {
	f, a := parse(fg)
	b, _ := parse(bg)

	var out rgb
	for i := range out {
		out[i] = (f[i]*a + b[i]*(maxChannel-a) + maxChannel/2) / maxChannel
	}

	return out
}

// nano writes the colour as nano's #rgb, one hex digit per channel.
func (c rgb) nano() string {
	d := func(v int) int { return (v*hexDigits + maxChannel/2) / maxChannel }

	return fmt.Sprintf("#%x%x%x", d(c[0]), d(c[1]), d(c[2]))
}

// contrast is the WCAG contrast ratio of two colours.
func contrast(a, b rgb) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}

	return (la + 0.05) / (lb + 0.05) //nolint:mnd // WCAG's definition.
}

func luminance(c rgb) float64 {
	lin := func(v int) float64 {
		s := float64(v) / maxChannel
		if s <= 0.03928 { //nolint:mnd // WCAG's definition.
			return s / 12.92 //nolint:mnd // WCAG's definition.
		}

		return math.Pow((s+0.055)/1.055, 2.4) //nolint:mnd // WCAG's definition.
	}

	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}
