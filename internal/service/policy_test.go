package service

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"axiom/internal/store"
)

func setup(t *testing.T) *Service {
	t.Helper()
	data, err := store.Load("../../data")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(data, store.Log(filepath.Join(t.TempDir(), "log")))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOriginalNoticeAndPause(t *testing.T) {
	s := setup(t)
	b := s.current["S001"]
	st := s.data.ByID[b.Student]
	now := s.data.Now
	for _, tc := range []struct {
		name   string
		offset time.Duration
		status string
		permit bool
	}{
		{"one second short", Notice - time.Second, "active", false}, {"exact notice", Notice, "active", true}, {"paused", Notice, "paused", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b.Start = now.Add(tc.offset)
			st.Status = tc.status
			p := s.checkMove(b, st, now.Add(96*time.Hour), now)
			if (p == nil) != tc.permit {
				t.Error(p)
			}
		})
	}
}

func TestCurrentPoliciesAgreeWithFAQ(t *testing.T) {
	s := setup(t)
	policy := s.search("reschedule", "teen")
	if len(policy) != 1 || policy[0].ID != "F017" || !strings.Contains(policy[0].Answer, fmt.Sprintf("%d hours", int(Notice/time.Hour))) || !strings.Contains(policy[0].Answer, fmt.Sprintf("%d sessions a month", Limit)) {
		t.Fatal(policy)
	}
	closure := s.search("winter break", "parent")
	if len(closure) != 1 || !strings.Contains(closure[0].Answer, "30 December to 3 January") {
		t.Fatal(closure)
	}
}

func TestMonthlyQuotaUsesISTActionTime(t *testing.T) {
	s := setup(t)
	now := s.data.Now
	for i := 0; i < Limit; i++ {
		at := time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC)
		b := s.current["S001"]
		next := b.Start.Add(time.Hour)
		event := store.Action{Request: store.Request{Identity: store.Identity{ID: "ST001", Role: "teen"}, Args: map[string]string{"session_id": b.ID, "new_datetime": next.Format(time.RFC3339)}}, At: at, Old: &b.Start, New: &next, Student: b.Student, Tool: "reschedule_session"}
		if err := s.replay(event); err != nil {
			t.Fatal(err)
		}
	}
	if s.moves[monthKey("ST001", now)] != 0 || s.moves["ST001/2026-11"] != Limit {
		t.Fatal(s.moves)
	}
	if monthKey("ST001", time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC).In(now.Location())) != "ST001/2026-12" {
		t.Fatal("wrong IST month")
	}
}

func TestMostRecentExplicitEvidence(t *testing.T) {
	s := setup(t)
	var r store.Roadmap
	for _, v := range s.data.Roadmaps {
		if v.Student == "ST002" {
			r = v
		}
	}
	base := s.data.Entries
	for _, tc := range []struct {
		name, date, text string
		disputed         bool
	}{
		{"old evidence", "2026-11-30", "is pending", false},
		{"unfinished equivalent", "2026-12-19", "remains unfinished", true},
		{"prefix must not confirm", "2026-12-19", "is completely unverified", true},
		{"explicit completion", "2026-12-19", "is completed.", false},
		{"latest denial", "2026-12-19", "is incomplete", true},
		{"newer confirmation", "2026-12-19", "is now complete", false},
		{"unrelated progress", "2026-12-19", "was discussed", true},
		{"same day ambiguity", "2026-12-18", "is complete", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.data.Entries = append(base, store.Entry{Date: tc.date, Student: r.Student, Text: "'Build the first prototype' " + tc.text})
			if tc.name == "old evidence" {
				s.data.Entries = s.data.Entries[len(base):]
			}
			if (s.contradiction(r) != nil) != tc.disputed {
				t.Fatal(tc)
			}
		})
	}
}

func TestMissingCoachCannotCreateTask(t *testing.T) {
	s := setup(t)
	delete(s.data.Scope, store.Identity{ID: "C01", Role: "coach"})
	q := store.Request{Identity: store.Identity{ID: "ST001", Role: "teen"}, Args: map[string]string{"student_id": "ST001", "reason": "session", "summary": "Need help"}}
	_, p, err := s.Call("escalate_to_coach", q)
	if err != nil || p == nil || p.Code != "needs_clarification" || s.count != 0 {
		t.Fatal(p, err)
	}
}
