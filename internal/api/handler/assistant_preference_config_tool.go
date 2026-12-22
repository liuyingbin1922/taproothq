package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/strelov1/freehire/internal/ai/assistant"
	"github.com/strelov1/freehire/internal/identity/userprofile"
)

var preferenceConfigFields = []string{
	"remote_only", "employment_types", "seniority", "locations", "blocked_locations", "exclude",
	"role_keywords", "skills", "search_queries", "min_score", "digest_threshold",
}

func (h *assistantHandlers) getPreferenceConfigTool() assistant.Tool {
	return assistant.Tool{
		Name: "get_preference_config", Title: "Read my preference scoring config", Effect: assistant.EffectReads,
		Description: "Read the candidate-owned preference scoring configuration: weighted roles and skills, " +
			"locations, exclusions, search queries and score thresholds. This is independent of the professional " +
			"profile returned by get_profile. Takes no arguments.",
		Schema: assistant.EmptySchema,
		Run: func(ctx context.Context, userID int64, _ json.RawMessage) (any, error) {
			if h.profile == nil || h.profile.preferences == nil {
				return nil, unavailable("the preference config")
			}
			return h.profile.preferences.Get(ctx, userID)
		},
	}
}

func (h *assistantHandlers) replacePreferenceConfigTool() assistant.Tool {
	stringsSchema := func(description string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
	}
	weightedSchema := func(description string) map[string]any {
		return map[string]any{
			"type": "array", "description": description,
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"term":   map[string]any{"type": "string", "description": "Role or skill text to match."},
					"weight": map[string]any{"type": "number", "minimum": 1, "maximum": 100},
				},
				"required": []string{"term", "weight"}, "additionalProperties": false,
			},
		}
	}
	return assistant.Tool{
		Name: "replace_preference_config", Title: "Replace my preference scoring config", Effect: assistant.EffectOverwrites,
		Description: "Replace the candidate-owned preference scoring configuration. This changes their account, " +
			"so explain the change and get their agreement first. Call get_preference_config and send EVERY field, " +
			"including fields that stay unchanged; a partial document is refused rather than clearing omitted fields. " +
			"This does not change the professional profile, CV documents, or job-feed ordering.",
		Idempotent: true,
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"remote_only":       map[string]any{"type": "boolean"},
				"employment_types":  stringsSchema("Employment types to reward."),
				"seniority":         stringsSchema("Seniority levels to reward."),
				"locations":         stringsSchema("Preferred regions, countries, or location text."),
				"blocked_locations": stringsSchema("Locations to penalize."),
				"exclude":           stringsSchema("Title keywords that exclude a vacancy."),
				"role_keywords":     weightedSchema("Weighted role signals."),
				"skills":            weightedSchema("Weighted skill signals."),
				"search_queries":    stringsSchema("Saved free-text search queries."),
				"min_score":         map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
				"digest_threshold":  map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
			},
			"required": preferenceConfigFields, "additionalProperties": false,
		},
		Run: func(ctx context.Context, userID int64, raw json.RawMessage) (any, error) {
			if h.profile == nil || h.profile.preferences == nil {
				return nil, unavailable("the preference config")
			}
			config, err := decodeCompletePreferenceConfig(raw)
			if err != nil {
				return nil, err
			}
			saved, err := h.profile.preferences.Save(ctx, userID, config)
			if errors.Is(err, userprofile.ErrInvalidPreferenceConfig) {
				return nil, fmt.Errorf("%w: %v", assistant.ErrInvalidArguments, err)
			}
			return saved, err
		},
	}
}

func decodeCompletePreferenceConfig(raw json.RawMessage) (userprofile.PreferenceConfig, error) {
	var provided map[string]json.RawMessage
	if err := json.Unmarshal(raw, &provided); err != nil {
		return userprofile.PreferenceConfig{}, fmt.Errorf("%w: %v", assistant.ErrInvalidArguments, err)
	}
	var missing []string
	for _, field := range preferenceConfigFields {
		if _, ok := provided[field]; !ok {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		return userprofile.PreferenceConfig{}, fmt.Errorf("%w: missing required fields: %s; call get_preference_config and send the whole document", assistant.ErrInvalidArguments, strings.Join(missing, ", "))
	}
	var config userprofile.PreferenceConfig
	if err := assistant.DecodeArgs(raw, &config); err != nil {
		return userprofile.PreferenceConfig{}, err
	}
	return config, nil
}
