package handler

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
	initOnce sync.Once
	apiHandler http.Handler
	initErr error
	apiDB *sql.DB
)

// Handler adapts the existing Go HTTP API to Vercel's file-based Go runtime.
// Vercel rewrites /api/* and /media/* requests here, preserving the original
// route in the reserved __path query parameter.
func Handler(w http.ResponseWriter, r *http.Request) {
	initOnce.Do(initialize)
	if initErr != nil {
		slog.Error("API initialisation failed", "error", initErr)
		http.Error(w, "Service temporarily unavailable", http.StatusServiceUnavailable)
		return
	}

	route := strings.Trim(strings.TrimSpace(r.URL.Query().Get("__path")), "/")
	if route == "" {
		http.NotFound(w, r)
		return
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

	apiHandler.ServeHTTP(w, request)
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

	// Keep each warm serverless instance's database footprint conservative.
	apiDB.SetMaxOpenConns(5)
	apiDB.SetMaxIdleConns(2)
	apiDB.SetConnMaxLifetime(5 * time.Minute)
	apiDB.SetConnMaxIdleTime(1 * time.Minute)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	apiHandler = churchapi.NewServer(cfg, store.New(apiDB), logger).Handler()
}
