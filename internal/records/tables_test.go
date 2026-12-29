package records_test

import (
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

// An index serves a sort or a filter only as far as its leading plain columns
// reach, and not at all when it holds part of the rows or isn't a B-tree.
func TestIndexedColumnsAreThoseAListCanUse(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	run := func(statement string) {
		t.Helper()
		if _, err := db.Unprepared(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	run("drop table if exists index_shapes")
	run("create table index_shapes (id bigint primary key, a varchar(50), b varchar(50), c varchar(50))")
	defer run("drop table index_shapes")
	run("create index shapes_plain on index_shapes (a, b)")

	// An index that isn't named in want is one no list can use.
	want := []string{"id", "a,b"}
	add := func(statement, columns string) {
		run(statement)
		want = append(want, columns)
	}
	dialect := db.From(ctx).Dialect()
	if dialect != db.MariaDB {
		add("create index shapes_lowered on index_shapes ((lower(a)), b)", "")
		add("create index shapes_between on index_shapes (b, (lower(a)), c)", "b")
	}
	switch dialect {
	case db.SQLite, db.Postgres:
		run("create index shapes_partial on index_shapes (c) where a is not null")
	default:
		add("create index shapes_prefix on index_shapes (c(3), b)", "")
		run("create fulltext index shapes_text on index_shapes (a)")
	}
	switch dialect {
	case db.Postgres:
		run("create index shapes_hash on index_shapes using hash (a)")
		add("create index shapes_include on index_shapes (c) include (b)", "c")
	case db.MySQL:
		run("create index shapes_invisible on index_shapes (c) invisible")
	}

	have, err := records.IndexedColumns(ctx, "index_shapes")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, columns := range have {
		got = append(got, strings.ToLower(strings.Join(columns, ",")))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
