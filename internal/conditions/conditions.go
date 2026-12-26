// Package conditions decides which fields of a form are shown. The interface
// has the same rules, and both run cases.json.
package conditions

import (
	"slices"
	"strings"
	"time"

	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
)

// Visible reports each conditional field's visibility. values holds text; a
// missing name is empty, and so is a hidden field.
func Visible(when map[string]*spec.Condition, values map[string]*string) map[string]bool {
	out := make(map[string]bool, len(when))
	// Startup refuses circles; this only keeps one from recursing forever.
	deciding := map[string]bool{}

	var visible func(string) bool
	read := func(name string) string {
		if value := values[name]; value != nil && visible(name) {
			return *value
		}

		return ""
	}
	visible = func(name string) bool {
		if shown, decided := out[name]; decided {
			return shown
		}
		condition := when[name]
		if condition == nil || deciding[name] {
			return true
		}
		deciding[name] = true
		out[name] = holds(*condition, read)

		return out[name]
	}
	for name := range when {
		visible(name)
	}

	return out
}

// Fields lists the fields c reads.
func Fields(c spec.Condition) []string {
	var fields []string
	if c.Field != "" {
		fields = append(fields, c.Field)
	}
	for _, of := range c.Of {
		for _, name := range Fields(of) {
			if !slices.Contains(fields, name) {
				fields = append(fields, name)
			}
		}
	}

	return fields
}

func holds(c spec.Condition, read func(string) string) bool {
	switch c.Op {
	case "and":
		return !slices.ContainsFunc(c.Of, func(of spec.Condition) bool { return !holds(of, read) })
	case "or":
		return slices.ContainsFunc(c.Of, func(of spec.Condition) bool { return holds(of, read) })
	case "not":
		return len(c.Of) == 1 && !holds(c.Of[0], read)
	}

	value := read(c.Field)
	switch {
	case c.Op == "empty":
		return value == ""
	case c.Op == "ne":
		return value == "" || !slices.Contains(c.Texts, value)
	case value == "" || len(c.Texts) == 0:
		return false
	}

	switch c.Op {
	case "eq", "in":
		return slices.Contains(c.Texts, value)
	case "gt":
		return order(value, c.Texts[0]) > 0
	case "gte":
		return order(value, c.Texts[0]) >= 0
	case "lt":
		return order(value, c.Texts[0]) < 0
	case "lte":
		return order(value, c.Texts[0]) <= 0
	default:
		return false
	}
}

// Numbers by size, date-times by the instant, and anything else as text, which
// orders ISO dates.
func order(a, b string) int {
	x, errX := numeric.Parse(a)
	y, errY := numeric.Parse(b)
	if errX == nil && errY == nil {
		return x.Cmp(y)
	}
	from, errFrom := time.Parse(time.RFC3339Nano, a)
	to, errTo := time.Parse(time.RFC3339Nano, b)
	if errFrom == nil && errTo == nil {
		return from.Compare(to)
	}

	return strings.Compare(a, b)
}
