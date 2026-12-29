// Package doctor looks for what would stop a panel from working, or make it
// unsafe to run.
package doctor

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/indexes"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/saved"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// Level is how much a finding matters.
type Level int

// The levels, from nothing to do to something that must be fixed.
const (
	Fine Level = iota
	Warning
	Problem
)

// Finding is one thing the doctor looked at. Detail is shown on request.
type Finding struct {
	Level            Level
	Where, What, Fix string
	Detail           string
}

// Subject is what the panel knows about itself.
type Subject struct {
	Screens []*screens.Screen
	User    *meta.Model
	App     *config.Config
	Path    string
	// Queued says that large exports are queued, and Actions that runs over many
	// records are.
	Queued, Actions bool
	// Open says that Config.CanAccess is set.
	Open bool
	// Broken is what closed the panel.
	Broken error
	// Except is the CSRF check's exceptions.
	Except []string
}

// Examine returns what is right and wrong with a panel.
func Examine(ctx context.Context, s Subject) []Finding {
	out := panel(s)
	out = append(out, tables(ctx, s)...)
	out = append(out, engines(ctx, s)...)
	for _, screen := range s.Screens {
		if why := screen.CreateWarning(); why != "" {
			out = append(out, Finding{Level: Warning, Where: screen.Slug, What: "records can't be created: " + why})
		}
	}
	out = append(out, trashedUsers(s)...)
	out = append(out, queue(ctx, s)...)
	if s.App.App.Env == config.Production {
		out = append(out, production(s.App)...)
	}

	return out
}

func panel(s Subject) []Finding {
	var out []Finding
	if !s.Open {
		out = append(out, Finding{
			Level: Problem, Where: "Config.CanAccess",
			What: "it isn't set, so the panel is closed to everyone.", Fix: "Set it to say who may open the panel.",
		})
	}
	if s.Broken != nil {
		out = append(out, Finding{Level: Problem, Where: "panel", What: s.Broken.Error()})
	}
	if unchecked(s) {
		out = append(out, Finding{
			Level: Problem, Where: "bootstrap/app.go",
			What: fmt.Sprintf("middleware.ValidateCSRFToken's Except (%q) leaves panel requests unchecked.", strings.Join(s.Except, ", ")),
			Fix:  "Remove the pattern: the panel's writes need the CSRF check.",
		})
	}

	return out
}

// queue warns of a queue that queued work would not get through. Whether a
// worker is running can't be seen.
func queue(ctx context.Context, s Subject) []Finding {
	var on []string
	if s.Queued {
		on = append(on, "Config.Exports.Queue")
	}
	if s.Actions {
		on = append(on, "Config.Actions.Queue")
	}
	if on == nil {
		return nil
	}
	name := s.App.Queue.Default
	connection := s.App.Queue.Connections[name]
	warn := func(what, fix string) []Finding {
		return []Finding{{Level: Warning, Where: strings.Join(on, " and "), What: what, Fix: fix}}
	}
	// Actions stay in the page without a queue to take them, which is no fault.
	if !s.Queued && (connection.Driver == "sync" || connection.Driver == "discard") {
		return []Finding{{Level: Fine, Where: on[0], What: fmt.Sprintf("the queue connection %q does no work later, so actions over 10,000 records aren't queued.", name)}}
	}
	const another = "Set QUEUE_CONNECTION to one a worker reads, such as database."
	switch connection.Driver {
	case "sync":
		return warn(fmt.Sprintf("the queue connection %q writes an export inside the request.", name), another)
	case "discard":
		return warn(fmt.Sprintf("the queue connection %q throws jobs away.", name), another)
	case "database":
		// Another database is left to the application.
		if connection.Connection != "" {
			return nil
		}
		table := cmp.Or(connection.Table, "jobs")
		exists, err := schema.HasTable(ctx, table)
		switch {
		case err != nil:
			return nil // The database can't be read, which is already said.
		case !exists:
			return warn(fmt.Sprintf("there is no table %q for the queue.", table), "Add a migration that runs queue.CreateTables.")
		}
	}

	return nil
}

// The panel hides a user it moved to the trash, but the application's own
// provider decides who signs in.
func trashedUsers(s Subject) []Finding {
	for _, screen := range s.Screens {
		if screen.Trash && s.User != nil && screen.Model.Type == s.User.Type {
			return []Finding{{
				Level: Warning, Where: screen.Model.Table,
				What: "deleting a user here moves it to the trash, but it can still sign in unless your user provider refuses it.",
				Fix:  `Leave out rows with deleted_at in the provider. See "Users in the trash" in docs/sign-in.md.`,
			}}
		}
	}

	return nil
}

// unchecked reports whether an exception covers one of the panel's writes.
func unchecked(s Subject) bool {
	if len(s.Except) == 0 {
		return false
	}
	writes := []string{s.Path + "/login", s.Path + "/logout"}
	for _, op := range api.Operations() {
		if op.Method == http.MethodGet {
			continue
		}
		for _, screen := range s.Screens {
			path := strings.NewReplacer("{resource}", screen.Slug).Replace(op.Path)
			writes = append(writes, s.Path+"/api/v1"+parameter.ReplaceAllString(path, "1"))
		}
	}

	return slices.ContainsFunc(writes, func(path string) bool {
		return web.NewRequest(&http.Request{URL: &url.URL{Path: path}}).Is(s.Except...)
	})
}

var parameter = regexp.MustCompile(`\{[^}]*\}`)

// tables compares each model with its table. A package can't see the
// application's migrations, and a missing column is what breaks the panel.
func tables(ctx context.Context, s Subject) []Finding {
	var models []*meta.Model
	seen := map[string]bool{}
	add := func(m *meta.Model) {
		if m != nil && !seen[m.Type.String()] {
			seen[m.Type.String()] = true
			models = append(models, m)
		}
	}
	for _, screen := range s.Screens {
		add(screen.Model)
	}
	add(s.User)

	needs := map[string][]indexes.Need{}
	for _, screen := range s.Screens {
		needs[screen.Model.Table] = append(needs[screen.Model.Table], indexes.Needs(screen, records.IndexingOf(ctx))...)
	}

	var out []Finding
	for _, m := range models {
		missing, exists, err := compare(ctx, m)
		if err != nil {
			// The rest would fail the same way.
			return append(out, Finding{
				Level: Problem, Where: "database",
				What: "it can't be read.", Fix: "Check DATABASE_URL, and that the server is running.",
				Detail: mask(err.Error()),
			})
		}
		switch {
		case !exists:
			out = append(out, Finding{Level: Problem, Where: m.Table, What: "there is no such table.", Fix: `Run "migrate", or add a migration that creates it.`})
		case len(missing) > 0:
			noun := "column"
			if len(missing) > 1 {
				noun = "columns"
			}
			out = append(out, Finding{
				Level: Problem, Where: m.Table,
				What: fmt.Sprintf("the table has no %s %s, but %s does.", strings.Join(missing, ", "), noun, m.Type),
				Fix:  `Run "migrate", or add a migration.`,
			})
		default:
			out = append(out, Finding{Level: Fine, Where: m.Table, What: fmt.Sprintf("has every column of %s.", m.Type)})
			out = append(out, unindexed(ctx, m.Table, needs[m.Table])...)
			// Said once, whatever else reads the table.
			delete(needs, m.Table)
		}
	}

	return append(out, ownTables(ctx)...)
}

// unindexed warns of a large table without an index its list would use. A view
// is left alone: the indexes are on what it reads.
func unindexed(ctx context.Context, table string, needs []indexes.Need) []Finding {
	if len(needs) == 0 {
		return nil
	}
	advice, err := lacking(ctx, table, needs)
	switch {
	case err != nil:
		return []Finding{{Level: Warning, Where: table, What: "its indexes can't be looked at.", Detail: mask(err.Error())}}
	case len(advice) == 0:
		return nil
	}
	what, fix := indexes.Words(advice)

	return []Finding{{Level: Warning, Where: table, What: what, Fix: fix}}
}

func lacking(ctx context.Context, table string, needs []indexes.Need) ([]indexes.Advice, error) {
	if real, err := schema.HasTable(ctx, table); err != nil || !real {
		return nil, err
	}
	have, err := records.IndexedColumns(ctx, table)
	if err != nil {
		return nil, err
	}
	advice := indexes.Missing(table, needs, have)
	if len(advice) == 0 {
		return nil, nil
	}
	if large, err := indexes.Large(ctx, table); err != nil || !large {
		return nil, err
	}

	return advice, nil
}

// ownTables reports the panel's, which an upgrade adds.
func ownTables(ctx context.Context) []Finding {
	var out []Finding
	for _, table := range saved.Tables() {
		exists, err := schema.HasTable(ctx, table)
		switch {
		case err != nil:
			return append(out, Finding{Level: Problem, Where: table, What: "it can't be looked for.", Detail: mask(err.Error())})
		case !exists:
			out = append(out, Finding{Level: Problem, Where: table, What: "there is no such table.", Fix: "Run: laravel migrate"})
		}
	}

	return out
}

func compare(ctx context.Context, m *meta.Model) (missing []string, exists bool, err error) {
	exists, err = schema.HasTable(ctx, m.Table)
	if err == nil && !exists {
		exists, err = schema.HasView(ctx, m.Table)
	}
	if err != nil || !exists {
		return nil, exists, err
	}
	columns, err := schema.Columns(ctx, m.Table)
	if err != nil {
		return nil, true, err
	}
	have := map[string]bool{}
	for _, c := range columns {
		have[strings.ToLower(c.Name)] = true
	}
	for _, c := range m.Columns {
		if !have[strings.ToLower(c.Name)] {
			missing = append(missing, c.Name)
		}
	}

	return missing, true, nil
}

var credentials = regexp.MustCompile(`://[^/\s]*@`)

// A driver's error might repeat the connection string.
func mask(text string) string {
	return credentials.ReplaceAllString(text, "://***@")
}

func production(app *config.Config) []Finding {
	var out []Finding
	add := func(level Level, where, what, fix string) {
		out = append(out, Finding{Level: level, Where: where, What: what, Fix: fix})
	}
	if app.App.Debug {
		add(Problem, "APP_DEBUG", "errors show their details to anyone.", "Set it to false.")
	}
	switch app.Cache.Store {
	case "discard":
		add(Problem, "CACHE_STORE", "discard counts nothing, so guessing passwords isn't limited.", "Use database or redis.")
	case "memory":
		add(Warning, "CACHE_STORE", "memory counts sign-in attempts in each process apart.", "Use database or redis with more than one.")
	}
	switch app.Session.Driver {
	case "memory":
		add(Problem, "SESSION_DRIVER", "memory signs everyone out at each restart.", "Use database or redis.")
	case "cookie":
		add(Warning, "SESSION_DRIVER", "with cookie, signing out can't recall a copied session.", "Use database or redis.")
	}
	if !strings.HasPrefix(app.App.URL, "https://") {
		add(Warning, "APP_URL", "it isn't https.", "Serve the panel over HTTPS only.")
	}

	return out
}
