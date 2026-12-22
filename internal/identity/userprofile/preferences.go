package userprofile

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/strelov1/freehire/internal/dict/vocab"
)

// ErrInvalidPreferenceConfig marks a candidate preference write that failed validation.
var ErrInvalidPreferenceConfig = errors.New("userprofile: invalid preference config")

const maxPreferenceItems = 200

// WeightedPreferenceTerm is a candidate-owned role or skill signal. Weight is 1–100.
type WeightedPreferenceTerm struct {
	Term   string  `json:"term"`
	Weight float64 `json:"weight"`
}

// PreferenceConfig is the candidate's saved job-preference configuration. It is
// independent of the professional profile and of any tailored CV.
type PreferenceConfig struct {
	RemoteOnly       bool                     `json:"remote_only"`
	EmploymentTypes  []string                 `json:"employment_types"`
	Seniority        []string                 `json:"seniority"`
	Locations        []string                 `json:"locations"`
	BlockedLocations []string                 `json:"blocked_locations"`
	Exclude          []string                 `json:"exclude"`
	RoleKeywords     []WeightedPreferenceTerm `json:"role_keywords"`
	Skills           []WeightedPreferenceTerm `json:"skills"`
	SearchQueries    []string                 `json:"search_queries"`
	MinScore         int                      `json:"min_score"`
	DigestThreshold  int                      `json:"digest_threshold"`
}

// DefaultPreferenceConfig is the read-only starting point for an unset config.
// Missing role/skill terms deliberately produce no inferred candidate claims.
func DefaultPreferenceConfig() PreferenceConfig {
	return PreferenceConfig{
		RemoteOnly:       true,
		EmploymentTypes:  []string{},
		Seniority:        []string{},
		Locations:        []string{},
		BlockedLocations: []string{},
		Exclude:          []string{},
		RoleKeywords:     []WeightedPreferenceTerm{},
		Skills:           []WeightedPreferenceTerm{},
		SearchQueries:    []string{},
		MinScore:         50,
		DigestThreshold:  70,
	}
}

// PreferenceRepository persists one preference config per user.
type PreferenceRepository interface {
	GetPreferenceConfig(ctx context.Context, userID int64) (PreferenceConfig, error)
	UpsertPreferenceConfig(ctx context.Context, userID int64, config PreferenceConfig) (PreferenceConfig, error)
}

// PreferenceService validates and persists candidate-owned preferences.
type PreferenceService struct {
	repo PreferenceRepository
}

// NewPreferenceService creates the preference use case.
func NewPreferenceService(repo PreferenceRepository) *PreferenceService {
	return &PreferenceService{repo: repo}
}

// Get returns the saved config, or the defaults when the user has not saved one.
func (s *PreferenceService) Get(ctx context.Context, userID int64) (PreferenceConfig, error) {
	config, err := s.repo.GetPreferenceConfig(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return DefaultPreferenceConfig(), nil
	}
	return config, err
}

// Save validates and replaces the caller's preference config.
func (s *PreferenceService) Save(ctx context.Context, userID int64, config PreferenceConfig) (PreferenceConfig, error) {
	normalized, err := normalizePreferenceConfig(config)
	if err != nil {
		return PreferenceConfig{}, err
	}
	return s.repo.UpsertPreferenceConfig(ctx, userID, normalized)
}

func normalizePreferenceConfig(config PreferenceConfig) (PreferenceConfig, error) {
	if config.MinScore < 0 || config.MinScore > 100 || config.DigestThreshold < 0 || config.DigestThreshold > 100 {
		return PreferenceConfig{}, fmt.Errorf("%w: score thresholds must be between 0 and 100", ErrInvalidPreferenceConfig)
	}
	var err error
	if config.EmploymentTypes, err = normalizePreferenceEnum(config.EmploymentTypes, vocab.EmploymentTypeValues); err != nil {
		return PreferenceConfig{}, err
	}
	if config.Seniority, err = normalizePreferenceEnum(config.Seniority, vocab.SeniorityValues); err != nil {
		return PreferenceConfig{}, err
	}
	for name, values := range map[string][]string{
		"locations":         config.Locations,
		"blocked_locations": config.BlockedLocations,
		"exclude":           config.Exclude,
		"search_queries":    config.SearchQueries,
	} {
		normalized, err := normalizePreferenceStrings(values, name != "search_queries")
		if err != nil {
			return PreferenceConfig{}, err
		}
		switch name {
		case "locations":
			config.Locations = normalized
		case "blocked_locations":
			config.BlockedLocations = normalized
		case "exclude":
			config.Exclude = normalized
		case "search_queries":
			config.SearchQueries = normalized
		}
	}
	if config.RoleKeywords, err = normalizeWeightedPreferenceTerms(config.RoleKeywords); err != nil {
		return PreferenceConfig{}, err
	}
	if config.Skills, err = normalizeWeightedPreferenceTerms(config.Skills); err != nil {
		return PreferenceConfig{}, err
	}
	return config, nil
}

func normalizePreferenceEnum(values, allowed []string) ([]string, error) {
	out, err := normalizePreferenceStrings(values, true)
	if err != nil {
		return nil, err
	}
	for _, value := range out {
		if !slices.Contains(allowed, value) {
			return nil, fmt.Errorf("%w: unknown value %q", ErrInvalidPreferenceConfig, value)
		}
	}
	return out, nil
}

func normalizePreferenceStrings(values []string, lowercase bool) ([]string, error) {
	if len(values) > maxPreferenceItems {
		return nil, fmt.Errorf("%w: too many items", ErrInvalidPreferenceConfig)
	}
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if lowercase {
			value = strings.ToLower(value)
		}
		key := strings.ToLower(value)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
	}
	return out, nil
}

func normalizeWeightedPreferenceTerms(terms []WeightedPreferenceTerm) ([]WeightedPreferenceTerm, error) {
	if len(terms) > maxPreferenceItems {
		return nil, fmt.Errorf("%w: too many weighted terms", ErrInvalidPreferenceConfig)
	}
	out := make([]WeightedPreferenceTerm, 0, len(terms))
	seen := make(map[string]struct{}, len(terms))
	for _, term := range terms {
		term.Term = strings.TrimSpace(term.Term)
		if term.Term == "" {
			continue
		}
		if len(term.Term) > 100 || math.IsNaN(term.Weight) || math.IsInf(term.Weight, 0) || term.Weight < 1 || term.Weight > 100 {
			return nil, fmt.Errorf("%w: invalid weighted term %q", ErrInvalidPreferenceConfig, term.Term)
		}
		key := strings.ToLower(term.Term)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, term)
	}
	return out, nil
}
