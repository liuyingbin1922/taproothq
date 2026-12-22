package jobmatch

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/strelov1/freehire/internal/dict/location"
	"github.com/strelov1/freehire/internal/identity/userprofile"
)

const (
	maxPreferenceTitleScore = 42
	maxPreferenceSkillScore = 24
)

var juniorPreferenceSeniority = regexp.MustCompile(`junior|intern|entry`)

// WeightedTerm is one candidate-configured role or skill signal.
type WeightedTerm = userprofile.WeightedPreferenceTerm

// PreferenceProfile describes what the candidate wants, independently of any CV document.
type PreferenceProfile = userprofile.PreferenceConfig

// PreferenceJob is the vacancy data read by the preference scorer. The caller owns
// normalization and storage; this package keeps the scoring operation pure.
type PreferenceJob struct {
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	Location       string    `json:"location"`
	RemoteScope    string    `json:"remote_scope"`
	Countries      []string  `json:"countries"`
	Regions        []string  `json:"regions"`
	EmploymentType string    `json:"employment_type"`
	Seniority      string    `json:"seniority"`
	SalaryMin      int64     `json:"salary_min"`
	SalaryMax      int64     `json:"salary_max"`
	PostedAt       time.Time `json:"posted_at"`
}

// PreferenceScore is an explainable 0–100 job-preference match. Excluded jobs are
// not candidates for ingestion or ranking and always carry a zero score.
type PreferenceScore struct {
	Score    int      `json:"score"`
	Reasons  []string `json:"reasons"`
	Excluded bool     `json:"excluded"`
	// MeetsMinimum reports the candidate's min_score without filtering or reordering a feed.
	MeetsMinimum bool `json:"meets_minimum"`
}

// ScorePreferences scores a vacancy against the candidate's stated preferences.
// The clock is injected so freshness is deterministic and tests do not depend on
// when they run. No model, database, or network is involved.
func ScorePreferences(job PreferenceJob, profile PreferenceProfile, now time.Time) PreferenceScore {
	result := PreferenceScore{Reasons: []string{}}
	for _, term := range profile.Exclude {
		if containsPreferenceTerm(job.Title, term) {
			return PreferenceScore{Reasons: []string{"excluded:" + term}, Excluded: true}
		}
	}
	if profile.RemoteOnly && job.RemoteScope == "onsite" {
		return PreferenceScore{Reasons: []string{"excluded:onsite"}, Excluded: true}
	}

	score := 0.0
	titleHits := matchingWeightedTerms(job.Title, profile.RoleKeywords)
	sort.SliceStable(titleHits, func(i, j int) bool { return titleHits[i].Weight > titleHits[j].Weight })
	if len(titleHits) > 0 {
		primary := titleHits[0]
		secondary := 0.0
		for _, hit := range titleHits[1:] {
			secondary += hit.Weight * 0.15
		}
		titleScore := math.Min(maxPreferenceTitleScore, primary.Weight+secondary)
		score += titleScore
		result.Reasons = append(result.Reasons, fmt.Sprintf("title:%s +%d", primary.Term, int(math.Round(titleScore))))
	} else {
		descriptionHits := matchingWeightedTerms(job.Description, profile.RoleKeywords)
		sort.SliceStable(descriptionHits, func(i, j int) bool { return descriptionHits[i].Weight > descriptionHits[j].Weight })
		if len(descriptionHits) > 0 {
			hit := descriptionHits[0]
			value := int(math.Round(hit.Weight * 0.35))
			score += float64(value)
			result.Reasons = append(result.Reasons, fmt.Sprintf("description:%s +%d", hit.Term, value))
		}
	}

	skillHits := matchingWeightedTerms(job.Title+" "+job.Description, profile.Skills)
	if len(skillHits) > 0 {
		weighted := 0.0
		terms := make([]string, 0, len(skillHits))
		for _, hit := range skillHits {
			weighted += hit.Weight
			terms = append(terms, hit.Term)
		}
		skillScore := math.Min(maxPreferenceSkillScore, math.Round(weighted*0.6))
		score += skillScore
		result.Reasons = append(result.Reasons, fmt.Sprintf("skills:%s +%d", strings.Join(terms, ","), int(skillScore)))
	}

	score += scorePreferenceLocation(job, profile, &result.Reasons)

	if job.EmploymentType != "" && slices.Contains(profile.EmploymentTypes, job.EmploymentType) {
		score += 8
		result.Reasons = append(result.Reasons, "employment:"+job.EmploymentType+" +8")
	} else if job.EmploymentType == "part_time" {
		score -= 5
		result.Reasons = append(result.Reasons, "employment:part_time -5")
	}

	if job.Seniority != "" {
		seniority := strings.ToLower(job.Seniority)
		if juniorPreferenceSeniority.MatchString(seniority) {
			score -= 15
			result.Reasons = append(result.Reasons, "seniority:junior -15")
		} else {
			for _, level := range profile.Seniority {
				if strings.Contains(seniority, strings.ToLower(level)) {
					score += 5
					result.Reasons = append(result.Reasons, "seniority:match +5")
					break
				}
			}
		}
	}

	if job.SalaryMin != 0 || job.SalaryMax != 0 {
		score += 5
		result.Reasons = append(result.Reasons, "salary:disclosed +5")
	}

	if !job.PostedAt.IsZero() {
		age := int(now.Sub(job.PostedAt) / (24 * time.Hour))
		if age > 0 {
			penalty := min(age, 10)
			score -= float64(penalty)
			result.Reasons = append(result.Reasons, fmt.Sprintf("freshness:%dd -%d", age, penalty))
		}
	}

	result.Score = max(0, min(100, int(math.Round(score))))
	result.MeetsMinimum = result.Score >= profile.MinScore
	return result
}

func matchingWeightedTerms(text string, terms []WeightedTerm) []WeightedTerm {
	hits := make([]WeightedTerm, 0, len(terms))
	for _, term := range terms {
		if containsPreferenceTerm(text, term.Term) {
			hits = append(hits, term)
		}
	}
	return hits
}

func containsPreferenceTerm(text, term string) bool {
	target := canonicalPreferenceText(term)
	if target == "" {
		return false
	}
	source := canonicalPreferenceText(text)
	if len(target) <= 3 {
		return regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(target) + `([^a-z0-9]|$)`).MatchString(source)
	}
	return strings.Contains(source, target)
}

func canonicalPreferenceText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer("-", " ", "_", " ", "/", " ").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func scorePreferenceLocation(job PreferenceJob, profile PreferenceProfile, reasons *[]string) float64 {
	locationParts := []string{job.Location}
	locationParts = append(locationParts, job.Countries...)
	locationParts = append(locationParts, job.Regions...)
	locationText := canonicalPreferenceText(strings.Join(locationParts, " "))
	regions := preferenceRegions(job)
	preferredRegion := (slices.Contains(profile.Locations, "asia") || slices.Contains(profile.Locations, "apac")) && regions["apac"]
	preferred := preferredRegion
	for _, candidateLocation := range profile.Locations {
		if candidateLocation == "worldwide" || candidateLocation == "anywhere" {
			continue
		}
		if strings.Contains(locationText, canonicalPreferenceText(candidateLocation)) {
			preferred = true
			break
		}
	}

	switch {
	case job.RemoteScope == "onsite":
		*reasons = append(*reasons, "location:onsite -40")
		return -40
	case job.RemoteScope == "worldwide":
		*reasons = append(*reasons, "location:worldwide +12")
		return 12
	case preferred:
		*reasons = append(*reasons, "location:preferred-region +10")
		return 10
	}

	blocked := ""
	for _, candidateLocation := range profile.BlockedLocations {
		if strings.Contains(locationText+" "+canonicalPreferenceText(job.Title), canonicalPreferenceText(candidateLocation)) {
			blocked = candidateLocation
			break
		}
	}
	blockedGroup := ""
	for _, group := range []struct {
		name    string
		regions []string
	}{
		{name: "latam", regions: []string{"latam"}},
		{name: "europe", regions: []string{"eu", "uk"}},
		{name: "north-america", regions: []string{"north_america"}},
		{name: "africa", regions: []string{"africa"}},
	} {
		for _, region := range group.regions {
			if regions[region] {
				blockedGroup = group.name
				break
			}
		}
		if blockedGroup != "" {
			break
		}
	}
	if blocked != "" || blockedGroup != "" {
		label := blocked
		if label == "" {
			label = blockedGroup
		}
		*reasons = append(*reasons, fmt.Sprintf("location:ineligible-%s -40", label))
		return -40
	}

	switch job.RemoteScope {
	case "region":
		*reasons = append(*reasons, "location:region +4")
		return 4
	case "country":
		*reasons = append(*reasons, "location:other-country -15")
		return -15
	case "unknown":
		*reasons = append(*reasons, "location:unspecified +3")
		return 3
	default:
		*reasons = append(*reasons, "location:country-only +0")
		return 0
	}
}

func preferenceRegions(job PreferenceJob) map[string]bool {
	regions := make(map[string]bool)
	countryRegions := location.CountryToRegion()
	for _, region := range job.Regions {
		regions[strings.ToLower(strings.TrimSpace(region))] = true
	}
	for _, country := range job.Countries {
		if region := countryRegions[location.NormalizeCountry(country)]; region != "" {
			regions[region] = true
		}
	}
	parsed := location.Parse(job.Location)
	for _, region := range parsed.Regions {
		regions[region] = true
	}
	return regions
}
