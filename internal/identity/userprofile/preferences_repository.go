package userprofile

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/platform/db"
)

// PreferenceQueriesRepository adapts the generated preference queries without
// widening the professional profile repository's write surface.
type PreferenceQueriesRepository struct {
	q *db.Queries
}

// NewPreferenceQueriesRepository creates the SQL-backed preference repository.
func NewPreferenceQueriesRepository(q *db.Queries) *PreferenceQueriesRepository {
	return &PreferenceQueriesRepository{q: q}
}

// GetPreferenceConfig reads and decodes the caller's config. A missing profile or
// a NULL preference column both mean the config has not been saved.
func (r *PreferenceQueriesRepository) GetPreferenceConfig(ctx context.Context, userID int64) (PreferenceConfig, error) {
	raw, err := r.q.GetUserPreferenceConfig(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PreferenceConfig{}, ErrNotFound
	}
	if err != nil {
		return PreferenceConfig{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return PreferenceConfig{}, ErrNotFound
	}
	var config PreferenceConfig
	if err := json.Unmarshal(raw, &config); err != nil {
		return PreferenceConfig{}, err
	}
	return config, nil
}

// UpsertPreferenceConfig replaces only the caller's preference column.
func (r *PreferenceQueriesRepository) UpsertPreferenceConfig(ctx context.Context, userID int64, config PreferenceConfig) (PreferenceConfig, error) {
	raw, err := json.Marshal(config)
	if err != nil {
		return PreferenceConfig{}, err
	}
	stored, err := r.q.UpsertUserPreferenceConfig(ctx, db.UpsertUserPreferenceConfigParams{
		UserID:           userID,
		PreferenceConfig: raw,
	})
	if err != nil {
		return PreferenceConfig{}, err
	}
	var saved PreferenceConfig
	if err := json.Unmarshal(stored, &saved); err != nil {
		return PreferenceConfig{}, err
	}
	return saved, nil
}
