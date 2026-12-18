package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// fieldType walks path through the JSON tags of t; ok is false when a step
// names no field, or "[]" follows a field that is not a list.
func fieldType(t reflect.Type, path string) (reflect.Type, bool) {
	for _, seg := range strings.Split(path, ".") {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		name, each := strings.CutSuffix(seg, "[]")
		found := false
		for i := 0; i < t.NumField(); i++ {
			if strings.Split(t.Field(i).Tag.Get("json"), ",")[0] == name {
				t, found = t.Field(i).Type, true
				break
			}
		}
		if !found {
			return nil, false
		}
		if each {
			if t.Kind() != reflect.Slice {
				return nil, false
			}
			t = t.Elem()
		}
	}
	return t, true
}

func TestPartsReadBy_NamesOnlyRealFieldsOfEarlierParts(t *testing.T) {
	raw := validParts()
	for reader, reads := range partsReadBy {
		for earlier, fields := range reads {
			if UnitNumber(earlier) == 0 || UnitNumber(earlier) >= UnitNumber(reader) {
				t.Errorf("%s reads %s, which is not an earlier part", reader, earlier)
				continue
			}
			v, _, err := DecodePart(earlier, json.RawMessage(raw[earlier]))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range fields {
				if _, ok := fieldType(reflect.TypeOf(v), f); !ok {
					t.Errorf("%s reads %s.%s, which the part does not have", reader, earlier, f)
				}
			}
		}
	}
	if _, ok := PartsReadBy(UnitRepresentationRules); ok {
		t.Error("parts 1-4 read the earlier parts whole")
	}
}

func TestProjectFields_KeepsOnlyTheNamedFieldsNestedAndInEveryListItem(t *testing.T) {
	content := json.RawMessage(`{"characters":{"approach":"a","allowed_variations":["v"],"items":[{"term":"ong","draw":"đen","facts":["F01"]},{"term":"kiến","draw":"đỏ","facts":[]}]},"objects":[],"examples":["dài <b> & dài"],"tone":["ấm"]}`)
	got, err := ProjectFields(content, []string{"characters.approach", "characters.items[].term", "characters.items[].facts", "tone", "missing.field"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"characters":{"approach":"a","items":[{"facts":["F01"],"term":"ong"},{"facts":[],"term":"kiến"}]},"tone":["ấm"]}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	whole, _ := ProjectFields(content, []string{"examples"})
	if string(whole) != `{"examples":["dài <b> & dài"]}` {
		t.Errorf("a picked field keeps its text as written: %s", whole)
	}
	if _, err := ProjectFields(json.RawMessage(`{`), []string{"a"}); err == nil {
		t.Error("an unreadable part is an error")
	}
}
