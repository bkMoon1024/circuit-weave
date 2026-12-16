package weave

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPackageSchemaCoversSerializedTypes(t *testing.T) {
	b, e := os.ReadFile("schema/package-v1.json")
	if e != nil {
		t.Fatal(e)
	}
	var schema struct {
		Definitions map[string]struct {
			Properties map[string]any `json:"properties"`
			Additional bool           `json:"additionalProperties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []any{Package{}, Part{}, Point{}, Mark{}, Pin{}, UnitPosition{}} {
		typ := reflect.TypeOf(entry)
		d, ok := schema.Definitions[typ.Name()]
		if !ok || d.Additional {
			t.Fatal("undefined or open", typ.Name())
		}
		if len(d.Properties) != typ.NumField() {
			t.Fatal("schema field count", typ.Name())
		}
		for i := 0; i < typ.NumField(); i++ {
			name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
			if _, ok := d.Properties[name]; !ok {
				t.Fatal("not in schema", typ.Name(), name)
			}
		}
	}
}

func TestPackageIsAPortableDefinition(t *testing.T) {
	for _, f := range Library() {
		pkg, e := Pack(Make(f.Kind, "X1", Point{10, 10}), "original drawing", "Apache-2.0")
		if e != nil {
			t.Fatal(f.Kind, e)
		}
		if _, e = pkg.Instantiate("X2", Point{3, 4}); e != nil {
			t.Fatal(e)
		}
		pkg.Part.ID = "X1"
		if _, e = pkg.Instantiate("X2", Point{3, 4}); e == nil {
			t.Fatal("instance accepted as definition")
		}
		pkg.Part.ID = ""
		pkg.License = "  "
		if _, e = pkg.Instantiate("X2", Point{3, 4}); e == nil {
			t.Fatal("blank license")
		}
	}
}
