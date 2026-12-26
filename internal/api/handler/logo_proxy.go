package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/strelov1/freehire/internal/dict/normalize"
	"github.com/strelov1/freehire/internal/platform/safehttp"
)

const (
	logoFetchTimeout   = 10 * time.Second
	logoMaxBytes       = 300 << 10
	logoImageCacheTTL  = 24 * time.Hour
	logoMissCacheTTL   = 3 * time.Minute
	logoDomainCacheTTL = 24 * time.Hour
	logoMaxCacheItems  = 4096
)

var logoDomainRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*\.[a-z]{2,63}$`)

type logoCacheItem struct {
	data    []byte
	ctype   string
	ok      bool
	expires time.Time
}

type domainCacheItem struct {
	list    []string
	expires time.Time
}

// logoProxy serves company/source favicons behind one same-origin endpoint so the
// browser never talks to a third-party favicon service directly. A 404 tells the
// client's EntityLogo to draw its initials monogram instead.
type logoProxy struct {
	pool               *pgxpool.Pool
	http               *http.Client
	faviconURL         func(domain string) string
	fallbackFaviconURL func(domain string) string

	mu      sync.Mutex
	images  map[string]logoCacheItem
	domains map[string]domainCacheItem
}

func registerLogoProxy(api fiber.Router, pool *pgxpool.Pool) {
	p := &logoProxy{
		pool: pool,
		http: safehttp.NewClient(15 * time.Second),
		faviconURL: func(domain string) string {
			return "https://icons.duckduckgo.com/ip3/" + domain + ".ico"
		},
		fallbackFaviconURL: func(domain string) string {
			return "https://www.google.com/s2/favicons?domain=" + url.QueryEscape(domain) + "&sz=128"
		},
		images:  make(map[string]logoCacheItem),
		domains: make(map[string]domainCacheItem),
	}
	api.Get("/logo/:name", p.get)
}

func cleanLogoDomain(raw string) string {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if i := strings.IndexByte(d, '/'); i >= 0 {
		d = d[:i]
	}
	if i := strings.IndexByte(d, ':'); i >= 0 {
		d = d[:i]
	}
	d = strings.TrimSuffix(d, ".")
	if len(d) == 0 || len(d) > 253 || !logoDomainRE.MatchString(d) {
		return ""
	}
	return d
}

func (p *logoProxy) lookupDomains(ctx context.Context, name string) ([]string, bool) {
	if p.pool == nil {
		return nil, false
	}
	slug := normalize.CompanySlug(name)
	if slug == "" {
		return nil, false
	}
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if d != "" && !seen[d] && len(out) < 4 {
			seen[d] = true
			out = append(out, d)
		}
	}

	var raw string
	err := p.pool.QueryRow(ctx, `
		SELECT COALESCE(NULLIF(domains[1], ''), company_info->>'feed_website', '')
		FROM companies WHERE slug = $1 LIMIT 1`, slug).Scan(&raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}
	add(cleanLogoDomain(raw))

	rows, err := p.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(application_url, ''), url)
		FROM jobs
		WHERE company_slug = $1 AND closed_at IS NULL AND COALESCE(NULLIF(application_url, ''), url) <> ''
		LIMIT 16`, slug)
	if err != nil {
		return out, true
	}
	defer rows.Close()
	var urls []string
	for rows.Next() {
		var u string
		if rows.Scan(&u) == nil {
			urls = append(urls, u)
		}
	}
	addDirectAndInferred(urls, add)
	return out, true
}

var nonEmployerHostSuffixes = []string{
	"greenhouse.io", "lever.co", "ashbyhq.com", "myworkdayjobs.com", "workday.com",
	"smartrecruiters.com", "icims.com", "jobvite.com", "bamboohr.com", "workable.com",
	"recruitee.com", "personio.de", "personio.com", "himalayas.app", "remotive.com",
	"remoteok.com", "weworkremotely.com", "jobicy.com", "arbeitnow.com", "europa.eu",
	"jobnet.dk", "jobtechdev.se", "nofluffjobs.com", "mycareersfuture.gov.sg",
	"linkedin.com", "indeed.com", "t.me", "telegram.org", "google.com", "gmail.com",
	"applytojob.com", "recruiterbox.com", "talent.com", "jooble.org", "adzuna.com",
	"whatjobs.com", "ziprecruiter.com",
}

var twoPartSuffixes = map[string]bool{
	"co.uk": true, "org.uk": true, "me.uk": true, "com.au": true, "net.au": true,
	"co.jp": true, "co.kr": true, "com.sg": true, "com.hk": true, "co.in": true,
	"co.nz": true, "co.za": true, "com.br": true, "com.mx": true, "com.tr": true,
}

var wdTenantRE = regexp.MustCompile(`^https://([a-z0-9-]+)\.wd\d+\.myworkdayjobs\.com`)
var himalayasSlugRE = regexp.MustCompile(`^https://himalayas\.app/companies/([a-z0-9-]+)/`)

func addDirectAndInferred(urls []string, add func(string)) {
	var inferred []string
	for _, raw := range urls {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || u.Hostname() == "" {
			continue
		}
		host := strings.ToLower(u.Hostname())
		skip := false
		for _, suf := range nonEmployerHostSuffixes {
			if host == suf || strings.HasSuffix(host, "."+suf) {
				skip = true
				break
			}
		}
		if !skip {
			for _, pre := range []string{"careers.", "jobs.", "apply.", "job."} {
				host = strings.TrimPrefix(host, pre)
			}
			labels := strings.Split(host, ".")
			if len(labels) >= 2 {
				n := 2
				if len(labels) >= 3 && twoPartSuffixes[strings.Join(labels[len(labels)-2:], ".")] {
					n = 3
				}
				add(cleanLogoDomain(strings.Join(labels[len(labels)-n:], ".")))
			}
			continue
		}
		if m := wdTenantRE.FindStringSubmatch(strings.ToLower(raw)); m != nil && len(m[1]) >= 3 {
			inferred = append(inferred, m[1]+".com")
		} else if m := himalayasSlugRE.FindStringSubmatch(strings.ToLower(raw)); m != nil {
			s := strings.ReplaceAll(m[1], "-", "")
			if len(s) >= 3 {
				inferred = append(inferred, s+".com")
			}
		}
	}
	for _, d := range inferred {
		add(d)
	}
}

var commonSourceDomains = map[string]string{
	"himalayas": "himalayas.app", "greenhouse": "greenhouse.io", "lever": "lever.co",
	"ashby": "ashbyhq.com", "remoteok": "remoteok.com", "remotive": "remotive.com",
	"jobicy": "jobicy.com", "arbeitnow": "arbeitnow.com", "weworkremotely": "weworkremotely.com",
	"workday": "workday.com", "smartrecruiters": "smartrecruiters.com", "jobtech": "jobtechdev.se",
	"jobnet": "jobnet.dk", "eures": "europa.eu", "mycareersfuture": "mycareersfuture.gov.sg",
	"nofluffjobs": "nofluffjobs.com", "builtin": "builtin.com", "jobstash": "jobstash.xyz",
}

func (p *logoProxy) domainCandidates(ctx context.Context, name, hint string) []string {
	if d := cleanLogoDomain(hint); d != "" {
		return []string{d}
	}
	key := strings.ToLower(name)
	p.mu.Lock()
	if it, ok := p.domains[key]; ok && time.Now().Before(it.expires) {
		p.mu.Unlock()
		return it.list
	}
	p.mu.Unlock()

	list, cacheable := p.lookupDomains(ctx, name)
	if src, ok := commonSourceDomains[strings.ToLower(strings.TrimSpace(name))]; ok {
		list = append([]string{src}, list...)
	}
	if cacheable {
		p.mu.Lock()
		if len(p.domains) >= logoMaxCacheItems {
			p.domains = make(map[string]domainCacheItem, 256)
		}
		p.domains[key] = domainCacheItem{list: list, expires: time.Now().Add(logoDomainCacheTTL)}
		p.mu.Unlock()
	}
	return list
}

func (p *logoProxy) fetchIcon(domain string) (data []byte, ctype string, ok bool) {
	key := domain
	p.mu.Lock()
	if it, found := p.images[key]; found && time.Now().Before(it.expires) {
		p.mu.Unlock()
		if !it.ok {
			return nil, "", false
		}
		return it.data, it.ctype, true
	}
	p.mu.Unlock()

	urls := []string{p.faviconURL(domain)}
	if p.fallbackFaviconURL != nil {
		urls = append(urls, p.fallbackFaviconURL(domain))
	}
	for _, u := range urls {
		ctx, cancel := context.WithTimeout(context.Background(), logoFetchTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err == nil {
			req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; TaprootLogo/1.0)")
			resp, doErr := p.http.Do(req)
			if doErr == nil {
				if resp.StatusCode == http.StatusOK {
					ct := resp.Header.Get("Content-Type")
					if i := strings.IndexByte(ct, ';'); i >= 0 {
						ct = strings.TrimSpace(ct[:i])
					}
					b, readErr := io.ReadAll(io.LimitReader(resp.Body, logoMaxBytes+1))
					resp.Body.Close()
					if readErr == nil && len(b) > 0 && len(b) <= logoMaxBytes &&
						strings.HasPrefix(ct, "image/") && !bytesIsHTML(b) {
						data, ctype, ok = b, ct, true
					}
				} else {
					resp.Body.Close()
				}
			}
		}
		cancel()
		if ok {
			break
		}
	}

	ttl := logoMissCacheTTL
	if ok {
		ttl = logoImageCacheTTL
	}
	p.mu.Lock()
	if len(p.images) >= logoMaxCacheItems {
		p.images = make(map[string]logoCacheItem, 256)
	}
	p.images[key] = logoCacheItem{data: data, ctype: ctype, ok: ok, expires: time.Now().Add(ttl)}
	p.mu.Unlock()
	return data, ctype, ok
}

func bytesIsHTML(b []byte) bool {
	trimmed := strings.TrimLeft(string(b[:min(len(b), 64)]), " \t\r\n")
	return strings.HasPrefix(strings.ToLower(trimmed), "<")
}

func (p *logoProxy) get(c *fiber.Ctx) error {
	name := strings.TrimSpace(c.Params("name"))
	if name == "" || len(name) > 120 {
		return c.SendStatus(fiber.StatusNotFound)
	}
	candidates := p.domainCandidates(c.UserContext(), name, c.Query("domain"))
	var data []byte
	var ctype string
	ok := false
	for _, d := range candidates {
		if b, ct, found := p.fetchIcon(d); found {
			data, ctype, ok = b, ct, true
			break
		}
	}
	if !ok {
		return c.SendStatus(fiber.StatusNotFound)
	}
	c.Set("Content-Type", ctype)
	c.Set("Cache-Control", "public, max-age=86400, stale-while-revalidate=86400")
	c.Set("Access-Control-Allow-Origin", "*")
	return c.Send(data)
}
