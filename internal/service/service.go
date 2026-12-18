package service

import (
	"maps"
	"slices"
	"sync"
	"time"

	"axiom/internal/store"
)

type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func Invalid(msg string) *Problem { return &Problem{"invalid_request", msg} }

func deny(msg string) *Problem { return &Problem{"forbidden", msg} }

func clarify(msg string) *Problem { return &Problem{"needs_clarification", msg} }

type Service struct {
	data    *store.Dataset
	log     store.Log
	mu      sync.RWMutex
	current map[string]store.Booking
	moves   map[string]int
	count   int
}

func New(data *store.Dataset, log store.Log) (*Service, error) {
	s := &Service{data: data, log: log}
	s.restore()
	if err := log.Replay(s.replay); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) restore() {
	s.current = maps.Clone(s.data.Original)
	s.moves = map[string]int{}
	s.count = 0
}

func (s *Service) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.log.Reset(); err != nil {
		return err
	}
	s.restore()
	return nil
}

// Now is the simulation clock from meta.json, including the programme timezone.
func (s *Service) Now() time.Time { return s.data.Now }

func (s *Service) CheckCaller(who store.Identity) *Problem {
	if _, ok := s.data.Scope[who]; !ok {
		return deny("Unrecognized caller or role.")
	}
	return nil
}

// Session ownership comes from the stored booking, never from a supplied student ID.
func (s *Service) target(name string, q store.Request) (store.Student, *Problem) {
	id := q.Args["student_id"]
	if name == "reschedule_session" {
		id = s.current[q.Args["session_id"]].Student
	}
	st, ok := s.data.ByID[id]
	if !ok || !slices.Contains(s.data.Scope[q.Identity], id) {
		return store.Student{}, deny("You do not have access to the requested record.")
	}
	return st, nil
}

func (s *Service) Call(name string, q store.Request) (any, *Problem, error) {
	if p := s.CheckCaller(q.Identity); p != nil {
		return nil, p, nil
	}
	switch name {
	case "search_faqs":
		return faqResults{s.search(q.Args["query"], q.Role)}, nil, nil
	case "list_students":
		return s.students(q), nil, nil
	case "reschedule_session", "log_feedback", "escalate_to_coach":
		s.mu.Lock()
		defer s.mu.Unlock()
		event, result, p := s.prepare(name, q, s.data.Now)
		if p != nil {
			return nil, p, nil
		}
		if err := s.log.Append(event); err != nil {
			return nil, nil, err
		}
		s.apply(event)
		return result, nil, nil
	}
	st, p := s.target(name, q)
	if p != nil {
		return nil, p, nil
	}
	data, p := s.read(name, st.ID, q.Args)
	return data, p, nil
}
