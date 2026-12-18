package api_test

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"axiom/internal/api"
	"axiom/internal/service"
	"axiom/internal/store"
)

func TestModelFacingContract(t *testing.T) {
	w := httptest.NewRecorder()
	data, err := store.Load("../../data")
	if err != nil {
		t.Fatal(err)
	}
	data.Now = data.Now.AddDate(0, 0, 1) // Catch a hardcoded date in the catalogue.
	svc, err := service.New(data, store.Log(filepath.Join(t.TempDir(), "log")))
	if err != nil {
		t.Fatal(err)
	}
	api.New(svc).ServeHTTP(w, httptest.NewRequest("GET", "/tools", nil))
	var tools []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  struct {
			Type       string   `json:"type"`
			Required   []string `json:"required"`
			Extra      *bool    `json:"additionalProperties"`
			Properties map[string]struct {
				Type, Description, Pattern, Format string
				Enum                               []string
				MaxLength                          int
			} `json:"properties"`
		} `json:"parameters"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &tools) != nil || len(tools) != 8 {
		t.Fatal(w.Body)
	}
	expected := map[string][2]string{
		"list_students": {"", "name"}, "get_roadmap": {"student_id", ""},
		"list_sessions": {"student_id", "status"}, "get_progress": {"student_id", "from to"},
		"search_faqs": {"query", ""}, "reschedule_session": {"session_id new_datetime", ""},
		"escalate_to_coach": {"student_id reason summary", ""}, "log_feedback": {"student_id text", ""},
	}
	for _, d := range tools {
		e, ok := expected[d.Name]
		p := d.Parameters
		if !ok || p.Type != "object" || p.Required == nil || !slices.Equal(p.Required, strings.Fields(e[0])) || p.Extra == nil || *p.Extra {
			t.Fatal(d.Name)
		}
		if !strings.Contains(d.Description, "forbidden") || !strings.Contains(d.Description, "invalid_request") {
			t.Error(d.Name)
		}
		switch d.Name {
		case "list_sessions", "get_progress", "get_roadmap", "reschedule_session":
			if !strings.Contains(d.Description, data.Now.Format(time.RFC3339)) || !strings.Contains(d.Description, "Asia/Kolkata") {
				t.Error("missing application clock", d.Name)
			}
		case "search_faqs":
			for _, name := range []string{"get_progress", "get_roadmap", "list_sessions"} {
				if !strings.Contains(d.Description, name) {
					t.Error("missing routing guidance", name)
				}
			}
		}
		keys := strings.Fields(e[0] + " " + e[1])
		if len(keys) != len(p.Properties) {
			t.Fatal(d.Name)
		}
		for _, k := range keys {
			f := p.Properties[k]
			if f.Type != "string" || f.Description == "" || f.Pattern == "" {
				t.Error(d.Name, k)
			}
			if k == "status" && !slices.Equal(f.Enum, []string{"upcoming", "past"}) {
				t.Error("status enum")
			}
			if (k == "from" || k == "to") && f.Format != "date" || k == "new_datetime" && f.Format != "date-time" {
				t.Error(k)
			}
			if k == "query" && f.MaxLength != 512 {
				t.Error("query bound")
			}
		}
		delete(expected, d.Name)
	}
}
