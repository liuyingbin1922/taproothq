package handler

import (
	"context"
	"encoding/json"
	"time"

	"github.com/strelov1/freehire/internal/api/apigen"
	"github.com/strelov1/freehire/internal/candidate/hardconstraint"
	"github.com/strelov1/freehire/internal/candidate/jobmatch"
)

// jobMatchResponse is the profile-match payload: deterministic skill coverage,
// the optional preference score, and advisory hard-constraint blockers. Blockers is
// always present (empty when the caller has no structured résumé).
type jobMatchResponse struct {
	jobmatch.JobMatch
	Preference *jobmatch.PreferenceScore `json:"preference,omitempty"`
	Blockers   []hardconstraint.Blocker  `json:"blockers"`
}

// JobMatch serves the per-job profile match: how well the open job's skills are
// covered by the authenticated caller's profile skills (exact/adjacent/missing +
// coverage percent), an explainable preference score, and deterministic hard-constraint
// blockers (years, education, certifications, work authorization, location/work-mode)
// as advisory warnings — never hiding or downranking the job. Deterministic, no LLM. Cookie or API key; an
// unknown slug is a 404 (pgx.ErrNoRows via the central handler) and a caller without
// a profile is a 404 (profileError).
func (h *matchHandlers) GetJobMatch(ctx context.Context, params apigen.GetJobMatchParams) (*apigen.GetJobMatchOK, error) {
	userID, err := requireUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	job, err := h.queries.GetJobBySlug(ctx, params.Slug)
	if err != nil {
		return nil, err
	}
	if err := jobVisibleToCaller(job, userID, true); err != nil {
		return nil, err
	}
	profile, err := h.userProfile.Get(ctx, userID)
	if err != nil {
		return nil, profileError(err)
	}
	blockers := h.jobBlockers(ctx, userID, job, profile)
	if blockers == nil {
		blockers = []hardconstraint.Blocker{}
	}
	preferences, err := h.preferences.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	preference := scorePreferenceMatch(job, preferences, time.Now())
	raw, err := json.Marshal(jobMatchResponse{
		JobMatch:   jobmatch.Compute(job.Skills, profile.Skills),
		Preference: &preference,
		Blockers:   blockers,
	})
	if err != nil {
		return nil, err
	}
	return &apigen.GetJobMatchOK{Data: raw}, nil
}
