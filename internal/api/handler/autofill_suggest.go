package handler

import (
	"context"
	"log"

	"github.com/strelov1/freehire/internal/ai/autofillagent"
	"github.com/strelov1/freehire/internal/api/apigen"
	"github.com/strelov1/freehire/internal/platform/llm"
)

const suggestMaxLabelRunes = 300

// SuggestAutofill proposes values for form fields the browser extension already read from
// its own DOM and returns them for review. Unlike RunAutofill it never touches the page,
// needs no browser-tool relay socket and has no degraded browser-not-attached mode; the
// caller reviews/edits the proposals and writes them through its own content script.
func (h *autofillHandlers) SuggestAutofill(ctx context.Context, req *apigen.AutofillSuggestRequest) (*apigen.SuggestAutofillOK, error) {
	userID, err := requireUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	fields := make([]autofillagent.Field, 0, len(req.Fields))
	for _, f := range req.Fields {
		label := llm.TrimTruncateRunes(f.Label, suggestMaxLabelRunes)
		if label == "" {
			continue
		}
		var opts []string
		for i, o := range f.Options {
			if i >= 100 {
				break
			}
			if trimmed := llm.TrimTruncateRunes(o, 120); trimmed != "" {
				opts = append(opts, trimmed)
			}
		}
		frame, form := 0, 0
		if f.Frame.Set {
			frame = int(f.Frame.Value)
		}
		if f.Form.Set {
			form = int(f.Form.Value)
		}
		fields = append(fields, autofillagent.Field{
			Label:    label,
			Type:     f.Type.Value,
			Value:    f.Value.Value,
			Required: f.Required.Value,
			Combo:    f.Combo.Value,
			Options:  opts,
			Frame:    frame,
			Form:     form,
		})
	}

	profile, err := h.autofillProfile(ctx, userID)
	if err != nil {
		return nil, err
	}

	model, err := h.llm.bind(ctx, userID, llm.Feature(tagAutofill))
	if err != nil {
		return nil, err
	}

	suggestions, modelErr := autofillagent.Suggest(
		ctx,
		model,
		fields,
		autofillagent.Profile(profile.Fields()),
		autofillagent.Banked(profile.BankAnswers),
	)
	if modelErr != nil {
		// The model leg is an enhancement over profile and bank suggestions; bank recall
		// already landed in suggestions, so serve them rather than failing the preview.
		log.Printf("autofill suggest: model batch failed, serving bank recall only (user %d): %v", userID, modelErr)
	}

	out := make([]apigen.AutofillSuggestion, 0, len(suggestions))
	for _, s := range suggestions {
		out = append(out, apigen.AutofillSuggestion{
			Label:  s.Label,
			Value:  s.Value,
			Frame:  int32(s.Frame),
			Form:   int32(s.Form),
			Source: s.Source,
		})
	}
	return &apigen.SuggestAutofillOK{Data: out}, nil
}
