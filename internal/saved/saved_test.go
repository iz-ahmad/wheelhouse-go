package saved_test

import (
	"testing"

	"go.laravel.com/db"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func TestUserIDsThatDifferInCaseAreTwoPeople(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, wheelhouse.New[testapp.User]()).Context()
	lower := saved.Owner{User: "abc", Resource: "products"}
	upper := saved.Owner{User: "ABC", Resource: "products"}

	mine, err := saved.Add(ctx, lower, "Mine", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saved.Add(ctx, upper, "Mine", ""); err != nil {
		t.Fatalf("the name is free for someone else: %v", err)
	}
	if views, err := saved.Views(ctx, upper); err != nil || len(views) != 1 || views[0].ID == mine.ID {
		t.Errorf("ABC sees %+v, %v", views, err)
	}
	if err := saved.Remove(ctx, upper, mine.ID); !db.IsNotFound(err) {
		t.Errorf("ABC removing abc's view: %v", err)
	}

	if err := saved.KeepColumns(ctx, lower, map[string]bool{"a": false}); err != nil {
		t.Fatal(err)
	}
	if columns, err := saved.Columns(ctx, upper); err != nil || len(columns) != 0 {
		t.Errorf("ABC has %v, %v", columns, err)
	}
	if err := saved.KeepColumns(ctx, upper, map[string]bool{"b": true}); err != nil {
		t.Fatal(err)
	}
	if columns, err := saved.Columns(ctx, lower); err != nil || len(columns) != 1 || columns["a"] {
		t.Errorf("abc has %v, %v", columns, err)
	}
}
