package integration

import (
	"encoding/json"
	"strings"
	"testing"

	"axiom/internal/store"
)

func rows[T any](t *testing.T, r reply, key string) []T {
	t.Helper()
	var out []T
	if json.Unmarshal(r.Data[key], &out) != nil || out == nil {
		t.Fatalf("expected array for %s, got %s", key, r.Data[key])
	}
	return out
}

func TestNamesAndMembership(t *testing.T) {
	s := fresh(t)
	for _, c := range []struct{ who, term, ids string }{
		{"C02", "  AARAV ", "ST003 ST011"},
		{"P003", "aarav", "ST003"},
		{"P004", "Sethi", "ST005 ST006"},
		{"P004", "Anaya", "ST006"},
		{"P007", "", "ST008"},
		{"P006", "", "ST008"},
		{"P014", "D'Souza", "ST014"},
		{"ST001", "aarav", ""},
		{"ST013", "", "ST013"},
	} {
		a := args{}
		if c.term != "" {
			a["name"] = c.term
		}
		var ids []string
		for _, st := range rows[store.Student](t, check(t, s, c.who, "list_students", a, ""), "students") {
			ids = append(ids, st.ID)
			if st.Name != strings.TrimSpace(st.Name) {
				t.Error(st)
			}
		}
		if strings.Join(ids, " ") != c.ids {
			t.Error(c, ids)
		}
	}
}

func TestProgressDatesAndContradictions(t *testing.T) {
	s := fresh(t)
	for _, c := range []struct{ id, from, to, logs string }{
		{"ST002", "2026-12-17", "2026-12-17", "L006"},
		{"ST002", "2026-12-17", "", "L006 L057"},
		{"ST006", "2026-12-07", "", "L023"},
		{"ST011", "", "2026-11-09", "L044 L042"},
		{"ST003", "", "", "L010 L009 L011 L012"},
		{"ST001", "", "", "L001 L003 L002 L004"},
		{"ST015", "", "", ""},
		{"ST013", "2027-01-01", "", ""},
	} {
		a := args{"student_id": c.id}
		if c.from != "" {
			a["from"] = c.from
		}
		if c.to != "" {
			a["to"] = c.to
		}
		var ids []string
		for _, e := range rows[store.Entry](t, check(t, s, c.id, "get_progress", a, ""), "entries") {
			if e.Student != c.id || strings.Contains(e.Date, "/") {
				t.Error(e)
			}
			ids = append(ids, e.ID)
		}
		if strings.Join(ids, " ") != c.logs {
			t.Error(c, ids)
		}
	}
	for _, id := range []string{"ST013", "ST002", "ST015", "ST005"} {
		r := check(t, s, id, "get_roadmap", args{"student_id": id}, map[string]string{"ST002": "needs_clarification", "ST015": "not_found"}[id])
		if id == "ST005" && !strings.Contains(string(r.Data["goals"]), "in_progress") {
			t.Error("lost overdue milestone")
		}
	}

}

func TestSessionTimeAndHistory(t *testing.T) {
	s := fresh(t)
	for _, c := range []struct{ id, filter, want string }{
		{"ST002", "past", "S019 S006 S017 S018"},
		{"ST002", "upcoming", "S020"},
		{"ST004", "upcoming", "S028"},
		{"ST004", "", "S025 S026 S027 S009 S028"},
		{"ST012", "past", "S058 S059 S057"},
		{"ST007", "upcoming", "S007 S040"},
		{"ST010", "past", "S049 S050 S051 S008"},
		{"ST013", "upcoming", ""},
		{"ST015", "", "S068"},
		{"ST015", "past", ""},
		{"ST009", "past", "S045 S046 S011 S047"},
	} {
		a := args{"student_id": c.id}
		if c.filter != "" {
			a["status"] = c.filter
		}
		var ids []string
		for _, b := range rows[store.Session](t, check(t, s, c.id, "list_sessions", a, ""), "sessions") {
			ids = append(ids, b.ID)
			if b.ID == "S007" && b.Start.Format("15:04") != "11:30" {
				t.Error(b)
			}
			if b.ID == "S011" && b.Summary != nil {
				t.Error(b)
			}
		}
		if strings.Join(ids, " ") != c.want {
			t.Error(c, ids)
		}
	}
	check(t, s, "P015", "list_sessions", args{"student_id": "ST015", "status": "upcoming"}, "needs_clarification")
}
