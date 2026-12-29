package panel

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/action"
	"github.com/iz-ahmad/wheelhouse-go/field"

	"app/models"
	"app/policies"
)

// Actions are what staff do to products beyond editing them.
func (Products) Actions() []action.Action {
	staff := policies.Any[models.Product](policies.Staff)

	return []action.Action{
		action.Each("publish", publish).Icon("flag").When(isDraft).Can(staff),
		action.Each("move", move).Label("Move to category").Icon("folder").
			Form(field.BelongsTo("category").Required()).Can(staff),
		action.Each("restock", restock).Icon("package").Single().
			Form(field.Number("quantity").Label("How many arrived").Required().Min(1).Max(1000)).Can(staff),
		action.Each("archive", archive).Icon("inbox").Danger().
			Confirm("Archived products are no longer for sale.").
			When(isForSale).Can(policies.Any[models.Product](policies.Admins)),
		action.Page("archive-sold-out", archiveSoldOut).Label("Archive sold out").Danger().
			Confirm("Every product with none in stock will be archived.").Can(policies.Admins),
	}
}

func isDraft(p *models.Product) bool { return p.Status != nil && *p.Status == models.Draft }

func isForSale(p *models.Product) bool { return p.Status == nil || *p.Status != models.Archived }

// Each runs inside a transaction: use the ctx it gives.
func publish(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	return action.Result{}, model.Update(ctx, p, db.Values{"status": models.Live})
}

func archive(ctx context.Context, p *models.Product, _ action.Input) (action.Result, error) {
	return action.Result{}, model.Update(ctx, p, db.Values{"status": models.Archived})
}

func move(ctx context.Context, p *models.Product, in action.Input) (action.Result, error) {
	category, err := in.Get[int64]("category")
	if err != nil {
		return action.Result{}, err
	}

	return action.Result{}, model.Update(ctx, p, db.Values{"category_id": category})
}

func restock(ctx context.Context, p *models.Product, in action.Input) (action.Result, error) {
	arrived, err := in.Get[int64]("quantity")
	if err != nil {
		return action.Result{}, err
	}
	stock := int(arrived)
	if p.Stock != nil {
		stock += *p.Stock
	}

	return action.Result{}, model.Update(ctx, p, db.Values{"stock": stock, "restocked_at": date.Now(ctx)})
}

// A page action has no transaction of its own; one statement needs none.
func archiveSoldOut(ctx context.Context, _ action.Input) (action.Result, error) {
	// A query of your own reads the trash too.
	archived, err := model.Query[models.Product]().
		WhereNull("deleted_at").
		WhereEq("stock", 0).
		WhereGroup(func(q *model.Builder[models.Product]) *model.Builder[models.Product] {
			return q.WhereNull("status").OrWhere("status", "!=", models.Archived)
		}).
		Update(ctx, db.Values{"status": models.Archived})
	if err != nil {
		return action.Result{}, err
	}

	return action.Result{Message: lang.Choice(ctx, archived, ":count sold-out product archived.", ":count sold-out products archived.", "count", archived)}, nil
}
