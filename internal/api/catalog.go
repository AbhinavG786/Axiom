package api

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"axiom/internal/service"
)

type field struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	MaxLength   int      `json:"maxLength,omitempty"`
	Pattern     string   `json:"pattern"`
	Format      string   `json:"format,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

type schema struct {
	Type       string           `json:"type"`
	Properties map[string]field `json:"properties"`
	Required   []string         `json:"required"`
	Extra      bool             `json:"additionalProperties"`
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Schema      schema `json:"parameters"`
}

func define(name, description string, required, optional []string) tool {
	props := map[string]field{}
	for _, k := range append(required, optional...) {
		p := fields[k]
		if k == "query" {
			p.MaxLength = 512
		}
		if k == "new_datetime" {
			p.Pattern = timestamp.String()
		}
		props[k] = p
	}
	return tool{name, description + " Stop on forbidden. Correct arguments on invalid_request.", schema{"object", props, required, false}}
}

func str(description string) field {
	return field{Type: "string", Description: description, Pattern: `\S`}
}

func dateField(description, format string) field {
	p := str(description)
	p.Format = format
	return p
}

var fields = map[string]field{
	"student_id":   str("Exact student_id from list_students. Never guess an ID."),
	"name":         str("Partial or full name, case insensitive."),
	"status":       {Type: "string", Description: "Filter by time. Omit for complete recorded history including cancellations.", Enum: []string{"upcoming", "past"}, Pattern: `\S`},
	"from":         dateField("First included date (YYYY-MM-DD).", "date"),
	"to":           dateField("Last included date (YYYY-MM-DD).", "date"),
	"query":        str("A single programme question or specific topic."),
	"session_id":   str("Exact session_id from list_sessions for the intended student."),
	"new_datetime": dateField("Confirmed RFC3339 start with offset, e.g. 2026-12-28T17:30:00+05:30.", "date-time"),
	"reason":       str("Short reason for requesting help, e.g. mentor_change."),
	"summary":      str("Factual description of the issue and requested outcome."),
	"text":         str("The caller's feedback or complaint, in their own words."),
}

func catalog(now time.Time) []tool {
	clock := " Resolve relative dates from " + now.Format(time.RFC3339) + " (" + now.Location().String() + ")."
	return []tool{
		define("list_students", "Resolve students accessible to the caller. Empty means no match. If several match, ask which one before choosing an ID.", []string{}, []string{"name"}),
		define("get_roadmap", "Read a student's goals, milestones, recorded statuses and due dates. On not_found report the missing plan. On needs_clarification ask the coach to confirm the disputed status before claiming completion."+clock, []string{"student_id"}, nil),
		define("list_sessions", "Read sessions earliest first. Use upcoming for future scheduled appointments, past for earlier starts. Unfiltered history includes cancellations and disputed bookings. On needs_clarification confirm winter-break appointments with the coach before advising attendance. Null summary means none recorded."+clock, []string{"student_id"}, []string{"status"}),
		define("get_progress", "Read progress notes oldest first. Either inclusive date bound may be omitted. Empty means no notes in range. Never infer lack of progress from missing notes."+clock, []string{"student_id"}, []string{"from", "to"}),
		define("search_faqs", "Search general programme policies, best match first. Use get_roadmap, get_progress or list_sessions for personal questions. Empty means no supported answer. Never infer eligibility or authorize an action from a policy alone.", []string{"query"}, nil),
		define("reschedule_session", "Use list_sessions first. Move one active student's future appointment only after the caller confirms the session and time. "+service.NoticeRule()+" "+service.LimitRule()+" Closed "+service.Closure+". On needs_clarification ask for a free slot or confirm enrolment for dates beyond a year. Success changes the booking without sending a message."+clock, []string{"session_id", "new_datetime"}, nil),
		define("escalate_to_coach", "Create a task for the assigned coach when human follow-up is requested. The destination is automatic. Give a meaningful reason and summary. Ask for missing details instead of submitting placeholders. On needs_clarification verify the coach assignment. No message is sent. Do not repeat a successful call.", []string{"student_id", "reason", "summary"}, nil),
		define("log_feedback", "Record a comment or complaint once. This saves feedback without sending messages or creating tasks. Use escalate_to_coach for requested follow-up.", []string{"student_id", "text"}, nil),
	}
}

func (t tool) validate(args map[string]string) *service.Problem {
	for _, k := range t.Schema.Required {
		if args[k] == "" {
			return service.Invalid("Required argument missing: " + k)
		}
	}
	for k, v := range args {
		p, ok := t.Schema.Properties[k]
		if !ok || strings.TrimSpace(v) == "" {
			return service.Invalid("Use only documented arguments with nonblank string values.")
		}
		if p.MaxLength > 0 && utf8.RuneCountInString(v) > p.MaxLength {
			return service.Invalid("Shorten the query to one question (512 characters maximum).")
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, v) {
			return service.Invalid("Use upcoming or past, or omit status.")
		}
		if p.Format == "date" {
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return service.Invalid("Use YYYY-MM-DD dates.")
			}
		}
		if p.Format == "date-time" {
			if _, err := time.Parse(time.RFC3339, v); err != nil || !timestamp.MatchString(v) {
				return service.Invalid("Use RFC3339 with an explicit timezone.")
			}
		}
	}
	if args["to"] != "" && args["from"] > args["to"] {
		return service.Invalid("from cannot follow to.")
	}
	return nil
}

var timestamp = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)
