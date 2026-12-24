// Package theme turns a brand's accent color into tones that stay readable.
package theme

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// Tones is an accent for each theme, with the color of text on it.
type Tones struct{ Light, OnLight, Dark, OnDark string }

// The pages' background in each theme.
const (
	lightPage = "#ffffff"
	darkPage  = "#18181b"
)

// The lowest contrast WCAG AA allows for text.
const readable = 4.5

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

type rgb [3]float64

// Accent darkens the color for the light theme and lightens it for the dark
// one, only as far as reading needs.
func Accent(hex string) (Tones, error) {
	if !hexColor.MatchString(hex) {
		return Tones{}, errors.New("theme: a color is # and six hex digits")
	}
	color := parse(hex)

	return Tones{
		Light: toward(color, parse("#000000"), parse(lightPage)), OnLight: lightPage,
		Dark: toward(color, parse("#ffffff"), parse(darkPage)), OnDark: darkPage,
	}, nil
}

// toward mixes color with end until it can be read on page. Black on the light
// page and white on the dark one always can.
func toward(color, end, page rgb) string {
	for step := range 101 {
		var mixed rgb
		for i := range mixed {
			mixed[i] = math.Round(color[i] + (end[i]-color[i])*float64(step)/100)
		}
		if contrast(mixed, page) >= readable {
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
