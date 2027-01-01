package wheelhouse

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/auth"
	"go.laravel.com/config"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/theme"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

// Config is read from the environment at startup, then changed by the functions
// given to [New].
type Config[U auth.Authenticatable] struct {
	// Path comes from WHEELHOUSE_PATH and defaults to /admin.
	Path string
	// Brand is how the panel names itself.
	Brand Brand
	// CanAccess decides who may open the panel. Nil means nobody.
	CanAccess auth.Ability[U]
	// Grant makes a user one whom CanAccess lets in, such as by setting
	// IsAdmin. Only the command wheelhouse:make-user calls it, and it saves the
	// user's own columns, not relationships.
	Grant func(user *U)
	// OwnSignIn shows the panel's sign-in page even when the application has a
	// route named login. A password alone then opens the application's session,
	// so leave it off if the application's login checks more.
	OwnSignIn bool
	// Notices says how long a message such as "Changes saved." stays.
	Notices Notices
	// Exports says how much of a list can be taken away as a file, by those a
	// policy's Export allows.
	Exports Exports
	// Actions says how an action runs on many records.
	Actions   Actions
	Resources []resource.Resource
	// AllowAll lets everyone who may open the panel do everything with
	// resources that have no policy.
	AllowAll bool
}

// Actions says how an action runs on many records.
type Actions struct {
	// Queue runs an action or a delete over more than 10,000 records, up to
	// 100,000, on the queue. New turns it on. It needs a queue worker, and does
	// nothing with the sync or discard connection.
	Queue bool
}

// Exports limits the files a list is written to.
type Exports struct {
	// Direct is the most records a file is written with while the user waits,
	// up to 100,000. Zero means 10,000.
	Direct int
	// Queue writes lists over Direct on the queue, to be downloaded from the
	// panel's Background tasks page. It needs a queue worker.
	Queue bool
	// Disk keeps the queued files until they are downloaded. Empty is the
	// default disk, and it can't be a public one.
	Disk string
	// Keep is how long a queued file is kept, from an hour to 30 days. Zero
	// means 24 hours.
	Keep time.Duration
}

// A file on a disk that serves its files would be anyone's who has its path.
func (e Exports) checkDisk(disks config.Filesystems, found *problems.List) {
	name := e.Disk
	if name == "" {
		if !e.Queue {
			return
		}
		name = disks.Default
	}
	disk, configured := disks.Disks[name]
	local, _ := disk.(config.LocalDisk)
	switch {
	case !configured:
		found.Add("Config.Exports.Disk", fmt.Sprintf("there's no disk %q.", name), "Name one of config.Filesystems.Disks, such as \"local\".")
	case name == "public" || local.Public:
		found.Add("Config.Exports.Disk", fmt.Sprintf("the disk %q is public, so anyone with a file's address could read it.", name), "Name a private disk, such as \"local\".")
	}
}

// Notices is how the messages that report a finished action leave the screen.
// One that asks the reader to do something always stays until it is closed.
type Notices struct {
	// Duration is how long a message stays, from a second to an hour. Zero
	// means 4 seconds. The time doesn't run while the message is being pointed
	// at or has focus.
	Duration time.Duration
	// KeepOpen leaves a message until it is closed or the page changes.
	KeepOpen bool
}

// How long the interface keeps a message, where 0 means until it is closed.
func (n Notices) stay() time.Duration {
	if n.KeepOpen {
		return 0
	}
	if n.Duration == 0 {
		return defaultNotice
	}

	return n.Duration
}

// Brand is how the panel names and colors itself.
type Brand struct {
	// Name comes from WHEELHOUSE_BRAND and defaults to the application's name.
	Name string
	// Accent is a color such as "#4f46e5". The panel adjusts its lightness so
	// that text stays readable.
	Accent string
	// Logo, DarkLogo and Favicon are paths on this site, such as
	// "/images/logo.svg".
	Logo, DarkLogo, Favicon string
}

const (
	defaultPath   = "/admin"
	defaultAccent = "#4f46e5"
	defaultNotice = 4 * time.Second
	defaultDirect = 10_000
	mostDirect    = 100_000
	defaultKeep   = 24 * time.Hour
	mostKeep      = 30 * 24 * time.Hour
)

var pathPattern = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+$`)

func (c *Config[U]) check(appName string, found *problems.List) {
	c.Path = checkPath(c.Path, found)

	if c.Brand.Name == "" {
		c.Brand.Name = appName
	}
	switch {
	case strings.ContainsAny(c.Brand.Name, "\r\n"):
		found.Add("Config.Brand.Name", "the name has a line break.", "Remove it.")
	case strings.ContainsFunc(c.Brand.Name, unicode.IsControl):
		found.Add("Config.Brand.Name", "the name has a control character.", "Remove it.")
	}
	c.Brand.check(found)
	if d := c.Notices.Duration; d != 0 && (d < time.Second || d > time.Hour) {
		found.Add("Config.Notices.Duration", d.String()+" is outside 1 second to 1 hour.",
			"Write one such as 8 * time.Second, or set KeepOpen.")
	}
	switch d := c.Exports.Direct; {
	case d < 0 || d > mostDirect:
		found.Add("Config.Exports.Direct", fmt.Sprintf("%d is outside 1 to 100,000.", d), "Write one such as 20_000, or leave it 0 for 10,000.")
	case d == 0:
		c.Exports.Direct = defaultDirect
	}
	switch keep := c.Exports.Keep; {
	case keep != 0 && (keep < time.Hour || keep > mostKeep):
		found.Add("Config.Exports.Keep", keep.String()+" is outside 1 hour to 30 days.", "Write one such as 48 * time.Hour, or leave it 0 for 24 hours.")
	case keep == 0:
		c.Exports.Keep = defaultKeep
	}
}

func (b *Brand) check(found *problems.List) {
	if b.Accent == "" {
		b.Accent = defaultAccent
	}
	if _, err := theme.Accent(b.Accent); err != nil {
		found.Add("Config.Brand.Accent", fmt.Sprintf("%q isn't a color.", b.Accent), "Write it as six hex digits, such as #4f46e5.")
	}
	for _, image := range []struct{ name, path string }{{"Logo", b.Logo}, {"DarkLogo", b.DarkLogo}, {"Favicon", b.Favicon}} {
		if image.path != "" && !onThisSite(image.path) {
			found.Add("Config.Brand."+image.name, fmt.Sprintf("%q isn't a path on this site.", image.path), `Use one such as "/images/logo.svg".`)
		}
	}
}

// A browser reads "//host" and "/\host" as another site, and drops the control
// characters that would hide them.
func onThisSite(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") &&
		!strings.Contains(path, `\`) && !strings.ContainsFunc(path, unicode.IsControl)
}

func checkPath(path string, found *problems.List) string {
	if path == "" {
		return defaultPath
	}

	clean := "/" + strings.Trim(path, "/")
	switch {
	case clean == "/":
		found.Add("Config.Path",
			fmt.Sprintf("%q would put the panel at the application's root.", path),
			"Give it a path of its own, such as /admin.")
	case !pathPattern.MatchString(clean):
		found.Add("Config.Path",
			fmt.Sprintf("%q isn't a URL path.", path),
			"Use letters, digits, dashes, underscores and slashes, such as /admin.")
	case clean == "/vendor" || strings.HasPrefix(clean, "/vendor/"):
		found.Add("Config.Path",
			fmt.Sprintf("%q is where the framework serves package assets.", path),
			"Choose another path, such as /admin.")
	}

	return clean
}
