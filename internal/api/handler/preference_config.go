package handler

import (
	"context"

	"github.com/strelov1/freehire/internal/api/apigen"
	"github.com/strelov1/freehire/internal/identity/userprofile"
)

func preferenceConfigFromWire(in apigen.PreferenceConfig) userprofile.PreferenceConfig {
	out := userprofile.PreferenceConfig{
		RemoteOnly:       in.RemoteOnly,
		EmploymentTypes:  in.EmploymentTypes,
		Seniority:        in.Seniority,
		Locations:        in.Locations,
		BlockedLocations: in.BlockedLocations,
		Exclude:          in.Exclude,
		SearchQueries:    in.SearchQueries,
		MinScore:         int(in.MinScore),
		DigestThreshold:  int(in.DigestThreshold),
		RoleKeywords:     make([]userprofile.WeightedPreferenceTerm, 0, len(in.RoleKeywords)),
		Skills:           make([]userprofile.WeightedPreferenceTerm, 0, len(in.Skills)),
	}
	for _, term := range in.RoleKeywords {
		out.RoleKeywords = append(out.RoleKeywords, userprofile.WeightedPreferenceTerm{Term: term.Term, Weight: term.Weight})
	}
	for _, term := range in.Skills {
		out.Skills = append(out.Skills, userprofile.WeightedPreferenceTerm{Term: term.Term, Weight: term.Weight})
	}
	return out
}

func preferenceConfigToWire(in userprofile.PreferenceConfig) apigen.PreferenceConfig {
	out := apigen.PreferenceConfig{
		RemoteOnly:       in.RemoteOnly,
		EmploymentTypes:  in.EmploymentTypes,
		Seniority:        in.Seniority,
		Locations:        in.Locations,
		BlockedLocations: in.BlockedLocations,
		Exclude:          in.Exclude,
		SearchQueries:    in.SearchQueries,
		MinScore:         int32(in.MinScore),
		DigestThreshold:  int32(in.DigestThreshold),
		RoleKeywords:     make([]apigen.WeightedPreferenceTerm, 0, len(in.RoleKeywords)),
		Skills:           make([]apigen.WeightedPreferenceTerm, 0, len(in.Skills)),
	}
	for _, term := range in.RoleKeywords {
		out.RoleKeywords = append(out.RoleKeywords, apigen.WeightedPreferenceTerm{Term: term.Term, Weight: term.Weight})
	}
	for _, term := range in.Skills {
		out.Skills = append(out.Skills, apigen.WeightedPreferenceTerm{Term: term.Term, Weight: term.Weight})
	}
	return out
}

// GetPreferenceConfig returns the caller's saved preferences or the safe defaults.
// Reads accept a session or a full-scope key; no model call is involved.
func (h *profileHandlers) GetPreferenceConfig(ctx context.Context) (*apigen.GetPreferenceConfigOK, error) {
	userID, err := requireUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	config, err := h.preferences.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &apigen.GetPreferenceConfigOK{Data: preferenceConfigToWire(config)}, nil
}

// PutPreferenceConfig replaces the caller's whole preference config. The route is
// cookie-only; validation happens before the preference column is written.
func (h *profileHandlers) PutPreferenceConfig(ctx context.Context, req *apigen.PreferenceConfig) (*apigen.PutPreferenceConfigOK, error) {
	userID, err := requireUserIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	config, err := h.preferences.Save(ctx, userID, preferenceConfigFromWire(*req))
	if err != nil {
		return nil, profileError(err)
	}
	return &apigen.PutPreferenceConfigOK{Data: preferenceConfigToWire(config)}, nil
}
