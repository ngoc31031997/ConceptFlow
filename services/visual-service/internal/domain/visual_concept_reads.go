package domain

import (
	"bytes"
	"encoding/json"
	"strings"
)

// partsReadBy names, for each part that does not read the earlier parts whole,
// the fields of every earlier part its prompt carries. A part that is not
// listed, or an earlier part missing from its list, is not sent. Parts 1-4
// shape the look as a whole and read the earlier parts whole; parts 5-8 each
// need only the rules that touch their own subject, and sending every part in
// full made their prompts several times longer than the subject needs.
//
// A field is a path into the part's JSON: "a" is a top-level field, "a.b" the
// field b of the object a, and "a[].b" the field b of every item of the array a.
var partsReadBy = map[string]map[string][]string{
	UnitTypography: {
		UnitCreativeDirection: {"style_name", "tone", "description"},
		UnitColorSystem:       {"background", "palette", "contrast"},
		UnitVisualLanguage:    {"layout_rules", "composition_rules"},
	},
	UnitMotionLanguage: {
		UnitCreativeDirection:   {"style_name", "tone", "feeling", "abstraction_level"},
		UnitVisualLanguage:      {"depth_rules", "composition_rules"},
		UnitRepresentationRules: {"characters.approach", "characters.allowed_variations"},
		UnitTypography:          {"labels"},
	},
	UnitDoNotUse: {
		UnitCreativeDirection: {"style_name", "principles"},
		UnitColorSystem:       {"palette", "contrast"},
		UnitVisualLanguage:    {"shape_rules", "line_rules", "lighting_rules", "surface_rules"},
		UnitRepresentationRules: {
			"characters.items[].term", "characters.items[].must_not_imply", "characters.items[].facts",
			"objects[].term", "objects[].must_not_imply", "objects[].facts",
			"invisible[].term", "invisible[].must_not_imply", "invisible[].facts",
			"scientific_concepts[].term", "scientific_concepts[].must_not_imply", "scientific_concepts[].facts",
		},
		UnitMotionLanguage: {"avoid"},
	},
	UnitFeasibility: {
		UnitCreativeDirection: {"style_name", "abstraction_level", "description"},
		UnitVisualLanguage:    {"lighting_rules", "depth_rules", "surface_rules"},
		UnitRepresentationRules: {
			"characters.approach", "characters.allowed_variations", "characters.items[].term", "characters.items[].draw",
			"objects[].term", "invisible[].term", "scientific_concepts[].term",
		},
		UnitTypography:     {"font", "labels", "formulas"},
		UnitMotionLanguage: {"principles", "preferred_transitions", "character_motion"},
	},
}

// PartsReadBy returns, for part key, the fields of each earlier part its
// prompt carries, keyed by the earlier part; ok is false when key reads the
// earlier parts whole.
func PartsReadBy(key string) (fields map[string][]string, ok bool) {
	fields, ok = partsReadBy[key]
	return fields, ok
}

// ProjectFields returns content with only the given fields kept (paths as
// partsReadBy describes them). A field the content does not have is left out.
func ProjectFields(content json.RawMessage, fields []string) (json.RawMessage, error) {
	var v any
	if err := json.Unmarshal(content, &v); err != nil {
		return nil, err
	}
	paths := make([][]string, len(fields))
	for i, f := range fields {
		paths[i] = strings.Split(f, ".")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(project(v, paths)); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

// project keeps the paths of v. An empty path keeps v whole; a value that is
// not an object is kept whole, as no field below it can be picked.
func project(v any, paths [][]string) any {
	obj, isObject := v.(map[string]any)
	if !isObject {
		return v
	}
	for _, p := range paths {
		if len(p) == 0 {
			return v
		}
	}
	rests := map[string][][]string{}
	var segments []string
	for _, p := range paths {
		if _, seen := rests[p[0]]; !seen {
			segments = append(segments, p[0])
		}
		rests[p[0]] = append(rests[p[0]], p[1:])
	}
	out := map[string]any{}
	for _, seg := range segments {
		name, each := strings.CutSuffix(seg, "[]")
		val, ok := obj[name]
		if !ok {
			continue
		}
		items, isArray := val.([]any)
		if !each || !isArray {
			out[name] = project(val, rests[seg])
			continue
		}
		picked := make([]any, len(items))
		for i, it := range items {
			picked[i] = project(it, rests[seg])
		}
		out[name] = picked
	}
	return out
}
