package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/reactorlog/api/internal/api"
)

func TestParseCORSOrigins(t *testing.T) {
	if got := api.ParseCORSOrigins(""); got != nil {
		t.Fatalf("empty = %#v", got)
	}
	if got := api.ParseCORSOrigins("  ,  "); got != nil {
		t.Fatalf("blank = %#v", got)
	}
	got := api.ParseCORSOrigins(" https://www.reactorlog.com , https://reactorlog.com, ")
	if len(got) != 2 || got[0] != "https://www.reactorlog.com" || got[1] != "https://reactorlog.com" {
		t.Fatalf("origins = %#v", got)
	}
}

func TestCORSAllowsListedOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("sites"))
	})
	h := api.WithCORS(next, []string{
		"https://www.reactorlog.com",
		"https://reactorlog.com",
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/sites", nil)
	req.Header.Set("Origin", "https://www.reactorlog.com")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.String() != "sites" {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://www.reactorlog.com" {
		t.Fatalf("allow-origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, OPTIONS" {
		t.Fatalf("allow-methods = %q", got)
	}
	if got := rec.Header().Values("Vary"); len(got) != 1 || got[0] != "Origin" {
		t.Fatalf("vary = %#v", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "" {
		t.Fatalf("allow-headers = %q", got)
	}
}

func TestCORSDeniesUnlistedOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("sites"))
	})
	h := api.WithCORS(next, []string{"https://www.reactorlog.com"})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/sites", nil)
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.String() != "sites" {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("allow-origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "" {
		t.Fatalf("allow-methods = %q", got)
	}
	if got := rec.Header().Values("Vary"); len(got) != 0 {
		t.Fatalf("vary = %#v", got)
	}

	called := false
	next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	h = api.WithCORS(next, []string{"https://www.reactorlog.com"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodOptions, "/api/sites", nil)
	req.Header.Set("Origin", "https://evil.example")
	h.ServeHTTP(rec, req)
	if !called {
		t.Fatal("unlisted OPTIONS did not call next")
	}
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("allow-origin = %q", got)
	}
}

func TestCORSOptions(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("OPTIONS called next")
	})
	h := api.WithCORS(next, []string{"https://www.reactorlog.com"})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/api/sites", nil)
	req.Header.Set("Origin", "https://www.reactorlog.com")
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Headers", "X-Request-Id")
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://www.reactorlog.com" {
		t.Fatalf("allow-origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, OPTIONS" {
		t.Fatalf("allow-methods = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "X-Request-Id" {
		t.Fatalf("allow-headers = %q", got)
	}
	got := rec.Header().Values("Vary")
	if len(got) != 2 || got[0] != "Origin" || got[1] != "Access-Control-Request-Headers" {
		t.Fatalf("vary = %#v", got)
	}
}

func TestCORSEmptyAllowlist(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	lists := [][]string{nil, {}, {""}}
	for _, origins := range lists {
		h := api.WithCORS(next, origins)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/sites", nil)
		req.Header.Set("Origin", "https://www.reactorlog.com")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("origins %#v status = %d", origins, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("origins %#v allow-origin = %q", origins, got)
		}
	}
}

func TestCORSOnPublicAPIAndLive(t *testing.T) {
	pub := api.Public{API: api.NewMux(&fakeStore{})}
	h := api.WithCORS(pub, []string{"https://www.reactorlog.com"})

	for _, path := range []string{"/api/sites", "/live"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Origin", "https://www.reactorlog.com")
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://www.reactorlog.com" {
				t.Fatalf("allow-origin = %q", got)
			}
		})
	}
}
