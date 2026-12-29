package indexes

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"go.laravel.com/schema"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// Advisor logs, once for each table and column, an index that a list it was
// told about lacks. Its zero value is ready to use.
type Advisor struct {
	mu sync.Mutex
	// done are the columns there is nothing more to say about.
	done map[[2]string]bool
	// have are the indexes read, of each table. A view has no entry.
	have map[string][][]string
}

// Check looks for the indexes needs ask of table.
func (a *Advisor) Check(ctx context.Context, table string, needs []Need) error {
	needs = a.open(table, needs)
	if len(needs) == 0 {
		return nil
	}
	have, real, err := a.indexesOf(ctx, table)
	if err != nil {
		return err
	}
	if !real {
		a.settle(table, needs)

		return nil
	}
	advice := Missing(table, needs, have)
	a.settle(table, slices.DeleteFunc(slices.Clone(needs), func(n Need) bool {
		return slices.ContainsFunc(advice, func(one Advice) bool { return one.Column == n.Column })
	}))
	if len(advice) == 0 {
		return nil
	}
	// A small table may grow, so it is counted again next time.
	large, err := Large(ctx, table)
	if err != nil || !large {
		return err
	}
	lacking := make([]Need, len(advice))
	for i, one := range advice {
		lacking[i] = Need{Column: one.Column, Why: one.Why}
	}
	// Another request may have said it meanwhile.
	settled := a.settle(table, lacking)
	advice = slices.DeleteFunc(advice, func(one Advice) bool { return !slices.Contains(settled, one.Column) })
	if len(advice) > 0 {
		what, fix := Words(advice)
		slog.WarnContext(ctx, fmt.Sprintf("wheelhouse: %s %s %s", table, what, fix))
	}

	return nil
}

func (a *Advisor) open(table string, needs []Need) []Need {
	a.mu.Lock()
	defer a.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(needs), func(n Need) bool { return a.done[[2]string{table, n.Column}] })
}

// settle marks the columns done and returns those that weren't.
func (a *Advisor) settle(table string, needs []Need) []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.done == nil {
		a.done = map[[2]string]bool{}
	}
	var out []string
	for _, n := range needs {
		if key := [2]string{table, n.Column}; !a.done[key] {
			a.done[key] = true
			out = append(out, n.Column)
		}
	}

	return out
}

func (a *Advisor) indexesOf(ctx context.Context, table string) ([][]string, bool, error) {
	a.mu.Lock()
	have, read := a.have[table]
	a.mu.Unlock()
	if read {
		return have, true, nil
	}
	real, err := schema.HasTable(ctx, table)
	if err != nil {
		return nil, false, fmt.Errorf("wheelhouse: looking for %s: %w", table, err)
	}
	if !real {
		return nil, false, nil
	}
	if have, err = records.IndexedColumns(ctx, table); err != nil {
		return nil, false, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.have == nil {
		a.have = map[string][][]string{}
	}
	a.have[table] = have

	return have, true, nil
}
