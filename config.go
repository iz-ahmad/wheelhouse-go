package wheelhouse

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"go.laravel.com/auth"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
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
	Resources []resource.Resource
	// AllowAll lets everyone who may open the panel do everything with
	// resources that have no policy.
	AllowAll bool
}

// Brand is how the panel names itself.
type Brand struct {
	// Name comes from WHEELHOUSE_BRAND and defaults to the application's name.
	Name string
}

const defaultPath = "/admin"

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
