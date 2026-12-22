package bot_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/strelov1/freehire/internal/application/jobtracking"
	"github.com/strelov1/freehire/internal/engage/bot"
	"github.com/strelov1/freehire/internal/job/jobview"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/search/search"
)

type fakeSearcher struct {
	calls []search.SearchParams
	res   search.SearchResult
}

func (f *fakeSearcher) Search(_ context.Context, p search.SearchParams) (search.SearchResult, error) {
	f.calls = append(f.calls, p)
	return f.res, nil
}

func TestHelpListsOnlyPublicReadCommands(t *testing.T) {
	service := bot.New(&fakeSearcher{}, "https://jobs.example")
	for _, input := range []string{"", "help", "/start", "unknown"} {
		got := service.Handle(context.Background(), input)
		for _, want := range []string{"search <keywords>", "help"} {
			if !strings.Contains(got, want) {
				t.Errorf("Handle(%q) lacks %q: %s", input, want, got)
			}
		}
		for _, private := range []string{"save ", "hide ", "applied ", "ingest"} {
			if strings.Contains(got, private) {
				t.Errorf("Handle(%q) offers %q without account binding: %s", input, private, got)
			}
		}
	}
}

func TestSearchUsesThePublicCatalogue(t *testing.T) {
	searcher := &fakeSearcher{res: search.SearchResult{Hits: []search.JobDocument{
		{Job: jobview.Job{PublicSlug: "go-acme", Title: "Go Engineer", Company: "Acme", Location: "Remote"}},
	}}}
	service := bot.New(searcher, "https://jobs.example/")
	got := service.Handle(context.Background(), "search senior go")
	if len(searcher.calls) != 1 {
		t.Fatalf("search calls=%d", len(searcher.calls))
	}
	call := searcher.calls[0]
	if call.Query != "senior go" || call.Limit != 5 {
		t.Fatalf("search params = %+v", call)
	}
	for _, want := range []string{"Go Engineer", "Acme", "Remote", "https://jobs.example/jobs/go-acme"} {
		if !strings.Contains(got, want) {
			t.Errorf("reply lacks %q: %s", want, got)
		}
	}
}

type fakeTracker struct {
	calls []string
}

func (f *fakeTracker) SaveJob(_ context.Context, userID int64, slug string) (jobtracking.Interaction, error) {
	f.calls = append(f.calls, "save", strconv.FormatInt(userID, 10), slug)
	return jobtracking.Interaction{}, nil
}
func (f *fakeTracker) Dismiss(_ context.Context, userID int64, slug string) (jobtracking.Interaction, error) {
	f.calls = append(f.calls, "hide", strconv.FormatInt(userID, 10), slug)
	return jobtracking.Interaction{}, nil
}
func (f *fakeTracker) MarkApplied(_ context.Context, userID int64, slug, source string) (jobtracking.Interaction, error) {
	f.calls = append(f.calls, "applied:"+source, strconv.FormatInt(userID, 10), slug)
	return jobtracking.Interaction{}, nil
}

func TestLinkedAccountCommandsUseTheExistingTracker(t *testing.T) {
	tracker := &fakeTracker{}
	service := bot.New(&fakeSearcher{}, "https://jobs.example").WithTracker(tracker, "feishu")
	for _, command := range []string{"save go-acme", "hide go-acme", "applied go-acme"} {
		got := service.HandleLinked(context.Background(), command, 42)
		if !strings.Contains(got, "go-acme") {
			t.Errorf("%q = %q", command, got)
		}
	}
	if len(tracker.calls) != 9 {
		t.Fatalf("tracker calls=%v", tracker.calls)
	}
	if tracker.calls[0] != "save" || tracker.calls[3] != "hide" || tracker.calls[6] != "applied:feishu" {
		t.Fatalf("wrong operations: %v", tracker.calls)
	}
	for i := 1; i < len(tracker.calls); i += 3 {
		if tracker.calls[i] != "42" || tracker.calls[i+1] != "go-acme" {
			t.Fatalf("wrong owner/job in calls: %v", tracker.calls)
		}
	}
}

func TestAccountCommandsRequireALinkedUser(t *testing.T) {
	tracker := &fakeTracker{}
	service := bot.New(&fakeSearcher{}, "https://jobs.example").WithTracker(tracker, "feishu")
	got := service.HandleLinked(context.Background(), "save go-acme", 0)
	if !strings.Contains(got, "Link your account") || len(tracker.calls) != 0 {
		t.Fatalf("unlinked command = %q, calls=%v", got, tracker.calls)
	}
}

func TestSearchRequiresKeywordsAndHandlesNoResults(t *testing.T) {
	searcher := &fakeSearcher{}
	service := bot.New(searcher, "https://jobs.example")
	if got := service.Handle(context.Background(), "search"); !strings.Contains(got, "Usage: search <keywords>") {
		t.Fatalf("empty search = %q", got)
	}
	if got := service.Handle(context.Background(), "search missing"); !strings.Contains(got, "No jobs found") {
		t.Fatalf("empty result = %q", got)
	}
	if len(searcher.calls) != 1 {
		t.Fatalf("empty keyword search reached the index")
	}
}

func TestJobsListsLatestPublicPostings(t *testing.T) {
	searcher := &fakeSearcher{res: search.SearchResult{
		Total: 2,
		Hits: []search.JobDocument{
			{Job: jobview.Job{PublicSlug: "go-acme", Title: "Go Engineer", Company: "Acme"}},
			{Job: jobview.Job{PublicSlug: "rust-globe", Title: "Rust Engineer", Company: "Globe", Location: "Remote"}},
		},
	}}
	got := bot.New(searcher, "https://jobs.example").Handle(context.Background(), "jobs")
	if len(searcher.calls) != 1 || searcher.calls[0].Query != "" || searcher.calls[0].Limit != 5 {
		t.Fatalf("search calls = %+v", searcher.calls)
	}
	for _, want := range []string{"2 jobs", "Go Engineer", "https://jobs.example/jobs/rust-globe", "job <job-slug>"} {
		if !strings.Contains(got, want) {
			t.Errorf("jobs reply lacks %q:\n%s", want, got)
		}
	}
}

type fakeJobReader struct {
	job  db.Job
	err  error
	slug string
}

func (f *fakeJobReader) GetJobBySlug(_ context.Context, slug string) (db.Job, error) {
	f.slug = slug
	return f.job, f.err
}

func TestJobDetailUsesThePublicCatalogue(t *testing.T) {
	reader := &fakeJobReader{job: db.Job{
		PublicSlug:  "go-acme",
		Title:       "Go Engineer",
		Company:     "Acme",
		Location:    "Remote",
		Source:      "greenhouse",
		Description: "Build the global platform.",
		Enrichment:  []byte(`{"salary_min":130000,"salary_max":170000,"salary_currency":"USD","salary_period":"year"}`),
	}}
	got := bot.New(&fakeSearcher{}, "https://jobs.example").WithJobReader(reader).Handle(context.Background(), "job go-acme")
	if reader.slug != "go-acme" {
		t.Fatalf("slug = %q", reader.slug)
	}
	for _, want := range []string{"Go Engineer", "Acme", "$130K—$170K / year", "Build the global platform.", "https://jobs.example/jobs/go-acme", "save go-acme"} {
		if !strings.Contains(got, want) {
			t.Errorf("job reply lacks %q:\n%s", want, got)
		}
	}
}

func TestJobDetailDoesNotExposePrivatePostings(t *testing.T) {
	reader := &fakeJobReader{job: db.Job{PublicSlug: "private-job", Title: "Secret role", IsPrivate: true}}
	got := bot.New(&fakeSearcher{}, "https://jobs.example").WithJobReader(reader).Handle(context.Background(), "job private-job")
	if strings.Contains(got, "Secret role") || !strings.Contains(got, "not found") {
		t.Fatalf("private job leaked or returned the wrong error: %q", got)
	}
}

func TestJobDetailHandlesMissingPostings(t *testing.T) {
	reader := &fakeJobReader{err: pgx.ErrNoRows}
	got := bot.New(&fakeSearcher{}, "https://jobs.example").WithJobReader(reader).Handle(context.Background(), "job missing")
	if !strings.Contains(got, "not found") {
		t.Fatalf("missing job = %q", got)
	}
}
