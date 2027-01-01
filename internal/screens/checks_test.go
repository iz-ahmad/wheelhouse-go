package screens_test

import (
	"database/sql"
	"database/sql/driver"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// refused expects startup to say each of wants, under AllowAll.
func refused(t *testing.T, r resource.Resource, wants ...string) {
	t.Helper()

	refusedTogether(t, []resource.Resource{r}, wants...)
}

// refusedTogether is refused for a resource that needs others beside it, which
// come after it.
func refusedTogether(t *testing.T, all []resource.Resource, wants ...string) {
	t.Helper()

	r := all[0]
	var found problems.List
	screens.Build(all, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)

	err := found.Err()
	if err == nil {
		t.Errorf("%T: nothing was refused", r)

		return
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%T: got %v, want %q", r, err, want)
		}
	}
}

type noForeignKey struct {
	model.Model
	ID       int64
	Name     string
	Category *testapp.Category `model:"belongs_to"`
}

type wrongForeignKey struct {
	model.Model
	ID         int64
	Name       string
	CategoryID int64
	Category   *testapp.Category `model:"belongs_to,foreign_key=categry_id"`
}

type wrongOwnerKey struct {
	model.Model
	ID         int64
	Name       string
	CategoryID int64
	Category   *testapp.Category `model:"belongs_to,owner_key=nope"`
}

func TestARelationshipWithoutItsColumnsStopsStartup(t *testing.T) {
	t.Parallel()

	refused(t, resource.Of[noForeignKey](),
		`Table: the relationship "category" joins on screens_test.noForeignKey.category_id, which isn't a column. Add the field, or set foreign_key in the model tag.`)
	refused(t, resource.Of[wrongForeignKey](),
		`Table: the relationship "category" joins on screens_test.wrongForeignKey.categry_id, which isn't a column.`)
	refused(t, resource.Of[wrongOwnerKey](),
		`Table: the relationship "category" joins on testapp.Category.nope, which isn't a column. Set owner_key in the model tag.`)
}

type discreet struct {
	model.Model
	ID         int64
	Name       string
	CategoryID int64             `json:"-"`
	Category   *testapp.Category `model:"belongs_to" json:"-"`
}

func TestAHiddenRelationshipIsLeftOut(t *testing.T) {
	t.Parallel()

	if got := shape(build(t, resource.Of[discreet]())[0]); !slices.Equal(got, []string{"name(text)"}) {
		t.Errorf("got %v", got)
	}
}

// Go calls none of these methods, which is what the test is about.
//
//nolint:unused
type (
	ownPolicy   struct{}
	otherPolicy struct{}
	ownTable    struct{}
	otherTable  struct{}
	twoPolicies struct {
		resource.Base[testapp.Tag]
		ownPolicy
		otherPolicy
	}
	twoTables struct {
		resource.Base[testapp.Tag]
		ownTable
		*otherTable
	}
)

//nolint:unused
func (ownPolicy) Policy() policy.Policy { return policy.For[testapp.User, testapp.Tag]{} }

//nolint:unused
func (otherPolicy) Policy() policy.Policy { return nil }

//nolint:unused
func (ownTable) Table() []column.Column { return nil }

//nolint:unused
func (*otherTable) Table() []column.Column { return nil }

type wrapped struct{ resource.Derived[testapp.Tag] }

func TestAMethodGoNeverCallsStopsStartup(t *testing.T) {
	t.Parallel()

	refused(t, twoPolicies{},
		`Policy comes from more than one embedded type, so Go calls neither. Write: func (twoPolicies) Policy() policy.Policy`)
	refused(t, twoTables{},
		`Table comes from more than one embedded type, so Go calls neither. Write: func (twoTables) Table() []column.Column`)
	refused(t, wrapped{},
		`it embeds resource.Derived, whose Except and Only drop your methods. Embed resource.Base[testapp.Tag] instead.`)
}

type session struct {
	model.Model
	ID   string `db:"token"`
	Name string
}

func TestASecretKeyStopsStartup(t *testing.T) {
	t.Parallel()

	refused(t, resource.Of[session](), `its key "token" holds a secret, so the panel can't list it. Use a key that isn't one.`)
}

type slimCategory struct {
	model.Model
	ID   int64
	Name string
}

func (slimCategory) TableName() string { return "categories" }

type viaSlim struct {
	model.Model
	ID         int64
	Name       string
	CategoryID int64
	Category   *slimCategory `model:"belongs_to"`
}

// A policy must not be stepped around through a second struct of its table.
func TestARelationshipToAnotherStructOfAResourcesTableStopsStartup(t *testing.T) {
	t.Parallel()

	var found problems.List
	screens.Build([]resource.Resource{resource.Of[viaSlim](), resource.Of[testapp.Category]()},
		screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)

	want := `Config.Resources[0] (resource.Of[screens_test.viaSlim]): Table: "category.name" reads the categories table as screens_test.slimCategory, but its resource is testapp.Category, whose policy couldn't apply. Point the relationship at testapp.Category.`
	if err := found.Err(); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want %q", err, want)
	}
}

type priceTag struct{ resource.Base[testapp.Product] }

func (priceTag) Table() []column.Column {
	return []column.Column{column.Money("stock").Currency("euros"), column.Decimal("weight").Currency("eur")}
}

func TestACurrencyIsThreeCapitalLetters(t *testing.T) {
	t.Parallel()

	refused(t, priceTag{},
		`column.Money("stock") has the currency "euros". Write its three-letter code, such as "EUR".`,
		`column.Decimal("weight") has the currency "eur".`)
}

func TestExceptTakesEveryNameOfWhatItHides(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		except  string
		without string
	}{
		{"price_amount", "price(money)"},
		{"price_currency", "price(money)"},
		{"category_id", "category.name(text)"},
		{"category.name", "category.name(text)"},
	} {
		got := shape(build(t, resource.Of[testapp.Product]().Except(tt.except))[0])
		if len(got) == 0 || slices.Contains(got, tt.without) {
			t.Errorf("Except(%q): got %v", tt.except, got)
		}
	}
	refused(t, resource.Of[testapp.Product]().Only("name").Except("name"), "Except: it has no columns left.")
}

type floatTotal struct {
	model.Model
	ID    int64
	Name  string
	Total sql.NullFloat64
}

type floatMoney struct{ resource.Base[floatTotal] }

func (floatMoney) Table() []column.Column {
	return []column.Column{column.Money("total").Currency("EUR")}
}

type wrongTone struct{ resource.Base[testapp.Product] }

func (wrongTone) Table() []column.Column {
	return []column.Column{column.Badge("status").Tones(map[any]column.Tone{testapp.Live: "green"})}
}

func TestMoneyAndTonesAreChecked(t *testing.T) {
	t.Parallel()

	refused(t, floatMoney{},
		`column.Money("total") needs a money struct or an integer, but Total is a sql.NullFloat64.`)
	refused(t, wrongTone{},
		`column.Badge("status") has the tone "green". Use column.Neutral, Positive, Warning, Negative or Info.`)
}

type nilPolicy struct{ resource.Base[testapp.Tag] }

func (nilPolicy) Policy() policy.Policy {
	var none *policy.For[testapp.User, testapp.Tag]

	return none
}

type nilBase struct{ *resource.Base[testapp.Tag] }

func TestANilPointerIsReportedNotAPanic(t *testing.T) {
	t.Parallel()

	refused(t, nilPolicy{}, "Policy returns nil. Return a policy, or remove the method.")
	refused(t, nilBase{}, "Config.Resources[0] (screens_test.nilBase): it embeds a resource through a nil pointer. Embed resource.Base by value, not *resource.Base.")
}

type code string

type coded struct {
	model.Model
	ID         code
	CustomerID code
}

type serial struct{ text string }

func (s serial) Value() (driver.Value, error) { return s.text, nil }

func (s *serial) Scan(src any) error {
	s.text, _ = src.(string)

	return nil
}

type serialled struct {
	model.Model
	ID    serial
	Stock int
}

func TestAKeyOfTheApplicationsOwnType(t *testing.T) {
	t.Parallel()

	if got := shape(build(t, resource.Of[coded]())[0]); !slices.Equal(got, []string{"id(text)"}) {
		t.Errorf("a string key type: got %v", got)
	}
	if got := shape(build(t, resource.Of[serialled]())[0]); !slices.Equal(got, []string{"id(text)", "stock(number)"}) {
		t.Errorf("a Valuer key type: got %v", got)
	}
}

type centsElsewhere struct{ resource.Base[testapp.Product] }

func (centsElsewhere) Table() []column.Column {
	return []column.Column{column.Text("name").Cents(), column.Decimal("weight").Currency("EUR").Cents()}
}

func TestCentsIsOnlyForMoney(t *testing.T) {
	t.Parallel()

	refused(t, centsElsewhere{},
		`column.Text("name") has Cents, which is for Money. Remove it.`,
		`column.Decimal("weight") has Cents, which is for Money. Remove it.`)
}
