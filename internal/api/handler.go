package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"axiom/internal/service"
	"axiom/internal/store"
)

type handler struct {
	s     *service.Service
	tools []tool
}

func New(s *service.Service) http.Handler { return handler{s, catalog(s.Now())} }

func respond(w http.ResponseWriter, status int, data any, p *service.Problem) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(struct {
		OK    bool             `json:"ok"`
		Data  any              `json:"data,omitempty"`
		Error *service.Problem `json:"error,omitempty"`
	}{p == nil, data, p})
}

// Reject duplicate keys instead of letting the last identity or target silently win.
func object(raw []byte) map[string]json.RawMessage {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	m := map[string]json.RawMessage{}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil
		}
		name, ok := k.(string)
		if !ok || m[name] != nil {
			return nil
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil
		}
		m[name] = v
	}
	if _, err := d.Token(); err != nil || d.Decode(new(any)) != io.EOF {
		return nil
	}
	return m
}

func envelope(raw []byte) (store.Request, json.RawMessage, bool) {
	var q store.Request
	m := object(raw)
	if len(m) != 3 || !utf8.Valid(raw) || object(m["args"]) == nil {
		return q, nil, false
	}
	if json.Unmarshal(m["caller_id"], &q.ID) != nil || strings.TrimSpace(q.ID) == "" {
		return q, nil, false
	}
	if json.Unmarshal(m["role"], &q.Role) != nil || !slices.Contains([]string{"teen", "parent", "coach"}, q.Role) {
		return q, nil, false
	}
	return q, m["args"], true
}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/tools" && r.Method == "GET" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(h.tools)
		return
	}
	reset := r.URL.Path == "/reset"
	index := slices.IndexFunc(h.tools, func(t tool) bool { return r.URL.Path == "/tools/"+t.Name })
	if index < 0 && !reset && r.URL.Path != "/tools" {
		respond(w, 404, nil, &service.Problem{Code: "not_found", Message: "Unknown endpoint."})
		return
	}
	if r.Method != "POST" || r.URL.Path == "/tools" {
		respond(w, 405, nil, service.Invalid("Unsupported method."))
		return
	}

	if reset {
		if err := h.s.Reset(); err != nil {
			storageError(w, err)
			return
		}
		respond(w, 200, map[string]bool{"reset": true}, nil)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	q, args, ok := envelope(raw)
	if err != nil || !ok {
		respond(w, 400, nil, service.Invalid("Expected caller_id, role (teen, parent or coach) and an args object."))
		return
	}
	if p := h.s.CheckCaller(q.Identity); p != nil {
		respond(w, 200, nil, p)
		return
	}
	if json.Unmarshal(args, &q.Args) != nil {
		respond(w, 200, nil, service.Invalid("Arguments must be strings."))
		return
	}
	t := h.tools[index]
	if p := t.validate(q.Args); p != nil {
		respond(w, 200, nil, p)
		return
	}
	data, p, err := h.s.Call(t.Name, q)
	if err != nil {
		storageError(w, err)
		return
	}
	respond(w, 200, data, p)
}

func storageError(w http.ResponseWriter, err error) {
	log.Print(err)
	respond(w, 500, nil, &service.Problem{Code: "needs_clarification", Message: "Could not confirm the action due to a storage failure. Verify state before retrying."})
}
