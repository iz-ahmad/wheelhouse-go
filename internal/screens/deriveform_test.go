package screens_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func fieldNames(s *screens.Screen) []string {
	var names []string
	if s.Form != nil {
		for _, f := range s.Form.Fields {
			names = append(names, f.Name)
		}
	}

	return names
}

// The layout as text, such as "stack(name grid(2: price stock))".
func outline(n spec.Node) string {
	if n.Field != nil {
		return n.Field.Name
	}
	var children []string
	for _, c := range n.Children {
		children = append(children, outline(c))
	}
	inner := strings.Join(children, " ")
	if n.Kind == "grid" {
		inner = "2: " + inner
	}

	return n.Kind + "(" + inner + ")"
}

func described(s *screens.Screen) map[string]string {
	out := map[string]string{}
	for _, f := range s.Form.Fields {
		text := string(f.Kind)
		if f.Required {
			text += " required"
		}
		if f.Max != nil && *f.Max == 255 {
			text += " max255"
		}
		out[f.Name] = text
	}

	return out
}

func TestTheFormOfAModel(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[testapp.Product](), resource.Of[testapp.Category]())[0]

	want := "stack(name description grid(2: price category weight stock) side(status active released_on))"
	if got := outline(s.Form.Root); got != want {
		t.Errorf("got %s", got)
	}
	got := described(s)
	for name, kind := range map[string]string{
		"name": "text required max255", "description": "textarea", "status": "select required",
		"price": "money required", "category": "belongs_to", "weight": "decimal", "stock": "number required",
		"active": "toggle", "released_on": "date",
	} {
		if got[name] != kind {
			t.Errorf("%s: got %q, want %q", name, got[name], kind)
		}
	}
	// The hidden cost note has no default, so nothing could fill it.
	if !strings.HasPrefix(s.CreateOff, "cost_note: ") {
		t.Errorf("got %q", s.CreateOff)
	}
}

type safe struct {
	model.Model
	ID            int64
	Name          string
	BillingEmail  *string
	Password      string
	APIToken      *string
	RecoveryCodes *string
	Pin           *string
	OTPCode       *int64 `db:"otp_code"`
	Note          string `json:"-"`
	Extra         *struct{ A int }
}

func TestADerivedFormNeverOffersASecret(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[safe]())[0]

	if got := fieldNames(s); !slices.Equal(got, []string{"name", "billing_email"}) {
		t.Errorf("got %v", got)
	}
	if s.Form.Fields[1].Kind != spec.EmailField {
		t.Errorf("billing_email is %s", s.Form.Fields[1].Kind)
	}
}

func TestExceptAndOnlyTrimTheFormToo(t *testing.T) {
	t.Parallel()

	except := build(t, resource.Of[testapp.Product]().Except("price_currency", "category.name", "description", "cost_note"),
		resource.Of[testapp.Category]())[0]
	if got := fieldNames(except); !slices.Equal(got, []string{"name", "weight", "stock", "status", "active", "released_on"}) {
		t.Errorf("Except: got %v", got)
	}

	only := build(t, resource.Of[testapp.Product]().Only("status", "stock", "name", "category_id", "created_at"),
		resource.Of[testapp.Category]())[0]
	if got := fieldNames(only); !slices.Equal(got, []string{"stock", "name", "category", "status"}) {
		t.Errorf("Only: got %v", got)
	}
}

type centsList struct{ resource.Base[testapp.Product] }

func (centsList) Table() []column.Column {
	return []column.Column{column.Money("price").Cents(), column.Money("stock").Currency("EUR").Cents()}
}

type centsForm struct{ resource.Base[testapp.Product] }

func (centsForm) Form() layout.Node {
	return layout.Stack(field.Money("price").Cents(), field.Money("stock").Currency("EUR"))
}

func TestADerivedFormAndListShareAnAmountsUnit(t *testing.T) {
	t.Parallel()

	fromList := build(t, centsList{})[0]
	for _, f := range fromList.Form.Fields {
		switch f.Name {
		case "price":
			if !f.Cents {
				t.Error("the derived price isn't Cents")
			}
		case "stock":
			if f.Kind != spec.MoneyField || !f.Cents || !slices.Equal(f.Currencies, []string{"EUR"}) {
				t.Errorf("stock: got %s %v %v", f.Kind, f.Currencies, f.Cents)
			}
		}
	}

	fromForm := build(t, centsForm{})[0]
	seen := 0
	for _, c := range fromForm.Columns {
		switch c.Field.Name {
		case "price_amount":
			seen++
			if !c.Cents {
				t.Error("the derived price column isn't Cents")
			}
		case "stock":
			seen++
			if c.Kind != spec.Money || c.Column.Currency != "EUR" || c.Cents {
				t.Errorf("stock column: got %v %q %v", c.Kind, c.Column.Currency, c.Cents)
			}
		}
	}
	if seen != 2 {
		t.Errorf("got %v", shape(fromForm))
	}
}

type shelf struct {
	model.Model
	ID   uuid.UUID
	Name string
}

type book struct {
	model.Model
	ID      int64
	Name    string
	ShelfID uuid.UUID
	Shelf   *shelf `model:"belongs_to"`
}

func TestAForeignKeyWithoutAResourceIsLeftOut(t *testing.T) {
	t.Parallel()

	alone := build(t, resource.Of[book]())[0]
	if got := fieldNames(alone); !slices.Equal(got, []string{"name"}) || !strings.HasPrefix(alone.CreateOff, "shelf_id: ") {
		t.Errorf("got %v, %q", got, alone.CreateOff)
	}

	together := build(t, resource.Of[book](), resource.Of[shelf]())[0]
	if got := fieldNames(together); !slices.Equal(got, []string{"name", "shelf"}) || together.CreateOff != "" {
		t.Errorf("got %v, %q", got, together.CreateOff)
	}
}

type rawLinks struct {
	model.Model
	ID              int64
	Name            string
	SubjectType     string
	SubjectID       int64
	CommentableType *string
	CommentableID   *string
	TeamID          string
}

func TestADerivedFormNeverOffersARawReference(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[rawLinks]())[0]

	if got := fieldNames(s); !slices.Equal(got, []string{"name"}) {
		t.Errorf("got %v", got)
	}
	for _, column := range []string{"subject_type", "subject_id", "team_id"} {
		if !strings.Contains(s.CreateOff, column) {
			t.Errorf("creating: got %q, want %s", s.CreateOff, column)
		}
	}
}

type owned struct {
	model.Model
	ID       int64
	Name     string
	UserID   int64
	UserType string
	User     *testapp.User `model:"belongs_to"`
}

func TestADerivedFormNamesEachFieldOnce(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[parcel](), resource.Of[status]())[0]
	if got := fieldNames(s); !slices.Equal(got, []string{"name", "status"}) {
		t.Errorf("got %v", got)
	}

	pair := build(t, resource.Of[owned](), resource.Of[testapp.User]())[0]
	if got := fieldNames(pair); !slices.Contains(got, "user_type") {
		t.Errorf("a column beside a relationship's key: got %v", got)
	}
}

type status struct {
	model.Model
	ID   int64
	Name string
}

type parcel struct {
	model.Model
	ID       int64
	Name     string
	Legacy   *string `db:"status"`
	StatusID *int64
	Status   *status `model:"belongs_to"`
}

type parcelForm struct{ resource.Base[parcel] }

func (parcelForm) Form() layout.Node {
	return layout.Stack(field.Text("status"), field.BelongsTo("status"))
}

func TestAWrittenFormNamesEachFieldOnce(t *testing.T) {
	t.Parallel()

	var found problems.List
	screens.Build([]resource.Resource{parcelForm{}, resource.Of[status]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)

	want := `Form: two fields are named "status". Remove one.`
	if err := found.Err(); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want %q", err, want)
	}
}

type stamp struct {
	model.Model
	ID        int64
	CreatedAt time.Time
}

func TestAModelWithNothingToFillInHasNoForm(t *testing.T) {
	t.Parallel()

	s := build(t, resource.Of[stamp]())[0]

	if s.Form != nil || s.CreateOff == "" {
		t.Errorf("got %+v, %q", s.Form, s.CreateOff)
	}
}
