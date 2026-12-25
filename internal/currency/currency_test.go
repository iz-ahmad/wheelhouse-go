package currency_test

import (
	"strings"
	"testing"

	"go.laravel.com/number"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
)

func TestDecimalsOfACurrency(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]int{"EUR": 2, "JPY": 0, "KWD": 3, "kwd": 3, "CLF": 4, "UYI": 0, "XXX": 2} {
		if got := currency.Decimals(code, false); got != want {
			t.Errorf("%s: got %d, want %d", code, got, want)
		}
	}
	for code, want := range map[string]int{"EUR": 2, "JPY": 0, "KWD": 2, "CLF": 2} {
		if got := currency.Decimals(code, true); got != want {
			t.Errorf("%s with cents: got %d, want %d", code, got, want)
		}
	}
}

// An application that stores what number.Cents reads must see the same amount.
func TestCentsReadsAsTheFrameworkWrites(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"USD", "EUR", "JPY", "kwd", "BHD", "ISK", "UGX", "CLF", "UYI", "CHF", "XXX"} {
		written := number.Cents(12345, code)
		var digits int
		if _, fraction, ok := strings.Cut(written, "."); ok {
			digits = len(strings.Fields(fraction)[0])
		}
		if got := currency.Decimals(code, true); got != digits {
			t.Errorf("%s: got %d, number.Cents writes %q", code, got, written)
		}
	}
}
