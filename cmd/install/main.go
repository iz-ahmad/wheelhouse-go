// Command install gives a new Laravel Go application the Wheelhouse panel.
// Run it in the application's root:
//
//	go run github.com/iz-ahmad/wheelhouse-go/cmd/install@latest
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"go.laravel.com/console"

	"github.com/iz-ahmad/wheelhouse-go/internal/install"
	"github.com/iz-ahmad/wheelhouse-go/internal/source"
)

const usage = `Usage: install [--models Post,Tag] [--sqlite] [--dry-run] [-n]

  --models   the models the panel shows, instead of asking
  --sqlite   use SQLite in place of PostgreSQL
  --dry-run  print the changes and make none
  -n         ask nothing`

type runner func(ctx context.Context, dir, name string, args ...string) (output []byte, err error)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], ".", console.New(os.Stdin, os.Stdout, os.Stderr), execute)
	stop()
	os.Exit(code)
}

// execute runs a command without a shell.
func execute(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	//nolint:gosec // The installer only ever runs go, with arguments of its own.
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir

	return cmd.CombinedOutput()
}

func run(ctx context.Context, args []string, dir string, c *console.Console, run runner) int {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	models := flags.String("models", "", "")
	sqlite := flags.Bool("sqlite", false, "")
	dry := flags.Bool("dry-run", false, "")
	quiet := flags.Bool("n", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		c.Error(usage)

		return 2
	}
	if *quiet {
		c.Input = nil
	}
	// No application runs here, and date.Now needs one.
	o := install.Options{SQLite: *sqlite, Now: time.Now()} //nolint:forbidigo // As above.
	if *models != "" {
		for name := range strings.SplitSeq(*models, ",") {
			o.Models = append(o.Models, strings.TrimSpace(name))
		}
	}

	if err := do(ctx, dir, o, *dry, c, run); err != nil {
		c.Error(err.Error())

		return 1
	}

	return 0
}

func do(ctx context.Context, dir string, o install.Options, dry bool, c *console.Console, run runner) error {
	app, err := install.Look(dir)
	if err != nil {
		return err
	}
	if o.Models == nil && len(app.Models) > 1 {
		var names []string
		var all []any
		for _, m := range app.Models {
			names, all = append(names, m.Name), append(all, m.Name)
		}
		o.Models, err = c.MultiChoice(ctx, "Which models should the panel show?", names, console.Defaults(all...), console.Required())
		if err != nil {
			return err
		}
	}
	plan, err := install.Prepare(dir, app, o)
	if err != nil {
		return err
	}
	for _, note := range plan.Notes {
		c.Info(note)
	}
	if len(plan.Changes) == 0 {
		return nil
	}
	for _, change := range plan.Changes {
		verb := "change"
		if change.New {
			verb = "create"
		}
		c.Info(verb + " " + change.Path + ": " + change.What)
	}
	if dry {
		c.Info("Nothing was written.")

		return nil
	}
	agreed, err := c.Confirm(ctx, "Make these changes?", true)
	if err != nil {
		return err
	}
	if !agreed {
		c.Info("Nothing was written.")

		return nil
	}

	// Read before the files change, to keep their secrets off the screen.
	mask := masker(dir)
	command := func(args ...string) error {
		output, err := run(ctx, dir, "go", args...)
		if err != nil {
			c.Error(mask.Replace(strings.TrimSpace(string(output))))

			return errors.New("`go " + strings.Join(args, " ") + "` failed.")
		}

		return nil
	}
	gomod, err := fs.ReadFile(os.DirFS(dir), "go.mod")
	if err != nil {
		return err
	}
	if !source.Requires(gomod, install.Module) {
		version := ""
		if info, ok := debug.ReadBuildInfo(); ok {
			version = info.Main.Version
		}
		if err := command("get", install.Module+"@"+fetched(version)); err != nil {
			return errors.Join(err, errors.New("Nothing was written.")) //nolint:staticcheck // Shown to the developer as it is.
		}
	}
	if err := plan.Write(dir); err != nil {
		return err
	}
	for _, args := range [][]string{{"mod", "tidy"}, {"run", ".", "list"}} {
		// Listing the commands runs every check the application makes as it starts.
		if err := command(args...); err != nil {
			return errors.Join(err, errors.New("The files are written. Fix what it says, then run `go run . list`.")) //nolint:staticcheck // Shown to the developer as it is.
		}
	}

	c.Success("Wheelhouse is installed. Next:")
	c.Info("  laravel migrate\n  laravel wheelhouse:make-user\n  laravel serve\n\nThen open " + address(dir) +
		"\nWithout the laravel command, use `go run .` in its place.")

	return nil
}

var released = regexp.MustCompile(`^v\d+\.\d+\.\d+[0-9A-Za-z.-]*$`)

// fetched is the installer's own version, or latest for a build that has none
// that can be asked for.
func fetched(version string) string {
	if released.MatchString(version) {
		return version
	}

	return "latest"
}

// env is the values of an application's .env, or of another file like it.
func env(dir, name string) map[string]string {
	data, err := fs.ReadFile(os.DirFS(dir), name)
	out := map[string]string{}
	if err != nil {
		return out
	}
	for line := range strings.Lines(string(data)) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(key, "#") {
			out[key] = strings.Trim(value, `"'`)
		}
	}

	return out
}

var secretKey = regexp.MustCompile(`URL|KEY|SECRET|PASSWORD|TOKEN|DSN`)

// masker hides the application's secrets in what its own startup prints.
func masker(dir string) *strings.Replacer {
	var secrets []string
	for key, value := range env(dir, ".env") {
		if !secretKey.MatchString(key) {
			continue
		}
		if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			if password, ok := parsed.User.Password(); ok {
				secrets = append(secrets, password)
			} else {
				continue
			}
		}
		if len(value) > 3 {
			secrets = append(secrets, value)
		}
	}
	// The longest first, so that a whole URL goes before the password in it.
	slices.SortFunc(secrets, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, secret := range secrets {
		if secret != "" {
			pairs = append(pairs, secret, "***")
		}
	}

	return strings.NewReplacer(pairs...)
}

// address is where the panel will be, without any credentials in APP_URL.
func address(dir string) string {
	for _, name := range []string{".env", ".env.example"} {
		if parsed, err := url.Parse(env(dir, name)["APP_URL"]); err == nil && parsed.Host != "" {
			parsed.User = nil

			return strings.TrimRight(parsed.String(), "/") + "/admin"
		}
	}

	return "http://localhost:8000/admin"
}
