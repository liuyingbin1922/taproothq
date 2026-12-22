package handler

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/strelov1/freehire/internal/candidate/jobmatch"
	"github.com/strelov1/freehire/internal/identity/userprofile"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/htmltext"
)

// scorePreferenceMatch projects the stored posting onto the preference scorer.
// Source salary is the fallback when a moderator has not supplied a manual value.
func scorePreferenceMatch(job db.Job, config userprofile.PreferenceConfig, now time.Time) jobmatch.PreferenceScore {
	postedAt := time.Time{}
	if job.PostedAt.Valid {
		postedAt = job.PostedAt.Time
	}
	return jobmatch.ScorePreferences(jobmatch.PreferenceJob{
		Title:          job.Title,
		Description:    htmltext.ToTextFull(job.Description),
		Location:       job.Location,
		RemoteScope:    preferenceRemoteScope(job),
		Countries:      job.Countries,
		Regions:        job.Regions,
		EmploymentType: job.EmploymentType,
		Seniority:      job.Seniority,
		SalaryMin:      preferenceSalary(job.SalaryMinManual, job.SalaryMinSource),
		SalaryMax:      preferenceSalary(job.SalaryMaxManual, job.SalaryMaxSource),
		PostedAt:       postedAt,
	}, config, now)
}

func preferenceRemoteScope(job db.Job) string {
	if job.WorkMode == "onsite" {
		return "onsite"
	}
	for _, region := range job.Regions {
		if region == "global" {
			return "worldwide"
		}
	}
	if len(job.Countries) == 1 {
		return "country"
	}
	if len(job.Countries) > 1 || len(job.Regions) > 0 {
		return "region"
	}
	return "unknown"
}

func preferenceSalary(manual, source pgtype.Int4) int64 {
	if manual.Valid {
		return int64(manual.Int32)
	}
	if source.Valid {
		return int64(source.Int32)
	}
	return 0
}
