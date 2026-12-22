//go:build integration

package userprofile_test

import (
	"context"
	"testing"

	"github.com/strelov1/freehire/internal/identity/userprofile"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestPreferenceConfigRepositoryRoundTrip(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()
	var userID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (email) VALUES ($1) RETURNING id`, "preference-round-trip@example.test").Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	repo := userprofile.NewPreferenceQueriesRepository(db.New(pool))
	config := userprofile.DefaultPreferenceConfig()
	config.RoleKeywords = []userprofile.WeightedPreferenceTerm{{Term: "AI Engineer", Weight: 42}}
	config.MinScore, config.DigestThreshold = 60, 80

	saved, err := repo.UpsertPreferenceConfig(ctx, userID, config)
	if err != nil {
		t.Fatalf("UpsertPreferenceConfig: %v", err)
	}
	if saved.MinScore != 60 || saved.RoleKeywords[0].Weight != 42 {
		t.Fatalf("saved = %+v", saved)
	}
	read, err := repo.GetPreferenceConfig(ctx, userID)
	if err != nil {
		t.Fatalf("GetPreferenceConfig: %v", err)
	}
	if read.DigestThreshold != 80 || read.RoleKeywords[0].Term != "AI Engineer" {
		t.Fatalf("read = %+v", read)
	}

	profileRepo := userprofile.NewQueriesRepository(db.New(pool))
	if _, err := profileRepo.Upsert(ctx, userID, []string{"backend"}, []string{"go"}, []string{"senior"}, []string{"php"}, []string{"hh"}, []string{"en"}, nil); err != nil {
		t.Fatalf("seed professional profile: %v", err)
	}
	config.MinScore = 61
	if _, err := repo.UpsertPreferenceConfig(ctx, userID, config); err != nil {
		t.Fatalf("replace existing preference config: %v", err)
	}
	profile, err := profileRepo.Get(ctx, userID)
	if err != nil {
		t.Fatalf("read professional profile: %v", err)
	}
	if len(profile.Specializations) != 1 || profile.Specializations[0] != "backend" || len(profile.Skills) != 1 || profile.Skills[0] != "go" {
		t.Fatalf("preference save overwrote the professional profile: %+v", profile)
	}
}
