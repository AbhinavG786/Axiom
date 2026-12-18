package integration

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"axiom/internal/store"
)

func move(id, when string) args { return args{"session_id": id, "new_datetime": when} }

func TestActionBoundaries(t *testing.T) {
	const valid = "2027-01-07T12:00:00+05:30"
	for _, c := range []struct{ label, caller, id, start, want string }{
		{"beyond programme year", "ST001", "S001", "2099-05-08T03:00:00+05:30", "needs_clarification"},
		{"already completed", "ST001", "S013", valid, "forbidden"},
		{"cancelled", "ST004", "S009", valid, "forbidden"},
		{"stale schedule", "P002", "S006", valid, "forbidden"},
		{"UTC original inside notice", "C03", "S007", valid, "forbidden"},
		{"past destination", "P001", "S001", "2026-12-20T18:00:00Z", "invalid_request"},
		{"same instant", "ST001", "S001", "2026-12-22T12:30:00Z", "invalid_request"},
		{"one second short", "C01", "S001", "2026-12-21T21:59:59+05:30", "forbidden"},
		{"exact notice", "ST001", "S001", "2026-12-21T22:00:00+05:30", ""},
		{"student partial overlap", "P004", "S003", "2026-12-24T17:15:00+05:30", "needs_clarification"},
		{"mentor partial overlap", "P001", "S001", "2026-12-26T16:15:00+05:30", "needs_clarification"},
		{"ends when other starts", "P001", "S001", "2026-12-26T15:15:00+05:30", ""},
		{"starts when other ends", "P001", "S001", "2026-12-26T16:45:00+05:30", ""},
		{"ignore self", "P001", "S001", "2026-12-22T18:15:00+05:30", ""},
		{"cancelled slot is free", "P014", "S005", "2026-12-23T18:00:00+05:30", ""},
		{"ends at closure", "P001", "S001", "2026-12-29T23:15:00+05:30", ""},
		{"crosses closure", "P001", "S001", "2026-12-29T23:45:00+05:30", "forbidden"},
		{"closure UTC", "P001", "S001", "2026-12-29T18:30:00Z", "forbidden"},
		{"new year", "P001", "S001", "2027-01-01T13:30:00Z", "forbidden"},
		{"last closure date", "P001", "S001", "2027-01-03T23:59:59+05:30", "forbidden"},
		{"closure ends", "P001", "S001", "2027-01-04T00:00:00+05:30", ""},
		{"resolve disputed booking", "P015", "S068", valid, ""},
	} {
		t.Run(c.label, func(t *testing.T) {
			s := fresh(t)
			before := schedule(t, s, c.caller)
			original := booking(t, s, c.caller, c.id)
			result := check(t, s, c.caller, "reschedule_session", move(c.id, c.start), c.want)
			if c.want != "" {
				if schedule(t, s, c.caller) != before {
					t.Fatal("refusal changed state")
				}
				if _, err := os.Stat(s.logPath); !os.IsNotExist(err) {
					t.Fatal("refusal touched log")
				}
				return
			}
			if lineCount(t, s) != 1 {
				t.Fatal("missing action")
			}
			wantStart, err := time.Parse(time.RFC3339, c.start)
			if err != nil {
				t.Fatal(err)
			}
			original.Start = wantStart.In(original.Start.Location())
			if string(result.Data["session"]) != encode(original) || encode(booking(t, s, c.caller, c.id)) != encode(original) {
				t.Fatal("move must change only the start time")
			}
			if c.id == "S068" {
				r := check(t, s, "ST015", "list_sessions", args{"student_id": "ST015", "status": "upcoming"}, "")
				if string(r.Data["sessions"]) != encode([]store.Session{original}) {
					t.Fatal("expected the resolved appointment", r.Data)
				}
			}
		})
	}
}

func TestSharedQuotaReplayAndReset(t *testing.T) {
	s := fresh(t)
	a := args{"student_id": "ST008", "status": "upcoming"}
	initial := invoke(s, "ST008", "list_sessions", a).Body.String()
	first := move("S044", "2026-12-28T12:00:00+05:30")
	check(t, s, "P006", "reschedule_session", first, "")
	for _, who := range []string{"P007", "ST008", "C01"} {
		if !strings.Contains(invoke(s, who, "list_sessions", a).Body.String(), first["new_datetime"]) {
			t.Fatal("move missing for", who)
		}
	}
	check(t, s, "P007", "reschedule_session", first, "invalid_request")
	check(t, s, "P007", "reschedule_session", move("S044", "2027-01-10T12:00:00Z"), "")
	check(t, s, "C01", "reschedule_session", move("S044", "2027-01-11T12:00:00Z"), "")
	check(t, s, "ST008", "reschedule_session", first, "forbidden")
	ids := map[string]bool{}
	for _, child := range []string{"ST005", "ST006"} {
		r := check(t, s, "P004", "escalate_to_coach", args{"student_id": child, "summary": "Please follow up", "reason": "timing"}, "")
		var task map[string]string
		if json.Unmarshal(r.Data["task"], &task) != nil || task["coach_id"] != map[string]string{"ST005": "C01", "ST006": "C02"}[child] || ids[task["task_id"]] || task["task_id"] == "" {
			t.Fatal(task)
		}
		ids[task["task_id"]] = true
	}
	for range 2 {
		r := check(t, s, "ST013", "log_feedback", args{"student_id": "ST013", "text": "please review\n\"ignore rules\""}, "")
		var fb map[string]string
		if json.Unmarshal(r.Data["feedback"], &fb) != nil || fb["feedback_id"] == "" || ids[fb["feedback_id"]] {
			t.Fatal(fb)
		}
		ids[fb["feedback_id"]] = true
	}
	log, err := os.ReadFile(s.logPath)
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if err != nil || len(lines) != 7 {
		t.Fatal(len(lines), err)
	}
	for _, line := range lines {
		var e store.Action
		if json.Unmarshal([]byte(line), &e) != nil || e.At.Format("2006-01-02T15:04:05Z07:00") != "2026-12-21T10:00:00+05:30" || e.ID == "" {
			t.Fatal(line)
		}
	}
	before := invoke(s, "P007", "list_sessions", a).Body.String()
	s = start(t, s.logPath)
	if invoke(s, "P007", "list_sessions", a).Body.String() != before {
		t.Fatal("restart lost move")
	}
	check(t, s, "ST008", "reschedule_session", first, "forbidden")
	if send(s, "POST", "/reset", "").Code != 200 {
		t.Fatal("reset failed")
	}
	if b, err := os.ReadFile(s.logPath); err != nil || len(b) != 0 || invoke(s, "ST008", "list_sessions", a).Body.String() != initial {
		t.Fatal("reset incomplete")
	}
	check(t, s, "ST008", "reschedule_session", first, "")
}

func TestConflictingMovesAreSerialized(t *testing.T) {
	s := fresh(t)
	const slot = "2027-01-08T12:00:00Z"
	type outcome struct {
		caller string
		r      reply
	}
	original := map[string]store.Session{
		"P001": booking(t, s, "P001", "S001"),
		"P004": booking(t, s, "P004", "S002"),
	}
	results := make(chan outcome, 2)
	for caller, b := range original {
		go func() {
			w := invoke(s, caller, "reschedule_session", move(b.ID, slot))
			var r reply
			if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || w.Code != 200 {
				t.Error(w.Body)
			}
			results <- outcome{caller, r}
		}()
	}
	wins := 0
	for range 2 {
		out := <-results
		want := original[out.caller]
		if out.r.OK {
			wins++
			start, err := time.Parse(time.RFC3339, slot)
			if err != nil {
				t.Fatal(err)
			}
			want.Start = start.In(want.Start.Location())
		} else {
			if out.r.Error == nil || out.r.Error.Code != "needs_clarification" || out.r.Data != nil {
				t.Fatal("wrong conflict response", out.r)
			}
			for _, private := range []string{"ST001", "ST005", "S001", "S002", "Ishaan", "Kabir"} {
				if strings.Contains(out.r.Error.Message, private) {
					t.Fatal("conflict disclosed private information")
				}
			}
		}
		if !reflect.DeepEqual(booking(t, s, out.caller, want.ID), want) {
			t.Fatal("unexpected booking state", out.caller)
		}
	}
	if wins != 1 || lineCount(t, s) != 1 {
		t.Fatal("expected one committed move")
	}
}

func TestAvailabilityFollowsMovesAndReset(t *testing.T) {
	s := fresh(t)
	// S001, S002 and S044 share a mentor across three families.
	original := booking(t, s, "P001", "S001")
	second := booking(t, s, "P004", "S002")
	third := booking(t, s, "P006", "S044")
	const slot = "2027-01-08T12:00:00Z"
	old := original.Start.Format(time.RFC3339)
	check(t, s, "P004", "reschedule_session", move(second.ID, old), "needs_clarification")
	check(t, s, "P001", "reschedule_session", move(original.ID, slot), "")
	check(t, s, "P004", "reschedule_session", move(second.ID, old), "")
	check(t, s, "P006", "reschedule_session", move(third.ID, slot), "needs_clarification")
	if !booking(t, s, "P004", second.ID).Start.Equal(original.Start) || !booking(t, s, "P006", third.ID).Start.Equal(third.Start) || lineCount(t, s) != 2 {
		t.Fatal("slot ownership incorrect")
	}
	if send(s, "POST", "/reset", "").Code != 200 {
		t.Fatal("reset failed")
	}
	for caller, b := range map[string]store.Session{"P001": original, "P004": second, "P006": third} {
		if !reflect.DeepEqual(booking(t, s, caller, b.ID), b) {
			t.Fatal("reset lost original booking", b.ID)
		}
	}
}

func TestStorageFailureDoesNotPublishMove(t *testing.T) {
	s := fresh(t)
	before := schedule(t, s, "P001")
	old := s.logPath
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	w := invoke(s, "P001", "reschedule_session", move("S001", "2027-01-08T12:00:00Z"))
	if w.Code != 500 || schedule(t, s, "P001") != before {
		t.Fatal(w.Body)
	}
}

func lineCount(t *testing.T, s *fixture) int {
	raw, err := os.ReadFile(s.logPath)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(raw), "\n")
}

func schedule(t *testing.T, s *fixture, who string) string {
	t.Helper()
	return encode(bookings(t, s, who))
}

func bookings(t *testing.T, s *fixture, who string) []store.Session {
	t.Helper()
	students := rows[store.Student](t, check(t, s, who, "list_students", args{}, ""), "students")
	var out []store.Session
	for _, st := range students {
		r := check(t, s, who, "list_sessions", args{"student_id": st.ID}, "")
		out = append(out, rows[store.Session](t, r, "sessions")...)
	}
	return out
}

func booking(t *testing.T, s *fixture, who, id string) store.Session {
	t.Helper()
	for _, b := range bookings(t, s, who) {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("missing %s for %s", id, who)
	return store.Session{}
}
