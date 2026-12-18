package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"axiom/internal/api"
	"axiom/internal/service"
	"axiom/internal/store"
)

type args = map[string]string
type reply struct {
	OK    bool                       `json:"ok"`
	Data  map[string]json.RawMessage `json:"data"`
	Error *service.Problem           `json:"error"`
}

type fixture struct {
	http.Handler
	logPath string
}

func fresh(t *testing.T) *fixture {
	t.Helper()
	return start(t, filepath.Join(t.TempDir(), "actions_log.jsonl"))
}

func start(t *testing.T, path string) *fixture {
	t.Helper()
	data, err := store.Load("../data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := service.New(data, store.Log(path))
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{api.New(s), path}
}

func send(s *fixture, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func invoke(s *fixture, caller, name string, a args) *httptest.ResponseRecorder {
	role := map[byte]string{'S': "teen", 'C': "coach", 'P': "parent"}[caller[0]]
	return send(s, "POST", "/tools/"+name, encode(map[string]any{"caller_id": caller, "role": role, "args": a}))
}

func check(t *testing.T, s *fixture, caller, name string, a args, want string) reply {
	t.Helper()
	w := invoke(s, caller, name, a)
	var r reply
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil {
		t.Fatalf("%s %v: %d %s", name, a, w.Code, w.Body)
	}
	if want == "" {
		if !r.OK || r.Error != nil || r.Data == nil {
			t.Fatalf("%s %v: %s", name, a, w.Body)
		}
	} else if r.OK || r.Data != nil || r.Error == nil || r.Error.Code != want || r.Error.Message == "" {
		t.Fatalf("%s %v: expected %s, got %s", name, a, want, w.Body)
	}
	return r
}
