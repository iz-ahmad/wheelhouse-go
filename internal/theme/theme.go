// Package theme turns a brand's accent color into tones that stay readable.
package theme

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// Tones is an accent for each theme, with the color of text on it. DarkMark is
// the accent for what has to be seen on a dark card, such as an icon.
type Tones struct{ Light, OnLight, Dark, OnDark, DarkMark string }

// The cards' background in each theme.
const (
	lightCard = "#ffffff"
	darkCard  = "#18181b"
)

const (
	// The lowest contrast WCAG AA allows for text.
	readable = 4.5
	// What sets a button apart from the card.
	distinct = 2
)

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type rgb [3]float64

// Accent darkens the color for the light theme and lightens it for the dark
// one, only as far as reading needs. A dark button keeps the color itself where
// white text reads on it and it stands out.
func Accent(hex string) (Tones, error) {
	if !hexColor.MatchString(hex) {
		return Tones{}, errors.New("theme: a color is # and six hex digits")
	}
	color := parse(hex)
	light := toward(color, parse("#000000"), parse(lightCard))
	mark := toward(color, parse("#ffffff"), parse(darkCard))

	tones := Tones{Light: light, OnLight: lightCard, Dark: mark, OnDark: darkCard, DarkMark: mark}
	if light == write(color) && contrast(color, parse(darkCard)) >= distinct {
		tones.Dark, tones.OnDark = light, lightCard
	}

	return tones, nil
}

// toward mixes color with end until it can be read on card. Black on the light
// card and white on the dark one always can.
func toward(color, end, card rgb) string {
	for step := range 101 {
		var mixed rgb
		for i := range mixed {
			mixed[i] = math.Round(color[i] + (end[i]-color[i])*float64(step)/100)
		}
		if contrast(mixed, card) >= readable {
			return write(mixed)
		}
	}

	return write(end)
}

func parse(hex string) rgb {
	var color rgb
	for i := range color {
		n, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8) // checked by hexColor
		color[i] = float64(n)
	}

	return color
}

func write(color rgb) string {
	return fmt.Sprintf("#%02x%02x%02x", int(color[0]), int(color[1]), int(color[2]))
}

func contrast(a, b rgb) float64 {
	high, low := luminance(a), luminance(b)

	return (max(high, low) + 0.05) / (min(high, low) + 0.05)
}

func luminance(color rgb) float64 {
	sum := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		c := color[i] / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		sum += weight * c
	}

	return sum
}
