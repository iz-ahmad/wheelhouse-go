// Package currency says how many decimals an amount of money has.
package currency

import (
	"strings"

	"go.laravel.com/number"
)

// Decimals is ISO 4217's count for the code, 2 unless it says otherwise. With
// cents it is number.Cents's: 2, or 0 for a currency without minor units.
func Decimals(code string, cents bool) int {
	if cents {
		if !strings.Contains(number.Cents(1, code), ".") {
			return 0
		}

		return 2
	}
	switch strings.ToUpper(code) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	case "CLF", "UYW":
		return 4
	default:
		return 2
	}
}
