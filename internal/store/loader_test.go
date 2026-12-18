package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSourceConsistency(t *testing.T) {
	dir := t.TempDir()
	paths, err := filepath.Glob("../../data/*.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(p)), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := Load(dir)
	if err != nil || len(data.Original) != 68 {
		t.Fatal("identical duplicates should collapse", err)
	}
	for _, name := range []string{"parents", "coaches", "sessions"} {
		path := filepath.Join(dir, name+".json")
		raw, err := os.ReadFile(path)
		var records []map[string]any
		if err != nil || json.Unmarshal(raw, &records) != nil {
			t.Fatal(name)
		}
		if name == "sessions" {
			records[0]["duration_min"] = 30
			records = append(records, map[string]any{"session_id": "S001", "student_id": "ST001", "mentor_id": "M01", "duration_min": 45, "start": "2026-12-22T18:00:00+05:30"})
		} else {
			records[0]["student_ids"] = []string{"ST003"}
		}
		changed, err := json.Marshal(records)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, changed, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "conflicting session") {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../data/sessions.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sessions.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	data, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, who := range []Identity{{"P001", "parent"}, {"C01", "coach"}} {
		if slices.Contains(data.Scope[who], "ST001") || slices.Contains(data.Scope[who], "ST003") {
			t.Fatal("one-sided relationship granted", who)
		}
	}
}
