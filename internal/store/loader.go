package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
)

func Load(dir string) (*Dataset, error) {
	var meta struct {
		Now      time.Time
		Timezone string
	}
	var students []struct {
		Student
		Parents []string `json:"parent_ids"`
	}
	var parents []struct {
		ID       string   `json:"parent_id"`
		Students []string `json:"student_ids"`
	}
	var coaches []struct {
		ID       string   `json:"coach_id"`
		Students []string `json:"student_ids"`
	}
	var sessions []Booking
	var articles []Article
	s := &Dataset{Scope: make(map[Identity][]string), Original: make(map[string]Booking), ByID: make(map[string]Student)}
	files := map[string]any{
		"meta":          &meta,
		"students":      &students,
		"parents":       &parents,
		"coaches":       &coaches,
		"sessions":      &sessions,
		"progress_logs": &s.Entries,
		"roadmaps":      &s.Roadmaps,
		"faqs":          &articles,
	}
	for name, target := range files {
		b, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(b, target); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if meta.Now.IsZero() || meta.Timezone == "" {
		return nil, fmt.Errorf("missing application clock")
	}
	loc, err := time.LoadLocation(meta.Timezone)
	if err != nil {
		return nil, err
	}
	s.Now = meta.Now.In(loc)
	for _, p := range parents {
		s.Scope[Identity{p.ID, "parent"}] = nil
	}
	for _, c := range coaches {
		s.Scope[Identity{c.ID, "coach"}] = nil
	}
	// Grant a relationship only if both sides agree.
	for _, st := range students {
		st.Name = strings.TrimSpace(st.Name)
		if _, ok := s.ByID[st.ID]; ok || st.ID == "" {
			return nil, fmt.Errorf("invalid or duplicate student %q", st.ID)
		}
		s.ByID[st.ID] = st.Student
		s.Students = append(s.Students, st.Student)
		s.Scope[Identity{st.ID, "teen"}] = []string{st.ID}
		for _, p := range parents {
			if slices.Contains(st.Parents, p.ID) && slices.Contains(p.Students, st.ID) {
				key := Identity{p.ID, "parent"}
				s.Scope[key] = append(s.Scope[key], st.ID)
			}
		}
		for _, c := range coaches {
			if st.Coach == c.ID && slices.Contains(c.Students, st.ID) {
				key := Identity{c.ID, "coach"}
				s.Scope[key] = append(s.Scope[key], st.ID)
			}
		}
	}
	for _, b := range sessions {
		if _, ok := s.ByID[b.Student]; !ok || b.ID == "" || b.Mentor == "" || b.Start.IsZero() || b.Minutes <= 0 {
			return nil, fmt.Errorf("invalid session %q", b.ID)
		}
		b.Start = b.Start.In(loc)
		b.Summary = nil
		if b.Family != nil && strings.TrimSpace(*b.Family) != "" {
			b.Summary = b.Family
		}
		if old, ok := s.Original[b.ID]; ok && !reflect.DeepEqual(old, b) {
			return nil, fmt.Errorf("conflicting session %s", b.ID)
		}
		s.Original[b.ID] = b
	}
	for i, e := range s.Entries {
		layout := time.DateOnly
		if strings.Contains(e.Date, "/") {
			layout = "02/01/2006"
		}
		d, err := time.Parse(layout, e.Date)
		if err != nil {
			return nil, err
		}
		s.Entries[i].Date = d.Format(time.DateOnly)
		s.Entries[i].Student = strings.ToUpper(e.Student)
	}
	slices.SortStableFunc(s.Entries, func(a, b Entry) int { return strings.Compare(a.Date, b.Date) })
	latest := map[string]Article{}
	for _, a := range articles {
		key := strings.ToLower(strings.TrimSpace(a.Question))
		if a.Updated > latest[key].Updated {
			latest[key] = a
		}
	}
	for _, a := range latest {
		s.FAQs = append(s.FAQs, a)
	}
	return s, nil
}
