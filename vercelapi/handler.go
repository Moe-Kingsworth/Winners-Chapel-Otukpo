package vercelapi

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	churchapi "github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/api"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/config"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/database"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

var (
	initOnce   sync.Once
	apiHandler http.Handler
	initErr    error
	apiDB      *sql.DB
)

// Handler adapts the existing application HTTP router to Vercel's Go runtime.
// This package is inside the Go module, so it can legally import internal packages.
func Handler(w http.ResponseWriter, r *http.Request) {
	initOnce.Do(initialize)
	if initErr != nil {
		slog.Error("API initialisation failed", "error", initErr)
		http.Error(w, "Service temporarily unavailable", http.StatusServiceUnavailable)
		return
	}

	request, ok := rewriteRequest(r)
	if !ok {
		http.NotFound(w, r)
		return
	}

	apiHandler.ServeHTTP(w, request)
}

// rewriteRequest converts a Vercel rewrite query (__path=...) into the path
// expected by the existing Go router while preserving other query parameters.
func rewriteRequest(r *http.Request) (*http.Request, bool) {
	route := strings.Trim(strings.TrimSpace(r.URL.Query().Get("__path")), "/")
	if route == "" {
		return nil, false
	}
	targetPath := "/api/" + route
	if strings.HasPrefix(route, "media/") {
		targetPath = "/" + route
	}
	request := r.Clone(r.Context())
	requestURL := *r.URL
	requestURL.Path = targetPath
	requestURL.RawPath = ""
	query := url.Values(requestURL.Query())
	query.Del("__path")
	requestURL.RawQuery = query.Encode()
	request.URL = &requestURL
	return request, true
}

func initialize() {
	cfg, err := config.Load()
	if err != nil {
		initErr = err
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	apiDB, err = database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		initErr = err
		return
	}

	apiDB.SetMaxOpenConns(5)
	apiDB.SetMaxIdleConns(2)
	apiDB.SetConnMaxLifetime(5 * time.Minute)
	apiDB.SetConnMaxIdleTime(1 * time.Minute)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	apiHandler = churchapi.NewServer(cfg, store.New(apiDB), logger).Handler()
}
