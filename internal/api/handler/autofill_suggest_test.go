package handler

import (
	"context"
	"testing"

	"github.com/tmc/langchaingo/llms"

	"github.com/strelov1/freehire/internal/ai/plan"
	"github.com/strelov1/freehire/internal/api/apigen"
	"github.com/strelov1/freehire/internal/api/candidateprofile"
	"github.com/strelov1/freehire/internal/candidate/cv"
	"github.com/strelov1/freehire/internal/candidate/resumeextract"
	"github.com/strelov1/freehire/internal/dict/answertopic"
	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/ingest/screeninganswers"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/llm"
)

type suggestFakeCV struct {
	rec cv.Record
	ok  bool
}

func (f suggestFakeCV) BaseCV(context.Context, int64) (cv.Record, bool, error) {
	return f.rec, f.ok, nil
}

type suggestFakeResume struct{}

func (suggestFakeResume) Structured(context.Context, int64) (resumeextract.Structured, bool, error) {
	return resumeextract.Structured{}, false, nil
}

type suggestFakeAccount struct{}

func (suggestFakeAccount) GetUserByID(_ context.Context, id int64) (db.GetUserByIDRow, error) {
	return db.GetUserByIDRow{ID: id, Email: "account@example.com"}, nil
}

type suggestFakeScreening struct{}

func (suggestFakeScreening) Get(context.Context, int64) (screeninganswers.Answers, error) {
	return screeninganswers.Answers{}, screeninganswers.ErrNotFound
}

type suggestFakeBank struct{ m map[string]string }

func (f suggestFakeBank) Sendable(context.Context, int64) (map[string]string, error) { return f.m, nil }

type suggestHandlerModel struct{ resp string }

func (m suggestHandlerModel) Call(context.Context, string, ...llms.CallOption) (string, error) {
	return m.resp, nil
}

func (m suggestHandlerModel) GenerateContent(context.Context, []llms.MessageContent, ...llms.CallOption) (*llms.ContentResponse, error) {
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: m.resp}}}, nil
}

func TestSuggestAutofill_ReturnsGroundedAndBankSuggestions(t *testing.T) {
	shiftTopic, ok := answertopic.Of("Which shifts can you work?")
	if !ok {
		t.Fatal("expected shift question to fold to a topic")
	}
	h := &autofillHandlers{
		profiles: candidateprofile.NewAssembler(
			suggestFakeCV{ok: true, rec: cv.Record{Document: cv.Document{Header: cv.Header{
				FullName: "Ada Lovelace", Email: "ada@example.com", Location: "London, UK",
			}}}},
			suggestFakeResume{}, suggestFakeAccount{}, suggestFakeScreening{},
			suggestFakeBank{m: map[string]string{shiftTopic: "Early shifts"}},
		),
		llm: llmBinding{client: llm.NewWithModel(suggestHandlerModel{resp: `{"suggestions":[{"label":"City","value":"London"},{"label":"School","value":"Oxford"}]}`})},
	}
	ctx := context.WithValue(plan.WithPaidAI(context.Background()), auth.LocalsUserID, int64(7))

	got, err := h.SuggestAutofill(ctx, &apigen.AutofillSuggestRequest{
		Fields: []apigen.AutofillSuggestField{
			{Label: "City", Type: apigen.OptString{Value: "text", Set: true}, Frame: apigen.OptInt32{Value: 2, Set: true}, Form: apigen.OptInt32{Value: -1, Set: true}},
			{Label: "School"},
			{Label: "Which shifts can you work?"},
		},
	})
	if err != nil {
		t.Fatalf("SuggestAutofill err: %v", err)
	}
	// School is ungrounded; city is grounded. Bank topic key depends on dictionary fold.
	foundCity := false
	for _, s := range got.Data {
		if s.Label == "City" {
			foundCity = s.Value == "London" && s.Frame == 2 && s.Form == -1 && s.Source == "profile"
		}
		if s.Label == "School" {
			t.Fatalf("ungrounded school suggested: %+v", s)
		}
	}
	if !foundCity {
		t.Fatalf("grounded city suggestion missing: %+v", got.Data)
	}
	foundBank := false
	for _, s := range got.Data {
		if s.Label == "Which shifts can you work?" && s.Value == "Early shifts" && s.Source == "bank" {
			foundBank = true
		}
	}
	if !foundBank {
		t.Fatalf("bank recall suggestion missing: %+v", got.Data)
	}
}

func TestSuggestAutofill_RefusesModelBindingWithoutPaidContext(t *testing.T) {
	h := &autofillHandlers{
		profiles: candidateprofile.NewAssembler(
			suggestFakeCV{}, suggestFakeResume{}, suggestFakeAccount{}, suggestFakeScreening{}, suggestFakeBank{},
		),
		llm: llmBinding{client: llm.NewWithModel(suggestHandlerModel{resp: `{"suggestions":[]}`})},
	}
	ctx := context.WithValue(context.Background(), auth.LocalsUserID, int64(7))
	if _, err := h.SuggestAutofill(ctx, &apigen.AutofillSuggestRequest{
		Fields: []apigen.AutofillSuggestField{{Label: "Email"}},
	}); err == nil {
		t.Fatal("model binding without paid-AI context must fail closed")
	}
}
