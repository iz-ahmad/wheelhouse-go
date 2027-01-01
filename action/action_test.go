package action_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func publish(_ context.Context, tag *testapp.Tag, _ action.Input) (action.Result, error) {
	return action.Result{Message: "Published " + tag.Name, To: "tags"}, nil
}

func tidy(context.Context, action.Input) (action.Result, error) { return action.Result{}, nil }

func named(tag *testapp.Tag) auth.Ability[testapp.User] {
	return func(context.Context, *testapp.User) error { return auth.Allow(tag.Name != "") }
}

func TestEveryOptionReturnsAChangedCopy(t *testing.T) {
	t.Parallel()

	base := action.Each("publish", publish)
	changed := base.Label("Make live").Icon("send").Danger().Single().Confirm("Sure?").
		Form(field.Text("note")).Can(named).When(func(*testapp.Tag) bool { return false })

	plain := base.Spec()
	if plain.Label != "" || plain.Icon != "" || plain.Confirm != "" || plain.Danger || plain.Single || plain.Form != nil || plain.Can != nil || plain.Applies != nil {
		t.Errorf("the first one changed: %+v", plain)
	}
	if off := base.NoQueue(); !off.Spec().NoQueue || base.Spec().NoQueue {
		t.Errorf("NoQueue: got %+v and %+v", off.Spec(), base.Spec())
	}
	got := changed.Spec()
	if got.Name != "publish" || got.Label != "Make live" || got.Icon != "send" || got.Confirm != "Sure?" || !got.Danger || !got.Single || got.Page {
		t.Errorf("got %+v", got)
	}
	if got.Form == nil || len(got.Form.Children) != 1 || got.Can == nil || got.Applies == nil || got.User == nil || got.Model.Name() != "Tag" {
		t.Errorf("got %+v", got)
	}

	page := action.Page("tidy", tidy)
	loud := page.Label("Tidy up").Danger().Confirm("All of it?").Icon("trash-2").Form(field.Toggle("deep"))
	if s := page.Spec(); s.Label != "" || s.Danger || s.Form != nil || !s.Page || s.Model != nil {
		t.Errorf("got %+v", s)
	}
	if s := loud.Spec(); s.Label != "Tidy up" || !s.Danger || s.Confirm != "All of it?" || s.Icon != "trash-2" || s.Form == nil || !s.Page {
		t.Errorf("got %+v", s)
	}
}

func TestAHandlerGetsTheRecordAndAnswers(t *testing.T) {
	t.Parallel()

	run := action.Each("publish", publish).Spec().Run
	message, to, err := run(context.Background(), &testapp.Tag{Name: "lamps"}, nil)
	if err != nil || message != "Published lamps" || to != "tags" {
		t.Errorf("got %q, %q, %v", message, to, err)
	}
	if _, _, err := run(context.Background(), &testapp.User{}, nil); err == nil || !strings.Contains(err.Error(), "testapp.User") {
		t.Errorf("a record of another model: got %v", err)
	}
}

func TestRefuseIsAnAnswerToThePerson(t *testing.T) {
	t.Parallel()

	err := action.Refuse("It has already shipped.")
	var status interface{ StatusCode() int }
	if !errors.As(err, &status) || status.StatusCode() != http.StatusUnprocessableEntity || err.Error() != "It has already shipped." {
		t.Errorf("got %v", err)
	}
}

func TestReadingAnInput(t *testing.T) {
	t.Parallel()

	quantity, empty := int64(3), (*string)(nil)
	in := action.NewInput(map[string]any{"quantity": &quantity, "note": empty, "label": "x", "gone": nil})

	if got, err := in.Get[int64]("quantity"); err != nil || got != 3 {
		t.Errorf("got %d, %v", got, err)
	}
	if got, err := in.Get[string]("label"); err != nil || got != "x" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, name := range []string{"note", "gone"} {
		if got, err := in.Get[string](name); err != nil || got != "" {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
		if in.Has(name) {
			t.Errorf("%s is empty", name)
		}
	}
	if !in.Has("quantity") || !in.Has("label") || in.Has("nothing") {
		t.Error("Has: got the wrong answer")
	}

	for _, tt := range []struct {
		err  error
		want string
	}{
		{second(in.Get[int64]("quantty")), `action: there is no input "quantty": did you mean "quantity"?`},
		{second(in.Get[string]("zzz")), `action: there is no input "zzz": the inputs are gone, label, note and quantity`},
		{second(in.Get[string]("quantity")), `action: the input "quantity" is an int64, not a string: read it with Get[int64]`},
		{second(in.Get[int64]("note")), `action: the input "note" is a string, not an int64: read it with Get[string]`},
	} {
		if tt.err == nil || tt.err.Error() != tt.want {
			t.Errorf("got %v, want %q", tt.err, tt.want)
		}
	}
}

func second[V any](_ V, err error) error { return err }
