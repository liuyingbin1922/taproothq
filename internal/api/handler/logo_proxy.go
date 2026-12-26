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
	logoFetchTimeout   = 5 * time.Second
	logoMaxBytes       = 300 << 10
	logoImageCacheTTL  = 24 * time.Hour
	logoMissCacheTTL   = 20 * time.Minute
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
	domain  string
	expires time.Time
}

// logoProxy serves company/source favicons behind one same-origin endpoint so the
// browser never talks to a third-party favicon service directly. A 404 tells the
// client's EntityLogo to draw its initials monogram instead.
type logoProxy struct {
	pool       *pgxpool.Pool
	http       *http.Client
	faviconURL func(domain string) string

	mu      sync.Mutex
	images  map[string]logoCacheItem
	domains map[string]domainCacheItem
}

func registerLogoProxy(api fiber.Router, pool *pgxpool.Pool) {
	p := &logoProxy{
		pool: pool,
		http: safehttp.NewClient(logoFetchTimeout),
		faviconURL: func(domain string) string {
			return "https://www.google.com/s2/favicons?sz=128&domain=" + url.QueryEscape(domain)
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

func (p *logoProxy) lookupDomain(ctx context.Context, name string) (string, bool) {
	if p.pool == nil {
		return "", false
	}
	slug := normalize.CompanySlug(name)
	if slug == "" {
		return "", false
	}
	var domain string
	err := p.pool.QueryRow(ctx, `
		SELECT domains[1] FROM companies
		WHERE slug = $1 AND cardinality(domains) > 0 AND domains[1] <> ''
		LIMIT 1`, slug).Scan(&domain)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", true
		}
		return "", false
	}
	return cleanLogoDomain(domain), true
}

func (p *logoProxy) domainFor(ctx context.Context, name, hint string) (string, bool) {
	if d := cleanLogoDomain(hint); d != "" {
		return d, true
	}
	key := strings.ToLower(name)
	p.mu.Lock()
	if it, ok := p.domains[key]; ok && time.Now().Before(it.expires) {
		p.mu.Unlock()
		return it.domain, true
	}
	p.mu.Unlock()

	d, cacheable := p.lookupDomain(ctx, name)
	if cacheable {
		p.mu.Lock()
		if len(p.domains) >= logoMaxCacheItems {
			p.domains = make(map[string]domainCacheItem, 256)
		}
		p.domains[key] = domainCacheItem{domain: d, expires: time.Now().Add(logoDomainCacheTTL)}
		p.mu.Unlock()
	}
	return d, true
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

	ctx, cancel := context.WithTimeout(context.Background(), logoFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.faviconURL(domain), nil)
	if err == nil {
		req.Header.Set("User-Agent", "taproot-logo-proxy/1.0")
		var resp *http.Response
		resp, err = p.http.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ctype = resp.Header.Get("Content-Type")
				if i := strings.IndexByte(ctype, ';'); i >= 0 {
					ctype = strings.TrimSpace(ctype[:i])
				}
				b, readErr := io.ReadAll(io.LimitReader(resp.Body, logoMaxBytes+1))
				if readErr == nil && len(b) > 0 && len(b) <= logoMaxBytes &&
					strings.HasPrefix(ctype, "image/") && !bytesIsHTML(b) {
					data, ok = b, true
				}
			}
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
	domain, _ := p.domainFor(c.UserContext(), name, c.Query("domain"))
	if domain == "" {
		return c.SendStatus(fiber.StatusNotFound)
	}
	data, ctype, ok := p.fetchIcon(domain)
	if !ok {
		return c.SendStatus(fiber.StatusNotFound)
	}
	c.Set("Content-Type", ctype)
	c.Set("Cache-Control", "public, max-age=86400, stale-while-revalidate=86400")
	c.Set("Access-Control-Allow-Origin", "*")
	return c.Send(data)
}
