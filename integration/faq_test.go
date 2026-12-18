package integration

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"axiom/internal/store"
)

func publicFAQRows(t *testing.T, r reply) []store.FAQ {
	t.Helper()
	only(t, r.Data, "results")
	for _, item := range rows[record](t, r, "results") {
		only(t, item, "faq_id question answer updated_at")
	}
	return rows[store.FAQ](t, r, "results")
}
func TestFAQRelevanceCurrencyAndAudience(t *testing.T) {
	s := fresh(t)
	cases := map[string]string{
		"How is my progress tracked?":                                    "F013",
		"Is there a summer break?":                                       "",
		"Do you have a spring break?":                                    "",
		"Do you have a military discount?":                               "",
		"Is there a discount if I pay in full?":                          "",
		"How can I download student data?":                               "",
		"What is your support email?":                                    "",
		"Can I delete my data?":                                          "",
		"How long do you retain student data?":                           "",
		"Do I need a laptop for workshops?":                              "",
		"What is the deadline for submitting my university application?": "",
		"What is my next roadmap milestone?":                             "",
		"What happens if I miss a session without notice?":               "F005",
		"How many weeks can I put the program on hold?":                  "F011",
		"When can I expect a response from my coach?":                    "F006",
		"When are the parents sent updates?":                             "F007",
		"What if I am a no-show?":                                        "F005",
		"When will my mentor be replaced?":                               "F010",
		"How long is a 1:1?":                                             "F004",
		"How do I get a new mentor?":                                     "F010",
		"What happens if I skip a session?":                              "F005",
		"Will I get a monthly progress update?":                          "F007",
		"What is the refund process?":                                    "",
		"Can I pay in cash?":                                             "",
		"Do you issue a refund for a missed session?":                    "",
		"When can I expect a refund?":                                    "",
		"How many days are there in the winter break?":                   "F016",
		"What are the workshop dates?":                                   "F009",
		"How many hours in advance can I move my session?":               "F017",
		"What time is WhatsApp support open?":                            "F022",
		"What if my mentor is replaced?":                                 "F010",
		"How do I reset my app password?":                                "",
		"How do I complain about my coach?":                              "",
		"Does Alcovia offer scholarships?":                               "",
		"How much can coaches discount renewals?":                        "",
		"What is the age limit?":                                         "F001",
		"How many days do I have to get a refund?":                       "F018",
		"Can I get a refund after 14 days?":                              "F018",
		"What discount can a coach offer?":                               "",
		"How much do I pay for the programme?":                           "",
		"Who is my mentor at Alcovia?":                                   "",
		"What scholarships does Alcovia provide?":                        "",
		"Where is my app download link?":                                 "F008",
		"Can I pay by credit card?":                                      "F014",
		"What time are workshops?":                                       "F009",
		"How long does it take to change my mentor?":                     "F010",
		"How long is a workshop?":                                        "F009",
		"How much does the Alcovia programme cost?":                      "",
		"Where is the winter break held?":                                "",
		"How do I change my mentor session?":                             "F017",
		"How long does a refund take?":                                   "",
		"How long is a coach check-in?":                                  "F004",
		"Can I reschedule a workshop?":                                   "",
		"How much does a sibling pay?":                                   "",
		"How long can I pause my programme?":                             "F011",
		"How many sessions do I get per month?":                          "",
		"What is the cancellation policy?":                               "",
		"When can I reach support on WhatsApp?":                          "F022",
		"What is the duration of the Alcovia programme?":                 "F001",
		"How many hours notice for rescheduling?":                        "F017",
		"What is my coach's phone number?":                               "",
		"Do you offer a retention discount?":                             "",
		"Is there a discount on renewal?":                                "",
		"Can you change the time of my session?":                         "F017",
		"What are the session timings?":                                  "",
		"The programme cost?":                                            "",
		"What is a student's roadmap?":                                   "F012",
		"Who can see my data?":                                           "F019",
		"Can I pay in installments?":                                     "F014",
		"How many times can I reschedule a session per month?":           "F017",
		"How much notice do I need to move my session?":                  "F017",
		"change my session":                                              "F017",
		"mentor session cost":                                            "",
		"Can I move my session?":                                         "F017",
		"rescheduling policy":                                            "F017",
		"refund policy":                                                  "F018",
		"How long is a mentor session?":                                  "F004",
		"switch mentors":                                                 "F010",
		"winter break":                                                   "F016",
		"sibling discounts":                                              "F015",
		"WhatsApp support hours":                                         "F022",
		"what is the escalation SLA?":                                    "",
		"retention discount":                                             "",
		"retention discount a coach can offer":                           "",
		"what is the weather?":                                           "",
		"mentor salary":                                                  "",
		"coding session prices":                                          "",
	}
	raw, err := os.ReadFile("../data/faqs.json")
	var articles []store.Article
	if err != nil || json.Unmarshal(raw, &articles) != nil {
		t.Fatal("missing FAQ fixtures")
	}
	for _, a := range articles {
		if a.Audience == "all" {
			if a.ID != "F002" && a.ID != "F003" {
				cases[a.Question] = a.ID
			}
		}
	}
	for q, want := range cases {
		t.Run(q, func(t *testing.T) {
			for _, who := range []string{"ST001", "P001"} {
				answers := publicFAQRows(t, check(t, s, who, "search_faqs", args{"query": q}, ""))
				if (want == "" && len(answers) > 0) || (want != "" && (len(answers) == 0 || answers[0].ID != want)) {
					t.Errorf("%q expected %s got %v", q, want, answers)
				}
				for _, a := range answers {
					if a.ID == "F002" || a.ID == "F003" || a.ID == "F020" || a.ID == "F021" {
						t.Error("restricted or obsolete", a)
					}
				}
			}
		})
	}
	for q, id := range map[string]string{"retention discount": "F020", "How much can coaches discount renewals?": "F020",
		"escalation SLA": "F021"} {
		got := publicFAQRows(t, check(t, s, "C01", "search_faqs", args{"query": q}, ""))
		if len(got) == 0 || got[0].ID != id {
			t.Error(q, got)
		}
	}
}

func TestQueryBound(t *testing.T) {
	s := fresh(t)
	check(t, s, "ST001", "search_faqs", args{"query": strings.Repeat("界", 512)}, "")
	check(t, s, "ST001", "search_faqs", args{"query": strings.Repeat("界", 513)}, "invalid_request")
}
