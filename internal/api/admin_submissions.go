package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/media"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

func (s *Server) registerSubmissionRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/submissions", s.admin(nil, s.handleAdminListSubmissions))
	mux.Handle("PUT /api/v1/admin/submissions/{id}", s.admin(nil, s.handleAdminReviewSubmission))
	mux.Handle("DELETE /api/v1/admin/submissions/{id}", s.admin([]string{"admin"}, s.handleAdminDeleteSubmission))
}

func (s *Server) handleAdminListSubmissions(w http.ResponseWriter, r *http.Request) {
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	switch kind {
	case "", "prayer_request", "testimony", "service_unit_interest", "fellowship_interest":
	default:
		writeError(w, badRequest("Invalid submission kind filter.", nil))
		return
	}
	switch status {
	case "", "new", "reviewed", "archived":
	default:
		writeError(w, badRequest("Invalid submission status filter.", nil))
		return
	}
	items, err := s.store.ListSubmissions(r.Context(), kind, status)
	if err != nil {
		writeStoreError(w, r, s, err, "submissions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type reviewSubmissionInput struct {
	Status     string `json:"status"`
	AdminNotes string `json:"admin_notes"`
}

func (s *Server) handleAdminReviewSubmission(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Submission not found."))
		return
	}
	var input reviewSubmissionInput
	if apiErr := decodeJSON(w, r, &input, 16<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	switch input.Status {
	case "new", "reviewed", "archived":
	default:
		writeError(w, badRequest("Choose a valid review status.", map[string]string{"status": "Status must be new, reviewed or archived."}))
		return
	}
	notes, msg := trimOptional(input.AdminNotes, 2000)
	if msg != "" {
		writeError(w, badRequest("Please correct the highlighted fields.", map[string]string{"admin_notes": msg}))
		return
	}
	if err := s.store.UpdateSubmissionReview(r.Context(), id, input.Status, notes); err != nil {
		writeStoreError(w, r, s, err, "submission")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": input.Status, "admin_notes": notes})
}

func (s *Server) handleAdminDeleteSubmission(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Submission not found."))
		return
	}
	if err := s.store.DeleteSubmission(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "submission")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) registerMediaRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/admin/media", s.admin(nil, s.handleAdminListMedia))
	mux.Handle("POST /api/v1/admin/media", s.admin(nil, s.handleAdminUploadMedia))
	mux.Handle("PATCH /api/v1/admin/media/{id}", s.admin(nil, s.handleAdminUpdateMedia))
	mux.Handle("DELETE /api/v1/admin/media/{id}", s.admin([]string{"admin"}, s.handleAdminDeleteMedia))
}

func (s *Server) handleAdminListMedia(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListMedia(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "media")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminUploadMedia(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(s.cfg.MaxUploadBytes + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The uploaded image is too large."})
			return
		}
		writeError(w, badRequest("Upload must be multipart form data.", nil))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, badRequest("Choose an image file to upload.", map[string]string{"file": "Image file is required."}))
		return
	}
	defer file.Close()
	saved, err := s.mediaStorage.Save(r.Context(), file, s.cfg.MaxUploadBytes)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrUnsupportedType):
			writeError(w, badRequest("Only JPEG, PNG and WebP images are allowed.", map[string]string{"file": "Only JPEG, PNG and WebP images are allowed."}))
		case errors.Is(err, media.ErrTooLarge):
			writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The uploaded image is too large."})
		case errors.Is(err, media.ErrEmptyFile):
			writeError(w, badRequest("The uploaded file is empty.", map[string]string{"file": "The uploaded file is empty."}))
		default:
			s.logError(r, err, "media save failed")
			writeError(w, internalError())
		}
		return
	}
	altText, _ := trimOptional(r.FormValue("alt_text"), 300)
	me := currentAdmin(r)
	asset := &models.MediaAsset{
		Filename:     saved.Filename,
		OriginalName: truncate(header.Filename, 255),
		MimeType:     saved.MimeType,
		SizeBytes:    saved.SizeBytes,
		URLPath:      saved.URLPath,
		AltText:      altText,
	}
	if me != nil {
		id := me.ID
		asset.CreatedBy = &id
	}
	if err := s.store.CreateMedia(r.Context(), asset); err != nil {
		_ = s.mediaStorage.Remove(r.Context(), asset.Filename)
		writeStoreError(w, r, s, err, "media")
		return
	}
	writeJSON(w, http.StatusCreated, asset)
}

type mediaAltInput struct {
	AltText string `json:"alt_text"`
}

func (s *Server) handleAdminUpdateMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Media asset not found."))
		return
	}
	var input mediaAltInput
	if apiErr := decodeJSON(w, r, &input, 8<<10); apiErr != nil {
		writeError(w, apiErr)
		return
	}
	altText, msg := trimOptional(input.AltText, 300)
	if msg != "" {
		writeError(w, badRequest("Please correct the highlighted fields.", map[string]string{"alt_text": msg}))
		return
	}
	if err := s.store.UpdateMediaAlt(r.Context(), id, altText); err != nil {
		writeStoreError(w, r, s, err, "media asset")
		return
	}
	asset, err := s.store.GetMedia(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "media asset")
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (s *Server) handleAdminDeleteMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Media asset not found."))
		return
	}
	asset, err := s.store.GetMedia(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "media asset")
		return
	}
	if err := s.store.DeleteMedia(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "media asset")
		return
	}
	if err := s.mediaStorage.Remove(r.Context(), asset.Filename); err != nil {
		s.logError(r, err, "media file cleanup failed")
	}
	w.WriteHeader(http.StatusNoContent)
}
