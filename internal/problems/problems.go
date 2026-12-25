// Package problems collects everything that is wrong at startup into one error,
// so a developer can fix it all at once.
package problems

import (
	"errors"
	"fmt"
	"strings"
)

type List struct {
	lines []string
}

func (l *List) Add(where, what, fix string) {
	l.lines = append(l.lines, strings.TrimSpace(fmt.Sprintf("%s: %s %s", where, what, fix)))
}

func (l *List) Err() error {
	if len(l.lines) == 0 {
		return nil
	}

	count := "1 problem stops"
	if len(l.lines) > 1 {
		count = fmt.Sprintf("%d problems stop", len(l.lines))
	}

	return errors.New("wheelhouse: " + count + " the panel from starting:\n  - " + strings.Join(l.lines, "\n  - "))
}
