package records

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

func (source[T]) New() any {
	return new(T)
}

func (s source[T]) Find(ctx context.Context, scope Scope, key string, lock bool) (any, error) {
	q, err := s.query(ctx, scope)
	if err != nil {
		return nil, err
	}
	if lock {
		q = q.LockForUpdate()
	}
	found, err := q.Find(ctx, key)
	if err != nil {
		return nil, err
	}

	return &found, nil
}

func (s source[T]) Create(ctx context.Context, record any, zeros db.Values) error {
	r, err := s.record(record)
	if err != nil {
		return err
	}
	if err := model.Create(ctx, r); err != nil || len(zeros) == 0 {
		return err
	}

	return model.Update(ctx, r, zeros)
}

func (s source[T]) Update(ctx context.Context, record any, values db.Values) error {
	r, err := s.record(record)
	if err != nil {
		return err
	}

	return model.Update(ctx, r, values)
}

func (s source[T]) Delete(ctx context.Context, record any) error {
	r, err := s.record(record)
	if err != nil {
		return err
	}

	return model.Delete(ctx, r)
}

func (s source[T]) record(record any) (*T, error) {
	r, ok := record.(*T)
	if !ok || r == nil {
		return nil, fmt.Errorf("wheelhouse: the record is a %T, not a *%s", record, s.ModelType())
	}

	return r, nil
}
