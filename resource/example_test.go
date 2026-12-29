package resource_test

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/column"
	"github.com/iz-ahmad/wheelhouse-go/cond"
	"github.com/iz-ahmad/wheelhouse-go/field"
	"github.com/iz-ahmad/wheelhouse-go/filter"
	models "github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/layout"
	"github.com/iz-ahmad/wheelhouse-go/policy"
	"github.com/iz-ahmad/wheelhouse-go/resource"
	"github.com/iz-ahmad/wheelhouse-go/tab"
)

// The code of docs/resources.md, so that it compiles and starts.

func Example() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.AllowAll = true
		cfg.Resources = []resource.Resource{
			resource.Of[models.Product](),
			resource.Of[models.Category](),
		}
	})
}

func trimmed() []resource.Resource {
	return []resource.Resource{
		resource.Of[models.Product]().Except("stock", "category"),
		resource.Of[models.Category]().Only("name", "team_id"),
	}
}

type Products struct{ resource.Base[models.Product] }

func (Products) Meta() resource.Meta {
	return resource.Meta{Group: "Shop", Icon: "package", DefaultSort: "name"}
}

func (Products) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable(),
		column.Text("category.name"),
		column.Badge("status").Tones(map[any]column.Tone{models.Live: column.Positive}),
		column.Money("price").Sortable(),
		column.DateTime("created_at").Since().Sortable(),
		column.DateTime("updated_at").HiddenByDefault(),
	}
}

func (Products) Form() layout.Node {
	return layout.Stack(
		layout.Grid(2,
			field.Text("name").Required().Max(120),
			field.BelongsTo("category"),
			field.Money("price").Currency("EUR", "USD"),
			field.Number("stock").Min(0),
		),
		field.Textarea("description").VisibleWhen(cond.Eq("status", models.Live)),
		layout.Side(
			field.Select("status").Default(models.Draft),
			field.Toggle("active"),
		),
	)
}

func (Products) Detail() layout.Node {
	return layout.Stack(
		layout.Section("Product", layout.Grid(2,
			column.Text("name").Editable(),
			column.Text("category.name").Label("Category").Editable(),
			column.Money("price").Editable(),
			column.Text("description").Editable(),
		)),
		layout.Side(
			column.Badge("status").Editable(),
			column.DateTime("created_at").Since(),
		),
	)
}

func (Products) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status"),
		filter.BelongsTo("category"),
		filter.Boolean("active"),
		filter.NumberRange("stock"),
		filter.NumberRange("price").Currency("EUR"),
		filter.DateRange("created_at"),
	}
}

// Inventory is the table of "Editing in the list".
type Inventory struct{ resource.Base[models.Product] }

func (Inventory) Table() []column.Column {
	return []column.Column{
		column.Text("name").Sortable().Searchable().Editable(),
		column.Badge("status").Editable(),
		column.Boolean("active").Editable(),
		column.Number("stock").Editable(),
	}
}

// Takings is the table of "Totals under the list".
type Takings struct{ resource.Base[models.Product] }

func (Takings) Table() []column.Column {
	return []column.Column{
		column.Text("name").Searchable(),
		column.Money("price").Sum().Avg(),
		column.Number("stock").Sum(),
		column.DateTime("created_at").Min().Max(),
	}
}

type Posts struct{ resource.Base[models.Post] }

func (Posts) Tabs() []tab.Tab {
	return []tab.Tab{
		tab.All(),
		tab.Where("mine", func(ctx context.Context, q *model.Builder[models.Post]) *model.Builder[models.Post] {
			return q.WhereEq("author_id", auth.User[models.User](ctx).ID)
		}),
		tab.Where("free", func(_ context.Context, q *model.Builder[models.Post]) *model.Builder[models.Post] {
			return q.WhereEq("price_amount", 0)
		}).Label("Free of charge").NoCount(),
	}
}

type Categories struct{ resource.Base[models.Category] }

func (Categories) Policy() policy.Policy {
	return policy.For[models.User, models.Category]{
		ViewAny: viewCategories,
		View:    viewCategory,
		Create:  createCategories,
		Update:  updateCategory,
		Delete:  deleteCategory,
		Scope: func(ctx context.Context, q *model.Builder[models.Category]) *model.Builder[models.Category] {
			return q.WhereEq("team_id", teamID(ctx))
		},
	}
}

func viewCategories() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error { return auth.Allow(user.IsAdmin) }
}

func createCategories() auth.Ability[models.User] { return viewCategories() }

func viewCategory(category *models.Category) auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		return auth.Allow(user.IsAdmin || category.TeamID == user.ID)
	}
}

func updateCategory(category *models.Category) auth.Ability[models.User] {
	return viewCategory(category)
}

func deleteCategory(*models.Category) auth.Ability[models.User] { return viewCategories() }

func teamID(ctx context.Context) int64 {
	return auth.User[models.User](ctx).ID
}

type Notes struct{ resource.Base[models.Note] }

func (Notes) Policy() policy.Policy {
	return policy.For[models.User, models.Note]{
		ViewAny:     viewNotes,
		View:        viewNote,
		Delete:      editNote,
		Restore:     editNote,
		ForceDelete: purgeNote,
		AllRecords:  true,
	}
}

func viewNotes() auth.Ability[models.User] {
	return func(context.Context, *models.User) error { return nil }
}

func viewNote(*models.Note) auth.Ability[models.User] { return viewNotes() }

func editNote(*models.Note) auth.Ability[models.User] { return viewNotes() }

func purgeNote(*models.Note) auth.Ability[models.User] { return viewCategories() }

// Shelves is the resource of docs/exports.md.
type Shelves struct{ resource.Base[models.Category] }

func (Shelves) Policy() policy.Policy {
	return policy.For[models.User, models.Category]{
		ViewAny:    viewCategories,
		Export:     exportCategories,
		AllRecords: true,
	}
}

func exportCategories() auth.Ability[models.User] { return viewCategories() }

// TeamGoods has the scope of docs/exports.md, for a job that has no request.
type TeamGoods struct{ resource.Base[models.Product] }

type teamKey struct{}

func (TeamGoods) Policy() policy.Policy {
	return policy.For[models.User, models.Product]{
		ViewAny: viewCategories,
		Scope: func(ctx context.Context, q *model.Builder[models.Product]) *model.Builder[models.Product] {
			team, ok := ctx.Value(teamKey{}).(int64)
			if !ok {
				return q.WhereRaw("1 = 0")
			}

			return q.WhereEq("team_id", team)
		},
	}
}

// History is the resource of docs/large-tables.md.
type History struct{ resource.Base[models.Note] }

func (History) Meta() resource.Meta {
	return resource.Meta{
		Slug:        "history",
		Total:       resource.CappedTotal,
		Paging:      resource.CursorPaging,
		DefaultSort: "-created_at",
	}
}

// notTrashed is the application's own query of "The trash".
func notTrashed(ctx context.Context) ([]models.Note, error) {
	notes, err := model.Query[models.Note]().WhereNull("deleted_at").Get(ctx)

	return notes, err
}

var _ = notTrashed

func Example_brand() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.Brand = wheelhouse.Brand{
			Name:     "Acme",
			Accent:   "#7c3aed",
			Logo:     "/images/logo.svg",
			DarkLogo: "/images/logo-dark.svg",
			Favicon:  "/images/favicon.svg",
		}
	})
}

func Example_notices() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.Notices.Duration = 8 * time.Second // from 1 second to 1 hour
		cfg.Notices.KeepOpen = true            // or leave them until closed
	})
}

func Example_exports() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.Exports.Direct = 50_000
	})
}

func Example_queuedExports() {
	wheelhouse.New(func(cfg *wheelhouse.Config[models.User]) {
		cfg.Exports.Queue = true
	})
}

func TestTheGuidesResourcesStart(t *testing.T) {
	t.Parallel()

	for name, configure := range map[string]func(*wheelhouse.Config[models.User]){
		"branded": func(cfg *wheelhouse.Config[models.User]) {
			cfg.Brand = wheelhouse.Brand{Name: "Acme", Accent: "#7c3aed", Logo: "/images/logo.svg"}
		},
		"trimmed": func(cfg *wheelhouse.Config[models.User]) {
			cfg.AllowAll = true
			cfg.Resources = trimmed()
		},
		"written out": func(cfg *wheelhouse.Config[models.User]) {
			cfg.AllowAll = true
			cfg.Resources = []resource.Resource{Products{}, Categories{}, Posts{}}
		},
		"edited in the list": func(cfg *wheelhouse.Config[models.User]) {
			cfg.AllowAll = true
			cfg.Resources = []resource.Resource{Inventory{}, Categories{}}
		},
		"totalled": func(cfg *wheelhouse.Config[models.User]) {
			cfg.AllowAll = true
			cfg.Resources = []resource.Resource{Takings{}, Categories{}}
		},
		"with a trash": func(cfg *wheelhouse.Config[models.User]) {
			cfg.Resources = []resource.Resource{Notes{}}
		},
		"large": func(cfg *wheelhouse.Config[models.User]) {
			cfg.AllowAll = true
			cfg.Resources = []resource.Resource{History{}}
		},
		"exported": func(cfg *wheelhouse.Config[models.User]) {
			cfg.Exports.Direct = 50_000
			cfg.Resources = []resource.Resource{Shelves{}}
		},
		"with only a policy": func(cfg *wheelhouse.Config[models.User]) {
			cfg.Resources = []resource.Resource{Categories{}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			models.New(t, wheelhouse.New(configure))
		})
	}
}

// Every Go block of these guides is in this file, ignoring indentation.
func TestTheGuideMatchesTheExamples(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile("example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	code := lines(string(source))

	for _, name := range []string{"resources.md", "large-tables.md", "exports.md"} {
		guide, err := fs.ReadFile(os.DirFS("../docs"), name)
		if err != nil {
			t.Fatal(err)
		}
		blocks := strings.Split(string(guide), "```go\n")[1:]
		if len(blocks) == 0 {
			t.Fatalf("%s has no Go examples", name)
		}
		for _, block := range blocks {
			block, _, _ = strings.Cut(block, "```")
			if !strings.Contains(code, lines(block)) {
				t.Errorf("%s: not in example_test.go:\n%s", name, block)
			}
		}
	}
}

func lines(code string) string {
	var kept []string
	for line := range strings.Lines(code) {
		if line = strings.TrimSpace(line); line != "" {
			kept = append(kept, line)
		}
	}

	return "\n" + strings.Join(kept, "\n") + "\n"
}
