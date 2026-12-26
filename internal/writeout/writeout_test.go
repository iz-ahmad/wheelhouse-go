package writeout_test

import (
	"encoding/json"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iz-ahmad/wheelhouse-go/internal/problems"
	"github.com/iz-ahmad/wheelhouse-go/internal/screens"
	"github.com/iz-ahmad/wheelhouse-go/internal/spec"
	"github.com/iz-ahmad/wheelhouse-go/internal/testapp"
	"github.com/iz-ahmad/wheelhouse-go/internal/writeout"
	"github.com/iz-ahmad/wheelhouse-go/resource"
)

func TestWrittenOutScreensMeanTheSame(t *testing.T) {
	t.Parallel()

	derived := []resource.Resource{
		resource.Of[testapp.User](), resource.Of[testapp.Post](), resource.Of[testapp.Tag](), resource.Of[testapp.Profile](),
		resource.Of[testapp.Comment](), resource.Of[testapp.Category](), resource.Of[testapp.Product](), resource.Of[testapp.Widget](),
		resource.Of[testapp.Gadget](), resource.Of[testapp.Code](), resource.Of[testapp.Part](),
		resource.Of[testapp.Meeting](), resource.Of[testapp.Offer](), resource.Of[testapp.Order](),
		resource.Of[testapp.Shipment](),
	}
	var found problems.List
	built := screens.Build(derived, screens.Options{UserType: reflect.TypeFor[testapp.User](), AllowAll: true}, &found)
	if err := found.Err(); err != nil {
		t.Fatal(err)
	}

	var types, lists, written []string
	imports := map[string]bool{}
	for _, s := range built {
		name := s.Model.Type.Name()
		receiver := "written" + name
		table, form := s.Derived()
		code, err := writeout.Table(receiver, table)
		if err != nil {
			t.Fatal(name, err)
		}
		types = append(types, "type "+receiver+" struct{ resource.Base[testapp."+name+"] }", code)
		imports["column"] = true
		if form != nil {
			code, err := writeout.Form(receiver, *form)
			if err != nil {
				t.Fatal(name, err)
			}
			types = append(types, code)
			imports["field"], imports["layout"] = true, true
		}
		lists = append(lists, "resource.Of[testapp."+name+"](),")
		written = append(written, receiver+"{},")
	}

	src := "package roundtrip_test\n\nimport (\n\"github.com/iz-ahmad/wheelhouse-go/internal/testapp\"\n\"github.com/iz-ahmad/wheelhouse-go/resource\"\n"
	for _, name := range []string{"column", "field", "layout"} {
		if imports[name] {
			src += "\"github.com/iz-ahmad/wheelhouse-go/" + name + "\"\n"
		}
	}
	src += ")\n\n" + strings.Join(types, "\n\n") +
		"\n\nfunc derivedResources() []resource.Resource {\nreturn []resource.Resource{\n" + strings.Join(lists, "\n") + "\n}\n}" +
		"\n\nfunc writtenResources() []resource.Resource {\nreturn []resource.Resource{\n" + strings.Join(written, "\n") + "\n}\n}\n"
	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatal(err, "\n", src)
	}

	dir := t.TempDir()
	stub, err := filepath.Abs("testdata/roundtrip/written_test.go")
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {stub: filepath.Join(dir, "written_test.go")}})
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]byte{"written_test.go": formatted, "overlay.json": overlay} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	//nolint:gosec // The only variable is a file this test just wrote.
	cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", "-v", "-overlay="+filepath.Join(dir, "overlay.json"), "./testdata/roundtrip")
	// Which database serves them changes nothing about what a screen says.
	cmd.Env = append(os.Environ(), "WHEELHOUSE_TEST_DATABASE_URL=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, out, formatted)
	}
	if !strings.Contains(string(out), "compared") {
		t.Errorf("nothing was compared:\n%s", out)
	}
}

// Whatever a spec gains later is either written or refused, never dropped.
func TestTheWriterRefusesWhatItCantSay(t *testing.T) {
	t.Parallel()

	columns := map[string]bool{"Name": true, "Kind": true, "Sortable": true, "Searchable": true, "Since": true, "Currency": true, "Cents": true}
	fields := map[string]bool{"Name": true, "Kind": true, "Required": true, "Max": true, "Currencies": true, "Cents": true}

	set := func(v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			v.SetString("x")
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Pointer:
			v.Set(reflect.New(v.Type().Elem()))
		case reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		case reflect.Map:
			v.Set(reflect.MakeMap(v.Type()))
		case reflect.Func:
			v.Set(reflect.MakeFunc(v.Type(), func([]reflect.Value) []reflect.Value { return []reflect.Value{reflect.ValueOf("")} }))
		case reflect.Interface:
			v.Set(reflect.ValueOf(1))
		default:
			t.Fatalf("a field of kind %s: teach this test to set it", v.Kind())
		}
	}

	for _, f := range reflect.VisibleFields(reflect.TypeFor[spec.Column]()) {
		if columns[f.Name] {
			continue
		}
		c := spec.Column{Name: "title", Kind: spec.Text}
		set(reflect.ValueOf(&c).Elem().FieldByIndex(f.Index))
		if _, err := writeout.Table("Posts", []spec.Column{c}); err == nil || !strings.Contains(err.Error(), f.Name) {
			t.Errorf("column %s: %v", f.Name, err)
		}
	}
	for _, f := range reflect.VisibleFields(reflect.TypeFor[spec.Field]()) {
		if fields[f.Name] {
			continue
		}
		field := spec.Field{Name: "title", Kind: spec.TextField}
		set(reflect.ValueOf(&field).Elem().FieldByIndex(f.Index))
		root := spec.Node{Kind: "stack", Children: []spec.Node{{Kind: "field", Field: &field}}}
		if _, err := writeout.Form("Posts", root); err == nil || !strings.Contains(err.Error(), f.Name) {
			t.Errorf("field %s: %v", f.Name, err)
		}
	}
	for _, root := range []spec.Node{{Kind: "tabs"}, {Kind: "section"}, {Kind: "stack", Title: "x"}} {
		if _, err := writeout.Form("Posts", root); err == nil {
			t.Errorf("%+v was written", root)
		}
	}
}
