package wheelhouse_test

import (
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// operator is a user whose flag is tagged as the installer tags it.
type operator struct {
	ID       int64
	Name     string
	Email    string
	Password string `json:"-"`
	IsAdmin  bool   `json:"-" db:",default"`
}

func (operator) TableName() string { return "users" }

func TestTheFlagThatLetsUsersInIsInNoResponse(t *testing.T) {
	t.Parallel()

	client := serve(t, managing(resource.Of[operator]()))
	admin := account(t, client, "ana@example.com", true)
	client = client.ActingAs(&admin)
	record := operator{Name: "Ben", Email: "ben@example.com"}
	if err := model.Create(client.Context(), &record); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"", "/records", "/form", "/records/" + strconv.FormatInt(record.ID, 10)} {
		res := client.GetJSON("/admin/api/v1/resources/operators" + path).AssertOK()
		if strings.Contains(strings.ToLower(res.Body), "is_admin") || strings.Contains(res.Body, "IsAdmin") {
			t.Errorf("%s: %s", path, res.Body)
		}
	}
}
