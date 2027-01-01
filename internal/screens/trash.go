package screens

import (
	"context"
	"database/sql"
	"reflect"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/iz-ahmad/wheelhouse-go/internal/records"
)

// TrashTab is the name of the list's view of the trash.
const TrashTab = "trash"

// SeesTrash says the list has a view of the trash: there is one, and somebody
// may do something with what is in it.
func (s *Screen) SeesTrash() bool {
	return s.Trash && (s.Can("delete") || s.Can("restore") || s.Can("forceDelete"))
}

func (s *Screen) inTrash(tab string) bool {
	return tab == TrashTab && s.SeesTrash()
}

// from is where the records of a tab are read.
func (s *Screen) from(tab string) records.Source {
	if s.inTrash(tab) {
		return s.Source.Trash()
	}

	return s.Source
}

func (s *Screen) noTrash() error {
	return &db.NotFoundError{Table: s.Model.Table}
}

// asDeleted is a copy of a live record with its deleted_at set to now, so that
// Restore is asked about it as it will be once it is in the trash.
func (s *Screen) asDeleted(ctx context.Context, record any) any {
	deleted := reflect.New(reflect.TypeOf(record).Elem())
	deleted.Elem().Set(reflect.ValueOf(record).Elem())
	at, _ := s.Model.DeletedAt()
	field := deleted.Elem()
	for _, i := range at.Index {
		// An embedded pointer is copied too, to leave the record as it is.
		if field.Kind() == reflect.Pointer {
			own := reflect.New(field.Type().Elem())
			if !field.IsNil() {
				own.Elem().Set(field.Elem())
			}
			field.Set(own)
			field = own.Elem()
		}
		field = field.Field(i)
	}
	if field.Kind() == reflect.Pointer {
		field.Set(reflect.New(field.Type().Elem()))
		field = field.Elem()
	}
	now := date.Now(ctx)
	if null, ok := field.Addr().Interface().(sql.Scanner); ok {
		// Scanning a time into a null time can't fail.
		_ = null.Scan(now)
	} else {
		field.Set(reflect.ValueOf(now).Convert(field.Type()))
	}

	return deleted.Interface()
}

// Trashed is one record in the trash, to read.
func (s *Screen) Trashed(ctx context.Context, key string) (Record, error) {
	if !s.SeesTrash() {
		return Record{}, s.noTrash()
	}
	record, err := s.Source.Trash().Find(ctx, s.Visible(ctx), key, false)
	if err != nil {
		return Record{}, err
	}
	if err := s.MayView(ctx, record); err != nil {
		return Record{}, err
	}

	return s.describe(ctx, record, true)
}

// Restore takes a record out of the trash.
func (s *Screen) Restore(ctx context.Context, key string) error {
	_, err := s.restore(ctx, key, nil)

	return err
}

// ForceDelete removes a record in the trash for good.
func (s *Screen) ForceDelete(ctx context.Context, key string) error {
	_, err := s.forceDelete(ctx, key, nil)

	return err
}

// RestoreBulk restores each selected record the user may restore.
func (s *Screen) RestoreBulk(ctx context.Context, sel Selection) (Report, error) {
	if !s.Trash {
		return Report{}, s.noTrash()
	}

	return s.over(ctx, "restore", sel, true, alone(s.restore))
}

// ForceDeleteBulk deletes for good each selected record the user may.
func (s *Screen) ForceDeleteBulk(ctx context.Context, sel Selection) (Report, error) {
	if !s.Trash || s.NoBulkDelete {
		return Report{}, s.noTrash()
	}

	return s.over(ctx, "force-delete", sel, true, alone(s.forceDelete))
}

func (s *Screen) restore(ctx context.Context, key string, last func(context.Context) error) (string, error) {
	return s.thrown(ctx, key, s.MayRestore, false, last, func(ctx context.Context, record any) error {
		if err := s.Source.SetDeleted(ctx, record, nil); err != nil {
			return err
		}
		// As with a save, not to where the user can't see it.
		_, err := s.stays(ctx, key)

		return err
	})
}

func (s *Screen) forceDelete(ctx context.Context, key string, last func(context.Context) error) (string, error) {
	return s.thrown(ctx, key, s.MayForceDelete, true, last, s.Source.Delete)
}

// thrown does something to a record in the trash. Only one that is there is
// found, so one already restored is left alone and a live one is never deleted
// for good.
func (s *Screen) thrown(ctx context.Context, key string, may func(context.Context, any) error, deleting bool, last func(context.Context) error, do func(context.Context, any) error) (title string, err error) {
	if !s.Trash {
		return "", s.noTrash()
	}
	err = db.TransactionWithAttempts(ctx, writeAttempts, func(ctx context.Context) error {
		record, err := s.Source.Trash().Find(ctx, s.Visible(ctx), key, true)
		if err != nil {
			return err
		}
		view, err := allowed(s.MayView(ctx, record))
		if err != nil {
			return err
		}
		if view {
			title = s.titleOf(record)
		}
		if err := may(ctx, record); err != nil {
			return err
		}

		if err := do(ctx, record); err != nil {
			return err
		}

		return after(ctx, last)
	})
	if err != nil {
		return title, refusal(ctx, err, deleting, nil)
	}

	return title, nil
}

// remove is what Delete does to a record the user may delete.
func (s *Screen) remove(ctx context.Context, record any) error {
	if !s.Trash {
		return s.Source.Delete(ctx, record)
	}
	now := date.Now(ctx)

	return s.Source.SetDeleted(ctx, record, &now)
}
