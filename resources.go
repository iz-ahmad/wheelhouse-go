package wheelhouse

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func checkResources(resources []resource.Resource, found *problems.List) {
	slugs := map[string]resource.Resource{}
	for i, r := range resources {
		where := fmt.Sprintf("Config.Resources[%d]", i)
		if isNil(r) {
			found.Add(where, "the resource is nil.", "Remove it, or set it to a resource.")
			continue
		}
		where += fmt.Sprintf(" (%T)", r)

		var m resource.Meta
		if described, ok := r.(interface{ Meta() resource.Meta }); ok {
			m = described.Meta()
		}
		switch first, taken := slugs[m.Slug]; {
		case !slugPattern.MatchString(m.Slug):
			found.Add(where,
				fmt.Sprintf("the slug %q can't be used in a URL.", m.Slug),
				"Use lowercase letters, digits and single dashes, such as blog-posts.")
		case taken:
			found.Add(where,
				fmt.Sprintf("the slug %q is already used by %T.", m.Slug, first),
				"Give each resource a slug of its own.")
		default:
			slugs[m.Slug] = r
		}

		if m.Label == "" {
			found.Add(where, "it has no label.", `Set Label in Meta, such as "Posts".`)
		}

		if _, err := meta.Of(r.ModelType()); err != nil {
			found.Add(where,
				strings.TrimPrefix(err.Error(), "meta: ")+".",
				"Fix the model's struct.")
		}
	}
}

func isNil(r resource.Resource) bool {
	if r == nil {
		return true
	}
	v := reflect.ValueOf(r)

	return v.Kind() == reflect.Pointer && v.IsNil()
}
