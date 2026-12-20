package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/importer"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/media"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
)

func (s *Server) registerImportRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/admin/imports", s.admin(nil, s.handleAdminImportDocument))
	mux.Handle("GET /api/v1/admin/import-documents", s.admin(nil, s.handleAdminListImportDocuments))
	mux.Handle("GET /api/v1/admin/import-documents/{id}/download", s.admin(nil, s.handleAdminDownloadImportDocument))
	mux.Handle("DELETE /api/v1/admin/import-documents/{id}", s.admin([]string{"admin"}, s.handleAdminDeleteImportDocument))
}

func (s *Server) handleAdminImportDocument(w http.ResponseWriter, r *http.Request) {
	maxBytes := s.cfg.MaxImportBytes
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(1<<20))
	if err := r.ParseMultipartForm(maxBytes + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The document is too large."})
			return
		}
		writeError(w, badRequest("Import must be multipart form data.", nil))
		return
	}
	kind := strings.TrimSpace(r.FormValue("kind"))
	switch kind {
	case importer.KindPrayerBulletin, importer.KindHymn, importer.KindAnnouncement:
	default:
		writeError(w, badRequest("Choose a supported content type.", map[string]string{"kind": "Content type must be prayer_bulletin, hymn or announcement."}))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, badRequest("Choose a DOCX or TXT document to import.", map[string]string{"file": "Document file is required."}))
		return
	}
	defer file.Close()
	filename := header.Filename
	if filename == "" {
		writeError(w, badRequest("Document filename is required.", map[string]string{"file": "Document filename is required."}))
		return
	}
	ext := importer.Extension(filename)
	if ext != ".docx" && ext != ".txt" {
		writeError(w, badRequest("Only .docx and .txt documents can be imported.", map[string]string{"file": "Unsupported file type. Upload a .docx or .txt file."}))
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		s.logError(r, err, "import read failed")
		writeError(w, internalError())
		return
	}
	if len(data) == 0 {
		writeError(w, badRequest("The uploaded document is empty.", map[string]string{"file": "The uploaded document is empty."}))
		return
	}
	if int64(len(data)) > maxBytes {
		writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The document is too large."})
		return
	}

	digest := sha256.Sum256(data)
	sha := hex.EncodeToString(digest[:])
	if existing, err := s.store.FindImportDocumentByHash(r.Context(), kind, sha); err == nil && existing != nil {
		writeError(w, &APIError{
			Status:  http.StatusConflict,
			Code:    "duplicate_import",
			Message: "This document has already been imported as " + existing.OriginalName + ". Edit the existing draft or upload a different document.",
		})
		return
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.logError(r, err, "import duplicate check failed")
		writeError(w, internalError())
		return
	}

	parsed, err := importer.ParseDocument(kind, filename, data)
	if err != nil {
		switch {
		case errors.Is(err, importer.ErrUnsupported):
			writeError(w, badRequest("Only .docx and .txt documents can be imported.", map[string]string{"file": "Unsupported file type."}))
		case errors.Is(err, importer.ErrEmpty):
			writeError(w, badRequest("The uploaded document is empty or contains no readable text.", map[string]string{"file": "The document is empty."}))
		case errors.Is(err, importer.ErrTooLarge):
			writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The document is too large."})
		case errors.Is(err, importer.ErrCorrupt):
			writeError(w, &APIError{Status: http.StatusBadRequest, Code: "corrupt_document", Message: "The document is corrupted or is not a valid DOCX/TXT file."})
		case errors.Is(err, importer.ErrParse):
			writeError(w, &APIError{Status: http.StatusUnprocessableEntity, Code: "import_parse_error", Message: "The document content could not be parsed: " + err.Error()})
		default:
			s.logError(r, err, "document parse failed")
			writeError(w, internalError())
		}
		return
	}

	saved, err := s.mediaStorage.SaveDocument(r.Context(), bytes.NewReader(data), ext, maxBytes)
	if err != nil {
		switch {
		case errors.Is(err, media.ErrTooLarge):
			writeError(w, &APIError{Status: http.StatusRequestEntityTooLarge, Code: "file_too_large", Message: "The document is too large."})
		case errors.Is(err, media.ErrEmptyFile):
			writeError(w, badRequest("The uploaded document is empty.", map[string]string{"file": "The uploaded document is empty."}))
		default:
			s.logError(r, err, "import document save failed")
			writeError(w, internalError())
		}
		return
	}
	me := currentAdmin(r)
	doc := &models.ImportDocument{
		Kind:         kind,
		Filename:     saved.Filename,
		OriginalName: truncate(filename, 255),
		MimeType:     saved.MimeType,
		SizeBytes:    saved.SizeBytes,
		SHA256:       sha,
		StoragePath:  saved.StoragePath,
	}
	if me != nil {
		id := me.ID
		doc.UploadedBy = &id
	}
	if err := s.store.CreateImportDocument(r.Context(), doc); err != nil {
		_ = s.mediaStorage.RemoveDocument(r.Context(), saved.StoragePath)
		if errors.Is(err, store.ErrConflict) {
			writeError(w, &APIError{Status: http.StatusConflict, Code: "duplicate_import", Message: "This document has already been imported."})
			return
		}
		writeStoreError(w, r, s, err, "import document")
		return
	}

	var draft any
	switch kind {
	case importer.KindPrayerBulletin:
		draft = parsed.Prayer
	case importer.KindHymn:
		draft = parsed.Hymn
	case importer.KindAnnouncement:
		draft = parsed.Announcement
	}
	warnings := parsed.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"document": doc,
		"kind":     kind,
		"draft":    draft,
		"warnings": warnings,
	})
}

func (s *Server) handleAdminListImportDocuments(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListImportDocuments(r.Context())
	if err != nil {
		writeStoreError(w, r, s, err, "import documents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminDownloadImportDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Import document not found."))
		return
	}
	doc, err := s.store.GetImportDocument(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "import document")
		return
	}
	object, err := s.mediaStorage.OpenDocument(r.Context(), doc.StoragePath)
	if err != nil {
		if errors.Is(err, media.ErrNotFound) {
			writeError(w, notFound("Import document file not found."))
			return
		}
		s.logError(r, err, "import document download failed")
		writeError(w, internalError())
		return
	}
	defer object.Body.Close()
	data, err := io.ReadAll(object.Body)
	if err != nil {
		s.logError(r, err, "import document read failed")
		writeError(w, internalError())
		return
	}
	contentType := object.ContentType
	if contentType == "" {
		contentType = doc.MimeType
	}
	safeName := strings.ReplaceAll(strings.ReplaceAll(doc.OriginalName, "\"", ""), "\r", "")
	safeName = strings.ReplaceAll(safeName, "\n", "")
	if safeName == "" {
		safeName = "import-document" + importer.Extension(doc.OriginalName)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+safeName+`"`)
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, safeName, object.ModTime, bytes.NewReader(data))
}

func (s *Server) handleAdminDeleteImportDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validUUID(id) {
		writeError(w, notFound("Import document not found."))
		return
	}
	doc, err := s.store.GetImportDocument(r.Context(), id)
	if err != nil {
		writeStoreError(w, r, s, err, "import document")
		return
	}
	if err := s.store.DeleteImportDocument(r.Context(), id); err != nil {
		writeStoreError(w, r, s, err, "import document")
		return
	}
	if err := s.mediaStorage.RemoveDocument(r.Context(), doc.StoragePath); err != nil {
		s.logError(r, err, "import document cleanup failed")
	}
	w.WriteHeader(http.StatusNoContent)
}
