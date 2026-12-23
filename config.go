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

// Config is the panel's settings. The panel reads them from the environment
// when the application starts, then calls the functions given to [New].
type Config[U auth.Authenticatable] struct {
	// Path is where the panel is served. WHEELHOUSE_PATH sets it, and it is
	// /admin unless set.
	Path string
	// Brand is how the panel names itself.
	Brand Brand
	// CanAccess decides who may open the panel. While it is nil, nobody may.
	CanAccess auth.Ability[U]
	// Resources are the models the panel manages.
	Resources []resource.Resource
}

// Brand is how the panel names itself.
type Brand struct {
	// Name is shown in the panel. WHEELHOUSE_BRAND sets it, and it is the
	// application's name unless set.
	Name string
}

const defaultPath = "/admin"

var pathPattern = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+$`)

// check records what is wrong with the settings and puts the rest in the form
// the panel uses.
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

	checkResources(c.Resources, found)
}

// checkPath returns path with one leading slash and no trailing one.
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
