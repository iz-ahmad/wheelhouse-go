package wheelhousetest

import (
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/currency"
)

type totalled struct {
	Data map[string][]struct {
		Of     string `json:"of"`
		Values []struct {
			Value    *string `json:"value"`
			Currency string  `json:"currency"`
			Decimals *int    `json:"decimals"`
		} `json:"values"`
		More bool `json:"more"`
	} `json:"data"`
}

// AssertTotal fails unless the total under a column of the user's list reads
// want. of is "sum", "avg", "min", "max" or "count". Money is written with its
// currency, "9.95 EUR", several currencies in the order shown, "9.95 EUR, 300
// JPY", and a total of nothing is "". On a tab or with filters it is the total
// of those records.
func (r *Resource) AssertTotal(column, of, want string) *Resource {
	p := r.panel
	p.t.Helper()
	described := decode[struct {
		Columns []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"columns"`
	}](p, r.listed(r.url("resource")))

	query := url.Values{"filter": r.filters}
	if r.tab != "" {
		query.Set("tab", r.tab)
	}
	// The totals leave out a tab or a filter they don't know, as the list does.
	r.check(decode[listing](p, r.listed(r.url("records")+"?"+query.Encode())))

	var names []string
	kind := ""
	for _, c := range described.Columns {
		names = append(names, c.Name)
		if c.Name == column {
			kind = c.Kind
		}
	}
	if !slices.Contains(names, column) {
		p.t.Fatalf("%s: no column %q on %s%s", p.who, column, r.slug, meant(column, names))
	}

	for _, total := range decode[totalled](p, r.listed(r.url("totals")+"?"+query.Encode())).Data[column] {
		if total.Of != of {
			continue
		}
		var written []string
		for _, v := range total.Values {
			if v.Value == nil {
				continue
			}
			value := *v.Value
			// An amount of money is sent as a whole number of its smallest unit.
			if kind == "money" && of != "count" {
				value = r.amount(value, v.Currency, v.Decimals)
			}
			written = append(written, strings.TrimSpace(value+" "+v.Currency))
		}
		got := strings.Join(written, ", ")
		if total.More {
			got += " and more"
		}
		if got != want {
			p.t.Errorf("%s: the %s of %s on %s is %q, not %q", p.who, of, column, r.slug, got, want)
		}

		return r
	}
	p.t.Fatalf("%s: the column %q of %s has no %s", p.who, column, r.slug, of)

	return r
}

func (r *Resource) amount(units, code string, decimals *int) string {
	p := r.panel
	p.t.Helper()
	places := currency.Decimals(code, false)
	if decimals != nil {
		places = *decimals
	}
	whole, err := numeric.Parse(units)
	if err != nil {
		p.t.Fatalf("%s: %s totals an amount of %q: %v", p.who, r.slug, units, err)
	}
	scale := int64(1)
	for range places {
		scale *= 10
	}

	return whole.Div(numeric.FromInt(scale), places).String()
}
