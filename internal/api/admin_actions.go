package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

var contentResources = map[string]bool{
	"programmes":       true,
	"service-units":    true,
	"announcements":    true,
	"prayer-bulletins": true,
	"hymns":            true,
	"events":           true,
}

func (s *Server) registerContentActionRoutes(mux *http.ServeMux) {
	mux.Handle("PATCH /api/v1/admin/content/{resource}/{id}/archive", s.admin(nil, s.handleAdminContentArchive))
	mux.Handle("PATCH /api/v1/admin/content/{resource}/{id}/publish", s.admin(nil, s.handleAdminContentPublish))
}

func (s *Server) handleAdminContentArchive(w http.ResponseWriter, r *http.Request) {
	resource := strings.TrimSpace(r.PathValue("resource"))
	id := r.PathValue("id")
	if !contentResources[resource] {
		writeError(w, notFound("Content resource not found."))
		return
	}
	if !validUUID(id) {
		writeError(w, notFound("Content not found."))
		return
	}
	var input struct {
		Archived *bool `json:"archived"`
	}
	if apiErr := decodeJSON(w, r, &input, 8<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if input.Archived == nil {
		writeError(w, badRequest("archived is required.", map[string]string{"archived": "This field is required."}))
		return
	}
	if err := s.store.SetContentArchived(r.Context(), resource, id, *input.Archived); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, notFound("Content not found."))
			return
		}
		s.logError(r, err, "archive content failed")
		writeError(w, internalError())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "archived": *input.Archived})
}

func (s *Server) handleAdminContentPublish(w http.ResponseWriter, r *http.Request) {
	resource := strings.TrimSpace(r.PathValue("resource"))
	id := r.PathValue("id")
	if !contentResources[resource] {
		writeError(w, notFound("Content resource not found."))
		return
	}
	if !validUUID(id) {
		writeError(w, notFound("Content not found."))
		return
	}
	var input struct {
		IsPublished *bool `json:"is_published"`
	}
	if apiErr := decodeJSON(w, r, &input, 8<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	if input.IsPublished == nil {
		writeError(w, badRequest("is_published is required.", map[string]string{"is_published": "This field is required."}))
		return
	}
	if err := s.store.SetContentPublished(r.Context(), resource, id, *input.IsPublished); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, notFound("Content not found."))
			return
		}
		s.logError(r, err, "publish content failed")
		writeError(w, internalError())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "is_published": *input.IsPublished})
}

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard, err := s.store.GetAdminDashboard(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "dashboard")
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}
