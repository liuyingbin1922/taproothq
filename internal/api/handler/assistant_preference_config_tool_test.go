package handler

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/strelov1/freehire/internal/ai/assistant"
	"github.com/strelov1/freehire/internal/identity/userprofile"
)

func preferenceToolHandlers(repo *preferenceConfigRepo) *assistantHandlers {
	return &assistantHandlers{profile: &profileHandlers{preferences: userprofile.NewPreferenceService(repo)}}
}

func TestPreferenceConfigTools_AreScopedToGeneralChat(t *testing.T) {
	tests := []struct {
		name string
		sess assistant.Session
		want bool
	}{
		{name: "general chat", sess: assistant.Session{Preset: assistant.PresetChat}, want: true},
		{name: "shortlist", sess: assistant.Session{Preset: assistant.PresetChat, SearchContext: &assistant.SearchContext{Query: "go"}}},
		{name: "tailor", sess: assistant.Session{Preset: assistant.PresetTailor}},
		{name: "support", sess: assistant.Session{Preset: assistant.PresetSupport}},
		{name: "browse", sess: assistant.Session{Preset: assistant.PresetBrowse}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			names := presetAPI().registry(tt.sess, uuid.New()).Names()
			for _, name := range []string{"get_preference_config", "replace_preference_config"} {
				if got := slices.Contains(names, name); got != tt.want {
					t.Errorf("%s registered = %v, want %v", name, got, tt.want)
				}
			}
		})
	}
}

func TestGetPreferenceConfigTool_ReadsDefaults(t *testing.T) {
	h := preferenceToolHandlers(&preferenceConfigRepo{})
	out, err := toolByName(t, h.profileMCPTools(), "get_preference_config").
		Run(context.Background(), 42, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("get_preference_config: %v", err)
	}
	got := out.(userprofile.PreferenceConfig)
	if !got.RemoteOnly || got.MinScore != 50 || got.DigestThreshold != 70 {
		t.Fatalf("defaults = %+v", got)
	}
}

func TestReplacePreferenceConfigTool_SavesTheWholeDocument(t *testing.T) {
	repo := &preferenceConfigRepo{}
	h := preferenceToolHandlers(repo)
	config := userprofile.PreferenceConfig{
		RemoteOnly: true, EmploymentTypes: []string{"full_time"}, Seniority: []string{"senior"},
		Locations: []string{"apac"}, BlockedLocations: []string{}, Exclude: []string{},
		RoleKeywords:  []userprofile.WeightedPreferenceTerm{{Term: "AI Engineer", Weight: 42}},
		Skills:        []userprofile.WeightedPreferenceTerm{{Term: "Go", Weight: 10}},
		SearchQueries: []string{"AI Agent"}, MinScore: 55, DigestThreshold: 75,
	}
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	out, err := toolByName(t, h.profileMCPTools(), "replace_preference_config").Run(context.Background(), 42, raw)
	if err != nil {
		t.Fatalf("replace_preference_config: %v", err)
	}
	if !repo.found || repo.config.MinScore != 55 || repo.config.RoleKeywords[0].Term != "AI Engineer" {
		t.Fatalf("saved config = %+v", repo.config)
	}
	if out.(userprofile.PreferenceConfig).DigestThreshold != 75 {
		t.Fatalf("tool result = %+v", out)
	}
}

func TestReplacePreferenceConfigTool_RefusesPartialDocument(t *testing.T) {
	repo := &preferenceConfigRepo{}
	h := preferenceToolHandlers(repo)
	_, err := toolByName(t, h.profileMCPTools(), "replace_preference_config").
		Run(context.Background(), 42, json.RawMessage(`{"min_score":55}`))
	if err == nil || !strings.Contains(err.Error(), "missing required fields") {
		t.Fatalf("partial write error = %v", err)
	}
	if repo.found {
		t.Fatal("a partial document reached the repository")
	}
}

func TestReplacePreferenceConfigTool_UsesPreferenceValidation(t *testing.T) {
	repo := &preferenceConfigRepo{}
	h := preferenceToolHandlers(repo)
	config := userprofile.DefaultPreferenceConfig()
	config.RoleKeywords = []userprofile.WeightedPreferenceTerm{{Term: "AI Engineer", Weight: 0}}
	raw, _ := json.Marshal(config)
	_, err := toolByName(t, h.profileMCPTools(), "replace_preference_config").Run(context.Background(), 42, raw)
	if err == nil || !strings.Contains(err.Error(), "invalid weighted term") {
		t.Fatalf("invalid weight error = %v", err)
	}
	if repo.found {
		t.Fatal("an invalid weight reached the repository")
	}
}
