package policy_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
)

type categories = policy.For[testapp.User, testapp.Category]

func viewAny() auth.Ability[testapp.User] {
	return func(_ context.Context, u *testapp.User) error { return auth.Allow(u.IsAdmin) }
}

func TestAPolicyAsksTheApplicationsAbilities(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ana := auth.WithUser(ctx, &testapp.User{ID: 1, IsAdmin: true})
	ben := auth.WithUser(ctx, &testapp.User{ID: 2})

	if err := (categories{ViewAny: viewAny}).MayViewAny(ana); err != nil {
		t.Errorf("Ana: %v", err)
	}
	for name, p := range map[string]categories{
		"Ben":          {ViewAny: viewAny},
		"no ViewAny":   {},
		"a nil answer": {ViewAny: func() auth.Ability[testapp.User] { return nil }},
	} {
		var denial *auth.Denial
		if err := p.MayViewAny(ben); !errors.As(err, &denial) {
			t.Errorf("%s: got %v, want a denial", name, err)
		}
	}
}

func TestAPolicysScopeLimitsTheRecords(t *testing.T) {
	t.Parallel()

	client := testapp.New(t, nil)
	for _, team := range []int64{1, 2} {
		if err := model.Create(client.Context(), &testapp.Category{TeamID: team, Name: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	ctx := auth.WithUser(client.Context(), &testapp.User{ID: 7})

	mine := categories{Scope: func(ctx context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] {
		return q.WhereEq("team_id", auth.User[testapp.User](ctx).ID-6)
	}}
	for name, tt := range map[string]struct {
		policy categories
		want   int
	}{"the user's": {mine, 1}, "all": {categories{AllRecords: true}, 2}} {
		got, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: tt.policy.Visible(ctx)})
		if err != nil || got.N != tt.want {
			t.Errorf("%s: got %v, %v", name, got, err)
		}
	}
	if _, err := records.Of[testapp.Category]().Count(ctx, records.Query{Scope: (categories{}).Visible(ctx)}); err == nil {
		t.Error("a policy without a scope showed records")
	}
}

func TestAPolicyDescribesItself(t *testing.T) {
	t.Parallel()

	var p policy.Policy = categories{AllRecords: true}

	if p.UserType() != reflect.TypeFor[testapp.User]() || p.ModelType() != reflect.TypeFor[testapp.Category]() {
		t.Errorf("got %s and %s", p.UserType(), p.ModelType())
	}
	if got := p.Problems(); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	all := func(_ context.Context, q *model.Builder[testapp.Category]) *model.Builder[testapp.Category] { return q }
	for want, broken := range map[string]categories{
		"Scope is missing: say which records are visible, or set AllRecords": {ViewAny: viewAny},
		"Scope and AllRecords are both set: keep one":                        {Scope: all, AllRecords: true},
	} {
		if got := broken.Problems(); !slices.Equal(got, []string{want}) {
			t.Errorf("got %v, want %q", got, want)
		}
	}
}

func TestARecordsAbilities(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ana := auth.WithUser(ctx, &testapp.User{ID: 1, IsAdmin: true})
	failed := errors.New("the check couldn't run")

	admins := func(*testapp.Category) auth.Ability[testapp.User] { return viewAny() }
	broken := func(*testapp.Category) auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return failed }
	}
	record := &testapp.Category{}

	for operation, ask := range map[string]func(categories, any) error{
		"view":   func(p categories, r any) error { return p.MayView(ana, r) },
		"update": func(p categories, r any) error { return p.MayUpdate(ana, r) },
		"delete": func(p categories, r any) error { return p.MayDelete(ana, r) },
	} {
		set := func(ability func(*testapp.Category) auth.Ability[testapp.User]) categories {
			return map[string]categories{"view": {View: ability}, "update": {Update: ability}, "delete": {Delete: ability}}[operation]
		}
		var denial *auth.Denial
		if err := ask(set(admins), record); err != nil {
			t.Errorf("%s, allowed: %v", operation, err)
		}
		if err := ask(categories{}, record); !errors.As(err, &denial) {
			t.Errorf("%s without an ability: got %v", operation, err)
		}
		if err := ask(set(broken), record); !errors.Is(err, failed) {
			t.Errorf("%s with a failing check: got %v", operation, err)
		}
		for _, wrong := range []any{nil, testapp.Category{}, &testapp.Tag{}, (*testapp.Category)(nil)} {
			if err := ask(set(admins), wrong); err == nil || errors.As(err, &denial) {
				t.Errorf("%s of a %T: got %v, want an error", operation, wrong, err)
			}
		}
	}
}

func TestCreatingIsItsOwnAbility(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ana := auth.WithUser(ctx, &testapp.User{ID: 1, IsAdmin: true})

	if err := (categories{Create: viewAny}).MayCreate(ana); err != nil {
		t.Error(err)
	}
	var denial *auth.Denial
	if err := (categories{ViewAny: viewAny}).MayCreate(ana); !errors.As(err, &denial) {
		t.Errorf("without Create: got %v", err)
	}
}

func TestAPolicySaysWhichAbilitiesItHas(t *testing.T) {
	t.Parallel()

	record := func(*testapp.Category) auth.Ability[testapp.User] { return viewAny() }
	p := categories{AllRecords: true, View: record, Create: viewAny, Update: record}

	for operation, want := range map[string]bool{"view": true, "create": true, "update": true, "delete": false, "other": false} {
		if got := p.Has(operation); got != want {
			t.Errorf("%s: got %v", operation, got)
		}
	}
	for name, p := range map[string]categories{"update": {AllRecords: true, Update: record}, "delete": {AllRecords: true, Delete: record}} {
		if got := p.Problems(); len(got) != 1 || got[0] != "View is missing, so the record's page couldn't open" {
			t.Errorf("%s without view: got %v", name, got)
		}
	}
	if got := p.Problems(); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestExportIsItsOwnAbility(t *testing.T) {
	t.Parallel()

	ctx := testapp.New(t, nil).Context()
	ana := auth.WithUser(ctx, &testapp.User{ID: 1, IsAdmin: true})
	ben := auth.WithUser(ctx, &testapp.User{ID: 2})
	broken := errors.New("the database is down")

	if err := (categories{Export: viewAny}).MayExport(ana); err != nil {
		t.Errorf("Ana: %v", err)
	}
	for name, p := range map[string]categories{
		"Ben":               {Export: viewAny},
		"only ViewAny":      {ViewAny: viewAny},
		"a nil answer":      {Export: func() auth.Ability[testapp.User] { return nil }},
		"no ability at all": {},
	} {
		var denial *auth.Denial
		if err := p.MayExport(ben); !errors.As(err, &denial) {
			t.Errorf("%s: got %v, want a denial", name, err)
		}
	}
	failing := categories{Export: func() auth.Ability[testapp.User] {
		return func(context.Context, *testapp.User) error { return broken }
	}}
	if err := failing.MayExport(ana); !errors.Is(err, broken) {
		t.Errorf("a failing ability: got %v", err)
	}
	if !(categories{Export: viewAny}).Has("export") || (categories{ViewAny: viewAny}).Has("export") {
		t.Error("Has doesn't say whether anyone may export")
	}
}
