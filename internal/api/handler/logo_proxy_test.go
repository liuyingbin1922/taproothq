package handler

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestLogoProxy(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0}
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		d := r.URL.Query().Get("domain")
		if d == "html.example" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an icon</html>"))
			return
		}
		if d != "good.example" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer upstream.Close()

	p := &logoProxy{
		http:       upstream.Client(),
		faviconURL: func(d string) string { return upstream.URL + "/favicon?domain=" + url.QueryEscape(d) },
		images:     make(map[string]logoCacheItem),
		domains:    make(map[string]domainCacheItem),
	}
	app := fiber.New()
	app.Get("/api/v1/logo/:name", p.get)

	// Valid domain -> 200 image/png with long cache header
	res, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/Acme?domain=good.example", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png, got %s", ct)
	}
	if cc := res.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age=86400") {
		t.Fatalf("expected cache-control, got %q", cc)
	}

	// Second call hits the cache, not upstream
	res2, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/Acme?domain=good.example", nil))
	if err != nil || res2.StatusCode != http.StatusOK {
		t.Fatalf("cached fetch failed: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected 1 upstream call after cache hit, got %d", got)
	}

	// Non-image upstream -> 404
	res3, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/Foo?domain=html.example", nil))
	if err != nil || res3.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for html upstream, got %v %v", res3.StatusCode, err)
	}

	// SSRF-shaped domain rejected before calling upstream
	before := calls.Load()
	for _, bad := range []string{"http://169.254.169.254/latest", "localhost", "foo..bar", "127.0.0.1"} {
		r, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/SSRF?domain="+url.QueryEscape(bad), nil))
		if err != nil || r.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 for bad domain %q, got %d", bad, r.StatusCode)
		}
	}
	if after := calls.Load(); after != before {
		t.Fatalf("expected zero upstream calls for invalid domains, got %d new", after-before)
	}

	// Miss caches 404 so repeated unknown logos cost one upstream fetch
	_, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/Missing?domain=missing.example", nil))
	_, _ = app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/logo/Missing?domain=missing.example", nil))
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected cached miss to avoid repeat upstream calls, got %d calls", got)
	}
}

func TestAddDirectAndInferred(t *testing.T) {
	var got []string
	seen := map[string]bool{}
	add := func(d string) {
		if d != "" && !seen[d] {
			seen[d] = true
			got = append(got, d)
		}
	}
	addDirectAndInferred([]string{
		"https://job-boards.greenhouse.io/acme/jobs/123",
		"https://careers.toasttab.com/jobs?gh_jid=1",
		"https://leidos.wd5.myworkdayjobs.com/External/job/1",
		"https://himalayas.app/companies/nttdata/jobs/1",
	}, add)
	joined := strings.Join(got, ",")
	for _, want := range []string{"toasttab.com", "leidos.com", "nttdata.com"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %s in %s", want, joined)
		}
	}
}
