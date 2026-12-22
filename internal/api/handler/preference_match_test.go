package handler

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/strelov1/freehire/internal/identity/userprofile"
	"github.com/strelov1/freehire/internal/platform/db"
)

func TestPreferenceMatchFromStoredJob(t *testing.T) {
	now := time.Date(2026, time.November, 29, 12, 0, 0, 0, time.UTC)
	postedAt := now.Add(-48 * time.Hour)
	job := db.Job{
		Title:           "Senior AI Engineer",
		Description:     "<p>Build services in Go and TypeScript</p>",
		WorkMode:        "remote",
		Regions:         []string{"global"},
		EmploymentType:  "full_time",
		Seniority:       "senior",
		SalaryMinSource: pgtype.Int4{Int32: 120000, Valid: true},
		PostedAt:        pgtype.Timestamptz{Time: postedAt, Valid: true},
	}
	config := userprofile.PreferenceConfig{
		RoleKeywords:    []userprofile.WeightedPreferenceTerm{{Term: "ai engineer", Weight: 42}},
		Skills:          []userprofile.WeightedPreferenceTerm{{Term: "go", Weight: 10}, {Term: "typescript", Weight: 10}},
		EmploymentTypes: []string{"full_time"},
		Seniority:       []string{"senior"},
	}
	got := scorePreferenceMatch(job, config, now)
	if got.Score != 82 || got.Excluded {
		t.Fatalf("preference match = %+v, want 82", got)
	}
	if len(got.Reasons) != 7 {
		t.Fatalf("reasons = %v, want all seven score components", got.Reasons)
	}
}
