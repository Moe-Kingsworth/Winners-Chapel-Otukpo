package api

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/config"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/media"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

// Server wires HTTP routes to the store, configuration and logger.
type Server struct {
	cfg          config.Config
	store        store.Store
	mediaStorage media.Storage
	logger       *slog.Logger
	loginLimits  *loginLimiter
}

func NewServer(cfg config.Config, st store.Store, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	var mediaStorage media.Storage = media.NewLocalStorage(cfg.UploadDir)
	if cfg.SupabaseURL != "" && cfg.SupabaseServiceRoleKey != "" {
		mediaStorage = media.NewSupabaseStorage(cfg.SupabaseURL, cfg.SupabaseServiceRoleKey, cfg.SupabaseStorageBucket, nil)
	}
	return &Server{
		cfg:          cfg,
		store:        st,
		mediaStorage: mediaStorage,
		logger:       logger,
		loginLimits:  newLoginLimiter(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public API
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/site", s.handleSite)
	mux.HandleFunc("GET /api/v1/church", s.handleChurch)
	mux.HandleFunc("GET /api/v1/programmes", s.handlePublicProgrammes)
	mux.HandleFunc("GET /api/v1/service-units", s.handlePublicServiceUnits)
	mux.HandleFunc("GET /api/v1/announcements", s.handlePublicAnnouncements)
	mux.HandleFunc("GET /api/v1/prayer-bulletins/current", s.handleCurrentPrayerBulletin)
	mux.HandleFunc("GET /api/v1/prayer-bulletins", s.handlePublicPrayerBulletins)
	mux.HandleFunc("GET /api/v1/hymns", s.handlePublicHymns)
	mux.HandleFunc("GET /api/v1/events", s.handlePublicEvents)
	mux.HandleFunc("POST /api/v1/prayer-requests", s.handlePrayerRequest)
	mux.HandleFunc("POST /api/v1/testimonies", s.handleTestimony)
	mux.HandleFunc("POST /api/v1/service-unit-interests", s.handleServiceUnitInterest)
	mux.HandleFunc("POST /api/v1/fellowship-interests", s.handleFellowshipInterest)
	mux.HandleFunc("GET /api/v1/resources/weekly-prayer-card", s.handleWeeklyPrayerCard)
	mux.HandleFunc("GET /api/v1/resources/announcement-bulletin", s.handleAnnouncementBulletin)

	// Admin authentication
	mux.HandleFunc("POST /api/v1/admin/login", s.handleLogin)
	mux.Handle("POST /api/v1/admin/logout", s.admin(nil, s.handleLogout))
	mux.Handle("GET /api/v1/admin/me", s.admin(nil, s.handleMe))

	// Admin settings and users (admin role only)
	mux.Handle("GET /api/v1/admin/church", s.admin(nil, s.handleAdminGetChurch))
	mux.Handle("PUT /api/v1/admin/church", s.admin([]string{"admin"}, s.handleAdminUpdateChurch))
	mux.Handle("GET /api/v1/admin/users", s.admin([]string{"admin"}, s.handleAdminListUsers))
	mux.Handle("POST /api/v1/admin/users", s.admin([]string{"admin"}, s.handleAdminCreateUser))
	mux.Handle("PUT /api/v1/admin/users/{id}", s.admin([]string{"admin"}, s.handleAdminUpdateUser))
	mux.Handle("DELETE /api/v1/admin/users/{id}", s.admin([]string{"admin"}, s.handleAdminDeleteUser))

	// Admin weekly programmes
	s.registerProgrammeRoutes(mux)
	// Admin service units
	s.registerServiceUnitRoutes(mux)
	// Admin announcements
	s.registerAnnouncementRoutes(mux)
	// Admin prayer bulletins
	s.registerPrayerBulletinRoutes(mux)
	// Admin hymns
	s.registerHymnRoutes(mux)
	// Admin events
	s.registerEventRoutes(mux)
	// Admin submissions
	s.registerSubmissionRoutes(mux)
	// Admin media
	s.registerMediaRoutes(mux)
	// Admin document imports, content archiving and dashboard overview
	s.registerImportRoutes(mux)
	s.registerContentActionRoutes(mux)
	mux.Handle("GET /api/v1/admin/dashboard", s.admin(nil, s.handleAdminDashboard))

	// API fallback returns JSON 404 rather than the public HTML shell.
	// Method-specific patterns avoid conflicting with the GET-only static root.
	apiNotFound := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, notFound("API endpoint not found."))
	}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		mux.HandleFunc(method+" /api/", apiNotFound)
	}

	// Static public website and separate admin interface.
	webFS := http.FileServer(http.Dir(s.cfg.WebDir))
	mux.Handle("GET /", webFS)
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusMovedPermanently)
	})
	mux.Handle("GET /admin/", http.StripPrefix("/admin/", http.FileServer(http.Dir(s.cfg.AdminDir))))
	mux.HandleFunc("GET /media/{filename}", s.handleMediaFile)

	return s.withMiddleware(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		s.logError(r, err, "health check failed")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMediaFile(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if !media.SafeFilename(filename) {
		http.NotFound(w, r)
		return
	}
	object, err := s.mediaStorage.Open(r.Context(), filename)
	if err != nil {
		if errors.Is(err, media.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.logError(r, err, "media fetch failed")
		http.Error(w, "Media temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	defer object.Body.Close()
	data, err := io.ReadAll(object.Body)
	if err != nil {
		s.logError(r, err, "media read failed")
		http.Error(w, "Media temporarily unavailable", http.StatusServiceUnavailable)
		return
	}
	contentType := object.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, filename, object.ModTime, bytes.NewReader(data))
}

func writeStoreError(w http.ResponseWriter, r *http.Request, s *Server, err error, entity string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, notFound(strings.ToUpper(entity[:1])+entity[1:]+" not found."))
	case errors.Is(err, store.ErrConflict):
		writeError(w, conflict("A record with that value already exists."))
	case errors.Is(err, sql.ErrNoRows):
		writeError(w, notFound(strings.ToUpper(entity[:1])+entity[1:]+" not found."))
	default:
		s.logError(r, err, "store operation failed")
		writeError(w, internalError())
	}
}

var _ = models.ChurchSettings{}
