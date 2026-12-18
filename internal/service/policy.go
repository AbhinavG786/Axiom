package service

import (
	"fmt"
	"time"

	"axiom/internal/store"
)

const Notice = 12 * time.Hour
const Limit = 3
const Closure = "30 December through 3 January IST"

func NoticeRule() string {
	return fmt.Sprintf("Both starts require at least %d hours' notice.", int(Notice/time.Hour))
}

func LimitRule() string {
	return fmt.Sprintf("At most %d changes per student per IST calendar month.", Limit)
}

func monthKey(id string, at time.Time) string { return id + "/" + at.Format("2006-01") }

func (s *Service) checkMove(b store.Booking, st store.Student, start, now time.Time) *Problem {
	if st.Status != "active" || b.Status != "scheduled" || !b.Start.After(now) {
		return deny("Only future scheduled sessions for active students can be moved.")
	}
	if !start.After(now) || start.Equal(b.Start) {
		return Invalid("Choose a different future time.")
	}
	if b.Start.Sub(now) < Notice || start.Sub(now) < Notice {
		return deny(NoticeRule())
	}
	if winter(start, b.Minutes) {
		return deny("No sessions during winter break, " + Closure + ".")
	}
	if s.moves[monthKey(st.ID, now)] >= Limit {
		return deny("Allowance exhausted. " + LimitRule())
	}
	// The dataset describes a year-long programme but gives no individual expiry dates.
	if start.After(now.AddDate(1, 0, 0)) {
		return clarify("This date is beyond a programme year. Confirm enrolment and scheduling with the coach.")
	}
	end := start.Add(time.Duration(b.Minutes) * time.Minute)
	for _, other := range s.current {
		if other.ID == b.ID || other.Status != "scheduled" || (other.Student != st.ID && other.Mentor != b.Mentor) {
			continue
		}
		if other.Start.Before(end) && start.Before(other.Start.Add(time.Duration(other.Minutes)*time.Minute)) {
			return clarify("The student or mentor is unavailable. Ask for another time.")
		}
	}
	return nil
}

func winter(start time.Time, minutes int) bool {
	year := start.Year()
	if start.Month() == time.January {
		year--
	}
	begin := time.Date(year, 12, 30, 0, 0, 0, 0, start.Location())
	return start.Before(begin.AddDate(0, 0, 5)) && start.Add(time.Duration(minutes)*time.Minute).After(begin)
}
