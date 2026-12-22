//go:build integration

package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/testdb"
)

func TestJobDetailUsesRealPublicSchema(t *testing.T) {
	pool := testdb.Pool(t)
	queries := db.New(pool)
	ctx := context.Background()
	for _, job := range []struct {
		externalID string
		slug       string
		title      string
		private    bool
	}{
		{externalID: "public", slug: "go-acme", title: "Go Engineer"},
		{externalID: "private", slug: "secret-role", title: "Secret role", private: true},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO jobs (source, external_id, url, title, public_slug, company, description, is_private)
			VALUES ('test', $1, 'https://example.test/job', $2, $3, 'Acme', 'Build the platform.', $4)`,
			job.externalID, job.title, job.slug, job.private); err != nil {
			t.Fatal(err)
		}
	}
	service := New(nil, "https://jobs.example").WithJobReader(queries)
	got := service.Handle(ctx, "job go-acme")
	if !strings.Contains(got, "Go Engineer") || !strings.Contains(got, "https://jobs.example/jobs/go-acme") {
		t.Fatalf("public detail = %q", got)
	}
	private := service.Handle(ctx, "job secret-role")
	if strings.Contains(private, "Secret role") || !strings.Contains(private, "not found") {
		t.Fatalf("private detail = %q", private)
	}
}
