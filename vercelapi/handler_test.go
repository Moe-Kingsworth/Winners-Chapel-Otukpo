package vercelapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/database"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/migrations"
)

func TestRewriteRequestMapsVercelPaths(t *testing.T) {
	cases := []struct {
		rawURL    string
		wantPath  string
		wantQuery string
	}{
		{"/api/index?__path=v1/site", "/api/v1/site", ""},
		{"/api/index?__path=/v1/admin/submissions&status=new", "/api/v1/admin/submissions", "status=new"},
		{"/api/index?__path=media/photo.png", "/media/photo.png", ""},
		{"/api/index?__path=%2Fv1%2Fhealth", "/api/v1/health", ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest("GET", tc.rawURL, nil)
		rewritten, ok := rewriteRequest(req)
		if !ok {
			t.Fatalf("rewriteRequest(%q) rejected", tc.rawURL)
		}
		if rewritten.URL.Path != tc.wantPath || rewritten.URL.RawQuery != tc.wantQuery {
			t.Errorf("rewriteRequest(%q) = path %q query %q; want %q %q", tc.rawURL, rewritten.URL.Path, rewritten.URL.RawQuery, tc.wantPath, tc.wantQuery)
		}
	}
	req := httptest.NewRequest("GET", "/api/index", nil)
	if _, ok := rewriteRequest(req); ok {
		t.Fatal("missing __path should be rejected")
	}
}

func TestHandlerRoutesAPIRequests(t *testing.T) {
	// Skipped unless a disposable PostgreSQL test database is provided.
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	t.Setenv("DATABASE_URL", databaseURL)
	t.Setenv("SUPABASE_URL", "")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := database.Migrate(ctx, db, migrations.FS); err != nil {
		_ = db.Close()
		t.Fatalf("migrate: %v", err)
	}
	_ = db.Close()

	req := httptest.NewRequest(http.MethodGet, "/api/index?__path=v1/site", nil)
	rec := httptest.NewRecorder()
	Handler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/site via Vercel adapter: status %d body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Living Faith Church Otukpo") {
		t.Fatalf("unexpected site payload: %s", rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/index?__path=v1/health", nil)
	rec = httptest.NewRecorder()
	Handler(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("GET /api/v1/health via Vercel adapter: status %d body %s", rec.Code, rec.Body.String())
	}
}
