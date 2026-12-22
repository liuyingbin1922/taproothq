package notify

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/strelov1/freehire/internal/identity/userprofile"
	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/search/search"
)

func preferenceNotifyHit(id int64, title string, created time.Time) search.JobDocument {
	stamp := created.Format(time.RFC3339)
	return search.JobDocument{ID: id, Job: jobview.Job{
		Title: title, Regions: []string{"global"}, PostedAt: &stamp, CreatedAt: &stamp,
	}}
}

func preferenceNotifySub(id int64, created time.Time) db.ListActiveSubscriptionsRow {
	return db.ListActiveSubscriptionsRow{
		ID: id, UserID: id, StartAt: pgtype.Timestamptz{Time: created, Valid: true}, QueryRevision: 1,
	}
}

func TestRecordHits_AppliesSavedDigestThresholdPerSubscriber(t *testing.T) {
	store := &fakeStore{}
	runner := New(store, nil, &fakeNotifier{}, DefaultConfig())
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	runner.now = func() time.Time { return now }
	high := preferenceNotifyHit(1, "AI Engineer", now)
	low := preferenceNotifyHit(2, "Support Engineer", now)
	subs := []db.ListActiveSubscriptionsRow{
		preferenceNotifySub(1, now.Add(-time.Hour)),
		preferenceNotifySub(2, now.Add(-time.Hour)),
		preferenceNotifySub(3, now.Add(-time.Hour)),
	}
	role := []userprofile.WeightedPreferenceTerm{{Term: "AI Engineer", Weight: 100}}
	skills := map[int64]subscriberSkills{
		1: {preference: &userprofile.PreferenceConfig{DigestThreshold: 70, RoleKeywords: role}},
		2: {preference: &userprofile.PreferenceConfig{DigestThreshold: 50, RoleKeywords: role}},
		3: {},
	}

	if err := runner.recordHits(context.Background(), []search.JobDocument{high, low}, subs, skills, 0, &Stats{}); err != nil {
		t.Fatal(err)
	}
	want := []recordedMatch{{sub: 2, job: 1}, {sub: 3, job: 1}, {sub: 3, job: 2}}
	if !slices.Equal(store.recorded, want) {
		t.Fatalf("recorded = %+v, want %+v", store.recorded, want)
	}
}

func TestSkillSetsByUser_DecodesOnlyExplicitPreferenceConfigs(t *testing.T) {
	raw, err := json.Marshal(userprofile.PreferenceConfig{DigestThreshold: 75})
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{
		heldSkills:        map[int64][]string{1: {"go"}, 2: {"go"}, 3: {"go"}},
		preferenceConfigs: map[int64]json.RawMessage{1: raw, 2: nil, 3: json.RawMessage("null")},
	}
	runner := New(store, nil, &fakeNotifier{}, DefaultConfig())
	got, err := runner.skillSetsByUser(context.Background(), []db.ListActiveSubscriptionsRow{{UserID: 1}, {UserID: 2}, {UserID: 3}})
	if err != nil {
		t.Fatal(err)
	}
	if got[1].preference == nil || got[1].preference.DigestThreshold != 75 {
		t.Fatalf("saved config was not decoded: %+v", got[1])
	}
	for _, id := range []int64{2, 3} {
		if got[id].preference != nil {
			t.Errorf("user %d inherited a threshold without an explicit config", id)
		}
	}
}

func TestRecordHits_PreferenceExclusionWinsAtZeroThreshold(t *testing.T) {
	store := &fakeStore{}
	runner := New(store, nil, &fakeNotifier{}, DefaultConfig())
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	runner.now = func() time.Time { return now }
	subs := []db.ListActiveSubscriptionsRow{preferenceNotifySub(1, now.Add(-time.Hour))}
	skills := map[int64]subscriberSkills{
		1: {preference: &userprofile.PreferenceConfig{Exclude: []string{"php"}}},
	}
	hits := []search.JobDocument{
		preferenceNotifyHit(1, "PHP Engineer", now),
		preferenceNotifyHit(2, "Go Engineer", now),
	}

	if err := runner.recordHits(context.Background(), hits, subs, skills, 0, &Stats{}); err != nil {
		t.Fatal(err)
	}
	want := []recordedMatch{{sub: 1, job: 2}}
	if !slices.Equal(store.recorded, want) {
		t.Fatalf("recorded = %+v, want only the non-excluded job", store.recorded)
	}
}
