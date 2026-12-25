package meta_test

import (
	"database/sql"
	"net/netip"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

type vault struct {
	model.Model
	ID                int64
	Password          string
	RememberToken     *string
	APIToken          string
	StripeSecret      string
	RecoveryCodes     []byte
	Key               crypt.Encrypted[string]
	PassHash          string `db:"digest"`
	Password2         string `db:"pw_password"`
	Sealed            *crypt.Encrypted[[]string]
	TokenCount        int64
	PasswordChangedAt *time.Time
	Secretary         string
	Author            string
	PasswordRequired  bool
}

func TestSecretColumns(t *testing.T) {
	t.Parallel()

	m := of[vault](t)
	for name, want := range map[string]bool{
		"password": true, "remember_token": true, "api_token": true, "stripe_secret": true,
		"recovery_codes": true, "key": true, "pw_password": true, "sealed": true,
		"id": false, "token_count": false, "password_changed_at": false, "secretary": false,
		"author": false, "password_required": false, "digest": false,
	} {
		c, ok := m.Column(name)
		if !ok {
			t.Errorf("no column %q", name)
			continue
		}
		if c.Secret != want {
			t.Errorf("%s: Secret is %v, want %v", name, c.Secret, want)
		}
	}
}

type renamed struct {
	ID       int64
	Password string `db:"digest"`
}

func TestARenamedSecretStaysSecret(t *testing.T) {
	t.Parallel()

	if c, _ := of[renamed](t).Column("digest"); !c.Secret {
		t.Error("Password under another column name isn't secret")
	}
}

type audit struct{ Note string }

type concealed struct {
	ID    int64
	Note  string `json:"-"`
	Shown string `json:"shown,omitempty"`
	Inner audit  `json:"-" db:",embed"`
}

func TestHiddenColumns(t *testing.T) {
	t.Parallel()

	m := of[concealed](t)
	for name, want := range map[string]bool{"note": true, "inner_note": true, "shown": false, "id": false} {
		if c, ok := m.Column(name); !ok || c.Hidden != want {
			t.Errorf("%s: got %+v, want Hidden %v", name, c, want)
		}
	}
}

type word string

func pointerTo[T any]() reflect.Type { return reflect.TypeFor[*T]() }

func TestFamilies(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		plain, pointer reflect.Type
		want           meta.Family
	}{
		{reflect.TypeFor[int64](), pointerTo[int64](), meta.Number},
		{reflect.TypeFor[int32](), pointerTo[int32](), meta.Number},
		{reflect.TypeFor[uint](), pointerTo[uint](), meta.Number},
		{reflect.TypeFor[float32](), pointerTo[float32](), meta.Number},
		{reflect.TypeFor[float64](), pointerTo[float64](), meta.Number},
		{reflect.TypeFor[numeric.Decimal](), pointerTo[numeric.Decimal](), meta.Decimal},
		{reflect.TypeFor[bool](), pointerTo[bool](), meta.Boolean},
		{reflect.TypeFor[string](), pointerTo[string](), meta.Text},
		{reflect.TypeFor[word](), pointerTo[word](), meta.Enum},
		{reflect.TypeFor[[]byte](), pointerTo[[]byte](), meta.Other},
		{reflect.TypeFor[time.Time](), pointerTo[time.Time](), meta.DateTime},
		{reflect.TypeFor[date.Date](), pointerTo[date.Date](), meta.Date},
		{reflect.TypeFor[uuid.UUID](), pointerTo[uuid.UUID](), meta.Other},
		{reflect.TypeFor[netip.Addr](), pointerTo[netip.Addr](), meta.Other},
		{reflect.TypeFor[db.JSON[audit]](), pointerTo[db.JSON[audit]](), meta.Other},
		{reflect.TypeFor[db.Vector](), pointerTo[db.Vector](), meta.Other},
		{reflect.TypeFor[crypt.Encrypted[string]](), pointerTo[crypt.Encrypted[string]](), meta.Other},
		{reflect.TypeFor[sql.NullString](), pointerTo[sql.NullString](), meta.Text},
		{reflect.TypeFor[sql.NullBool](), pointerTo[sql.NullBool](), meta.Boolean},
		{reflect.TypeFor[sql.NullTime](), pointerTo[sql.NullTime](), meta.DateTime},
		{reflect.TypeFor[sql.Null[int64]](), pointerTo[sql.Null[int64]](), meta.Number},
	} {
		for _, typ := range []reflect.Type{tt.plain, tt.pointer} {
			if got := meta.FamilyOf(typ); got != tt.want {
				t.Errorf("%s: got %q, want %q", typ, got, tt.want)
			}
		}
	}

	body, _ := of[testapp.Product](t).Column("description")
	if body.Family != meta.Text {
		t.Errorf("a column carries its family, got %q", body.Family)
	}
}

type order struct {
	ID       int64
	Total    testapp.Money `db:",embed"`
	Refunded testapp.Money `db:"refund,embed"`
	Fee      struct {
		Amount   string
		Currency string
	} `db:",embed"`
	TaxAmount   int64
	TaxCurrency string
}

func TestMoneyIsFoundByItsPrefix(t *testing.T) {
	t.Parallel()

	m := of[order](t)
	for name, want := range map[string]bool{"total": true, "refund": true, "refunded": false, "fee": false, "tax": false, "id": false, "": false} {
		amount, currency, ok := m.Money(name)
		if ok != want {
			t.Errorf("%q: got %v", name, ok)
		}
		if ok && (amount.Name != name+"_amount" || currency.Name != name+"_currency") {
			t.Errorf("%q: got %s and %s", name, amount.Name, currency.Name)
		}
	}
}

type nameless struct {
	ID    int64
	Name  string `json:"-"`
	Title string
}

func TestTheTitleColumn(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		model *meta.Model
		want  string
	}{
		{of[testapp.Product](t), "name"},
		{of[testapp.User](t), "name"},
		{of[testapp.Comment](t), "id"},
		{of[testapp.Post](t), "title"},
		{of[nameless](t), "title"},
	} {
		if got := tt.model.Title().Name; got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.model.Type, got, tt.want)
		}
	}
}

type strongbox struct {
	ID               int64
	Passwords        string
	Passphrases      string
	Passcodes        string
	OTPs             string `db:"otps"`
	CVVs             string `db:"cvvs"`
	CardCVC          string `db:"card_cvc"`
	OneTimeCode      string
	VerificationCode string
	TwoFactorCode    string
	ResetCode        string
	Apitoken         string
	Secretkey        string
	Authkey          string
	Pwd              string
	Credentials      string
	Pin              string
	OTPCode          int64  `db:"otp_code"`
	CVV              int    `db:"cvv"`
	Cred             nested `db:"vault_token,embed"`

	PinCode      string
	PostalCode   int64
	ZipCode      string
	PinnedAt     *time.Time
	Spinner      string
	CountryCode  string
	ShippingCode int64
}

type nested struct{ Value string }

func TestEveryCommonSecretNameIsSecret(t *testing.T) {
	t.Parallel()

	m := of[strongbox](t)
	open := []string{"id", "pin_code", "postal_code", "zip_code", "pinned_at", "spinner", "country_code", "shipping_code"}
	for _, c := range m.Columns {
		if want := !slices.Contains(open, c.Name); c.Secret != want {
			t.Errorf("%s: Secret is %v, want %v", c.Name, c.Secret, want)
		}
	}
}

type secretive struct {
	ID       int64
	AuthorID int64    `json:"-"`
	Author   *renamed `model:"belongs_to" json:"-"`
	EditorID int64
	Editor   *renamed `model:"belongs_to"`
}

func TestAHiddenRelationshipIsKnown(t *testing.T) {
	t.Parallel()

	for _, r := range of[secretive](t).Relations {
		if want := r.Name == "author"; r.Hidden != want {
			t.Errorf("%s: Hidden is %v, want %v", r.Name, r.Hidden, want)
		}
	}
}
