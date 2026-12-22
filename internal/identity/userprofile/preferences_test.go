package userprofile

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
)

type memoryPreferenceRepository struct {
	config PreferenceConfig
	err    error
	writes int
}

func (r *memoryPreferenceRepository) GetPreferenceConfig(context.Context, int64) (PreferenceConfig, error) {
	return r.config, r.err
}

func (r *memoryPreferenceRepository) UpsertPreferenceConfig(_ context.Context, _ int64, config PreferenceConfig) (PreferenceConfig, error) {
	r.config = config
	r.writes++
	return config, nil
}

func TestPreferenceServiceMissingConfigUsesDefaults(t *testing.T) {
	repo := &memoryPreferenceRepository{err: ErrNotFound}
	got, err := NewPreferenceService(repo).Get(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if !got.RemoteOnly || got.MinScore != 50 || got.DigestThreshold != 70 {
		t.Fatalf("defaults = %+v, want remote-only, 50 and 70", got)
	}
	if got.RoleKeywords == nil || got.Skills == nil || got.EmploymentTypes == nil || got.SearchQueries == nil {
		t.Fatalf("default lists must be arrays, not null: %+v", got)
	}
	if repo.writes != 0 {
		t.Fatalf("writes = %d, want no write for a missing config", repo.writes)
	}
}

func TestPreferenceServiceSaveNormalizesConfig(t *testing.T) {
	repo := &memoryPreferenceRepository{}
	input := PreferenceConfig{
		RemoteOnly:      true,
		EmploymentTypes: []string{" FULL_TIME ", "full_time"},
		Seniority:       []string{" Senior ", "senior"},
		Locations:       []string{" APAC ", "apac", " Singapore "},
		Exclude:         []string{" PHP ", "php"},
		RoleKeywords:    []WeightedPreferenceTerm{{Term: " AI Engineer ", Weight: 42}},
		Skills:          []WeightedPreferenceTerm{{Term: " Go ", Weight: 10}},
		SearchQueries:   []string{" AI Agent ", "AI Agent"},
		MinScore:        55,
		DigestThreshold: 75,
	}
	got, err := NewPreferenceService(repo).Save(context.Background(), 42, input)
	if err != nil {
		t.Fatal(err)
	}
	if got.RoleKeywords[0].Term != "AI Engineer" || got.Skills[0].Term != "Go" {
		t.Errorf("weighted terms lost their surface form: %+v", got)
	}
	if !reflect.DeepEqual(got.EmploymentTypes, []string{"full_time"}) ||
		!reflect.DeepEqual(got.Locations, []string{"apac", "singapore"}) ||
		!reflect.DeepEqual(got.SearchQueries, []string{"AI Agent"}) {
		t.Errorf("normalization = %+v", got)
	}
	if repo.writes != 1 {
		t.Fatalf("writes = %d, want 1", repo.writes)
	}
}

func TestPreferenceServiceRejectsInvalidConfigBeforeWriting(t *testing.T) {
	tests := []struct {
		name   string
		config PreferenceConfig
	}{
		{name: "zero weight", config: PreferenceConfig{RoleKeywords: []WeightedPreferenceTerm{{Term: "AI", Weight: 0}}}},
		{name: "weight over limit", config: PreferenceConfig{Skills: []WeightedPreferenceTerm{{Term: "Go", Weight: 101}}}},
		{name: "non-finite weight", config: PreferenceConfig{Skills: []WeightedPreferenceTerm{{Term: "Go", Weight: math.NaN()}}}},
		{name: "score below range", config: PreferenceConfig{MinScore: -1}},
		{name: "digest above range", config: PreferenceConfig{DigestThreshold: 101}},
		{name: "unknown employment type", config: PreferenceConfig{EmploymentTypes: []string{"unknown"}}},
		{name: "unknown seniority", config: PreferenceConfig{Seniority: []string{"unknown"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &memoryPreferenceRepository{}
			_, err := NewPreferenceService(repo).Save(context.Background(), 42, tt.config)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if repo.writes != 0 {
				t.Fatalf("writes = %d, want no write", repo.writes)
			}
		})
	}
}

func TestPreferenceServiceDoesNotHideRepositoryFailure(t *testing.T) {
	failure := errors.New("database unavailable")
	repo := &memoryPreferenceRepository{err: failure}
	_, err := NewPreferenceService(repo).Get(context.Background(), 42)
	if !errors.Is(err, failure) {
		t.Fatalf("error = %v, want repository failure", err)
	}
}
