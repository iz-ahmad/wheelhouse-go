package theme_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/theme"
)

// contrast is WCAG's ratio between two #rrggbb colors.
func contrast(t *testing.T, a, b string) float64 {
	t.Helper()

	luminance := func(color string) float64 {
		if len(color) != 7 {
			t.Fatalf("got color %q", color)
		}
		sum := 0.0
		for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
			n, err := strconv.ParseUint(color[1+2*i:3+2*i], 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			c := float64(n) / 255
			if c <= 0.04045 {
				c /= 12.92
			} else {
				c = math.Pow((c+0.055)/1.055, 2.4)
			}
			sum += weight * c
		}

		return sum
	}
	high, low := luminance(a), luminance(b)
	if low > high {
		high, low = low, high
	}

	return (high + 0.05) / (low + 0.05)
}

func TestEveryAccentIsReadable(t *testing.T) {
	t.Parallel()

	accents := []string{"#ffff00", "#000000", "#ffffff", "#0f766e", "#ff0000", "#0000ff", "#00FF00", "#808080"}
	for n := range 512 {
		accents = append(accents, "#"+[]string{"00", "24", "48", "6c", "90", "b4", "d8", "ff"}[n/64]+
			[]string{"00", "24", "48", "6c", "90", "b4", "d8", "ff"}[n/8%8]+[]string{"00", "24", "48", "6c", "90", "b4", "d8", "ff"}[n%8])
	}

	for _, accent := range accents {
		tones, err := theme.Accent(accent)
		if err != nil {
			t.Fatal(err)
		}
		for name, pair := range map[string]struct {
			a, b string
			want float64
		}{
			"text on the light tone":   {tones.OnLight, tones.Light, 4.5},
			"the light tone on a card": {tones.Light, "#ffffff", 4.5},
			"text on the dark tone":    {tones.OnDark, tones.Dark, 4.5},
			"the dark tone on a card":  {tones.Dark, "#18181b", 2},
			"the dark mark on a card":  {tones.DarkMark, "#18181b", 4.5},
		} {
			if got := contrast(t, pair.a, pair.b); got < pair.want {
				t.Errorf("%s: %s is %.2f (%v)", accent, name, got, pair)
			}
		}
	}
}

func TestAReadableAccentIsKept(t *testing.T) {
	t.Parallel()

	tones, err := theme.Accent("#0F766E")

	if err != nil || tones.Light != "#0f766e" || tones.OnLight != "#ffffff" {
		t.Errorf("got %+v, %v", tones, err)
	}
}

func TestADarkButtonKeepsTheBrandsColorWhereItStandsOut(t *testing.T) {
	t.Parallel()

	tones, err := theme.Accent("#4F46E5")
	want := theme.Tones{Light: "#4f46e5", OnLight: "#ffffff", Dark: "#4f46e5", OnDark: "#ffffff", DarkMark: "#7771eb"}
	if err != nil || tones != want {
		t.Errorf("got %+v, %v, want %+v", tones, err, want)
	}

	// Too dark to stand out, or too bright for white text.
	for _, accent := range []string{"#1e3a8a", "#000000", "#7f1d1d", "#ffff00"} {
		tones, err := theme.Accent(accent)
		if err != nil || tones.Dark != tones.DarkMark || tones.OnDark != "#18181b" {
			t.Errorf("%s: got %+v, %v", accent, tones, err)
		}
	}
}

func TestOnlySixHexDigitsAreAColor(t *testing.T) {
	t.Parallel()

	for _, color := range []string{"", "red", "#fff", "0f766e", "#0f766e;}", "#0f766g", "#0f766e00", " #0f766e", "#+f766e"} {
		if _, err := theme.Accent(color); err == nil {
			t.Errorf("%q was taken", color)
		}
	}
}
