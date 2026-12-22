package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/strelov1/freehire/internal/platform/db"
)

func testRow() hfRow {
	yes := true
	min, max := 90000, 120000
	currency, period := "EUR", "year"
	return hfRow{
		PublicSlug:         "senior-go-engineer-acme-1a2b",
		Source:             "greenhouse",
		Title:              "Senior Go Engineer",
		Company:            "Acme",
		CompanySlug:        "acme",
		Location:           "Remote — Europe",
		Description:        "Build Go services.",
		URL:                "https://boards.greenhouse.io/acme/jobs/1",
		PostedAt:           time.Now().UTC().Add(-2 * 24 * time.Hour).Format("2006-01-02T15:04:05"),
		WorkMode:           "remote",
		Countries:          []string{"de"},
		Regions:            []string{"eu"},
		Skills:             []string{"go", "postgresql"},
		IsTech:             &yes,
		Seniority:          "senior",
		Category:           "backend",
		EmploymentType:     "full_time",
		ExperienceYearsMin: &[]int{5}[0],
		SalaryMin:          &min,
		SalaryMax:          &max,
		SalaryCurrency:     &currency,
		SalaryPeriod:       &period,
	}
}

func TestConvertMapsSnapshotRow(t *testing.T) {
	row := testRow()
	params, reason, ok := convert(row, options{}, time.Now().UTC().AddDate(0, 0, -45))
	if !ok || reason != "" {
		t.Fatalf("convert = ok %v reason %q", ok, reason)
	}
	if params.Source != "greenhouse" || params.ExternalID != row.PublicSlug {
		t.Fatalf("identity = %q/%q", params.Source, params.ExternalID)
	}
	if params.PublicSlug != row.PublicSlug || params.CompanySlug != "acme" {
		t.Fatalf("slugs = %q/%q", params.PublicSlug, params.CompanySlug)
	}
	if !params.Remote || !params.IsTech.Valid || !params.IsTech.Bool {
		t.Fatalf("remote/tech = %v/%+v", params.Remote, params.IsTech)
	}
	if params.SalaryMinSource.Int32 != 90000 || params.SalaryMaxSource.Int32 != 120000 {
		t.Fatalf("salary = %+v/%+v", params.SalaryMinSource, params.SalaryMaxSource)
	}
	if params.ContentHash.String == "" || params.RoleFingerprint.String == "" {
		t.Fatal("hashes were not derived")
	}
	if params.ExperienceYearsMin.Int32 != 5 {
		t.Fatalf("experience = %+v", params.ExperienceYearsMin)
	}
}

func TestConvertFiltersClosedStaleAndNonTech(t *testing.T) {
	closed := testRow()
	closed.ClosedAt = "2026-08-05T00:00:00Z"
	if _, reason, _ := convert(closed, options{}, time.Time{}); reason != "closed" {
		t.Fatalf("closed reason = %q", reason)
	}

	stale := testRow()
	stale.PostedAt = "2020-01-01T00:00:00Z"
	if _, reason, _ := convert(stale, options{}, time.Now().UTC().AddDate(0, 0, -45)); reason != "stale" {
		t.Fatalf("stale reason = %q", reason)
	}

	nonTech := testRow()
	no := false
	nonTech.IsTech = &no
	if _, reason, _ := convert(nonTech, options{techOnly: true}, time.Time{}); reason != "non-tech" {
		t.Fatalf("non-tech reason = %q", reason)
	}
}

func TestConvertRejectsInvalidAndDuplicates(t *testing.T) {
	invalid := testRow()
	invalid.Title = ""
	if _, reason, ok := convert(invalid, options{}, time.Time{}); ok || reason != "invalid" {
		t.Fatalf("invalid = ok %v reason %q", ok, reason)
	}

	if _, reason, ok := convert(testRow(), options{}, time.Time{}); !ok || reason != "" {
		t.Fatalf("row should convert, got ok=%v reason=%q", ok, reason)
	}
	if dedupeKey("greenhouse", "a") != dedupeKey("greenhouse", "a") {
		t.Fatal("dedupe key is not stable")
	}
	if dedupeKey("greenhouse", "a") == dedupeKey("lever", "a") {
		t.Fatal("dedupe key ignores the source")
	}
}

func TestParseTimeAcceptsDatasetLayouts(t *testing.T) {
	for _, value := range []string{
		"2026-08-03T09:03:37",
		"2026-08-03T09:03:37.123456",
		"2026-08-03T09:03:37Z",
		"2026-08-03T09:03:37+00:00",
		"2026-08-03",
	} {
		if _, ok := parseTime(value); !ok {
			t.Errorf("parseTime(%q) failed", value)
		}
	}
}

func TestRunReportsWithoutDatabase(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "freehire_jobs_part_000.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	row := testRow()
	if err := json.NewEncoder(gz).Encode(row); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := scan(t.Context(), options{dir: dir, minPostedDays: 45, batch: 10}, &out, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "accepted=1") || !strings.Contains(out.String(), "report only") {
		t.Fatalf("report = %q", out.String())
	}
}

func TestRunMeasuresWindowFromAsOf(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "freehire_jobs_part_000.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	row := testRow()
	row.PostedAt = "2026-08-01T10:00:00"
	if err := json.NewEncoder(gz).Encode(row); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	asOf, ok := parseTime("2026-08-07")
	if !ok {
		t.Fatal("parseTime(as-of) failed")
	}

	// A 30-day window measured from the export date keeps the row; the same window
	// measured from now would drop it once the snapshot ages past it.
	var out bytes.Buffer
	if err := scan(t.Context(), options{dir: dir, minPostedDays: 30, asOf: asOf, batch: 10}, &out, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "accepted=1") {
		t.Fatalf("as-of window dropped the row: %q", out.String())
	}

	out.Reset()
	if err := scan(t.Context(), options{dir: dir, minPostedDays: 3, asOf: asOf, batch: 10}, &out, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(out.String(), "stale=1") {
		t.Fatalf("narrow window kept the row: %q", out.String())
	}
}

func TestRunWritesThroughInjectedWriter(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "freehire_jobs_part_000.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	if err := json.NewEncoder(gz).Encode(testRow()); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	var batches int
	var out bytes.Buffer
	write := func(_ context.Context, batch []db.UpsertJobParams) (int64, int64, int64) {
		batches++
		if len(batch) != 1 || batch[0].Title != "Senior Go Engineer" {
			t.Errorf("batch = %+v", batch)
		}
		return int64(len(batch)), 0, 0
	}
	if err := scan(t.Context(), options{dir: dir, minPostedDays: 45, batch: 10}, &out, write); err != nil {
		t.Fatalf("run: %v", err)
	}
	if batches != 1 || !strings.Contains(out.String(), "inserted=1") {
		t.Fatalf("batches=%d out=%q", batches, out.String())
	}
}

func TestUnmarshalRowRepairsDoubleEscapedQuotes(t *testing.T) {
	// The export escapes an embedded quote twice, which JSON reads as a literal backslash
	// followed by the end of the string.
	broken := []byte(`{"title":"Werkstudent:in IT Product \\"MIA\\" (m/w/d)","source":"arbeitsagentur"}`)
	row, repaired, err := unmarshalRow(broken)
	if err != nil {
		t.Fatalf("unmarshalRow: %v", err)
	}
	if !repaired {
		t.Fatal("row should be reported as repaired")
	}
	if row.Title != `Werkstudent:in IT Product "MIA" (m/w/d)` {
		t.Fatalf("title = %q", row.Title)
	}

	clean := []byte(`{"title":"Senior Go Engineer","source":"greenhouse"}`)
	row, repaired, err = unmarshalRow(clean)
	if err != nil || repaired || row.Title != "Senior Go Engineer" {
		t.Fatalf("clean row = %+v repaired=%v err=%v", row, repaired, err)
	}

	if _, _, err := unmarshalRow([]byte(`{"title":`)); err == nil {
		t.Fatal("a truly broken line should still fail")
	}
}

func TestConvertReportsUndatedSeparately(t *testing.T) {
	row := testRow()
	row.PostedAt = ""
	if _, reason, ok := convert(row, options{}, time.Time{}); ok || reason != "undated" {
		t.Fatalf("undated = ok %v reason %q", ok, reason)
	}
}
