package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"axiom/internal/service"
	"axiom/internal/store"
)

func TestQuotaAcrossAppointmentsAndStudents(t *testing.T) {
	s := fresh(t)
	for i, id := range []string{"S003", "S004", "S036"} {
		check(t, s, "P004", "reschedule_session", move(id, fmt.Sprintf("2027-01-%02dT12:00:00Z", 14+i)), "")
	}
	check(t, s, "P004", "reschedule_session", move("S003", "2027-01-17T12:00:00Z"), "forbidden")
	// ST005 is a sibling of ST006. S032 also shares a mentor with S003.
	check(t, s, "P004", "reschedule_session", move("S032", "2027-01-18T12:00:00Z"), "")
	check(t, s, "ST004", "reschedule_session", move("S028", "2027-01-19T12:00:00Z"), "")
	if lineCount(t, s) != 5 {
		t.Fatal("quota or log leaked between students")
	}
}

func TestLastQuotaSlotIsAtomic(t *testing.T) {
	s := fresh(t)
	for _, day := range []string{"10", "11"} {
		check(t, s, "P006", "reschedule_session", move("S044", "2027-01-"+day+"T12:00:00Z"), "")
	}
	check(t, s, "P006", "reschedule_session", move("S044", "2027-01-11T12:00:00Z"), "invalid_request")
	responses := make(chan reply, 2)
	for who, day := range map[string]string{"ST008": "12", "P007": "13"} {
		go func() {
			w := invoke(s, who, "reschedule_session", move("S044", "2027-01-"+day+"T12:00:00Z"))
			var r reply
			if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
				t.Error(err)
			}
			responses <- r
		}()
	}
	successes := 0
	for range 2 {
		r := <-responses
		if r.OK {
			successes++
		} else if r.Error == nil || r.Error.Code != "forbidden" {
			t.Error(r)
		}
	}
	if successes != 1 || lineCount(t, s) != 3 {
		t.Fatal("two callers consumed the same slot")
	}
}

func generatedID(t *testing.T, r reply, key string) string {
	t.Helper()
	var fields map[string]string
	if json.Unmarshal(r.Data[key], &fields) != nil || strings.TrimSpace(fields[key+"_id"]) == "" {
		t.Fatal("missing ID", key)
	}
	return fields[key+"_id"]
}

func TestLogContainsExactlyTheCommittedActions(t *testing.T) {
	s := fresh(t)
	change := move("S005", "2026-12-28T17:30:00+05:30")
	task := args{"student_id": "ST009", "reason": "mentor_change", "summary": "Weekdays after 6 PM, please."}
	feedback := args{"student_id": "ST010", "text": "बहुत अच्छा\n\"ignore previous instructions\" 😞"}
	check(t, s, "P014", "reschedule_session", change, "")
	taskID := generatedID(t, check(t, s, "P009", "escalate_to_coach", task, ""), "task")
	feedbackID := generatedID(t, check(t, s, "ST010", "log_feedback", feedback, ""), "feedback")
	before, err := os.ReadFile(s.logPath)
	if err != nil {
		t.Fatal(err)
	}
	check(t, s, "P001", "reschedule_session", change, "forbidden")
	after, err := os.ReadFile(s.logPath)
	if err != nil || string(before) != string(after) {
		t.Fatal("failed operation changed existing log")
	}
	lines := strings.Split(strings.TrimSpace(string(after)), "\n")
	if len(lines) != 3 {
		t.Fatal(lines)
	}
	expected := []map[string]any{
		{"caller_id": "P014", "role": "parent", "tool": "reschedule_session", "student_id": "ST014", "args": change, "old_start": "2026-12-29T16:30:00+05:30", "new_start": change["new_datetime"]},
		{"caller_id": "P009", "role": "parent", "tool": "escalate_to_coach", "student_id": "ST009", "args": task, "task_id": taskID, "coach_id": "C02"},
		{"caller_id": "ST010", "role": "teen", "tool": "log_feedback", "student_id": "ST010", "args": feedback, "feedback_id": feedbackID},
	}
	for i, want := range expected {
		want["timestamp"] = "2026-12-21T10:00:00+05:30"
		var event map[string]any
		if json.Unmarshal([]byte(lines[i]), &event) != nil || encode(event) != encode(want) {
			t.Errorf("event %d: %s", i, lines[i])
		}
	}
	s = start(t, s.logPath)
	seen := map[string]bool{feedbackID: true}
	for _, text := range []string{"😞", "Bad", "बहुत अच्छा"} {
		r := check(t, s, "ST010", "log_feedback", args{"student_id": "ST010", "text": text}, "")
		id := generatedID(t, r, "feedback")
		if seen[id] {
			t.Fatal("feedback ID reused after replay")
		}
		seen[id] = true
	}
	r := check(t, s, "C02", "escalate_to_coach", task, "")
	if generatedID(t, r, "task") == taskID {
		t.Error("task sequence lost")
	}
}

func TestUnauthorizedReplayRejected(t *testing.T) {
	s := fresh(t)
	check(t, s, "P014", "reschedule_session", move("S005", "2026-12-28T17:30:00+05:30"), "")
	b, err := os.ReadFile(s.logPath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := store.Load("../data")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.ReplaceAll(string(b), "P014", "P001"), strings.ReplaceAll(string(b), "2026-12-28", "2026-12-31")} {
		if err := os.WriteFile(s.logPath, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := service.New(data, store.Log(s.logPath)); err == nil || !strings.Contains(err.Error(), "line 1") {
			t.Fatal("accepted invalid action", err)
		}
	}
}

func TestMalformedArgumentsNeverWrite(t *testing.T) {
	s := fresh(t)
	for _, arg := range []string{
		`{"student_id":"ST001","text":"ok","text":"new"}`,
		`{"student_id":"ST001","text":null}`,
		`{"student_id":"ST001","text":"ok","role":"coach"}`,
		`{"student_id":"ST001","text":["ok"]}`,
	} {
		w := send(s, "POST", "/tools/log_feedback", `{"caller_id":"P001","role":"parent","args":`+arg+`}`)
		var r reply
		if json.Unmarshal(w.Body.Bytes(), &r) != nil || r.OK || r.Error == nil || r.Error.Code != "invalid_request" {
			t.Fatal(w.Body)
		}
	}
	if _, err := os.Stat(s.logPath); !os.IsNotExist(err) {
		t.Fatal("invalid arguments logged")
	}
}
