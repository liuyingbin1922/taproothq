package autofillagent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/tmc/langchaingo/llms"

	"github.com/strelov1/freehire/internal/dict/answertopic"
	"github.com/strelov1/freehire/internal/platform/llm"
)

type stubSuggestModel struct {
	resp    string
	err     error
	gotUser string
}

func (m *stubSuggestModel) Call(_ context.Context, _ string, _ ...llms.CallOption) (string, error) {
	return m.resp, m.err
}

func (m *stubSuggestModel) GenerateContent(_ context.Context, msgs []llms.MessageContent, _ ...llms.CallOption) (*llms.ContentResponse, error) {
	for _, msg := range msgs {
		for _, part := range msg.Parts {
			if txt, ok := part.(llms.TextContent); ok {
				m.gotUser += txt.Text + "\n"
			}
		}
	}
	if m.err != nil {
		return nil, m.err
	}
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: m.resp}}}, nil
}

func bankKeyFor(t *testing.T, question string) string {
	t.Helper()
	topic, ok := answertopic.Of(question)
	if !ok {
		t.Fatalf("no topic for %q", question)
	}
	return topic
}

func TestSuggest_GroundsModelValuesAndStampsFrameForm(t *testing.T) {
	m := &stubSuggestModel{resp: `{"suggestions":[
		{"label":"Current city","value":"Berlin"},
		{"label":"Current city","value":"Oslo"},
		{"label":"Desired school","value":"Harvard University"},
		{"label":"How did you hear","value":"ignored second entry"}
	]}`}
	profile := Profile{"location": "Berlin, Germany", "email": "me@example.com"}
	fields := []Field{
		{Label: "Current city", Type: "text", Frame: 3, Form: 2},
		{Label: "Desired school", Type: "text", Frame: 3, Form: 2},
		{Label: "How did you hear", Type: "text", Frame: 3, Form: 2},
	}
	banked := map[string]string{
		bankKeyFor(t, "How did you hear"): "A colleague referral",
	}

	got, err := Suggest(context.Background(), llm.NewWithModel(m), fields, profile, banked)
	if err != nil {
		t.Fatalf("Suggest err: %v", err)
	}
	byLabel := map[string]Suggestion{}
	for _, s := range got {
		byLabel[s.Label] = s
	}
	city, ok := byLabel["Current city"]
	if !ok || city.Value != "Berlin" || city.Frame != 3 || city.Form != 2 || city.Source != SourceProfile {
		t.Fatalf("city suggestion wrong: %+v ok=%v", city, ok)
	}
	if _, ok := byLabel["Desired school"]; ok {
		t.Fatal("ungrounded invented value must be dropped")
	}
	if heard := byLabel["How did you hear"]; heard.Value != "A colleague referral" || heard.Source != SourceBank {
		t.Fatalf("bank recall for unmapped field missing: %+v", heard)
	}
}

func TestSuggest_ModelNeverTicksStandaloneCheckboxes(t *testing.T) {
	m := &stubSuggestModel{resp: `{"suggestions":[
		{"label":"Require sponsorship","value":"true"},
		{"label":"Agree to newsletter","value":"true"}
	]}`}
	profile := Profile{"visa_sponsorship_needed": "Yes"}
	fields := []Field{
		{Label: "Require sponsorship", Type: "checkbox", Frame: 0, Form: 0},
		{Label: "Agree to newsletter", Type: "checkbox", Frame: 0, Form: 0},
	}
	got, err := Suggest(context.Background(), llm.NewWithModel(m), fields, profile, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("checkbox grounding wrong: got=%+v err=%v", got, err)
	}
}

func TestSuggest_NeverRecallsWorkAuthorizationFromBankAndNeverSendsBankToModel(t *testing.T) {
	q := "Are you authorized to work in the country of this role?"
	bankSecret := "BANK_ONLY_SECRET_ANSWER_7741"
	m := &stubSuggestModel{resp: `{"suggestions":[]}`}
	topic := bankKeyFor(t, q)
	fields := []Field{{Label: q, Type: "text", Frame: 0, Form: 0}}
	banked := map[string]string{topic: bankSecret}

	got, err := Suggest(context.Background(), llm.NewWithModel(m), fields, Profile{"email": "a@b.c"}, banked)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	for _, s := range got {
		if s.Value == bankSecret {
			t.Fatal("work-authorization question must never recall a banked answer")
		}
	}
	if strings.Contains(m.gotUser, bankSecret) {
		t.Fatal("bank answers must never be sent to the model prompt")
	}
}

func TestSuggest_ModelErrorStillReturnsBankRecall(t *testing.T) {
	q := "What are your salary expectations?"
	// Salary may or may not be Recallable — pick a neutral topic recallable question instead.
	q = "Which shifts can you work?"
	topic := bankKeyFor(t, q)
	m := &stubSuggestModel{err: errors.New("gateway timeout")}
	fields := []Field{{Label: q, Type: "text", Frame: 1, Form: 4}}
	banked := map[string]string{topic: "Morning shifts"}

	got, err := Suggest(context.Background(), llm.NewWithModel(m), fields, Profile{}, banked)
	if err == nil {
		t.Fatal("expected model error to be surfaced to caller")
	}
	if len(got) != 1 || got[0].Value != "Morning shifts" || got[0].Frame != 1 || got[0].Form != 4 || got[0].Source != SourceBank {
		t.Fatalf("bank recall must survive model failure: %+v", got)
	}
}

func TestSuggest_NilClientStillRecallsBank(t *testing.T) {
	q := "Which shifts can you work?"
	topic := bankKeyFor(t, q)
	got, err := Suggest(context.Background(), nil, []Field{{Label: q}}, Profile{}, map[string]string{topic: "Night"})
	if err != nil || len(got) != 1 || got[0].Value != "Night" {
		t.Fatalf("nil client bank recall: got=%+v err=%v", got, err)
	}
}
