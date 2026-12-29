package records

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
)

// half is which of its records a source with a trash reads.
type half int

const (
	notTrashed half = iota
	inTrash
	all
)

func (s source[T]) Kept(column string) Source {
	s.trash, s.half = column, notTrashed

	return s
}

func (s source[T]) Trash() Source {
	s.half = inTrash

	return s
}

func (s source[T]) WithTrash() Source {
	s.half = all

	return s
}

// read is the query of the half the source reads.
func (s source[T]) read() (*model.Builder[T], error) {
	q := model.Query[T]()
	switch {
	case s.half == inTrash && s.trash == "":
		return nil, fmt.Errorf("wheelhouse: %s has no trash", s.ModelType())
	case s.half == inTrash:
		return q.WhereNotNull(s.trash), nil
	case s.half == notTrashed && s.trash != "":
		return q.WhereNull(s.trash), nil
	}

	return q, nil
}

func (s source[T]) Holds(ctx context.Context, column string, value, except any) (bool, error) {
	q, err := s.read()
	if err != nil {
		return false, err
	}
	q = q.WhereEq(column, value)
	if except != nil {
		described, err := meta.Of(s.ModelType())
		if err != nil {
			return false, err
		}
		q = q.Where(described.Key.Name, "<>", except)
	}

	return q.Exists(ctx)
}

// SetDeleted moves the record, a *T, to the trash, or out of it when at is nil.
func (s source[T]) SetDeleted(ctx context.Context, record any, at *time.Time) error {
	r, err := s.record(record)
	if err != nil {
		return err
	}
	if s.trash == "" {
		return fmt.Errorf("wheelhouse: %s has no trash", s.ModelType())
	}
	described, err := meta.Of(s.ModelType())
	if err != nil {
		return err
	}
	values := db.Values{s.trash: at}
	// Naming updated_at keeps the framework from moving it.
	if c, ok := described.Column("updated_at"); ok {
		now, err := reflect.ValueOf(r).Elem().FieldByIndexErr(c.Index)
		if err != nil {
			return fmt.Errorf("wheelhouse: reading updated_at of %s: %w", s.ModelType(), err)
		}
		values["updated_at"] = now.Interface()
	}

	return s.changedUnless(ctx, model.Update(ctx, r, values))
}
