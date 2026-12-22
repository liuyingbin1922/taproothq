package jobmatch

import (
	"reflect"
	"testing"
	"time"
)

var preferenceNow = time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)

func TestScorePreferencesWorkedExample(t *testing.T) {
	profile := PreferenceProfile{
		RoleKeywords:    []WeightedTerm{{Term: "ai engineer", Weight: 42}},
		Skills:          []WeightedTerm{{Term: "go", Weight: 10}, {Term: "typescript", Weight: 10}},
		EmploymentTypes: []string{"full_time"},
		Seniority:       []string{"senior"},
	}
	job := PreferenceJob{
		Title:          "Senior AI Engineer",
		Description:    "Build services in Go and TypeScript",
		RemoteScope:    "worldwide",
		EmploymentType: "full_time",
		Seniority:      "senior",
		SalaryMin:      120000,
		PostedAt:       preferenceNow.Add(-48 * time.Hour),
	}

	got := ScorePreferences(job, profile, preferenceNow)
	if got.Score != 82 || got.Excluded {
		t.Fatalf("score = %+v, want 82 and not excluded", got)
	}
	wantReasons := []string{
		"title:ai engineer +42",
		"skills:go,typescript +12",
		"location:worldwide +12",
		"employment:full_time +8",
		"seniority:match +5",
		"salary:disclosed +5",
		"freshness:2d -2",
	}
	if !reflect.DeepEqual(got.Reasons, wantReasons) {
		t.Errorf("reasons = %v, want %v", got.Reasons, wantReasons)
	}
}

func TestScorePreferencesExcludesTitleTerm(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Senior PHP Engineer", RemoteScope: "worldwide"},
		PreferenceProfile{Exclude: []string{"php"}},
		preferenceNow,
	)
	if !got.Excluded || got.Score != 0 || !reflect.DeepEqual(got.Reasons, []string{"excluded:php"}) {
		t.Fatalf("score = %+v, want PHP exclusion", got)
	}
}

func TestScorePreferencesUsesAPACCountryEligibility(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer", Location: "Singapore", Countries: []string{"sg"}, RemoteScope: "country"},
		PreferenceProfile{Locations: []string{"apac"}},
		preferenceNow,
	)
	if got.Score != 10 || !reflect.DeepEqual(got.Reasons, []string{"location:preferred-region +10"}) {
		t.Fatalf("score = %+v, want APAC preference", got)
	}
}

func TestScorePreferencesPenalizesIneligibleRegion(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer", Location: "Brazil", Countries: []string{"br"}, RemoteScope: "region"},
		PreferenceProfile{},
		preferenceNow,
	)
	if got.Score != 0 || !reflect.DeepEqual(got.Reasons, []string{"location:ineligible-latam -40"}) {
		t.Fatalf("score = %+v, want LATAM penalty", got)
	}
}

func TestScorePreferencesShortSkillUsesWordBoundary(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer", Description: "Golang services", RemoteScope: "unknown"},
		PreferenceProfile{Skills: []WeightedTerm{{Term: "go", Weight: 10}}},
		preferenceNow,
	)
	if got.Score != 3 || !reflect.DeepEqual(got.Reasons, []string{"location:unspecified +3"}) {
		t.Fatalf("score = %+v, want no Go match inside Golang", got)
	}
}

func TestScorePreferencesRemoteOnlyExcludesOnsite(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer", RemoteScope: "onsite"},
		PreferenceProfile{RemoteOnly: true},
		preferenceNow,
	)
	if !got.Excluded || !reflect.DeepEqual(got.Reasons, []string{"excluded:onsite"}) {
		t.Fatalf("score = %+v, want onsite exclusion", got)
	}
}

func TestScorePreferencesReportsMinimumThreshold(t *testing.T) {
	job := PreferenceJob{Title: "Engineer", RemoteScope: "worldwide"}
	for _, tc := range []struct {
		name    string
		profile PreferenceProfile
		want    bool
	}{
		{name: "met", profile: PreferenceProfile{MinScore: 12}, want: true},
		{name: "below", profile: PreferenceProfile{MinScore: 13}},
		{name: "excluded never meets a zero minimum", profile: PreferenceProfile{Exclude: []string{"engineer"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ScorePreferences(job, tc.profile, preferenceNow)
			if got.MeetsMinimum != tc.want {
				t.Errorf("MeetsMinimum = %v, want %v for %+v", got.MeetsMinimum, tc.want, got)
			}
		})
	}
}

func TestScorePreferencesUsesDescriptionFallback(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Open Role", Description: "We need an AI Engineer", RemoteScope: "unknown"},
		PreferenceProfile{RoleKeywords: []WeightedTerm{{Term: "ai engineer", Weight: 40}}},
		preferenceNow,
	)
	wantReasons := []string{"description:ai engineer +14", "location:unspecified +3"}
	if got.Score != 17 || !reflect.DeepEqual(got.Reasons, wantReasons) {
		t.Fatalf("score = %+v, want description fallback", got)
	}
}

func TestScorePreferencesCapsSecondaryTitleWeights(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "AI Backend Platform Engineer", RemoteScope: "worldwide"},
		PreferenceProfile{RoleKeywords: []WeightedTerm{
			{Term: "ai", Weight: 100},
			{Term: "backend", Weight: 100},
			{Term: "platform", Weight: 100},
		}},
		preferenceNow,
	)
	wantReasons := []string{"title:ai +42", "location:worldwide +12"}
	if got.Score != 54 || !reflect.DeepEqual(got.Reasons, wantReasons) {
		t.Fatalf("score = %+v, want title score cap", got)
	}
}

func TestScorePreferencesCapsFreshnessPenalty(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer", RemoteScope: "unknown", PostedAt: preferenceNow.Add(-20 * 24 * time.Hour)},
		PreferenceProfile{},
		preferenceNow,
	)
	wantReasons := []string{"location:unspecified +3", "freshness:20d -10"}
	if got.Score != 0 || !reflect.DeepEqual(got.Reasons, wantReasons) {
		t.Fatalf("score = %+v, want capped freshness penalty", got)
	}
}

func TestScorePreferencesClampsNegativeScore(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{
			Title:          "Junior Engineer",
			RemoteScope:    "onsite",
			EmploymentType: "part_time",
			Seniority:      "junior",
			PostedAt:       preferenceNow.Add(-20 * 24 * time.Hour),
		},
		PreferenceProfile{},
		preferenceNow,
	)
	if got.Score != 0 || got.Excluded {
		t.Fatalf("score = %+v, want non-excluded zero", got)
	}
}

func TestScorePreferencesPenalizesCustomBlockedLocation(t *testing.T) {
	got := ScorePreferences(
		PreferenceJob{Title: "Engineer, US only", Location: "United States", RemoteScope: "region"},
		PreferenceProfile{BlockedLocations: []string{"us-only"}},
		preferenceNow,
	)
	if got.Score != 0 || !reflect.DeepEqual(got.Reasons, []string{"location:ineligible-us-only -40"}) {
		t.Fatalf("score = %+v, want custom location penalty", got)
	}
}
