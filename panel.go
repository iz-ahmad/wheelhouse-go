package wheelhouse

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/schedule"

	"github.com/iz-ahmad/wheelhouse-go/internal/exports"
	"github.com/iz-ahmad/wheelhouse-go/internal/indexes"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/runs"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/theme"
)

// Panel is the admin panel package. Install it with laravel.Options.Packages.
type Panel[U auth.Authenticatable] struct {
	configure []func(cfg *Config[U])
	cfg       Config[U]
	links     links
	screens   []*screens.Screen
	runner    *exports.Runner
	// queued says that actions over many records can run on the queue.
	queued bool
	runs   *runs.Runner
	accent theme.Tones
	gate   gate[U]
	// advisor is nil without APP_DEBUG.
	advisor *indexes.Advisor
	// input is where commands read piped input.
	input io.Reader
}

// New returns the panel. U must be the only user type signed in by session,
// because a session holds a user's ID and not its type.
func New[U auth.Authenticatable](configure ...func(cfg *Config[U])) *Panel[U] {
	return &Panel[U]{configure: configure, input: os.Stdin}
}

// Register installs the panel and reports every bad setting in one error.
func (p *Panel[U]) Register(app *laravel.Registrar) error {
	env, appName := app.Env(), app.Config().App.Name

	cfg := Config[U]{
		Path:  env.String("WHEELHOUSE_PATH", defaultPath),
		Brand: Brand{Name: env.String("WHEELHOUSE_BRAND", appName)},
		// Set before the application's functions run, so that one can turn it off.
		Actions: Actions{Queue: true},
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	var found problems.List
	cfg.check(appName, &found)
	cfg.Exports.checkDisk(app.Config().Filesystems, &found)
	p.screens = screens.Build(cfg.Resources, screens.Options{UserType: reflect.TypeFor[U](), AllowAll: cfg.AllowAll, SearchEngine: app.Config().Search.Engine}, &found)
	p.cfg = cfg
	p.advisor = nil
	if app.Config().App.Debug {
		p.advisor = &indexes.Advisor{}
	}
	if err := found.Err(); err != nil {
		return err
	}
	accent, err := theme.Accent(cfg.Brand.Accent)
	if err != nil {
		return err
	}
	p.accent = accent

	files, pages, err := embedded()
	if err != nil {
		return fmt.Errorf("wheelhouse: the panel's interface can't be loaded: %w", err)
	}
	p.links = linksTo(cfg.Path, files.Entry())

	catalog := &screens.Catalog{Actions: map[string]screens.ActionNames{}}
	for _, s := range p.screens {
		catalog.Slugs = append(catalog.Slugs, s.Slug)
		var names screens.ActionNames
		for _, a := range s.Actions {
			if a.Page {
				names.Pages = append(names.Pages, a.Name)
			} else {
				names.Records = append(names.Records, a.Name)
			}
		}
		catalog.Actions[s.Slug] = names
		if s.Global() {
			catalog.Searched = append(catalog.Searched, s.Slug)
		}
	}
	app.Services(catalog)
	app.Migrations(saved.Migrations()...)
	p.runner = exports.New(p.screens, p.actingAs, cfg.Exports.Disk, cfg.Exports.Keep)
	app.Services(p.runner)
	app.Jobs(exports.Run{}, exports.Clear{})
	// A sync queue would run 100,000 records inside the request.
	driver := app.Config().Queue.Connections[app.Config().Queue.Default].Driver
	p.queued = cfg.Actions.Queue && driver != "sync" && driver != "discard"
	p.runs = runs.New(p.screens, p.actingAs)
	app.Services(p.runs)
	// Registered even when off, so that a run queued before still runs.
	app.Jobs(runs.Run{}, runs.Clear{})
	if p.queued {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Job(runs.Clear{}).Hourly().Name("wheelhouse.clear-runs")
		})
	}
	if cfg.Exports.Queue {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Job(exports.Clear{}).Hourly().Name("wheelhouse.clear-exports")
		})
	}
	app.Commands(p.commands()...)
	app.Views("wheelhouse", pages)
	app.Bare(func(route *routing.Router, _ *config.Config) {
		route.Get(cfg.Path+"/assets/{file...}", files.Serve).Name("wheelhouse.assets")
	})

	// Read late, after the application has changed them.
	var stacks *laravel.Middleware
	app.Middleware(func(m *laravel.Middleware) { stacks = m })
	app.Web(func(route *routing.Router, settings *config.Config) { p.web(route, settings, stacks) })

	return nil
}

// actingAs is a job's context as a request of the user's would be, or a denial
// when the user may no longer open the panel. The user is read from the
// model's table, since a package can't reach the application's user provider,
// which looks it up by its key: one known by another number is refused rather
// than taken for whoever has that key.
func (p *Panel[U]) actingAs(ctx context.Context, id string) (context.Context, error) {
	user, err := auth.ModelUsers[U]{}.Find(ctx, id)
	switch {
	case err != nil:
		return ctx, fmt.Errorf("wheelhouse: reading the user: %w", err)
	case user == nil || (*user).AuthIdentifier() != id || trashed(user) || p.cfg.CanAccess == nil:
		return ctx, &auth.Denial{}
	}
	ctx = auth.WithUser(ctx, user)

	return ctx, auth.Authorize(ctx, p.cfg.CanAccess)
}

// trashed says the user's row is in the trash.
func trashed[U any](user *U) bool {
	described, err := meta.Of(reflect.TypeFor[U]())
	if err != nil {
		return false
	}
	column, ok := described.DeletedAt()

	return ok && !reflect.ValueOf(user).Elem().FieldByIndex(column.Index).IsZero()
}

// Path is set once the application has started.
func (p *Panel[U]) Path() string {
	return p.cfg.Path
}
