package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/strelov1/freehire/internal/identity/auth"
	"github.com/strelov1/freehire/internal/identity/userprofile"
)

type preferenceConfigRepo struct {
	config userprofile.PreferenceConfig
	found  bool
}

func (r *preferenceConfigRepo) GetPreferenceConfig(context.Context, int64) (userprofile.PreferenceConfig, error) {
	if !r.found {
		return userprofile.PreferenceConfig{}, userprofile.ErrNotFound
	}
	return r.config, nil
}

func (r *preferenceConfigRepo) UpsertPreferenceConfig(_ context.Context, _ int64, config userprofile.PreferenceConfig) (userprofile.PreferenceConfig, error) {
	r.config = config
	r.found = true
	return config, nil
}

func TestPreferenceConfigReadAndSave(t *testing.T) {
	repo := &preferenceConfigRepo{}
	h := &profileHandlers{preferences: userprofile.NewPreferenceService(repo)}
	issuer := auth.NewIssuer("test-secret", time.Hour)
	token, err := issuer.Issue(42, testTokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	gate := auth.RequireAuth(issuer, testVersions)
	contract := newContract(contractHandlers{profileHandlers: h})
	app.Get("/api/v1/me/preference-config", gate, contract)
	app.Put("/api/v1/me/preference-config", gate, contract)

	req := httptest.NewRequest(fiber.MethodGet, "/api/v1/me/preference-config", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("GET status = %d, want 200", resp.StatusCode)
	}
	var read struct {
		Data userprofile.PreferenceConfig `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&read); err != nil {
		t.Fatal(err)
	}
	if !read.Data.RemoteOnly || read.Data.MinScore != 50 || read.Data.DigestThreshold != 70 {
		t.Fatalf("GET defaults = %+v", read.Data)
	}

	body := `{
		"remote_only":true,
		"employment_types":["full_time"],
		"seniority":["senior"],
		"locations":["apac"],
		"blocked_locations":[],
		"exclude":[],
		"role_keywords":[{"term":"AI Engineer","weight":42}],
		"skills":[{"term":"Go","weight":10}],
		"search_queries":["AI Agent"],
		"min_score":55,
		"digest_threshold":75
	}`
	req = httptest.NewRequest(fiber.MethodPut, "/api/v1/me/preference-config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	resp, err = app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("PUT status = %d, want 200", resp.StatusCode)
	}
	if !repo.found || repo.config.MinScore != 55 || repo.config.RoleKeywords[0].Term != "AI Engineer" {
		t.Fatalf("saved config = %+v", repo.config)
	}
}

func TestPreferenceConfigRejectsInvalidWeight(t *testing.T) {
	repo := &preferenceConfigRepo{}
	h := &profileHandlers{preferences: userprofile.NewPreferenceService(repo)}
	issuer := auth.NewIssuer("test-secret", time.Hour)
	token, err := issuer.Issue(42, testTokenVersion)
	if err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{ErrorHandler: RenderError})
	contract := newContract(contractHandlers{profileHandlers: h})
	app.Put("/api/v1/me/preference-config", auth.RequireAuth(issuer, testVersions), contract)

	body := `{"role_keywords":[{"term":"AI Engineer","weight":0}],"min_score":50,"digest_threshold":70}`
	req := httptest.NewRequest(fiber.MethodPut, "/api/v1/me/preference-config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("PUT status = %d, want 400", resp.StatusCode)
	}
	if repo.found {
		t.Fatal("invalid config reached the repository")
	}
}
