package resource_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"
	models "github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/wheelhousetest"
)

// The code of docs/actions.md, so that it compiles and starts.

func (Products) Actions() []action.Action {
	return []action.Action{
		action.Each("publish", publish).Can(editor).When(isDraft),
		action.Each("restock", restock).Single().Can(editor).
			Form(field.Number("quantity").Label("How many arrived").Required().Min(1)),
		action.Page("mark-sold-out", markSoldOut).Danger().Can(editors).
			Confirm("Every product with none in stock will be marked out of stock."),
	}
}

func publish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	return action.Result{}, model.Update(ctx, p, db.Values{"status": models.Live})
}

func editor(*models.Product) auth.Ability[models.User] { return editors() }

func editors() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error { return auth.Allow(user.IsAdmin) }
}

func isDraft(p *models.Product) bool { return p.Status == models.Draft }

func restock(ctx context.Context, p *models.Product, in action.Input) (action.Result, error) {
	arrived, err := in.Get[int64]("quantity")
	if err != nil {
		return action.Result{}, err
	}

	return action.Result{}, model.Update(ctx, p, db.Values{"stock": p.Stock + arrived})
}

func unpublish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	if p.Stock > 0 {
		return action.Result{}, action.Refuse("It still has stock to sell.")
	}

	return action.Result{Message: "Back to draft.", To: "products"}, model.Update(ctx, p, db.Values{"status": models.Draft})
}

func markSoldOut(ctx context.Context, _ action.Input) (action.Result, error) {
	_, err := model.Query[models.Product]().
		WhereEq("stock", 0).
		Update(ctx, db.Values{"status": models.OutOfStock})

	return action.Result{}, err
}

func announce(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	if err := model.Update(ctx, p, db.Values{"status": models.Live}); err != nil {
		return action.Result{}, err
	}

	return action.Result{}, db.AfterCommit(ctx, func(ctx context.Context) error {
		return mailArrival(ctx, p.ID)
	})
}

func mailArrival(context.Context, int64) error { return nil }

func clearSoldOut(ctx context.Context, _ action.Input) (action.Result, error) {
	_, err := model.Query[models.Category]().
		WhereEq("team_id", teamID(ctx)).
		WhereEq("name", "Sold out").
		Delete(ctx)

	return action.Result{}, err
}

func testingActions(t *testing.T, client *laraveltest.Client, editor models.User, draft, theirs models.Product) {
	products := wheelhousetest.As(t, client, &editor).Resource("products")
	products.AssertActions(draft.ID, "publish", "restock")
	products.Act("restock", draft.ID, wheelhousetest.Values{"quantity": 3}).AssertOK()
	products.Start("mark-sold-out", nil).AssertOK()
	products.ActOn("publish", []any{draft.ID, theirs.ID}, nil).AssertDone(1).AssertSkipped(1)
	products.Filter("status", "draft").ActOnAll("publish", nil).AssertDone(0)
}

// The guide's other functions, as actions of their own.
type Stock struct{ resource.Base[models.Product] }

func (Stock) Actions() []action.Action {
	return []action.Action{
		action.Each("publish", publish).NoQueue().Can(editor),
		action.Each("unpublish", unpublish),
		action.Each("announce", announce),
		action.Page("clear-sold-out", clearSoldOut),
	}
}

func TestTheActionsGuideMatchesTheExamples(t *testing.T) {
	t.Parallel()

	for name, resources := range map[string][]resource.Resource{
		"written out": {Products{}, Categories{}},
		"the others":  {Stock{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			models.New(t, wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
				cfg.AllowAll = true
				cfg.Resources = resources
			}))
		})
	}

	guide, err := os.ReadFile("../docs/actions.md")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("actions_example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	code := lines(string(source))

	for _, block := range strings.Split(string(guide), "```go\n")[1:] {
		block, _, _ = strings.Cut(block, "```")
		if !strings.Contains(code, lines(block)) {
			t.Errorf("not in actions_example_test.go:\n%s", block)
		}
	}
}

// Kept from being reported as unused.
var _ = testingActions
