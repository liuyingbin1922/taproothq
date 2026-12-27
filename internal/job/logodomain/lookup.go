package logodomain

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CompanyLogoSources reads the company's stated website and a sample of its open
// job posting URLs for the logo proxy to derive candidate domains from.
// cacheable is false on a company lookup error, so a transient database fault is
// not cached as an empty result.
func CompanyLogoSources(ctx context.Context, pool *pgxpool.Pool, slug string) (website string, urls []string, cacheable bool) {
	if pool == nil {
		return "", nil, false
	}
	err := pool.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(domains[1], ''), company_info->>'feed_website', '')
		FROM companies WHERE slug = $1 LIMIT 1`, slug).Scan(&website)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, false
	}

	rows, err := pool.Query(ctx, `
		SELECT COALESCE(NULLIF(application_url, ''), url)
		FROM jobs
		WHERE company_slug = $1 AND closed_at IS NULL AND COALESCE(NULLIF(application_url, ''), url) <> ''
		  AND NOT is_private
		LIMIT 16`, slug)
	if err != nil {
		return website, nil, true
	}
	defer rows.Close()
	for rows.Next() {
		var u string
		if rows.Scan(&u) == nil {
			urls = append(urls, u)
		}
	}
	return website, urls, true
}
