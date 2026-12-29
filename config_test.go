package wheelhouse_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	wheelhouse "github.com/iz-ahmad/wheelhouse-go"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

type settings = wheelhouse.Config[testapp.User]

func start(env map[string]string, panel *wheelhouse.Panel[testapp.User]) error {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(env),
		Packages: []laravel.Package{panel},
	})

	return err
}

func TestEveryBadSettingIsReportedAtStartup(t *testing.T) {
	t.Parallel()

	err := start(nil, wheelhouse.New(func(cfg *settings) {
		cfg.Path = "/my panel"
		cfg.Brand.Name = "Acme\nAdmin"
	}))

	want := "wheelhouse: 2 problems stop the panel from starting:\n" +
		"  - Config.Path: \"/my panel\" isn't a URL path. Use letters, digits, dashes, underscores and slashes, such as /admin.\n" +
		"  - Config.Brand.Name: the name has a line break. Remove it."
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want it to contain %q", err, want)
	}
}

func TestPaths(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ path, want string }{
		{"", "/admin"},
		{"admin", "/admin"},
		{"/admin/", "/admin"},
		{"/back-office/panel", "/back-office/panel"},
		{"/vendors", "/vendors"},
	} {
		panel := wheelhouse.New(func(cfg *settings) { cfg.Path = tt.path })
		if err := start(nil, panel); err != nil {
			t.Errorf("path %q: %v", tt.path, err)
		} else if got := panel.Path(); got != tt.want {
			t.Errorf("path %q: got %q, want %q", tt.path, got, tt.want)
		}
	}

	for _, path := range []string{"/", "/my panel", "/admin//x", "/admin/../x", "/{id}", "/vendor", "/vendor/panel", "https://x.test/admin"} {
		err := start(nil, wheelhouse.New(func(cfg *settings) { cfg.Path = path }))
		if err == nil || !strings.Contains(err.Error(), "Config.Path") {
			t.Errorf("path %q: got %v, want a Config.Path problem", path, err)
		}
	}
}

func TestCodeOverridesTheEnvironment(t *testing.T) {
	t.Parallel()

	var brand, path string
	panel := wheelhouse.New(func(cfg *settings) {
		brand, path = cfg.Brand.Name, cfg.Path
		cfg.Path = "/from-code"
	})
	if err := start(map[string]string{"WHEELHOUSE_PATH": "/from-env", "WHEELHOUSE_BRAND": "Acme"}, panel); err != nil {
		t.Fatal(err)
	}

	if brand != "Acme" || path != "/from-env" {
		t.Errorf("configure saw brand %q and path %q, want the environment's", brand, path)
	}
	if got := panel.Path(); got != "/from-code" {
		t.Errorf("got %q, want /from-code", got)
	}
}

func TestDefaults(t *testing.T) {
	t.Parallel()

	var brand, path string
	panel := wheelhouse.New(func(cfg *settings) { brand, path = cfg.Brand.Name, cfg.Path })
	if err := start(nil, panel); err != nil {
		t.Fatal(err)
	}

	if name := laraveltest.Config().App.Name; brand != name || name == "" {
		t.Errorf("got brand %q, want the application's name %q", brand, name)
	}
	if path != "/admin" || panel.Path() != "/admin" {
		t.Errorf("got path %q and %q, want /admin", path, panel.Path())
	}
}

func TestRegisterIsIdempotent(t *testing.T) {
	t.Parallel()

	panel := wheelhouse.New(func(cfg *settings) {
		cfg.Path += "/panel"
		cfg.AllowAll = true
		cfg.Resources = append(cfg.Resources, posts{})
	})
	options := laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{panel},
	}

	if _, err := laravel.Migrations(options); err != nil {
		t.Fatal(err)
	}
	if _, err := laravel.New(options); err != nil {
		t.Fatal(err)
	}

	if got := panel.Path(); got != "/admin/panel" {
		t.Fatalf("got %q, want /admin/panel", got)
	}
}

func TestABrandWithAControlCharacterIsRefused(t *testing.T) {
	t.Parallel()

	err := start(map[string]string{"WHEELHOUSE_BRAND": "Acme\x00"}, wheelhouse.New[testapp.User]())

	want := "Config.Brand.Name: the name has a control character. Remove it."
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want it to contain %q", err, want)
	}
}

func TestABadAccentStopsStartup(t *testing.T) {
	t.Parallel()

	for _, accent := range []string{"red", "#fff", `#0f766e;}`} {
		err := start(nil, wheelhouse.New(func(cfg *settings) { cfg.Brand.Accent = accent }))

		want := "Config.Brand.Accent: " + strconv.Quote(accent) + " isn't a color. Write it as six hex digits, such as #4f46e5."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v", accent, err)
		}
	}
}

func TestImagesMustBeOnThisSite(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"https://cdn.test/x.svg", "//evil.test/x.svg", "logo.svg", `/\evil.test/x.svg`, "/a\nb", "data:image/png;base64,x"} {
		err := start(nil, wheelhouse.New(func(cfg *settings) {
			cfg.Brand.Logo, cfg.Brand.DarkLogo, cfg.Brand.Favicon = path, path, path
		}))

		for _, name := range []string{"Logo", "DarkLogo", "Favicon"} {
			want := "Config.Brand." + name + ": " + strconv.Quote(path) + ` isn't a path on this site. Use one such as "/images/logo.svg".`
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: got %v, want %q", path, err, want)
			}
		}
	}

	err := start(nil, wheelhouse.New(func(cfg *settings) {
		cfg.Brand.Logo, cfg.Brand.DarkLogo, cfg.Brand.Favicon = "/images/logo.svg", "/images/logo.svg?v=2", "/favicon.ico"
	}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestANoticeTimeThatCantBeMeantIsRefused(t *testing.T) {
	t.Parallel()

	// A bare number is nanoseconds, which is the usual slip.
	for _, duration := range []time.Duration{-time.Second, 4, 999 * time.Millisecond, time.Hour + time.Second} {
		err := start(nil, wheelhouse.New(func(cfg *settings) { cfg.Notices.Duration = duration }))

		want := "Config.Notices.Duration: " + duration.String() + " is outside 1 second to 1 hour. Write one such as 8 * time.Second, or set KeepOpen."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: got %v", duration, err)
		}
	}
}

func TestAPublicDiskIsRefused(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		defaultDisk string
		exports     wheelhouse.Exports
		want        string
	}{
		"the public disk":         {exports: wheelhouse.Exports{Disk: "public"}, want: "Config.Exports.Disk"},
		"an unknown disk":         {exports: wheelhouse.Exports{Disk: "nowhere"}, want: "Config.Exports.Disk"},
		"a public default disk":   {defaultDisk: "public", exports: wheelhouse.Exports{Queue: true}, want: "Config.Exports.Disk"},
		"too short a time":        {exports: wheelhouse.Exports{Keep: time.Minute}, want: "Config.Exports.Keep"},
		"too long a time":         {exports: wheelhouse.Exports{Keep: 31 * 24 * time.Hour}, want: "Config.Exports.Keep"},
		"a public default unused": {defaultDisk: "public"},
		"the defaults":            {exports: wheelhouse.Exports{Queue: true}},
		"the longest":             {exports: wheelhouse.Exports{Queue: true, Disk: "local", Keep: 30 * 24 * time.Hour}},
	} {
		cfg := laraveltest.Config()
		if tt.defaultDisk != "" {
			cfg.Filesystems.Default = tt.defaultDisk
		}
		_, err := laravel.New(laravel.Options{Config: cfg, Packages: []laravel.Package{
			wheelhouse.New(func(c *settings) { c.Exports = tt.exports }),
		}})
		if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestActionsAreQueuedUnlessTurnedOff(t *testing.T) {
	t.Parallel()

	var on bool
	if err := start(nil, wheelhouse.New(func(cfg *settings) { on = cfg.Actions.Queue })); err != nil {
		t.Fatal(err)
	}
	if !on {
		t.Error("Actions.Queue: New didn't turn it on")
	}

	// An application turns it off, and a second Register starts from the preset.
	var seen []bool
	panel := wheelhouse.New(func(cfg *settings) {
		seen = append(seen, cfg.Actions.Queue)
		cfg.Actions.Queue = false
	})
	for range 2 {
		if err := start(nil, panel); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 || !seen[0] || !seen[1] {
		t.Errorf("each Register was given %v", seen)
	}
}
