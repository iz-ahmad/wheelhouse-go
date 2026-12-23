package forms_test

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/lang"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/iz-ahmad/wheelhouse-go/internal/forms"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
)

func rules(all ...validation.Rule) func(*web.Request) []validation.Rule {
	return func(*web.Request) []validation.Rule { return all }
}

func postForm(t testing.TB) *forms.Form {
	t.Helper()

	form, err := forms.New(
		forms.Field{Name: "title", Label: "Title", Type: reflect.TypeFor[string](), Rules: func(r *web.Request) []validation.Rule {
			return []validation.Rule{
				rule.Required, rule.Max(5),
				rule.Unique("posts", "title").Where("team_id", cmp.Or(r.Header.Get("X-Team"), "1")),
			}
		}},
		forms.Field{Name: "age", Label: "Age", Type: reflect.TypeFor[int](), Rules: rules(rule.Min(18))},
		forms.Field{Name: "note", Label: "Note", Type: reflect.TypeFor[*string]()},
	)
	if err != nil {
		t.Fatal(err)
	}

	return form
}

// serve runs an application whose one route validates with form, and counts
// the times the handler got past validation.
func serve(t *testing.T, form *forms.Form) (*laraveltest.Client, *atomic.Int64) {
	t.Helper()

	writes := &atomic.Int64{}
	client := testapp.New(t, nil, laraveltest.OptionFunc(func(_ testing.TB, options *laravel.Options) {
		options.Translations = fstest.MapFS{"es.json": {Data: []byte(`{
			"The :attribute field must not be greater than :max characters.": "El campo :attribute no debe superar los :max caracteres.",
			"Title": "Título"
		}`)}}
		options.Routes.Bare = func(route *routing.Router, _ *config.Config) {
			route.Precognitive().JSON().Post("/form", func(r *web.Request) *web.Response {
				if locale := r.Header.Get("X-Locale"); locale != "" {
					r = r.WithContext(lang.WithLocale(r, locale))
				}
				values, err := form.Validate(r, strings.Split(r.Header.Get("X-Hidden"), ",")...)
				if err != nil {
					return web.Fail(err)
				}
				writes.Add(1)

				return web.JSON(values)
			})
		}
	}))

	return client, writes
}

type body = map[string]any

func send(client *laraveltest.Client, input body, headers ...string) *webtest.Response {
	for i := 0; i+1 < len(headers); i += 2 {
		client = client.WithHeader(headers[i], headers[i+1])
	}

	return client.PostJSON("/form", input)
}

func TestRulesAnswerWithTheFrameworksErrors(t *testing.T) {
	t.Parallel()

	client, writes := serve(t, postForm(t))

	send(client, body{"title": "much too long", "age": 17}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.title.0", "The Title field must not be greater than 5 characters.").
		AssertJSONPath("errors.age.0", "The Age field must be at least 18.")

	if n := writes.Load(); n != 0 {
		t.Fatalf("the handler wrote %d times", n)
	}
}

func TestOnlyTheFormsFieldsComeBack(t *testing.T) {
	t.Parallel()

	client, _ := serve(t, postForm(t))

	res := send(client, body{"title": "Hello", "age": 30, "note": "hi", "is_admin": 1})

	res.AssertOK()
	var got body
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatal(err)
	}
	if want := (body{"age": 30.0, "note": "hi", "title": "Hello"}); !maps.Equal(got, want) {
		t.Fatalf("got %s", res.Body)
	}
}

func TestARuleCanDependOnTheRequest(t *testing.T) {
	t.Parallel()

	client, _ := serve(t, postForm(t))
	author := testapp.User{Name: "Ana", Email: "ana@example.com"}
	if err := model.Create(client.Context(), &author); err != nil {
		t.Fatal(err)
	}
	post := testapp.Post{TeamID: 2, AuthorID: author.ID, Title: "taken"}
	if err := model.Create(client.Context(), &post); err != nil {
		t.Fatal(err)
	}

	send(client, body{"title": "taken"}, "X-Team", "2").
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.title.0", "The Title has already been taken.")
	send(client, body{"title": "taken"}, "X-Team", "1").AssertOK()
}

func TestAHiddenFieldIsNeitherCheckedNorReturned(t *testing.T) {
	t.Parallel()

	client, _ := serve(t, postForm(t))

	res := send(client, body{"title": "Hello", "age": "bad"}, "X-Hidden", "age")
	res.AssertOK()
	if strings.Contains(res.Body, "age") {
		t.Fatalf("got %s", res.Body)
	}

	send(client, body{"title": "Hello", "age": "bad"}).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertSee(`"age"`)

	// The required title is hidden too, so nothing asks for it.
	send(client, body{"age": 30}, "X-Hidden", "title").AssertOK()
	send(client, body{}, "X-Hidden", "title,age,note").AssertOK()

	// An object or a list in a scalar's place is refused even when hidden:
	// nothing is stored either way.
	for _, value := range []any{[]any{1}, body{"a": 1}} {
		send(client, body{"title": "Hello", "age": value}, "X-Hidden", "age").AssertStatus(http.StatusUnprocessableEntity)
	}
}

func TestLiveValidationChecksWithoutWriting(t *testing.T) {
	t.Parallel()

	client, writes := serve(t, postForm(t))
	live := []string{"Precognition", "true", "Precognition-Validate-Only", "title"}

	send(client, body{"title": "much too long"}, live...).
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.title.0", "The Title field must not be greater than 5 characters.")
	send(client, body{"title": "Hello", "age": 1}, live...).AssertStatus(http.StatusNoContent)

	if n := writes.Load(); n != 0 {
		t.Fatalf("the handler wrote %d times", n)
	}
}

func TestMessagesAreTranslated(t *testing.T) {
	t.Parallel()

	client, _ := serve(t, postForm(t))

	send(client, body{"title": "much too long"}, "X-Locale", "es").
		AssertStatus(http.StatusUnprocessableEntity).
		AssertJSONPath("errors.title.0", "El campo Título no debe superar los 5 caracteres.")
}

// Go never frees a type made at run time, so a form must not make one for each
// set of hidden fields.
func TestAFormKeepsOneStructType(t *testing.T) {
	t.Parallel()

	form := postForm(t)
	client, _ := serve(t, form)
	typ := forms.StructType(form)
	names := []string{"title", "age", "note"}

	for i := range 1000 {
		var hidden []string
		for bit, name := range names {
			if i>>bit&1 == 1 {
				hidden = append(hidden, name)
			}
		}

		res := send(client, body{"title": "Hello", "age": 30}, "X-Hidden", strings.Join(hidden, ","))
		res.AssertOK()
		for _, name := range names {
			if got := strings.Contains(res.Body, `"`+name+`"`); got == strings.Contains(strings.Join(hidden, ","), name) {
				t.Fatalf("hidden %v: got %s", hidden, res.Body)
			}
		}
	}

	if forms.StructType(form) != typ {
		t.Fatal("the form made another type")
	}
}

func TestNewRefusesAFormItCantValidate(t *testing.T) {
	t.Parallel()

	text := reflect.TypeFor[string]()

	for name, test := range map[string]struct {
		fields []forms.Field
		want   string
	}{
		"a repeated name": {[]forms.Field{{Name: "title", Type: text}, {Name: "title", Type: text}}, "two fields are named \"title\""},
		"a dotted name":   {[]forms.Field{{Name: "a.b", Type: text}}, "\"a.b\""},
		"a capital":       {[]forms.Field{{Name: "Title", Type: text}}, "\"Title\""},
		"no name":         {[]forms.Field{{Type: text}}, "\"\""},
		"no type":         {[]forms.Field{{Name: "title"}}, "has no type"},
	} {
		form, err := forms.New(test.fields...)
		if err == nil || form != nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got %v, %v", name, form, err)
		}
	}
}

type line struct {
	Label string    `json:"label"`
	Count int       `json:"count"`
	Due   time.Time `json:"due"`
}

// A field nobody can see must not block saving, whatever it holds.
func TestAHiddenListOrMapDoesNotBlockSaving(t *testing.T) {
	t.Parallel()

	form, err := forms.New(
		forms.Field{Name: "title", Label: "Title", Type: reflect.TypeFor[string](), Rules: rules(rule.Required)},
		forms.Field{Name: "tags", Label: "Tags", Type: reflect.TypeFor[[]int64]()},
		forms.Field{Name: "names", Label: "Names", Type: reflect.TypeFor[[]string]()},
		forms.Field{Name: "meta", Label: "Meta", Type: reflect.TypeFor[map[string]string]()},
		forms.Field{Name: "flags", Label: "Flags", Type: reflect.TypeFor[*[]bool]()},
		forms.Field{Name: "lines", Label: "Lines", Type: reflect.TypeFor[[]line]()},
		forms.Field{Name: "grid", Label: "Grid", Type: reflect.TypeFor[map[string][]float64]()},
	)
	if err != nil {
		t.Fatal(err)
	}
	client, _ := serve(t, form)
	hidden := "tags,names,meta,flags,lines,grid"

	for name, input := range map[string]body{
		"valid data": {
			"tags": []any{1, 2}, "names": []any{"a"}, "meta": body{"a": "b"}, "flags": []any{true},
			"lines": []any{body{"label": "x", "count": 2, "due": "2026-12-23T10:00:00Z"}}, "grid": body{"a": []any{1.5}},
		},
		"junk": {
			"tags": []any{"bad"}, "names": []any{1}, "meta": body{"a": 1}, "flags": []any{"no"},
			"lines": []any{body{"count": "many", "due": "soon", "other": 1}}, "grid": body{"a": []any{"x"}},
		},
	} {
		input["title"] = "Hello"
		res := send(client, input, "X-Hidden", hidden)
		if res.Status != http.StatusOK || res.Body == "" || strings.Contains(res.Body, "tags") {
			t.Errorf("%s: got %d %s", name, res.Status, res.Body)
		}
	}

	// A list or object where one value belongs is refused, as for any hidden
	// field: nothing is stored either way.
	send(client, body{"title": "Hello", "meta": body{"a": []any{1}}}, "X-Hidden", hidden).AssertStatus(http.StatusUnprocessableEntity)

	encoded := url.Values{"title": {"Hello"}, "tags[]": {"1", "2"}, "meta[a]": {"b"}, "lines[0][count]": {"many"}}
	client.WithHeader("X-Hidden", hidden).Post("/form", encoded).AssertOK()
}
