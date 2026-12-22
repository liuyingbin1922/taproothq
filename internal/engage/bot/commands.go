// Package bot provides platform-neutral, public read-only chat commands.
package bot

import (
	"context"
	"fmt"
	"strings"

	"github.com/strelov1/freehire/internal/application/jobtracking"
	"github.com/strelov1/freehire/internal/search/search"
)

// Searcher is the public job-search backend used by the search command.
type Searcher interface {
	Search(ctx context.Context, p search.SearchParams) (search.SearchResult, error)
}

// Tracker is Taproot's existing per-user job-state service.
type Tracker interface {
	SaveJob(ctx context.Context, userID int64, slug string) (jobtracking.Interaction, error)
	Dismiss(ctx context.Context, userID int64, slug string) (jobtracking.Interaction, error)
	MarkApplied(ctx context.Context, userID int64, slug, source string) (jobtracking.Interaction, error)
}

// Service executes public commands and account actions for an already resolved owner.
type Service struct {
	search  Searcher
	origin  string
	tracker Tracker
	channel string
	jobs    JobReader
}

func New(search Searcher, origin string) *Service {
	return &Service{search: search, origin: strings.TrimRight(origin, "/")}
}

// WithTracker enables account actions for linked chats through the existing tracking service.
func (s *Service) WithTracker(tracker Tracker, channel string) *Service {
	s.tracker, s.channel = tracker, channel
	return s
}

// Handle executes one public command. Account commands reject the missing identity.
func (s *Service) Handle(ctx context.Context, input string) string {
	return s.handle(ctx, input, 0)
}

// HandleLinked executes a command as the already resolved account owner.
func (s *Service) HandleLinked(ctx context.Context, input string, userID int64) string {
	return s.handle(ctx, input, userID)
}

func (s *Service) handle(ctx context.Context, input string, userID int64) string {
	raw := strings.TrimSpace(input)
	raw = strings.TrimSpace(strings.TrimLeft(raw, "/"))
	if raw == "" {
		return helpText()
	}
	parts := strings.Fields(raw)
	command := strings.ToLower(parts[0])
	switch command {
	case "help", "start":
		return helpText()
	case "search":
		query := strings.TrimSpace(strings.TrimPrefix(raw, parts[0]))
		if query == "" {
			return "Usage: search <keywords>"
		}
		return s.searchJobs(ctx, query)
	case "jobs", "list":
		return s.listJobs(ctx)
	case "job":
		return s.jobDetail(ctx, strings.TrimSpace(strings.TrimPrefix(raw, parts[0])))
	case "save", "hide", "applied":
		slug := strings.TrimSpace(strings.TrimPrefix(raw, parts[0]))
		return s.updateJob(ctx, command, slug, userID)
	default:
		return fmt.Sprintf("Unknown command %q.\n\n%s", command, helpText())
	}
}

func (s *Service) updateJob(ctx context.Context, action, slug string, userID int64) string {
	if slug == "" {
		return "Usage: " + action + " <job-slug>"
	}
	if s.tracker == nil {
		return "Account actions are not configured."
	}
	if userID == 0 {
		return "Link your account first, then retry this command."
	}
	var err error
	switch action {
	case "save":
		_, err = s.tracker.SaveJob(ctx, userID, slug)
	case "hide":
		_, err = s.tracker.Dismiss(ctx, userID, slug)
	case "applied":
		_, err = s.tracker.MarkApplied(ctx, userID, slug, s.channel)
	}
	if err != nil {
		return fmt.Sprintf("Could not update %q. Check the job slug and try again.", slug)
	}
	switch action {
	case "save":
		return fmt.Sprintf("Saved %q.", slug)
	case "hide":
		return fmt.Sprintf("Hid %q.", slug)
	default:
		return fmt.Sprintf("Marked %q as applied.", slug)
	}
}

func helpText() string {
	return "Taproot commands:\n\njobs              List latest public jobs\nsearch <keywords> Search public jobs\njob <job-slug>    Read a public job\nhelp              Show this help"
}

func (s *Service) searchJobs(ctx context.Context, query string) string {
	if s.search == nil {
		return "Job search is not configured."
	}
	result, err := s.search.Search(ctx, search.SearchParams{
		Query: query, Limit: 5, Sort: []string{"created_at:desc"},
	})
	if err != nil {
		return "Job search failed. Try again later."
	}
	if len(result.Hits) == 0 {
		return fmt.Sprintf("No jobs found for %q.", query)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Jobs for %q:\n", query)
	for i, hit := range result.Hits {
		job := hit.Job
		fmt.Fprintf(&out, "\n%d. %s — %s\n", i+1, job.Title, job.Company)
		if job.Location != "" {
			out.WriteString(job.Location + "\n")
		}
		out.WriteString(s.origin + "/jobs/" + job.PublicSlug + "\n")
	}
	return out.String()
}
