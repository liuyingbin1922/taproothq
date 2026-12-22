package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/engage/notify"
	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/search/search"
)

// JobReader reads a public job by its slug. The caller additionally rejects private postings.
type JobReader interface {
	GetJobBySlug(ctx context.Context, publicSlug string) (db.Job, error)
}

// WithJobReader enables the job-detail command through the shared public read model.
func (s *Service) WithJobReader(reader JobReader) *Service {
	s.jobs = reader
	return s
}

func (s *Service) listJobs(ctx context.Context) string {
	if s.search == nil {
		return "Job search is not configured."
	}
	result, err := s.search.Search(ctx, search.SearchParams{Limit: 5, Sort: []string{"created_at:desc"}})
	if err != nil {
		return "Could not load jobs. Try again later."
	}
	if len(result.Hits) == 0 {
		return "No open jobs found."
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%d jobs found:\n", result.Total)
	for i, hit := range result.Hits {
		job := hit.Job
		fmt.Fprintf(&out, "\n%d. %s — %s\n", i+1, oneLine(job.Title), oneLine(job.Company))
		if job.Location != "" {
			out.WriteString(oneLine(job.Location) + "\n")
		}
		out.WriteString(s.origin + "/jobs/" + job.PublicSlug + "\n")
	}
	out.WriteString("\nDetails: job <job-slug> · Save (linked): save <job-slug>")
	return out.String()
}

func (s *Service) jobDetail(ctx context.Context, slug string) string {
	if slug == "" {
		return "Usage: job <job-slug>"
	}
	if s.jobs == nil {
		return "Job details are not configured."
	}
	row, err := s.jobs.GetJobBySlug(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Sprintf("Job %q not found.", slug)
	}
	if err != nil {
		return "Could not load the job. Try again later."
	}
	if row.IsPrivate {
		return fmt.Sprintf("Job %q not found.", slug)
	}
	job, err := jobview.FromRow(row)
	if err != nil {
		return "Could not load the job. Try again later."
	}
	var out strings.Builder
	out.WriteString(oneLine(job.Title) + "\n")
	fmt.Fprintf(&out, "%s · %s", oneLine(job.Company), oneLine(job.Location))
	if job.WorkMode != "" {
		out.WriteString(" · " + oneLine(job.WorkMode))
	}
	out.WriteString("\n")
	if salary := (notify.DigestJob{
		SalaryMin:      intValue(job.Enrichment.SalaryMin),
		SalaryMax:      intValue(job.Enrichment.SalaryMax),
		SalaryCurrency: job.Enrichment.SalaryCurrency,
		SalaryPeriod:   job.Enrichment.SalaryPeriod,
	}).SalaryString(); salary != "" {
		out.WriteString("Salary: " + salary + "\n")
	}
	if job.Source != "" {
		out.WriteString("Source: " + oneLine(job.Source) + "\n")
	}
	out.WriteString("Link: " + s.origin + "/jobs/" + job.PublicSlug + "\n")
	if description := boundedText(job.Description, 1200); description != "" {
		out.WriteString("\n" + description + "\n")
	}
	fmt.Fprintf(&out, "\nCommands: save %s · applied %s · hide %s", job.PublicSlug, job.PublicSlug, job.PublicSlug)
	return out.String()
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func boundedText(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}
