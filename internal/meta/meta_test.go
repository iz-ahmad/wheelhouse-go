package meta_test

import (
	"database/sql"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"

	"github.com/iz-ahmad/wheelhouse-go/internal/meta"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func of[T any](t *testing.T) *meta.Model {
	t.Helper()

	m, err := meta.Of(reflect.TypeFor[T]())
	if err != nil {
		t.Fatal(err)
	}

	return m
}

func columnNames(m *meta.Model) []string {
	var names []string
	for _, c := range m.Columns {
		names = append(names, c.Name)
	}

	return names
}

func TestAModelsTableKeyAndColumns(t *testing.T) {
	t.Parallel()

	post := of[testapp.Post](t)

	if post.Table != "posts" || post.Key.Name != "id" || post.Type != reflect.TypeFor[testapp.Post]() {
		t.Errorf("got table %q, key %q, type %s", post.Table, post.Key.Name, post.Type)
	}
	want := []string{"id", "team_id", "author_id", "title", "body", "price_amount", "price_currency"}
	if got := columnNames(post); !slices.Equal(got, want) {
		t.Errorf("got columns %v, want %v", got, want)
	}

	body, ok := post.Column("body")
	if !ok || !body.Nullable || body.Field != "Body" || body.Type != reflect.TypeFor[*string]() {
		t.Errorf("got body %+v", body)
	}
	amount, ok := post.Column("price_amount")
	if !ok || amount.Nullable || amount.Field != "Price.Amount" || amount.Type != reflect.TypeFor[int64]() {
		t.Errorf("got price_amount %+v", amount)
	}
	value := reflect.ValueOf(testapp.Post{Price: testapp.Money{Amount: 995}}).FieldByIndex(amount.Index)
	if value.Int() != 995 {
		t.Errorf("price_amount's index reads %v", value)
	}
	if _, ok := post.Column("internal"); ok {
		t.Error("a db:\"-\" field is a column")
	}
}

func TestAModelsRelationships(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		model                          *meta.Model
		name, field                    string
		kind                           meta.Kind
		related                        reflect.Type
		foreignKey, ownerKey, localKey string
	}{
		{of[testapp.Post](t), "author", "Author", "belongs_to", reflect.TypeFor[testapp.User](), "author_id", "id", ""},
		{of[testapp.Post](t), "comments", "Comments", "has_many", reflect.TypeFor[testapp.Comment](), "post_id", "", "id"},
		{of[testapp.Post](t), "tags", "Tags", "belongs_to_many", reflect.TypeFor[testapp.Tag](), "", "", ""},
		{of[testapp.User](t), "posts", "Posts", "has_many", reflect.TypeFor[testapp.Post](), "author_id", "", "id"},
		{of[testapp.User](t), "profile", "Profile", "has_one", reflect.TypeFor[testapp.Profile](), "user_id", "", "id"},
	} {
		r, ok := tt.model.Relation(tt.name)
		if !ok {
			t.Errorf("%s has no relation %q", tt.model.Type, tt.name)
			continue
		}
		if r.Field != tt.field || r.Kind != tt.kind || r.Related != tt.related ||
			r.ForeignKey != tt.foreignKey || r.OwnerKey != tt.ownerKey || r.LocalKey != tt.localKey {
			t.Errorf("%s.%s: got %+v", tt.model.Type, tt.name, r)
		}
		if got := tt.model.Type.FieldByIndex(r.Index).Name; got != tt.field {
			t.Errorf("%s.%s's index names %q", tt.model.Type, tt.name, got)
		}
	}

	if _, ok := of[testapp.Post](t).Relation("nope"); ok {
		t.Error("found a relation that isn't there")
	}
}

type legacy struct {
	model.Model
	ID int64
}

func (*legacy) TableName() string { return "legacy_posts" }

type counted struct {
	ID         int64
	Posts      []testapp.Post `model:"has_many"`
	PostsCount int            `model:"count"`
	VotesSum   int            `model:"sum=posts.votes"`
}

type tagLink struct {
	testapp.Tag
	Pivot struct{ Position int } `model:"join"`
}

type tagged struct {
	ID   int64
	Tags []tagLink      `model:"belongs_to_many,table=post_tag"`
	Note sql.NullString `db:"note_text"`
	Rank int            `db:",default"`
}

func TestTheFrameworksOtherConventions(t *testing.T) {
	t.Parallel()

	if got := of[legacy](t).Table; got != "legacy_posts" {
		t.Errorf("got table %q, want the model's TableName", got)
	}

	c := of[counted](t)
	if got := columnNames(c); !slices.Equal(got, []string{"id"}) {
		t.Errorf("got columns %v: aggregates aren't columns", got)
	}
	if len(c.Relations) != 1 || c.Relations[0].Name != "posts" || c.Relations[0].ForeignKey != "counted_id" {
		t.Errorf("got relations %+v: aggregates aren't relations", c.Relations)
	}

	tg := of[tagged](t)
	tags, ok := tg.Relation("tags")
	if !ok || tags.Related != reflect.TypeFor[testapp.Tag]() || tags.Options["table"] != "post_tag" {
		t.Errorf("got tags %+v, want the model the join row embeds", tags)
	}
	if note, ok := tg.Column("note_text"); !ok || !note.Nullable || note.Field != "Note" {
		t.Errorf("got note %+v", note)
	}
	if rank, ok := tg.Column("rank"); !ok || !rank.HasDefault || rank.Nullable {
		t.Errorf("got rank %+v", rank)
	}
}

type noKey struct{ Name string }

type badEmbed struct {
	ID    int64
	Price string `db:",embed"`
}

type unknownTag struct {
	ID    int64
	Posts []testapp.Post `model:"has_lots"`
}

type wrongShape struct {
	ID    int64
	Posts testapp.Post `model:"has_many"`
}

func TestABadModelIsAnErrorThatNamesIt(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		typ  reflect.Type
		want []string
	}{
		"nil":          {nil, []string{"struct"}},
		"not a struct": {reflect.TypeFor[int](), []string{"int", "struct"}},
		"a pointer":    {reflect.TypeFor[*testapp.Post](), []string{"testapp.Post", "struct"}},
		"no ID":        {reflect.TypeFor[noKey](), []string{"noKey", "ID"}},
		"bad embed":    {reflect.TypeFor[badEmbed](), []string{"badEmbed", "Price"}},
		"unknown tag":  {reflect.TypeFor[unknownTag](), []string{"unknownTag", "Posts", "has_lots"}},
		"wrong shape":  {reflect.TypeFor[wrongShape](), []string{"wrongShape", "Posts", "slice"}},
		"a join row":   {reflect.TypeFor[tagLink](), []string{"tagLink", "join row"}},
	} {
		m, err := meta.Of(tt.typ)
		if err == nil {
			t.Errorf("%s: got %+v, want an error", name, m)
			continue
		}
		for _, want := range tt.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q doesn't mention %q", name, err, want)
			}
		}
	}
}

type (
	binned struct {
		model.Model
		ID        int64
		DeletedAt *time.Time
	}
	binnedNull struct {
		model.Model
		ID        int64
		DeletedAt sql.NullTime
	}
	alwaysDated struct {
		model.Model
		ID        int64
		DeletedAt time.Time
	}
	dated struct {
		model.Model
		ID        int64
		DeletedAt *string
	}
	elsewise struct {
		model.Model
		ID         int64
		ArchivedAt *time.Time
	}
)

func TestOnlyANullableTimeCalledDeletedAtSaysARecordIsInTheTrash(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		model *meta.Model
		want  bool
	}{
		"a pointer":      {of[binned](t), true},
		"a sql.NullTime": {of[binnedNull](t), true},
		"never empty":    {of[alwaysDated](t), false},
		"not a time":     {of[dated](t), false},
		"another name":   {of[elsewise](t), false},
	} {
		c, ok := tt.model.DeletedAt()
		if ok != tt.want || ok && c.Name != "deleted_at" {
			t.Errorf("%s: got %q, %t, want %t", name, c.Name, ok, tt.want)
		}
	}
}
