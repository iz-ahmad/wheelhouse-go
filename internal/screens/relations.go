package screens

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/records"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/relation"
)

// Table is the records a relationship reaches, listed on the parent's page with
// their own resource's columns and rules.
type Table struct {
	Name, Label string
	Link        meta.Link
	// From is the resource whose records are the parents, and Of the related
	// one.
	From, Of *Screen
	// Pivot is the join row's form and columns, or nil when it has none of its
	// own.
	Pivot *Screen
	// Creates and Links say what the kind of relationship and the resource
	// allow: a new record under the parent, and attaching one that exists.
	Creates, Links bool
	// Hidden are the related list's columns that only name the parent, and
	// Fixed the form's fields the panel fills in itself.
	Hidden, Fixed []string
	// KeyField is the one of Fixed that holds the parent's key, which the
	// form's conditions may read before the record exists.
	KeyField string
}

// Table returns the table of the relationship called name.
func (s *Screen) Table(name string) (Table, bool) {
	i := slices.IndexFunc(s.Tables, func(t Table) bool { return t.Name == name })
	if i < 0 {
		return Table{}, false
	}

	return s.Tables[i], true
}

// One says the relationship reaches one record at most.
func (t Table) One() bool {
	return t.Link.Kind == meta.HasOne || t.Link.Kind == meta.MorphOne || t.Link.Kind == meta.HasOneThrough
}

// MayCreateUnder says whether the user may make a record through the table of
// one of this screen's parents.
func (s *Screen) MayCreateUnder(ctx context.Context, table Table) error {
	return s.mayCreateUnder(ctx, table)
}

// The resource's own CreateOff doesn't count: the table fills the parent in.
func (s *Screen) mayCreateUnder(ctx context.Context, table Table) error {
	switch {
	case !table.Creates:
		return auth.Deny("Records can't be created here.")
	case s.Policy != nil:
		return s.Policy.MayCreate(ctx)
	default:
		return s.open()
	}
}

// reached is a parent's table, as a request names it.
type reached struct {
	table Table
	via   records.Via
	// parent is the record whose table it is.
	parent any
}

// mayLink says whether the parent takes a link to a record made under it,
// which changes the parent. A record that holds its parent's key doesn't.
func (r reached) mayLink(ctx context.Context) error {
	if r.table.Link.Join == nil {
		return nil
	}

	return r.table.From.MayUpdate(ctx, r.parent)
}

// filled is what a new record under the parent holds.
func (r reached) filled() db.Values {
	link := r.table.Link
	if link.Join != nil || link.Through != nil {
		return nil
	}
	values := db.Values{link.Remote: r.via.Value}
	if link.Morph != nil {
		values[link.Morph.Column] = link.Morph.Value
	}

	return values
}

// reach reads "<parent slug>/<relationship>/<parent key>", none of which is
// trusted: the parent has to be one the user may view, and the relationship's
// records this resource's.
func (s *Screen) reach(ctx context.Context, text string, lock bool) (reached, error) {
	none := web.Errorf(http.StatusNotFound, "Not Found")
	// The key comes last, so it may hold anything.
	parts := strings.SplitN(text, "/", 3)
	if len(parts) != 3 || parts[2] == "" {
		return reached{}, none
	}
	at := slices.IndexFunc(s.all, func(other *Screen) bool { return other.Slug == parts[0] })
	if at < 0 {
		return reached{}, none
	}
	_, found, err := s.all[at].holder(ctx, parts[1], parts[2], s, lock)

	return found, err
}

// holder reads one of this screen's records, which the user may view, as the
// parent of a table's records. of, when set, is the resource the table has to
// be of.
func (s *Screen) holder(ctx context.Context, relation, key string, of *Screen, lock bool) (any, reached, error) {
	// Before a policy reads anything: MySQL fixes what a transaction sees at
	// its first read without a lock, and what follows has to be as of now.
	if lock {
		if _, err := s.Source.Find(ctx, records.Everything, key, true); err != nil {
			return nil, reached{}, err
		}
	}
	if err := s.MayViewAny(ctx); err != nil {
		return nil, reached{}, err
	}
	table, ok := s.Table(relation)
	if !ok || of != nil && table.Of != of {
		return nil, reached{}, web.Errorf(http.StatusNotFound, "Not Found")
	}
	record, err := s.Source.Find(ctx, s.Visible(ctx), key, lock)
	if err != nil {
		return nil, reached{}, err
	}
	if err := s.MayView(ctx, record); err != nil {
		return nil, reached{}, err
	}
	column, ok := s.Model.Column(table.Link.Local)
	if !ok {
		return nil, reached{}, fmt.Errorf("wheelhouse: %s has no column %q", s.Model.Type, table.Link.Local)
	}
	out := reached{table: table, via: records.Via{Link: table.Link}, parent: record}
	if value, ok := plain(fieldOf(reflect.ValueOf(record).Elem(), column.Index)); ok {
		out.via.Value = table.Link.Held(value.Interface())
	}

	return record, out, nil
}

// Via is the condition that keeps a list to one parent's records.
func (s *Screen) Via(ctx context.Context, text string) (records.Via, Table, error) {
	found, err := s.reach(ctx, text, false)

	return found.via, found.table, err
}

// under is reach for a record that has to be among the parent's already.
func (s *Screen) under(ctx context.Context, via string, record any) (reached, error) {
	found, err := s.reach(ctx, via, false)
	if err != nil {
		return reached{}, err
	}
	key := fieldOf(reflect.ValueOf(record).Elem(), s.Model.Key.Index).Interface()
	held, err := s.Source.Matching(ctx, records.Query{
		Scope: s.Visible(ctx), Via: &found.via, Key: s.Model.Key.Name,
		Matches: []records.Match{{Column: s.Model.Key.Name, In: []any{key}}},
	})
	if err != nil {
		return reached{}, err
	}
	if held.N == 0 {
		return reached{}, web.Errorf(http.StatusNotFound, "Not Found")
	}

	return found, nil
}

// claim is the last look at the parent before a record is made under it. The
// parent's row is locked, so that two requests can't both make its one record.
func (s *Screen) claim(ctx context.Context, via string, values db.Values) (reached, error) {
	found, err := s.reach(ctx, via, true)
	if err != nil {
		return reached{}, err
	}
	if err := s.mayCreateUnder(ctx, found.table); err != nil {
		return reached{}, err
	}
	if err := found.mayLink(ctx); err != nil {
		return reached{}, err
	}
	filled := found.filled()
	if found.via.Value == nil {
		return reached{}, &Refused{Message: lang.Get(ctx, "This record has no value for its related records to hold.")}
	}
	maps.Copy(values, filled)
	if !found.table.One() {
		return found, nil
	}
	// Whoever may see it: a second one would break the relationship.
	held, err := s.Source.Matching(ctx, records.Query{Scope: records.Everything, Via: &found.via, Key: s.Model.Key.Name})
	if err != nil {
		return reached{}, err
	}
	if held.N > 0 {
		return reached{}, &Refused{Message: lang.Get(ctx, "This already has one.")}
	}

	return found, nil
}

type relating interface {
	Relations() []relation.Relation
}

// tables needs every screen's form, to know what a new record still lacks.
func (b builder) tables(s *Screen, built []*Screen, builders []builder) {
	written, ok := b.resource.(relating)
	if !ok {
		if b.reported["Relations"] {
			return
		}
		for _, r := range b.model.Relations {
			if table, err := b.table(r, spec.Relation{Name: r.Name}, built, builders); err == nil && derivedTable(r, table) {
				table.From = s
				s.Tables = append(s.Tables, table)
			}
		}

		return
	}

	named := map[string]bool{}
	for _, listed := range written.Relations() {
		asked := listed.Spec()
		r, known := b.model.Relation(asked.Name)
		switch {
		case !known:
			b.unknown("Relations", asked.Name, b.model.Type, "relationship", b.tabled())
		case named[r.Name]:
			b.add(fmt.Sprintf("Relations: %q is listed twice.", r.Name), "Remove one.")
		default:
			named[r.Name] = true
			table, err := b.table(r, asked, built, builders)
			if err != nil {
				b.add("Relations: "+reason(err)+".", "")

				continue
			}
			table.From = s
			s.Tables = append(s.Tables, table)
		}
	}
}

// A many-to-many whose join row holds nothing is a field of the form, and an
// application names it to have a table as well.
func derivedTable(r meta.Relation, table Table) bool {
	return !r.Hidden && (table.Link.Join == nil || len(joinColumns(table.Link)) > 0)
}

// joinColumns are the join row's own: not its keys, nor what the framework
// keeps itself.
func joinColumns(link meta.Link) []string {
	if link.Join == nil || link.Join.Row == nil {
		return nil
	}
	kept := []string{link.Remote, link.Join.Column, "created_at", "updated_at"}
	if link.Morph != nil {
		kept = append(kept, link.Morph.Column)
	}
	var columns []string
	for _, f := range db.Fields(link.Join.Row) {
		if !slices.Contains(kept, f.Column) {
			columns = append(columns, f.Column)
		}
	}

	return columns
}

// The relationships a table can be made of.
func (b builder) tabled() []string {
	var names []string
	for _, r := range b.model.Relations {
		if r.Kind != meta.BelongsTo && r.Kind != meta.MorphTo {
			names = append(names, r.Name)
		}
	}

	return names
}

// unfilled are the columns a new link needs that the join row's form doesn't
// write.
func unfilled(columns []string, pivot *Screen) []string {
	return slices.DeleteFunc(columns, func(column string) bool {
		return pivot != nil && slices.ContainsFunc(pivot.Form.Fields, func(f Field) bool { return f.Column.Name == column && !f.ReadOnly })
	})
}

func (b builder) table(r meta.Relation, asked spec.Relation, built []*Screen, builders []builder) (Table, error) {
	link, err := meta.LinkOf(b.model, r.Name)
	if err != nil {
		return Table{}, err
	}
	if link.OfMany {
		return Table{}, fmt.Errorf("%s.%s picks one of many, so it has no table: show it as a column of the list", b.model.Type, r.Field)
	}
	at := slices.IndexFunc(built, func(other *Screen) bool { return other.Model.Type == link.Related })
	if at < 0 {
		return Table{}, fmt.Errorf("%s: %s has no resource, so no policy could apply: add one to Config.Resources", r.Name, link.Related)
	}
	if asked.Pivot != nil && link.Join == nil {
		return Table{}, fmt.Errorf("%s: Pivot is for a relationship with a join table", r.Name)
	}
	of := built[at]
	if _, ok := b.model.Column(link.Local); !ok {
		return Table{}, fmt.Errorf("%s: %s has no column %q", r.Name, b.model.Type, link.Local)
	}
	// The related table's own column, that a new record is given.
	var filled []string
	if link.Join == nil && link.Through == nil {
		filled = append(filled, link.Remote)
		if link.Morph != nil {
			filled = append(filled, link.Morph.Column)
		}
	}
	for _, column := range filled {
		if _, ok := of.Model.Column(column); !ok {
			return Table{}, fmt.Errorf("%s: %s has no column %q", r.Name, link.Related, column)
		}
	}

	table := Table{Name: r.Name, Label: asked.Label, Link: link, Of: of}
	if table.Label == "" {
		table.Label = words(r.Name)
	}
	table.Links = link.Join != nil && !asked.ReadOnly
	if link.Join != nil && (asked.Pivot != nil || len(joinColumns(link)) > 0) {
		pivot, err := b.pivot(r, link, asked.Pivot, of)
		if err != nil {
			return Table{}, err
		}
		table.Pivot = pivot
	}
	// A many-to-many record is made and then linked, with no say in the join
	// row.
	linked := link.Join != nil
	if linked {
		columns, err := needed(link)
		if err != nil {
			return Table{}, fmt.Errorf("%s: %w", r.Name, err)
		}
		if missing := unfilled(columns, table.Pivot); table.Links && len(missing) > 0 {
			return Table{}, fmt.Errorf("%s: a new link has no value for %s: Add it to Pivot, give the column a default, or make the table ReadOnly",
				r.Name, strings.Join(missing, ", "))
		}
		linked = len(columns) == 0 &&
			(table.Pivot == nil || !slices.ContainsFunc(table.Pivot.Form.Fields, func(f Field) bool { return f.Required }))
	}
	table.Creates = !asked.ReadOnly && (len(filled) > 0 || linked) && link.Scope == "" &&
		of.Form != nil && builders[at].createOff(of.Form, !of.Written.Form, filled...) == ""
	for _, column := range of.Columns {
		switch {
		case column.Reach != nil:
		case column.TypeColumn != nil:
			if slices.Contains(filled, column.Field.Name) {
				table.Hidden = append(table.Hidden, column.Name)
			}
		case column.Relation != nil:
			if column.Relation.Related == b.model.Type && slices.Contains(filled, column.Relation.ForeignKey) {
				table.Hidden = append(table.Hidden, column.Name)
			}
		case slices.Contains(filled, column.Field.Name):
			table.Hidden = append(table.Hidden, column.Name)
		}
	}
	if of.Form != nil {
		for _, f := range of.Form.Fields {
			if slices.Contains(filled, f.Column.Name) {
				table.Fixed = append(table.Fixed, f.Name)
				if f.Targets == nil && f.Column.Name == link.Remote && link.Local == b.model.Key.Name {
					table.KeyField = f.Name
				}
			}
		}
	}

	return table, nil
}
