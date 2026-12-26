package doctor

import (
	"context"
	"fmt"
	"reflect"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// engines looks at each model a search engine answers for. Nothing a service
// says is shown: it can hold its address.
func engines(ctx context.Context, s Subject) []Finding {
	var out []Finding
	seen := map[reflect.Type]bool{}
	for _, screen := range s.Screens {
		model := screen.Model.Type
		if screen.Engine == "" || seen[model] {
			continue
		}
		seen[model] = true
		out = append(out, engine(ctx, screen)...)
	}

	return out
}

func engine(ctx context.Context, screen *screens.Screen) []Finding {
	model := screen.Model.Type
	problem := func(what, fix string) Finding {
		return Finding{Level: Problem, Where: screen.Slug, What: what, Fix: fix}
	}

	var out []Finding
	found, err := screen.Source.Indexed(ctx)
	switch {
	case meta.NotSearchable(err):
		return []Finding{problem(
			fmt.Sprintf("EngineSearch is set, but %s isn't searchable.", model),
			fmt.Sprintf("List %s{} in Searchable in bootstrap/app.go.", model),
		)}
	case err != nil:
		return []Finding{problem(
			fmt.Sprintf("the search service didn't answer for %s.", model),
			"Check that it's running, and its host and key settings.",
		)}
	case !found:
		// A table that can't be counted is reported with the tables.
		if count, err := screen.Source.Count(ctx, records.Everything, nil); err == nil && count > 0 {
			out = append(out, problem(
				"the search index holds nothing, but the table has records.",
				fmt.Sprintf("Run: laravel search:index, then laravel search:import %s.", model.Name()),
			))
		}
	}
	if _, ok := reflect.PointerTo(model).MethodByName("SearchIndexed"); ok {
		out = append(out, Finding{
			Level: Warning, Where: screen.Slug,
			What: fmt.Sprintf("%s has a SearchIndexed method: records it leaves out are found here only when there are too many matches or the engine is down.", model),
		})
	}

	return out
}
