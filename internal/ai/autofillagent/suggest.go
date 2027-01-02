package autofillagent

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/strelov1/freehire/internal/dict/answertopic"
	"github.com/strelov1/freehire/internal/platform/llm"
)

// Where a Suggestion's value came from.
const (
	SourceProfile = "profile"
	SourceBank    = "bank"
)

// SuggestMaxFields caps one batch so a pathological page cannot turn a preview into an
// unbounded model prompt.
const SuggestMaxFields = 120

// Suggestion is one proposed value for a field the caller read from its own DOM. Unlike
// Run it writes nothing to the browser: the caller shows the proposals for review and
// fills the ones the person kept.
type Suggestion struct {
	Label  string
	Value  string
	Frame  int
	Form   int
	Source string
}

const suggestSystemPrompt = `You map a candidate's profile onto job-application form questions.

You are given form fields (label, type, required, options where already visible, combo for
custom dropdowns) and the candidate's canonical profile fields. Return values only for the
questions the profile genuinely answers.

Rules:
- Ground every value in the profile. Never invent a fact, number, employer, degree or date.
  Leave a question out entirely when the profile does not answer it.
- Where options are listed for a single-choice field, value must be one of those options.
- Never return values for a single checkbox (type "checkbox" with no options list); leave those out.
- For a custom dropdown (combo true), return the short option text to look for among its
  options (for example "Germany" or "Yes"), grounded in the profile. Never return "".
- A value may be part of a profile value (for example city "Berlin" from location
  "Berlin, Germany"). Never invent numbers that are absent from the profile.
- Copy each label verbatim.

Respond with JSON: {"suggestions":[{"label":"...","value":"..."}]}`

// Suggest proposes values for fields from the canonical profile (via one model call) and
// recalls the caller's own banked answers by question topic for the rest.
//
// Grounding and bank rules are the same ones Run enforces:
//   - model values must pass groundedValue against profile.Fields(), and standalone
//     checkboxes are never proposed by the model (only multi-option checkbox groups);
//     BankAnswers never enter the model prompt;
//   - bank recall uses answertopic.Of and only when answertopic.Recallable(question), and
//     runs after the profile-backed plan so structured profile facts win over free text.
//
// A model failure is not fatal to a preview: bank recall still runs and its suggestions
// are returned alongside err so the caller can log the model fault without failing the user.
func Suggest(ctx context.Context, client *llm.Client, fields []Field, profile Profile, banked Banked) ([]Suggestion, error) {
	fields = capAndDedupeFields(fields)
	out := make([]Suggestion, 0, len(fields))
	if len(fields) == 0 {
		return out, nil
	}

	answered := make(map[int]bool)
	var modelErr error

	if client != nil {
		byLabel := indexFieldsByLabel(fields)
		planned, err := callSuggestModel(ctx, client, fields, profile)
		modelErr = err
		for _, fill := range planned {
			value := strings.TrimSpace(fill.Value)
			if value == "" {
				continue
			}
			for _, idx := range byLabel[normalizeSuggestLabel(fill.Label)] {
				if answered[idx] {
					continue
				}
				field := fields[idx]
				if !suggestionGrounded(profile, field, value) {
					continue
				}
				answered[idx] = true
				out = append(out, Suggestion{
					Label:  field.Label,
					Value:  value,
					Frame:  field.Frame,
					Form:   field.Form,
					Source: SourceProfile,
				})
			}
		}
	}

	for i, f := range fields {
		if answered[i] || len(banked) == 0 {
			continue
		}
		topic, ok := answertopic.Of(f.Label)
		if !ok || !answertopic.Recallable(f.Label) {
			continue
		}
		answer := strings.TrimSpace(banked[topic])
		if answer == "" {
			continue
		}
		answered[i] = true
		out = append(out, Suggestion{Label: f.Label, Value: answer, Frame: f.Frame, Form: f.Form, Source: SourceBank})
	}
	return out, modelErr
}

func callSuggestModel(ctx context.Context, client *llm.Client, fields []Field, profile Profile) ([]Fill, error) {
	type wireField struct {
		Label    string   `json:"label"`
		Type     string   `json:"type,omitempty"`
		Required bool     `json:"required,omitempty"`
		Combo    bool     `json:"combo,omitempty"`
		Options  []string `json:"options,omitempty"`
	}
	wire := make([]wireField, 0, len(fields))
	for _, f := range fields {
		wire = append(wire, wireField{Label: f.Label, Type: f.Type, Required: f.Required, Combo: f.Combo, Options: f.Options})
	}
	user, err := json.Marshal(map[string]any{"fields": wire, "profile": profile})
	if err != nil {
		return nil, err
	}
	raw, err := client.GenerateJSON(ctx, suggestSystemPrompt, string(user))
	if err != nil {
		return nil, err
	}
	var answer struct {
		Suggestions []Fill `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(llm.StripJSONFence(raw)), &answer); err != nil {
		return nil, err
	}
	return answer.Suggestions, nil
}

func suggestionGrounded(profile Profile, field Field, value string) bool {
	// An isolated checkbox's value ("true"/"false") carries no semantic words, so any
	// word-run check would either reject every tick or accept every tick from one "Yes"
	// elsewhere in the profile. Standalone checkboxes are left to explicit profile keys.
	if field.Type == "checkbox" && len(field.Options) == 0 {
		return false
	}
	return groundedValue(profile, value)
}

func normalizeSuggestLabel(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func indexFieldsByLabel(fields []Field) map[string][]int {
	m := make(map[string][]int, len(fields))
	for i, f := range fields {
		k := normalizeSuggestLabel(f.Label)
		m[k] = append(m[k], i)
	}
	return m
}

func capAndDedupeFields(fields []Field) []Field {
	seen := make(map[string]bool, len(fields))
	out := make([]Field, 0, min(len(fields), SuggestMaxFields))
	for _, f := range fields {
		f.Label = strings.TrimSpace(f.Label)
		if f.Label == "" {
			continue
		}
		key := strings.Join([]string{normalizeSuggestLabel(f.Label), strconv.Itoa(f.Frame), strconv.Itoa(f.Form)}, "|")
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
		if len(out) >= SuggestMaxFields {
			break
		}
	}
	return out
}
