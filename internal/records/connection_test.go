package records_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// A record read from one database would be saved in another, so a query that
// picks one is refused.
func TestAScopeOrTabCantPickADatabase(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	elsewhere := func(query any) any { return query.(*model.Builder[testapp.Category]).On(db.From(ctx)) }
	source := records.Of[testapp.Category]()

	for name, tt := range map[string]struct {
		scope, narrow records.Scope
		says          string
	}{
		"a scope": {elsewhere, nil, "policy for testapp.Category"},
		"a tab":   {records.Everything, elsewhere, "tab for testapp.Category"},
	} {
		q := records.Query{Scope: tt.scope, Narrow: tt.narrow, Columns: []string{"name"}, Sort: "id", Key: "id", Page: pagination.Page{Number: 1, Size: 10}}
		reads := map[string]func() error{
			"list": func() error { _, err := source.List(ctx, q); return err },
			"count": func() error {
				_, err := source.Count(ctx, records.Query{Scope: tt.scope, Narrow: tt.narrow})
				return err
			},
			"keys":     func() error { _, err := source.Keys(ctx, q, nil, 10); return err },
			"matching": func() error { _, err := source.Matching(ctx, q); return err },
		}
		if tt.narrow == nil {
			reads["find"] = func() error { _, err := source.Find(ctx, tt.scope, "1", false); return err }
			reads["by keys"] = func() error {
				_, err := source.ByKeys(ctx, tt.scope, "id", []string{"name"}, []any{int64(1)})
				return err
			}
		}
		for read, run := range reads {
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.says) || !strings.Contains(err.Error(), "db.Connection") {
				t.Errorf("%s, %s: got %v", name, read, err)
			}
		}
	}
}
