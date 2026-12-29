package records

import (
	"context"
	"errors"

	"go.laravel.com/model"
)

// ErrSearchDown means the search engine didn't answer, so what matches can't
// be told: the database alone would match a different set.
var ErrSearchDown = errors.New("wheelhouse: the search engine didn't answer")

// exactly is filtered without the fallback a list may take.
func (s source[T]) exactly(ctx context.Context, q Query) (*model.Builder[T], string, error) {
	b, described, _, fallback, err := s.filtered(ctx, q)
	switch {
	case err != nil:
		return nil, "", err
	case fallback:
		return nil, "", ErrSearchDown
	}

	return b, described.Key.Name, nil
}

func (s source[T]) Keys(ctx context.Context, q Query, after any, limit int) ([]any, error) {
	b, key, err := s.exactly(ctx, q)
	if err != nil {
		return nil, err
	}
	if after != nil {
		b = b.Where(key, ">", after)
	}
	found, err := b.OrderBy(key).Limit(limit).Select(key).Get[T](ctx)
	if err != nil {
		return nil, err
	}

	return pointers(found), nil
}

func (s source[T]) Matching(ctx context.Context, q Query) (Counted, error) {
	b, _, err := s.exactly(ctx, q)
	if err != nil {
		return Counted{}, err
	}

	return upTo(ctx, b, q.Most)
}
