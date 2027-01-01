package wheelhouse

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"github.com/iz-ahmad/wheelhouse-go/internal/doctor"
	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// doctorCommand is wheelhouse:doctor.
type doctorCommand[U auth.Authenticatable] struct{ panel *Panel[U] }

func (*doctorCommand[U]) Name() string { return "wheelhouse:doctor" }

func (*doctorCommand[U]) Description() string {
	return "Check the database, the settings and what the panel's screens show"
}

func (d *doctorCommand[U]) Run(ctx context.Context, c *console.Console) error {
	user, err := meta.Of(reflect.TypeFor[U]())
	if err != nil {
		return err
	}
	p := d.panel
	findings := doctor.Examine(ctx, doctor.Subject{
		Screens: p.screens, User: user, App: config.From(ctx), Path: p.cfg.Path,
		Queued: p.cfg.Exports.Queue, Actions: p.cfg.Actions.Queue, Open: p.cfg.CanAccess != nil, Broken: p.gate.broken, Except: p.gate.except,
	})

	exposed(c, p.screens)
	// Problems first, then warnings.
	slices.SortStableFunc(findings, func(a, b doctor.Finding) int { return cmp.Compare(b.Level, a.Level) })
	var problems, warnings int
	for _, f := range findings {
		text := strings.TrimSpace(f.Where + ": " + f.What + " " + f.Fix)
		switch f.Level {
		case doctor.Problem:
			problems++
			c.Line(c.Paint(console.Error, "problem") + "  " + text)
		case doctor.Warning:
			warnings++
			c.Line(c.Paint(console.Warning, "warning") + "  " + text)
		default:
			c.Verbose(text)
		}
		if f.Detail != "" {
			c.Verbose(f.Detail)
		}
	}
	if problems == 0 && warnings == 0 {
		c.Success("No problems found.")

		return nil
	}

	var total []string
	if problems > 0 {
		total = append(total, count(problems, "problem"))
	}
	if warnings > 0 {
		total = append(total, count(warnings, "warning"))
	}
	c.Info(strings.Join(total, ", ") + ".")
	if problems > 0 {
		return console.Exit(1)
	}

	return nil
}

func count(n int, noun string) string {
	if n > 1 {
		noun += "s"
	}

	return fmt.Sprintf("%d %s", n, noun)
}

// exposed lists what each derived screen shows, so nobody learns it from the
// panel.
func exposed(c *console.Console, all []*screens.Screen) {
	var rows [][]string
	for _, s := range all {
		if s.Written.Table && s.Written.Form {
			continue
		}
		var shows, writes, out []string
		for _, column := range s.Columns {
			shows = append(shows, column.Name)
		}
		if s.Form != nil {
			for _, field := range s.Form.Fields {
				writes = append(writes, field.Name)
			}
		}
		for _, o := range s.LeftOut() {
			out = append(out, o.Column+" ("+o.Why+")")
		}
		if s.Written.Table {
			shows = []string{"as written"}
		}
		if s.Written.Form {
			writes = []string{"as written"}
		}
		rows = append(rows, []string{s.Slug, strings.Join(shows, ", "), strings.Join(writes, ", "), strings.Join(out, ", ")})
	}
	if len(rows) > 0 {
		c.Info("What the panel derived from your models:")
		c.Table([]string{"Resource", "Shows", "Form writes", "Left out"}, rows)
	}
}
