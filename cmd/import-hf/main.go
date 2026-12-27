// Command import-hf backfills the catalogue from the public freehire Hugging Face
// dataset (istrelov/freehire-jobs). The dataset is a snapshot, not a live feed: it is
// a bootstrap for an empty or thin catalogue, and the normal ingest workers remain the
// source of freshness afterwards.
//
// The shards are read locally, so the command needs no network:
//
//	go run ./cmd/import-hf --dir ./freehire-jobs --as-of=2026-08-07 --min-posted-days=30
//	go run ./cmd/import-hf --dir ./freehire-jobs --as-of=2026-08-07 --min-posted-days=30 --limit=10000 --apply
//
// It reports by default; nothing is written without --apply. Every accepted row goes
// through jobderive and jobhash, the same derivation and change fingerprint the ingest
// pipeline uses, so a later live crawl of the same job updates rather than forks it.
// Rows already closed in the snapshot, rows whose posted_at is older than the window,
// and (optionally) non-technical rows are skipped.
//
// --as-of exists because the age window has to be measured against the snapshot's export
// date, not against today: the export date drifts further into the past on every run, so
// a window measured from now would silently accept nothing once the snapshot is older
// than the window itself.
//
// Two properties of the export shape the code below. About one row in seven escapes its
// embedded quotes twice, which is not valid JSON and is repaired before the row is
// dropped; roughly one row in thirty carries no posted_at at all, and those are counted
// separately rather than dated by guesswork. Decoding and derivation run on a worker pool
// and the writes go through job.Upsert, the same path ingest takes.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/job/job"
	"github.com/strelov1/freehire/internal/job/jobderive"
	"github.com/strelov1/freehire/internal/job/jobhash"
	"github.com/strelov1/freehire/internal/platform/db"
	"github.com/strelov1/freehire/internal/platform/pgconv"
	"github.com/strelov1/freehire/internal/platform/pgerr"
	"github.com/strelov1/freehire/internal/platform/worker"
)

const (
	defaultMinPostedDays = 45
	defaultBatch         = 500
	maxDescriptionBytes  = 8 << 20
)

type options struct {
	dir           string
	minPostedDays int
	asOf          time.Time
	limit         int
	batch         int
	includeClosed bool
	techOnly      bool
	apply         bool
}

// writer persists one accepted batch and reports what the upsert did.
type writer func(ctx context.Context, batch []db.UpsertJobParams) (inserted, changed, failed int64)

var (
	dir           = flag.String("dir", "", "directory containing freehire_jobs_part_*.jsonl.gz (required)")
	minPostedDays = flag.Int("min-posted-days", defaultMinPostedDays, "skip postings older than this many days before --as-of; 0 disables")
	asOf          = flag.String("as-of", "", "date the window is measured back from, YYYY-MM-DD or RFC3339 (default: now; use the snapshot's export date)")
	limit         = flag.Int("limit", 0, "maximum accepted rows to import; 0 means no limit")
	batchSize     = flag.Int("batch", defaultBatch, "rows per write batch")
	includeClosed = flag.Bool("include-closed", false, "import rows the snapshot already marks closed")
	techOnly      = flag.Bool("tech-only", false, "skip rows whose is_tech is false")
	apply         = flag.Bool("apply", false, "write to the database; without it the run only reports")
)

func main() {
	flag.Parse()
	worker.Main(run)
}

func run() int {
	opts := options{
		dir:           *dir,
		minPostedDays: *minPostedDays,
		limit:         *limit,
		batch:         *batchSize,
		includeClosed: *includeClosed,
		techOnly:      *techOnly,
		apply:         *apply,
	}
	if opts.dir == "" {
		log.Print("import-hf: --dir is required")
		return 2
	}
	if opts.batch < 1 {
		opts.batch = defaultBatch
	}
	if *asOf != "" {
		parsed, ok := parseTime(*asOf)
		if !ok {
			log.Printf("import-hf: --as-of %q is not a date", *asOf)
			return 2
		}
		opts.asOf = parsed
	}
	if opts.apply {
		return runApply(opts)
	}
	return runReport(opts)
}

func runReport(opts options) int {
	if err := scan(context.Background(), opts, os.Stdout, nil); err != nil {
		log.Printf("import-hf: %v", err)
		return 1
	}
	return 0
}

func runApply(opts options) int {
	ctx, _, pool, cleanup, err := worker.Bootstrap(context.Background())
	if err != nil {
		log.Printf("database: %v", err)
		return 1
	}
	defer cleanup()

	if err := scan(ctx, opts, os.Stdout, func(ctx context.Context, batch []db.UpsertJobParams) (int64, int64, int64) {
		return writeBatch(ctx, pool, batch)
	}); err != nil {
		log.Printf("import-hf: %v", err)
		return 1
	}
	return 0
}

type stats struct {
	files      int
	scanned    int64
	accepted   int64
	closed     int64
	stale      int64
	nonTech    int64
	invalid    int64
	undated    int64
	repaired   int64
	duplicates int64
	inserted   int64
	changed    int64
	failed     int64
}

func scan(ctx context.Context, opts options, stdout io.Writer, write writer) error {
	files, err := filepath.Glob(filepath.Join(opts.dir, "freehire_jobs_part_*.jsonl.gz"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no freehire_jobs_part_*.jsonl.gz files in %s", opts.dir)
	}
	sort.Strings(files)

	now := opts.asOf
	if now.IsZero() {
		now = time.Now().UTC()
	}
	cutoff := time.Time{}
	if opts.minPostedDays > 0 {
		cutoff = now.AddDate(0, 0, -opts.minPostedDays)
	}
	if !cutoff.IsZero() {
		_, _ = fmt.Fprintf(stdout, "import-hf: window %s .. %s (min-posted-days=%d)\n",
			cutoff.Format("2006-01-02"), now.Format("2006-01-02"), opts.minPostedDays)
	}

	st := &stats{files: len(files)}
	seen := make(map[uint64]struct{}, 1<<16)
	var batch []db.UpsertJobParams

	// The per-row work is dominated by JSON decoding and the dictionary passes in
	// jobderive, which is CPU-bound and independent per row: split it across workers.
	workers := runtime.GOMAXPROCS(0)
	if v := os.Getenv("IMPORT_HF_WORKERS"); v != "" {
		if n, convErr := strconv.Atoi(v); convErr == nil && n > 0 {
			workers = n
		}
	}
	lines := make(chan []byte, 64)
	results := make(chan outcome, 64)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for raw := range lines {
				results <- decode(raw, opts, cutoff)
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	// One dispatcher owns the dedupe set, the limit and the per-reason counters, so there
	// is exactly one place that decides what "accepted" means. Full batches go to a pool of
	// writers: one connection cannot push millions of rows (UpsertJob is a wide upsert with
	// the company write and the change fingerprint on it), and several connections in
	// parallel is what turns the import from days into an afternoon.
	batches := make(chan []db.UpsertJobParams, 4)
	var (
		stMu     sync.Mutex
		writeErr error
		pool     sync.WaitGroup
	)
	// Measured against a local Postgres, one writing connection is already the fastest
	// configuration (the shared companies row serializes concurrent upserts); a remote
	// database pays a round trip per row instead, where a few connections pay off. Keep
	// the pool small and configurable rather than assuming either.
	writerCount := min(workers, 4)
	if v := os.Getenv("IMPORT_HF_WRITERS"); v != "" {
		if n, convErr := strconv.Atoi(v); convErr == nil && n > 0 {
			writerCount = n
		}
	}
	if write == nil {
		writerCount = 0
	}
	for i := 0; i < writerCount; i++ {
		pool.Add(1)
		go func() {
			defer pool.Done()
			for b := range batches {
				inserted, changed, failed := write(ctx, b)
				stMu.Lock()
				st.inserted += inserted
				st.changed += changed
				st.failed += failed
				_, _ = fmt.Fprintf(stdout, "import-hf: scanned=%d accepted=%d inserted=%d changed=%d failed=%d\n",
					atomic.LoadInt64(&st.scanned), atomic.LoadInt64(&st.accepted), st.inserted, st.changed, st.failed)
				stMu.Unlock()
			}
		}()
	}

	dispatcher := make(chan struct{})
	go func() {
		defer close(dispatcher)
		send := func(rows []db.UpsertJobParams) bool {
			if write == nil {
				return true
			}
			select {
			case batches <- rows:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for res := range results {
			switch res.reason {
			case "closed":
				st.closed++
				continue
			case "stale":
				st.stale++
				continue
			case "non-tech":
				st.nonTech++
				continue
			case "invalid":
				st.invalid++
				continue
			case "undated":
				st.undated++
				continue
			}
			if !res.ok {
				st.invalid++
				continue
			}
			if res.repaired {
				st.repaired++
			}
			key := dedupeKey(res.params.Source, res.params.ExternalID)
			if _, exists := seen[key]; exists {
				st.duplicates++
				continue
			}
			seen[key] = struct{}{}
			if opts.limit > 0 && atomic.LoadInt64(&st.accepted) >= int64(opts.limit) {
				continue
			}
			atomic.AddInt64(&st.accepted, 1)
			batch = append(batch, res.params)
			if len(batch) >= opts.batch {
				if !send(batch) {
					writeErr = ctx.Err()
				}
				batch = nil
			}
		}
		if len(batch) > 0 {
			if !send(batch) {
				writeErr = ctx.Err()
			}
		}
	}()

	readErr := readShards(ctx, files, opts, st, lines)
	close(lines)
	<-dispatcher
	close(batches)
	pool.Wait()
	if readErr != nil {
		return readErr
	}
	if writeErr != nil {
		return writeErr
	}

	_, _ = fmt.Fprintf(stdout,
		"import-hf: files=%d scanned=%d accepted=%d closed=%d stale=%d non-tech=%d undated=%d invalid=%d duplicates=%d repaired=%d\n",
		st.files, st.scanned, st.accepted, st.closed, st.stale, st.nonTech, st.undated, st.invalid, st.duplicates, st.repaired)
	if write != nil {
		_, _ = fmt.Fprintf(stdout, "import-hf: wrote inserted=%d changed=%d failed=%d\n", st.inserted, st.changed, st.failed)
		if st.failed > 0 {
			return fmt.Errorf("%d rows failed to write", st.failed)
		}
	} else {
		_, _ = fmt.Fprintln(stdout, "import-hf: report only; rerun with --apply to write")
	}
	return nil
}

// outcome is one decoded row after conversion: either a reason it was dropped or the
// parameters to upsert.
type outcome struct {
	params   db.UpsertJobParams
	reason   string
	ok       bool
	repaired bool
}

func decode(raw []byte, opts options, cutoff time.Time) outcome {
	row, repaired, err := unmarshalRow(raw)
	if err != nil {
		return outcome{reason: "invalid"}
	}
	params, reason, ok := convert(row, opts, cutoff)
	return outcome{params: params, reason: reason, ok: ok, repaired: repaired}
}

// unmarshalRow decodes one JSONL line, repairing the export's double-escaped quotes.
//
// Roughly one row in seven carries its embedded quotes as `\\"` — a backslash, another
// backslash and the quote — which is not valid JSON: the first pair closes a literal
// backslash and the quote then ends the string, so encoding/json rejects the whole line.
// Measured on the 2026-08-07 export, collapsing that one sequence to `\\"` recovers every
// failing line in a 60,000-row shard (8,327 of them) and repairs none that were valid.
// The rewrite is only attempted after the row has already failed to parse, so it cannot
// damage a well-formed line, and a repair that still does not parse is still dropped.
func unmarshalRow(raw []byte) (hfRow, bool, error) {
	var row hfRow
	if err := json.Unmarshal(raw, &row); err == nil {
		return row, false, nil
	}
	var repairedRow hfRow
	if err := json.Unmarshal(collapseDoubleEscapedQuotes(raw), &repairedRow); err != nil {
		return hfRow{}, false, err
	}
	return repairedRow, true, nil
}

// collapseDoubleEscapedQuotes rewrites the byte sequence backslash, backslash, quote to
// backslash, quote. Everything else is left exactly as exported.
func collapseDoubleEscapedQuotes(raw []byte) []byte {
	if !bytes.Contains(raw, []byte{'\\', '\\', '"'}) {
		return raw
	}
	return bytes.ReplaceAll(raw, []byte{'\\', '\\', '"'}, []byte{'\\', '"'})
}

// dedupeKey folds (source, external id) to 64 bits so the run's duplicate set stays a few
// hundred MB at the full six-million-row snapshot instead of a few GB of strings.
func dedupeKey(source, externalID string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(source))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(externalID))
	return h.Sum64()
}

func readShards(ctx context.Context, files []string, opts options, st *stats, lines chan<- []byte) error {
	for _, path := range files {
		if err := readShard(ctx, path, opts, st, lines); err != nil {
			return err
		}
		if opts.limit > 0 && atomic.LoadInt64(&st.accepted) >= int64(opts.limit) {
			return nil
		}
	}
	return nil
}

func readShard(ctx context.Context, path string, opts options, st *stats, lines chan<- []byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer func() { _ = gz.Close() }()

	sc := bufio.NewScanner(gz)
	sc.Buffer(make([]byte, 64*1024), maxDescriptionBytes)
	for sc.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if opts.limit > 0 && atomic.LoadInt64(&st.accepted) >= int64(opts.limit) {
			return nil
		}
		// Scanner reuses its buffer, and the workers outlive this iteration.
		raw := make([]byte, len(sc.Bytes()))
		copy(raw, sc.Bytes())
		atomic.AddInt64(&st.scanned, 1)
		lines <- raw
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeBatch(ctx context.Context, pool *pgxpool.Pool, batch []db.UpsertJobParams) (inserted, changed, failed int64) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("import-hf: begin: %v", err)
		return 0, 0, int64(len(batch))
	}
	for _, params := range batch {
		row, err := job.Upsert(ctx, tx, params)
		if err != nil {
			_ = tx.Rollback(ctx)
			// Retry individually so one bad row does not discard the whole batch. The
			// transaction is aborted, so the retries take their own.
			for _, retry := range batch {
				row, err := upsertWithRetry(ctx, pool, retry)
				if err != nil {
					failed++
					log.Printf("import-hf: %s/%s: %v", retry.Source, retry.ExternalID, err)
					continue
				}
				if row.Inserted.Bool {
					inserted++
				}
				if row.Changed {
					changed++
				}
			}
			return inserted, changed, failed
		}
		if row.Inserted.Bool {
			inserted++
		}
		if row.Changed {
			changed++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("import-hf: commit: %v", err)
		return 0, 0, int64(len(batch))
	}
	return inserted, changed, failed
}

// upsertWithRetry retries a row the database refused for a transient reason. The durable one
// here is a deadlock: every upsert writes the posting's company row, so two writing
// connections that reach the same two companies in opposite orders deadlock, and the loser
// succeeds on a retry. Measured on the first 500k-row run, 23 rows hit it and every one was
// a plain row rather than a bad one.
func upsertWithRetry(ctx context.Context, pool *pgxpool.Pool, params db.UpsertJobParams) (db.UpsertJobRow, error) {
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return db.UpsertJobRow{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		row, err := upsertOnce(ctx, pool, params)
		if err == nil {
			return row, nil
		}
		lastErr = err
		if !retryableWrite(err) {
			return db.UpsertJobRow{}, err
		}
	}
	return db.UpsertJobRow{}, lastErr
}

// upsertOnce writes one row through the shared job.Upsert path in its own transaction.
func upsertOnce(ctx context.Context, pool *pgxpool.Pool, params db.UpsertJobParams) (db.UpsertJobRow, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return db.UpsertJobRow{}, err
	}
	row, err := job.Upsert(ctx, tx, params)
	if err != nil {
		_ = tx.Rollback(ctx)
		return db.UpsertJobRow{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return db.UpsertJobRow{}, err
	}
	return row, nil
}

// retryableWrite reports the SQLSTATEs a retry can clear: deadlock and serialization failure.
func retryableWrite(err error) bool {
	return pgerr.IsDeadlock(err) || pgerr.IsSerializationFailure(err)
}

// hfRow mirrors the dataset's JSONL row. Unknown fields are ignored, so a later export
// can add columns without breaking the importer.
type hfRow struct {
	PublicSlug         string   `json:"public_slug"`
	Source             string   `json:"source"`
	Title              string   `json:"title"`
	Company            string   `json:"company"`
	CompanySlug        string   `json:"company_slug"`
	Location           string   `json:"location"`
	Description        string   `json:"description"`
	URL                string   `json:"url"`
	PostedAt           string   `json:"posted_at"`
	ClosedAt           string   `json:"closed_at"`
	Countries          []string `json:"countries"`
	Regions            []string `json:"regions"`
	Cities             []string `json:"cities"`
	WorkMode           string   `json:"work_mode"`
	Skills             []string `json:"skills"`
	Collections        []string `json:"collections"`
	IsTech             *bool    `json:"is_tech"`
	Seniority          string   `json:"seniority"`
	Category           string   `json:"category"`
	PostingLanguage    string   `json:"posting_language"`
	EmploymentType     string   `json:"employment_type"`
	EducationLevel     string   `json:"education_level"`
	EnglishLevel       string   `json:"english_level"`
	ExperienceYearsMin *int     `json:"experience_years_min"`
	SalaryMin          *int     `json:"salary_min"`
	SalaryMax          *int     `json:"salary_max"`
	SalaryCurrency     *string  `json:"salary_currency"`
	SalaryPeriod       *string  `json:"salary_period"`
}

func convert(row hfRow, opts options, cutoff time.Time) (db.UpsertJobParams, string, bool) {
	if strings.TrimSpace(row.Title) == "" || strings.TrimSpace(row.URL) == "" || strings.TrimSpace(row.Source) == "" {
		return db.UpsertJobParams{}, "invalid", false
	}
	if row.ClosedAt != "" && !opts.includeClosed {
		return db.UpsertJobParams{}, "closed", false
	}
	posted, ok := parseTime(row.PostedAt)
	if !ok {
		// No posted_at is its own reason: the export omits it on a few percent of rows, and
		// that is a property of the source rather than a malformed line.
		return db.UpsertJobParams{}, "undated", false
	}
	if !cutoff.IsZero() && posted.Before(cutoff) {
		return db.UpsertJobParams{}, "stale", false
	}
	if opts.techOnly && row.IsTech != nil && !*row.IsTech {
		return db.UpsertJobParams{}, "non-tech", false
	}

	externalID := strings.TrimSpace(row.PublicSlug)
	if externalID == "" {
		externalID = row.URL
	}
	derived := jobderive.Derive(jobderive.Input{
		Title:              row.Title,
		Company:            row.Company,
		Source:             row.Source,
		ExternalID:         externalID,
		Location:           row.Location,
		Description:        row.Description,
		WorkMode:           row.WorkMode,
		Countries:          row.Countries,
		Regions:            row.Regions,
		Cities:             row.Cities,
		Seniority:          row.Seniority,
		Category:           row.Category,
		EmploymentType:     row.EmploymentType,
		Skills:             row.Skills,
		ExperienceYearsMin: row.ExperienceYearsMin,
		EducationLevel:     row.EducationLevel,
		EnglishLevel:       row.EnglishLevel,
		SalaryMin:          row.SalaryMin,
		SalaryMax:          row.SalaryMax,
		SalaryCurrency:     pointerValue(row.SalaryCurrency),
		SalaryPeriod:       pointerValue(row.SalaryPeriod),
		IsTechHint:         row.IsTech != nil && *row.IsTech,
	})
	if slug := strings.TrimSpace(row.CompanySlug); slug != "" {
		derived.CompanySlug = slug
	}
	if slug := strings.TrimSpace(row.PublicSlug); slug != "" {
		derived.PublicSlug = slug
	}

	workMode := derived.WorkMode
	remote := workMode == "remote" || strings.Contains(strings.ToLower(row.Location), "remote")
	isTech := pgtypeBool(row.IsTech, derived.IsTech)
	params := db.UpsertJobParams{
		Source:               row.Source,
		ExternalID:           externalID,
		URL:                  row.URL,
		Title:                row.Title,
		Company:              row.Company,
		CompanySlug:          derived.CompanySlug,
		Location:             row.Location,
		Remote:               remote,
		Description:          row.Description,
		PostedAt:             pgtypeTime(posted),
		PublicSlug:           derived.PublicSlug,
		Countries:            derived.Countries,
		Regions:              derived.Regions,
		Cities:               derived.Cities,
		Metros:               derived.Metros,
		WorkMode:             workMode,
		Skills:               derived.Skills,
		Seniority:            derived.Seniority,
		Category:             derived.Category,
		IsTech:               isTech,
		RequiresClearance:    pgtypeOptionalBool(derived.RequiresClearance),
		ViaRecruiter:         pgtypeOptionalBool(derived.ViaRecruiter),
		Equity:               pgtypeOptionalText(derived.Equity),
		ClearanceLevels:      derived.ClearanceLevels,
		Perks:                derived.Perks,
		Engagement:           derived.Engagement,
		PostingLanguage:      derived.PostingLanguage,
		EmploymentType:       derived.EmploymentType,
		EducationLevel:       derived.EducationLevel,
		EnglishLevel:         derived.EnglishLevel,
		ExperienceYearsMin:   pgtypeOptionalInt(derived.ExperienceYearsMin),
		SalaryMinSource:      pgtypeOptionalInt(derived.SalaryMin),
		SalaryMaxSource:      pgtypeOptionalInt(derived.SalaryMax),
		SalaryCurrencySource: pointerValue(row.SalaryCurrency),
		SalaryPeriodSource:   pointerValue(row.SalaryPeriod),
	}
	params.ContentHash = pgtypeOptionalText(jobhash.Of(params))
	params.RoleFingerprint = pgtypeOptionalText(jobhash.RoleFingerprint(params))
	return params, "", true
}

func parseTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func pointerValue[T any](v *T) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(*v)
}

func pgtypeTime(t time.Time) pgtype.Timestamptz {
	return pgconv.Instant(t)
}

func pgtypeOptionalText(s string) pgtype.Text {
	return pgconv.Text(s)
}

func pgtypeOptionalInt(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

func pgtypeOptionalBool(v *bool) pgtype.Bool {
	if v == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *v, Valid: true}
}

func pgtypeBool(primary, fallback *bool) pgtype.Bool {
	if primary != nil {
		return pgtype.Bool{Bool: *primary, Valid: true}
	}
	return pgtypeOptionalBool(fallback)
}
