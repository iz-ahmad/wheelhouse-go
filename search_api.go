package wheelhouse

import (
	"context"
	"errors"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/rate"
	"go.laravel.com/task"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/api"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
)

// What one palette search can cost: every one of them queries each resource.
const (
	searchesPerMinute = 120
	searchedAtOnce    = 4
	searchTime        = 3 * time.Second
)

type searchedResource struct {
	hits    []screens.Hit
	more    bool
	missing bool
}

// search is the command palette's: the first matches of every resource the user
// may open. One that fails is named and doesn't hide the others.
func (p *Panel[U]) search(r *web.Request) *web.Response {
	text, invalid := searched(r)
	if invalid != nil {
		return invalid
	}
	out := api.SearchResults{Groups: []api.SearchGroup{}, Missing: []string{}}
	if screens.CleanSearch(text) == "" {
		return web.JSON(out)
	}
	key := "wheelhouse:search:" + (*auth.User[U](r)).AuthIdentifier()
	if _, err := rate.Attempt(r, key, rate.PerMinute(searchesPerMinute)); err != nil {
		return web.Fail(err)
	}

	var global []*screens.Screen
	for _, s := range p.screens {
		if s.Global() {
			global = append(global, s)
		}
	}
	// No error is returned for one resource: Map would cancel the rest.
	results, err := task.Map(r, global, searchedAtOnce, func(ctx context.Context, s *screens.Screen) (searchedResource, error) {
		return searchResource(ctx, s, text), nil
	})
	if err != nil {
		return web.Fail(err)
	}

	for i, result := range results {
		s := global[i]
		if result.missing {
			out.Missing = append(out.Missing, translated(r, s.Label))
		}
		if len(result.hits) == 0 {
			continue
		}
		group := api.SearchGroup{Slug: s.Slug, Label: translated(r, s.Label), Hits: []api.SearchHit{}, More: result.more}
		for _, hit := range result.hits {
			group.Hits = append(group.Hits, api.SearchHit{Key: hit.Key, Title: hit.Title, Detail: hit.Detail})
		}
		out.Groups = append(out.Groups, group)
	}

	return web.JSON(out)
}

// A refusal leaves the resource out without a word.
func searchResource(ctx context.Context, s *screens.Screen, text string) searchedResource {
	found, err := task.Timeout(ctx, searchTime, func(ctx context.Context) (searchedResource, error) {
		if err := s.MayViewAny(ctx); err != nil {
			return searchedResource{}, err
		}
		hits, more, err := s.Find(ctx, text)

		return searchedResource{hits: hits, more: more}, err
	})
	var denial *auth.Denial
	switch {
	case err == nil:
		return found
	case errors.As(err, &denial):
		return searchedResource{}
	// A request that was given up, as the next keystroke does, is no fault.
	case ctx.Err() == nil:
		laravel.Report(ctx, fmt.Errorf("wheelhouse: searching %s for the palette: %w", s.Slug, err))
	}

	return searchedResource{missing: true}
}
