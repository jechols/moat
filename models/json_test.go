package models

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"
)

// readJSONSection returns one top-level section of a JSON test file, such as
// "person" from the full record sample.
func readJSONSection(t *testing.T, file string, path ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("Failed to read test file: %v", err)
	}
	for _, key := range path {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			t.Fatalf("Failed to read %q from %s: %v", key, file, err)
		}
		data = obj[key]
	}
	return data
}

func TestPersonJSONRoundTrip(t *testing.T) {
	original := readJSONSection(t, "testdata/record-full.json", "person")

	var p Person
	if err := json.Unmarshal(original, &p); err != nil {
		t.Fatalf("Failed to unmarshal person JSON: %v", err)
	}
	generated, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("Failed to marshal person JSON: %v", err)
	}
	if err := assertJSONEqual(original, generated); err != nil {
		t.Errorf("JSON round-trip verification failed: %v\nGenerated JSON:\n%s", err, generated)
	}
}

func TestDateJSON(t *testing.T) {
	tests := []struct {
		xml  Date
		json string
	}{
		{"2016-04-14T20:56:22.279Z", `{"value":1460667382279}`},
		{"2017-01-18T15:06:05.147-06:00\n\t\t", `{"value":1484773565147}`},
		{"2001-12-31T12:00:00", `{"value":1009800000000}`},
	}
	for _, tt := range tests {
		got, err := json.Marshal(tt.xml)
		if err != nil || string(got) != tt.json {
			t.Errorf("Marshal(%q) = %s, %v; want %s", tt.xml, got, err, tt.json)
		}
		var back Date
		if err := json.Unmarshal([]byte(tt.json), &back); err != nil {
			t.Fatalf("Unmarshal(%s): %v", tt.json, err)
		}
		want, _ := tt.xml.Time()
		if gotTime, err := back.Time(); err != nil || !gotTime.Equal(want) {
			t.Errorf("Unmarshal(%s) = %q, want the same instant as %q", tt.json, back, tt.xml)
		}
	}
	if _, err := json.Marshal(Date("yesterday")); err == nil {
		t.Error("Expected an error marshaling an unparseable date")
	}
}

// assertJSONEqual compares two JSON documents after normalizeJSON, and
// reports the first path where they differ.
func assertJSONEqual(want, got []byte, ignoreKeys ...string) error {
	decode := func(b []byte) (any, error) {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		var v any
		err := d.Decode(&v)
		return v, err
	}
	w, err := decode(want)
	if err != nil {
		return fmt.Errorf("decoding expected JSON: %w", err)
	}
	g, err := decode(got)
	if err != nil {
		return fmt.Errorf("decoding generated JSON: %w", err)
	}
	ignore := map[string]bool{}
	for _, k := range ignoreKeys {
		ignore[k] = true
	}
	return diffJSON("$", normalizeJSON(w, ignore), normalizeJSON(g, ignore))
}

// normalizeJSON drops what doesn't change a document's meaning to a client:
// nulls, empty lists and objects (ORCID writes these where Go omits fields),
// and ORCID's JSON-only objects marked "transient": true. It also drops any
// object key in ignore.
func normalizeJSON(v any, ignore map[string]bool) any {
	switch v := v.(type) {
	case map[string]any:
		if v["transient"] == true {
			return nil
		}
		out := map[string]any{}
		for k, val := range v {
			if ignore[k] {
				continue
			}
			if n := normalizeJSON(val, ignore); n != nil {
				out[k] = n
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		var out []any
		for _, val := range v {
			if n := normalizeJSON(val, ignore); n != nil {
				out = append(out, n)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		return v
	}
}

func diffJSON(path string, want, got any) error {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: want an object, got %v", path, got)
		}
		keys := map[string]bool{}
		for k := range w {
			keys[k] = true
		}
		for k := range g {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if err := diffJSON(path+"."+k, w[k], g[k]); err != nil {
				return err
			}
		}
		return nil
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return fmt.Errorf("%s: want %d items, got %v", path, len(w), got)
		}
		for i := range w {
			if err := diffJSON(fmt.Sprintf("%s[%d]", path, i), w[i], g[i]); err != nil {
				return err
			}
		}
		return nil
	default:
		if !reflect.DeepEqual(want, got) {
			return fmt.Errorf("%s: want %v, got %v", path, want, got)
		}
		return nil
	}
}
