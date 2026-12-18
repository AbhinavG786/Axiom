package integration

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestSampleContracts(t *testing.T) {
	var calls []struct {
		Tool     string
		Request  json.RawMessage
		Response map[string]any
	}
	b, err := os.ReadFile("../data/sample_calls.json")
	if err != nil || json.Unmarshal(b, &calls) != nil || len(calls) != 8 {
		t.Fatal("missing sample calls")
	}
	for _, c := range calls {
		t.Run(c.Tool, func(t *testing.T) {
			w := send(fresh(t), "POST", "/tools/"+c.Tool, string(c.Request))
			var got map[string]any
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got["ok"] != true {
				t.Fatal(w.Body)
			}
			data, ok := got["data"].(map[string]any)
			if !ok {
				t.Fatal("missing data")
			}
			// Sample IDs are illustrative. Compare all deterministic fields exactly.
			switch c.Tool {
			case "escalate_to_coach", "log_feedback":
				key := "task"
				if c.Tool == "log_feedback" {
					key = "feedback"
				}
				obj, ok := data[key].(map[string]any)
				if !ok {
					t.Fatal("missing", key)
				}
				id, ok := obj[key+"_id"].(string)
				if !ok || strings.TrimSpace(id) == "" {
					t.Fatal("expected a nonempty ID")
				}
				c.Response["data"].(map[string]any)[key].(map[string]any)[key+"_id"] = id
			case "search_faqs":
				results, ok := data["results"].([]any)
				if !ok || len(results) == 0 {
					t.Fatal("missing FAQ answer")
				}
				data["results"] = results[:1] // Other relevant matches are allowed.
			}
			if !reflect.DeepEqual(got, c.Response) {
				t.Fatalf("expected %s, got %s", encode(c.Response), w.Body)
			}
		})
	}
}

func TestTransportAndIdentity(t *testing.T) {
	s := fresh(t)
	for _, c := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"GET", "/tools/list_students", "", 405, "invalid_request"},
		{"POST", "/tools/unknown", "", 404, "not_found"},
		{"POST", "/tools/list_students", "{", 400, "invalid_request"},
		{"POST", "/tools/list_students", `{"caller_id":"P001","role":"parent","args":{}}{}`, 400, "invalid_request"},
		{"POST", "/tools/list_students", `{"caller_id":"P001","caller_id":"P002","role":"parent","args":{}}`, 400, "invalid_request"},
		{"POST", "/tools/list_students", `{"role":"parent","args":{}}`, 400, "invalid_request"},
		{"POST", "/tools/list_students", `{"caller_id":"P001","role":"admin","args":{}}`, 400, "invalid_request"},
		{"POST", "/tools/list_students", `{"caller_id":"P001","role":"coach","args":{}}`, 200, "forbidden"},
		{"POST", "/tools/search_faqs", `{"caller_id":"C99","role":"coach","args":{"query":"retention"}}`, 200, "forbidden"},
		{"POST", "/tools/list_students", `{"caller_id":"P001","role":"parent","args":{"name":3}}`, 200, "invalid_request"},
	} {
		w := send(s, c.method, c.path, c.body)
		var r reply
		if w.Code != c.status || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Error == nil || r.Error.Code != c.code || r.OK {
			t.Error(c, w.Code, w.Body)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	s := fresh(t)
	for _, c := range []struct {
		name string
		a    args
	}{
		{"get_progress", args{"student_id": "ST001", "from": "2026-02-30"}},
		{"get_progress", args{"student_id": "ST001", "from": "2026-11-02", "to": "2026-11-01"}},
		{"get_progress", args{"student_id": "ST001", "to": "17/12/2026"}},
		{"escalate_to_coach", args{"student_id": "ST001", "reason": "...", "summary": "."}},
		{"escalate_to_coach", args{"student_id": "ST001", "reason": "timing", "summary": "."}},
		{"log_feedback", args{"student_id": "ST001", "text": "\u200b"}},
		{"log_feedback", args{"student_id": "ST001", "text": "\x01"}},
		{"log_feedback", args{"student_id": "ST001", "text": "+++"}},
		{"get_roadmap", args{}},
		{"list_sessions", args{"student_id": "ST001", "status": "scheduled"}},
		{"search_faqs", args{"query": " "}},
		{"escalate_to_coach", args{"student_id": "ST001", "summary": "hello", "reason": " "}},
		{"escalate_to_coach", args{"student_id": "ST001", "summary": "hello", "reason": "issue", "coach_id": "C02"}},
		{"log_feedback", args{"student_id": "ST001", "text": "  "}},
		{"reschedule_session", args{"session_id": "S001", "new_datetime": "2026-12-23T17:30:00"}},
		{"reschedule_session", args{"session_id": "S001", "new_datetime": "2026-12-23T17:30:00+24:00"}},
	} {
		check(t, s, "P001", c.name, c.a, "invalid_request")
	}
}

func TestEscalationNeedsRealDetails(t *testing.T) {
	s := fresh(t)
	for _, field := range []string{"reason", "summary"} {
		for _, v := range []string{" N/A ", "TBD", "not applicable", "null"} {
			a := args{"student_id": "ST001", "reason": "timing", "summary": "Need a new time"}
			a[field] = v
			check(t, s, "P001", "escalate_to_coach", a, "invalid_request")
		}
	}
	if _, err := os.Stat(s.logPath); !os.IsNotExist(err) {
		t.Fatal("placeholder created an action")
	}
	check(t, s, "P001", "escalate_to_coach", args{"student_id": "ST001", "reason": "timing", "summary": "The app says TBD for tomorrow's meeting."}, "")
}
