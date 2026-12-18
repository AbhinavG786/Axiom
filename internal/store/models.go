package store

import "time"

// Only load fields needed for a tool. Contact details and internal notes never enter the service.
type Student struct {
	ID     string `json:"student_id"`
	Name   string `json:"name"`
	Grade  int    `json:"grade"`
	Coach  string `json:"coach_id"`
	Status string `json:"status"`
}

type Session struct {
	ID         string    `json:"session_id"`
	Student    string    `json:"student_id"`
	Type       string    `json:"type"`
	MentorName string    `json:"mentor_name"`
	Start      time.Time `json:"start"`
	Minutes    int       `json:"duration_min"`
	Status     string    `json:"status"`
	Summary    *string   `json:"summary"`
}

type Booking struct {
	Session
	Mentor string  `json:"mentor_id"`
	Family *string `json:"summary_for_family"`
}

type Entry struct {
	ID      string `json:"log_id"`
	Student string `json:"student_id"`
	Date    string `json:"date"`
	Text    string `json:"text"`
}

type Roadmap struct {
	Student string `json:"student_id"`
	Updated string `json:"updated_at"`
	Goals   []struct {
		ID         string `json:"goal_id"`
		Title      string `json:"title"`
		Milestones []struct {
			ID     string `json:"milestone_id"`
			Title  string `json:"title"`
			Status string `json:"status"`
			Due    string `json:"due_date"`
		} `json:"milestones"`
	} `json:"goals"`
}

type FAQ struct {
	ID       string `json:"faq_id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Updated  string `json:"updated_at"`
}

type Article struct {
	FAQ
	Category string `json:"category"`
	Audience string `json:"audience"`
}

type Identity struct {
	ID   string `json:"caller_id"`
	Role string `json:"role"`
}

type Request struct {
	Identity
	Args map[string]string `json:"args"`
}

type Action struct {
	Request
	Tool     string     `json:"tool"`
	At       time.Time  `json:"timestamp"`
	Student  string     `json:"student_id"`
	Old      *time.Time `json:"old_start,omitempty"`
	New      *time.Time `json:"new_start,omitempty"`
	Task     string     `json:"task_id,omitempty"`
	Coach    string     `json:"coach_id,omitempty"`
	Feedback string     `json:"feedback_id,omitempty"`
}

type Dataset struct {
	Now      time.Time
	Students []Student
	ByID     map[string]Student
	Scope    map[Identity][]string
	Roadmaps []Roadmap
	Entries  []Entry
	FAQs     []Article
	Original map[string]Booking
}
