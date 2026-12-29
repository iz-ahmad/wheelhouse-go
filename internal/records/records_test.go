package records_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func categories(t *testing.T) *laraveltest.Client {
	t.Helper()

	client := testapp.New(t, nil)
	for i, team := range []int64{1, 1, 1, 2, 2} {
		c := testapp.Category{TeamID: team, Name: strconv.Itoa(i)}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}

	return client
}

func team(query any) any {
	return query.(*model.Builder[testapp.Category]).WhereEq("team_id", 1).OrWhereEq("id", -1)
}

func TestCountingStaysInTheScope(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	source := records.Of[testapp.Category]()

	for name, tt := range map[string]struct {
		scope records.Scope
		want  int
	}{"a team": {team, 3}, "everything": {records.Everything, 5}} {
		got, err := source.Count(ctx, records.Query{Scope: tt.scope})
		if err != nil || got.N != tt.want {
			t.Errorf("%s: got %v, %v, want %v", name, got, err, tt.want)
		}
	}
}

func TestNoScopeMeansNoRecords(t *testing.T) {
	t.Parallel()

	got, err := records.Of[testapp.Category]().Count(categories(t).Context(), records.Query{})

	if err == nil || got.N != 0 || !strings.Contains(err.Error(), "testapp.Category") {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestAScopeThatReturnsNothingIsAnError(t *testing.T) {
	t.Parallel()

	ctx := categories(t).Context()
	want := "policy for testapp.Category: Scope returned nil: return the query it was given"

	for name, scope := range map[string]records.Scope{
		"nil":         func(any) any { return nil },
		"nil builder": func(any) any { return (*model.Builder[testapp.Category])(nil) },
		"another":     func(any) any { return model.Query[testapp.Post]() },
	} {
		got, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: scope})
		if err == nil || got.N != 0 || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}
}

// A query started anywhere else would not be scoped.
func TestOnlyThisPackageStartsAQuery(t *testing.T) {
	t.Parallel()

	// What the rest of the panel may use: nothing here reads a table.
	harmless := map[string][]string{
		"go.laravel.com/model": {"Builder", "CreatingHook", "KeyField", "Model"},
		"go.laravel.com/db": {"Asc", "ColumnName", "Desc", "Direction", "Fields", "NotFoundError", "Query", "TableName", "Values",
			"TransactionWithAttempts", "IsNotFound", "FailureOf", "UniqueViolation", "ForeignKeyViolation", "CheckViolation", "InvalidValue", "QueryError"},
	}

	root := "../.."
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if entry.IsDir() {
			// Go compiles nothing below testdata.
			if entry.Name() == "testdata" {
				return fs.SkipDir
			}
			switch relative {
			case ".git", ".superpowers", "dist", "docs", "examples", "internal/records", "internal/saved", "internal/testapp", "tools", "ui":
				return fs.SkipDir
			}

			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		imported := map[string]string{}
		for _, spec := range file.Imports {
			pkg, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if _, watched := harmless[pkg]; !watched {
				continue
			}
			name := filepath.Base(pkg)
			if spec.Name != nil {
				name = spec.Name.Name
			}
			imported[name] = pkg
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			name, ok := selector.X.(*ast.Ident)
			if !ok {
				return true
			}
			if pkg, watched := imported[name.Name]; watched && !slices.Contains(harmless[pkg], selector.Sel.Name) {
				t.Errorf("%s uses %s.%s: only internal/records may read a table", relative, name.Name, selector.Sel.Name)
			}

			return true
		})

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
