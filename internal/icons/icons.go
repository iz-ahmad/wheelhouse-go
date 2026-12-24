// Package icons lists the icons a resource may name. The interface ships
// exactly these, and its tests keep the two lists the same.
package icons

import (
	_ "embed"
	"strings"
)

//go:embed names.txt
var names string

// Names returns the icons' names.
func Names() []string {
	return strings.Fields(names)
}
