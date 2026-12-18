package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"axiom/internal/store"
)

type task struct {
	ID      string `json:"task_id"`
	Student string `json:"student_id"`
	Coach   string `json:"coach_id"`
	Reason  string `json:"reason"`
}

type feedback struct {
	ID      string `json:"feedback_id"`
	Student string `json:"student_id"`
}

func meaningful(text string, allowSymbols bool) bool {
	return strings.IndexFunc(text, func(r rune) bool {
		// Allow pictographic feedback without accepting bare mathematical operators.
		return unicode.IsLetter(r) || unicode.IsNumber(r) || allowSymbols && unicode.Is(unicode.So, r)
	}) >= 0
}

// Only reject a placeholder when it is the entire field.
func escalationDetail(text string) bool {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "n/a", "not applicable", "tbd", "null":
		return false
	}
	return meaningful(text, false)
}

// Build a proposed action without publishing it. Replay uses the same ownership and policy checks.
func (s *Service) prepare(name string, q store.Request, at time.Time) (store.Action, any, *Problem) {
	st, p := s.target(name, q)
	if p != nil {
		return store.Action{}, nil, p
	}
	a := q.Args
	event := store.Action{Request: q, Tool: name, At: at, Student: st.ID}
	switch name {
	case "reschedule_session":
		b := s.current[a["session_id"]]
		start, err := time.Parse(time.RFC3339, a["new_datetime"])
		if err != nil {
			return event, nil, Invalid("Use an RFC3339 timestamp with a timezone.")
		}
		start = start.In(at.Location())
		if p := s.checkMove(b, st, start, at); p != nil {
			return event, nil, p
		}
		old := b.Start
		event.Old = &old
		event.New = &start
		b.Start = start
		return event, struct {
			Session store.Session `json:"session"`
		}{b.Session}, nil
	case "escalate_to_coach":
		if !escalationDetail(a["reason"]) || !escalationDetail(a["summary"]) {
			return event, nil, Invalid("Give a reason and a summary describing the issue.")
		}
		if !slices.Contains(s.data.Scope[store.Identity{ID: st.Coach, Role: "coach"}], st.ID) {
			return event, nil, clarify("Confirm the assigned coach before escalating.")
		}
		event.Coach = st.Coach
		event.Task = fmt.Sprintf("T-%04d", s.count+1)
		return event, struct {
			Task task `json:"task"`
		}{task{event.Task, st.ID, st.Coach, a["reason"]}}, nil
	case "log_feedback":
		if !meaningful(a["text"], true) {
			return event, nil, Invalid("Supply feedback with visible words, numbers or symbols.")
		}
		event.Feedback = fmt.Sprintf("FB-%04d", s.count+1)
		return event, struct {
			Feedback feedback `json:"feedback"`
		}{feedback{event.Feedback, st.ID}}, nil
	}
	return event, nil, Invalid("Unknown action.")
}

func (s *Service) apply(e store.Action) {
	s.count++
	if e.Tool != "reschedule_session" {
		return
	}
	b := s.current[e.Args["session_id"]]
	b.Start = e.New.In(s.data.Now.Location())
	s.current[b.ID] = b
	s.moves[monthKey(e.Student, e.At.In(s.data.Now.Location()))]++
}

func sameTime(a, b *time.Time) bool { return a == b || a != nil && b != nil && a.Equal(*b) }

func (s *Service) replay(e store.Action) error {
	at := e.At.In(s.data.Now.Location())
	if e.At.IsZero() || at.After(s.data.Now) {
		return errors.New("invalid action time")
	}
	expected, _, p := s.prepare(e.Tool, e.Request, at)
	if p != nil || e.Student != expected.Student || e.Coach != expected.Coach || e.Task != expected.Task || e.Feedback != expected.Feedback ||
		!sameTime(e.Old, expected.Old) || !sameTime(e.New, expected.New) {
		return errors.New("inconsistent or unauthorized action")
	}
	s.apply(e)
	return nil
}
