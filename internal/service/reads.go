package service

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"axiom/internal/store"
)

type studentResults struct {
	Students []store.Student `json:"students"`
}

type sessionResults struct {
	Sessions []store.Session `json:"sessions"`
}

type progressResults struct {
	Entries []store.Entry `json:"entries"`
}

type faqResults struct {
	Results []store.FAQ `json:"results"`
}

func (s *Service) students(q store.Request) studentResults {
	scope := s.data.Scope[q.Identity]
	a := q.Args
	result := []store.Student{}
	term := strings.ToLower(strings.TrimSpace(a["name"]))
	for _, st := range s.data.Students {
		if slices.Contains(scope, st.ID) && strings.Contains(strings.ToLower(st.Name), term) {
			result = append(result, st)
		}
	}

	return studentResults{result}
}

func (s *Service) read(name, id string, a map[string]string) (any, *Problem) {
	switch name {
	case "get_roadmap":
		for _, r := range s.data.Roadmaps {
			if r.Student != id {
				continue
			}
			if conflict := s.contradiction(r); conflict != nil {
				return nil, conflict
			}
			return r, nil
		}
		return nil, &Problem{"not_found", "No roadmap is recorded for this student."}
	case "get_progress":
		result := []store.Entry{}
		for _, e := range s.data.Entries {
			if e.Student == id && e.Date >= a["from"] && (a["to"] == "" || e.Date <= a["to"]) {
				result = append(result, e)
			}
		}
		return progressResults{result}, nil
	case "list_sessions":
		s.mu.RLock()
		defer s.mu.RUnlock()
		result := []store.Session{}
		for _, b := range s.current {
			if b.Student != id {
				continue
			}
			switch a["status"] {
			case "past":
				if !b.Start.Before(s.data.Now) {
					continue
				}
			case "upcoming":
				if b.Status != "scheduled" || !b.Start.After(s.data.Now) {
					continue
				}
				if winter(b.Start, b.Minutes) {
					return nil, clarify("A recorded appointment conflicts with winter break (" + Closure + "). Confirm with the coach before attending.")
				}
			}
			result = append(result, b.Session)
		}
		slices.SortFunc(result, func(a, b store.Session) int {
			if a.Start.Equal(b.Start) {
				return strings.Compare(a.ID, b.ID)
			}
			return a.Start.Compare(b.Start)
		})
		return sessionResults{result}, nil
	}
	return nil, Invalid("Unknown read tool.")
}

// Scan newest first. On the same date, a denial takes precedence over a confirmation.
func (s *Service) contradiction(r store.Roadmap) *Problem {
	for _, g := range r.Goals {
		for _, m := range g.Milestones {
			if m.Status != "done" {
				continue
			}
			confirmed := ""
			for i := len(s.data.Entries) - 1; i >= 0; i-- {
				e := s.data.Entries[i]
				if e.Date <= r.Updated || confirmed != "" && e.Date < confirmed {
					break
				}
				if e.Student != r.Student {
					continue
				}
				before, after, found := strings.Cut(strings.ToLower(e.Text), strings.ToLower(m.Title))
				last, _ := utf8.DecodeLastRuneInString(before)
				if !found || unicode.IsLetter(last) || unicode.IsNumber(last) {
					continue
				}
				after = strings.TrimLeft(after, "'’\" :,-")
				if startsWith(after, "remains unfinished", "is unfinished", "is completely unfinished", "remains pending", "is not completed", "is still pending", "is pending", "is not submitted", "not submitted", "is incomplete", "is not complete", "still pending") {
					return clarify("The roadmap marks '" + m.Title + "' done, but progress on " + e.Date + " disputes completion. Confirm with the assigned coach.")
				}
				if startsWith(after, "is completed", "is now completed", "is complete", "is now complete", "is done", "has been completed", "was completed", "is now done") {
					confirmed = e.Date
				}
			}
		}
	}
	return nil
}

func startsWith(text string, phrases ...string) bool {
	for _, phrase := range phrases {
		rest, match := strings.CutPrefix(text, phrase)
		next, _ := utf8.DecodeRuneInString(rest)
		if match && !unicode.IsLetter(next) && !unicode.IsNumber(next) {
			return true
		}
	}
	return false
}
