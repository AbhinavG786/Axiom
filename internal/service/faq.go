package service

import (
	"slices"
	"strings"
	"unicode"

	"axiom/internal/store"
)

type terms map[string]bool

func (t terms) any(words ...string) bool {
	for _, w := range words {
		if t[w] {
			return true
		}
	}
	return false
}

var synonyms = map[string]string{
	"skip": "miss", "skipped": "miss", "replaced": "change", "replacement": "change",
	"response": "reply", "replies": "reply", "updates": "update", "timings": "time", "dates": "date",
	"classes": "session", "saturdays": "saturday", "hours": "hour", "weeks": "week",
	"card": "cards", "instalment": "instalments", "installments": "instalments", "installment": "instalments", "install": "download",
	"holiday": "break", "holidays": "break", "closure": "break", "goals": "goal", "helpdesk": "support",
	"costs": "cost", "prices": "price", "pricing": "price", "protects": "protected",
	"renewals": "renewal", "acknowledgment": "acknowledged", "resolution": "resolved",
	"month": "monthly", "moving": "reschedule",
	"changes": "change", "cancellation": "cancel",
	"refunds": "refund", "reimbursement": "refund", "moneyback": "refund", "program": "programme",
	"rescheduling": "reschedule", "rescheduled": "reschedule", "move": "reschedule", "postpone": "reschedule", "shift": "reschedule", "rebook": "reschedule",
	"sessions": "session", "appointment": "session", "appointments": "session", "meeting": "session",
	"length": "duration", "long": "duration", "minutes": "duration", "last": "duration",
	"switch": "change", "replace": "change", "different": "change", "changing": "change",
	"missed": "miss", "misses": "miss", "missing": "miss", "mentors": "mentor", "coaches": "coach",
	"reach": "contact", "message": "contact", "parents": "parent", "reports": "report",
	"tracking": "track", "tracked": "track", "workshop": "workshops", "milestones": "milestone",
	"paused": "pause", "freeze": "pause", "pay": "payment", "payments": "payment", "methods": "method",
	"siblings": "sibling", "discounts": "discount", "privacy": "protected", "protect": "protected",
	"escalations": "escalation", "certificates": "certificate", "applications": "application", "college": "university",
}

func tokenize(text string) terms {
	tokens := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	// Preserve compound meanings before reducing a query to individual terms.
	words := " " + strings.Join(tokens, " ") + " "
	phrases := terms{
		"oneOnOne":  strings.Contains(words, " 1 1 ") || strings.Contains(words, " one on one "),
		"noShow":    strings.Contains(words, " no show ") || strings.Contains(words, " noshow "),
		"onHold":    strings.Contains(words, " on hold "),
		"newMentor": strings.Contains(words, " new mentor "),
	}
	out := terms{}
	for k, match := range phrases {
		if match {
			out[k] = true
		}
	}
	for _, w := range tokens {
		if v, ok := synonyms[w]; ok {
			w = v
		}
		out[w] = true
	}
	return out
}

// Match the specific question before ranking. For example, a workshop FAQ
// covers timing, and a payment FAQ cannot establish eligibility for a discount.
func relevant(q, question, answer terms) bool {
	switch {
	case q.any("cost", "price", "salary", "phone", "address", "email", "cancel", "location", "venue", "weather"):
		return false
	case q.any("data", "protected", "visible") || q["who"] && q.any("access", "see"):
		access := q.any("protected", "visible", "access", "see", "view", "shared", "private", "safe")
		return question["protected"] && access && !q.any("retention", "retain", "delete", "export", "download", "erase", "stored")
	case q["refund"] || q["money"] && q["back"]:
		return question["refund"] && !q.any("take", "processing", "arrive", "status", "expect", "process", "miss", "issued")
	case q.any("retention", "renewal") || q["discount"] && q["coach"] && !q["sibling"]:
		return question["retention"]
	case q["sibling"] || q["second"] && q["child"]:
		return question["sibling"] && (q["discount"] || !q["payment"])
	case q["discount"]:
		return question["sibling"] && q["family"]
	case q.any("sla", "escalation", "acknowledged", "resolved"):
		return question["escalation"]
	case q["workshops"]:
		timing := q.any("when", "date", "time", "duration", "schedule", "frequency", "often", "saturday", "day", "days", "hour", "held")
		return question["workshops"] && (timing || len(q) == 1) && !q.any("where", "reschedule", "recording", "miss", "online", "attendance")
	case q.any("summer", "spring", "autumn", "fall") && q["break"]:
		return false
	case q["winter"] || q["december"] && q["january"]:
		return question["winter"] && !q["where"]
	case q["pause"] || q["onHold"]:
		return question["pause"]
	// A missed session without notice has its own policy.
	case q["miss"] || q["noShow"]:
		return question["miss"] && q.any("session", "mentor", "noShow", "class")
	case q["reschedule"] || q["notice"] || q["change"] && q["session"]:
		return question["reschedule"]
	case q["newMentor"] || q["change"] && q["mentor"]:
		return question["change"] && question["mentor"]
	case q.any("payment", "upi", "cards", "banking", "instalments"):
		return question["payment"] && !q.any("cash", "cheque", "crypto", "paypal") && !(q["how"] && q["much"])
	case q["app"] && q.any("download", "link", "get"):
		return question["download"]
	case q.any("support", "whatsapp"):
		return question["support"] && q.any("hour", "time", "open", "available", "contact", "sunday", "weekend", "when", "whatsapp")
	case q.any("contact", "reply", "respond") && q["coach"]:
		return question["contact"]
	case q["report"] || q.any("progress", "update") && q.any("parent", "monthly"):
		return question["report"]
	case q.any("track", "progress"):
		return question["track"] && (q["track"] || !q.any("my", "mine", "child"))
	case q.any("roadmap", "milestone", "goal"):
		return question["roadmap"] && !q.any("my", "mine", "next", "remaining", "left", "overdue", "completed")
	case q.any("university", "application"):
		return question["university"] && !q.any("deadline", "date", "when", "status", "admission")
	case q.any("certificate", "portfolio"):
		return question["certificate"] && !q.any("download", "where", "lost")
	case q["duration"] && q.any("mentor", "session", "check", "coach", "oneOnOne"):
		return question["duration"] && answer["duration"]
	case q.any("age", "ages", "teens") || q.any("programme", "alcovia") && q.any("duration", "about", "what", "explain", "describe"):
		return question["programme"] && question["alcovia"] && !q.any("fee", "fees", "join", "start", "time", "schedule", "session", "mentor", "coach", "office", "scholarships", "scholarship")
	}
	return false
}

func (s *Service) search(query, role string) []store.FAQ {
	type match struct {
		faq   store.FAQ
		score int
	}
	q := tokenize(query)
	var matches []match
	for _, a := range s.data.FAQs {
		if a.Audience != "all" && !(role == "coach" && a.Audience == "internal") {
			continue
		}
		question, answer := tokenize(a.Question), tokenize(a.Answer)
		exact := strings.EqualFold(strings.TrimSpace(query), a.Question)
		if !exact && !relevant(q, question, answer) {
			continue
		}
		score := 0
		if exact {
			score += 100
		}
		for w := range q {
			if question[w] {
				score += 3
			}
			if answer[w] {
				score++
			}
			if w == a.Category {
				score += 2
			}
		}
		matches = append(matches, match{a.FAQ, score})
	}
	slices.SortFunc(matches, func(a, b match) int {
		if a.score == b.score {
			return strings.Compare(a.faq.ID, b.faq.ID)
		}
		return b.score - a.score
	})
	result := []store.FAQ{}
	for _, m := range matches {
		result = append(result, m.faq)
	}
	return result
}
