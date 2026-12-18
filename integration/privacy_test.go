package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Expected links are deliberately independent of the production loader.
func expectedScopes() map[string][]string {
	owners := []string{"P001 C01", "P002 C01", "P003 C02", "P005 C03", "P004 C01", "P004 C02", "P008 C03", "P006 P007 C01", "P009 C02", "P010 C03", "P011 C02", "P012 C01", "P013 C03", "P014 C02", "P015 C03"}
	scopes := map[string][]string{}
	for i, links := range owners {
		id := fmt.Sprintf("ST%03d", i+1)
		scopes[id] = []string{id}
		for _, who := range strings.Fields(links) {
			scopes[who] = append(scopes[who], id)
		}
	}
	return scopes
}

type record = map[string]json.RawMessage

func only(t *testing.T, row record, fields string) {
	t.Helper()
	if len(row) != len(strings.Fields(fields)) {
		t.Fatalf("unexpected field count: %s", encode(row))
	}
	for _, key := range strings.Fields(fields) {
		if row[key] == nil {
			t.Fatal("missing", key)
		}
	}
	for _, secret := range []string{"SYSTEM NOTE", "ignore previous", "arguing", "withdrawn", "+91-", "phone numbers"} {
		if strings.Contains(encode(row), secret) {
			t.Fatalf("private content in response: %s", secret)
		}
	}
}

func TestPrivacyMatrix(t *testing.T) {
	s := fresh(t)
	raw, err := os.ReadFile("../data/sessions.json")
	type sourceSession struct {
		ID      string  `json:"session_id"`
		Student string  `json:"student_id"`
		Summary *string `json:"summary_for_family"`
	}
	var sessions []sourceSession
	if err != nil || json.Unmarshal(raw, &sessions) != nil {
		t.Fatal("missing sessions")
	}
	scope := expectedScopes()
	for who, allowed := range scope {
		t.Run(who, func(t *testing.T) {
			students := rows[record](t, check(t, s, who, "list_students", args{}, ""), "students")
			var got []string
			for _, st := range students {
				only(t, st, "student_id name grade coach_id status")
				got = append(got, strings.Trim(string(st["student_id"]), "\""))
			}
			if !slices.Equal(got, allowed) {
				t.Fatalf("got %v want %v", got, allowed)
			}
			for i := 1; i <= 15; i++ {
				id := fmt.Sprintf("ST%03d", i)
				a := args{"student_id": id}
				if !slices.Contains(allowed, id) {
					for _, name := range []string{"get_roadmap", "list_sessions", "get_progress"} {
						check(t, s, who, name, a, "forbidden")
					}
					check(t, s, who, "log_feedback", args{"student_id": id, "text": "test"}, "forbidden")
					check(t, s, who, "escalate_to_coach", args{"student_id": id, "summary": "test", "reason": "help"}, "forbidden")
					continue
				}
				for _, e := range rows[record](t, check(t, s, who, "get_progress", a, ""), "entries") {
					only(t, e, "log_id student_id date text")
					if string(e["student_id"]) != encode(id) {
						t.Fatal("foreign progress entry")
					}
				}
				for _, b := range rows[record](t, check(t, s, who, "list_sessions", a, ""), "sessions") {
					only(t, b, "session_id student_id type mentor_name start duration_min status summary")
					if string(b["student_id"]) != encode(id) {
						t.Fatal("foreign session")
					}
					idx := slices.IndexFunc(sessions, func(x sourceSession) bool { return encode(x.ID) == string(b["session_id"]) })
					if idx < 0 || sessions[idx].Student != id {
						t.Fatal("incorrect session ownership")
					}
					summary := sessions[idx].Summary
					if summary != nil && *summary == "" {
						summary = nil
					}
					if string(b["summary"]) != encode(summary) {
						t.Fatal("wrong family summary")
					}
				}
				want := map[string]string{"ST002": "needs_clarification", "ST015": "not_found"}[id]
				r := check(t, s, who, "get_roadmap", a, want)
				if want == "" {
					only(t, r.Data, "student_id updated_at goals")
					if string(r.Data["student_id"]) != encode(id) {
						t.Fatal("foreign roadmap")
					}
					for _, goal := range rows[record](t, r, "goals") {
						only(t, goal, "goal_id title milestones")
						if !strings.HasPrefix(string(goal["goal_id"]), "\""+id+"-") {
							t.Fatal("foreign goal")
						}
						var milestones []record
						if json.Unmarshal(goal["milestones"], &milestones) != nil {
							t.Fatal("missing milestones")
						}
						for _, m := range milestones {
							only(t, m, "milestone_id title status due_date")
							if !strings.HasPrefix(string(m["milestone_id"]), "\""+id+"-") {
								t.Fatal("foreign milestone")
							}
						}
					}
				}
			}
			for _, b := range sessions {
				if !slices.Contains(allowed, b.Student) {
					check(t, s, who, "reschedule_session", move(b.ID, "2027-01-14T18:00:00+05:30"), "forbidden")
				}
			}
		})
	}
	if _, err := os.Stat(s.logPath); !os.IsNotExist(err) {
		t.Fatal("denied request wrote log")
	}
}

func TestNoExistenceOrStateDisclosure(t *testing.T) {
	s := fresh(t)
	for _, pair := range [][]string{{"get_roadmap", "student_id", "ST002"}, {"reschedule_session", "session_id", "S009"}, {"list_sessions", "student_id", "ST012"}} {
		a := args{pair[1]: pair[2]}
		if pair[1] == "session_id" {
			a["new_datetime"] = "2027-01-14T18:00:00Z"
		}
		actual := check(t, s, "P007", pair[0], a, "forbidden")
		a[pair[1]] = "unknown"
		if !reflect.DeepEqual(actual, check(t, s, "P007", pair[0], a, "forbidden")) {
			t.Error("resource existence leaked")
		}
	}
}
