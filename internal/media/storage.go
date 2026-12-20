package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNotFound is returned when a media object does not exist.
var ErrNotFound = errors.New("media object not found")

// Object is a stored media file stream.
type Object struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
	ModTime     time.Time
}

// SavedDocument describes a validated import source document written to
// storage (DOCX/TXT).
type SavedDocument struct {
	Filename    string
	StoragePath string
	MimeType    string
	SizeBytes   int64
}

// Storage abstracts media persistence. The server uses local disk in
// development/tests and Supabase Storage when Supabase credentials are set.
type Storage interface {
	Save(ctx context.Context, r io.Reader, maxBytes int64) (SavedFile, error)
	Open(ctx context.Context, filename string) (Object, error)
	Remove(ctx context.Context, filename string) error

	SaveDocument(ctx context.Context, r io.Reader, ext string, maxBytes int64) (SavedDocument, error)
	OpenDocument(ctx context.Context, storagePath string) (Object, error)
	RemoveDocument(ctx context.Context, storagePath string) error
}

// LocalStorage stores media under a local directory.
type LocalStorage struct {
	Dir string
}

func NewLocalStorage(dir string) *LocalStorage {
	return &LocalStorage{Dir: dir}
}

func (l *LocalStorage) Save(_ context.Context, r io.Reader, maxBytes int64) (SavedFile, error) {
	return Save(l.Dir, r, maxBytes)
}

func (l *LocalStorage) Open(_ context.Context, filename string) (Object, error) {
	if !SafeFilename(filename) {
		return Object{}, ErrNotFound
	}
	path := filepath.Join(l.Dir, filename)
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("open local media: %w", err)
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_ = file.Close()
		return Object{}, ErrNotFound
	}
	return Object{
		Body:        file,
		ContentType: contentTypeForFilename(filename),
		Size:        info.Size(),
		ModTime:     info.ModTime(),
	}, nil
}

func (l *LocalStorage) Remove(_ context.Context, filename string) error {
	return Remove(l.Dir, filename)
}

func (l *LocalStorage) SaveDocument(_ context.Context, r io.Reader, ext string, maxBytes int64) (SavedDocument, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext != ".docx" && ext != ".txt" {
		return SavedDocument{}, ErrUnsupportedType
	}
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return SavedDocument{}, fmt.Errorf("read document upload: %w", err)
	}
	if len(data) == 0 {
		return SavedDocument{}, ErrEmptyFile
	}
	if int64(len(data)) > maxBytes {
		return SavedDocument{}, ErrTooLarge
	}
	docDir := filepath.Join(l.Dir, "documents")
	if err := os.MkdirAll(docDir, 0o750); err != nil {
		return SavedDocument{}, fmt.Errorf("create document directory: %w", err)
	}
	filename, err := newRandomFilename(ext)
	if err != nil {
		return SavedDocument{}, err
	}
	finalPath := filepath.Join(docDir, filename)
	tempPath := finalPath + ".tmp"
	file, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return SavedDocument{}, fmt.Errorf("create document file: %w", err)
	}
	cleanup := true
	defer func() {
		_ = file.Close()
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return SavedDocument{}, fmt.Errorf("write document upload: %w", err)
	}
	if err := file.Close(); err != nil {
		return SavedDocument{}, fmt.Errorf("close document upload: %w", err)
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return SavedDocument{}, fmt.Errorf("finalize document upload: %w", err)
	}
	cleanup = false
	return SavedDocument{
		Filename:    filename,
		StoragePath: "documents/" + filename,
		MimeType:    contentTypeForFilename(filename),
		SizeBytes:   int64(len(data)),
	}, nil
}

func localDocumentPath(dir, storagePath string) (string, bool) {
	if !strings.HasPrefix(storagePath, "documents/") {
		return "", false
	}
	filename := strings.TrimPrefix(storagePath, "documents/")
	if !SafeFilename(filename) {
		return "", false
	}
	return filepath.Join(dir, "documents", filename), true
}

func (l *LocalStorage) OpenDocument(_ context.Context, storagePath string) (Object, error) {
	path, ok := localDocumentPath(l.Dir, storagePath)
	if !ok {
		return Object{}, ErrNotFound
	}
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("open local document: %w", err)
	}
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		_ = file.Close()
		return Object{}, ErrNotFound
	}
	return Object{
		Body:        file,
		ContentType: contentTypeForFilename(filepath.Base(path)),
		Size:        info.Size(),
		ModTime:     info.ModTime(),
	}, nil
}

func (l *LocalStorage) RemoveDocument(_ context.Context, storagePath string) error {
	path, ok := localDocumentPath(l.Dir, storagePath)
	if !ok {
		return errors.New("unsafe document path")
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func contentTypeForFilename(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// SupabaseStorage stores media in a Supabase Storage bucket using the
// server-only service-role key. The key is never returned or sent to clients.
type SupabaseStorage struct {
	BaseURL        string
	ServiceRoleKey string
	Bucket         string
	Client         *http.Client
}

func NewSupabaseStorage(baseURL, serviceRoleKey, bucket string, client *http.Client) *SupabaseStorage {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if strings.TrimSpace(bucket) == "" {
		bucket = "church-media"
	}
	return &SupabaseStorage{
		BaseURL:        strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		ServiceRoleKey: serviceRoleKey,
		Bucket:         bucket,
		Client:         client,
	}
}

func (s *SupabaseStorage) objectURL(filename string) string {
	return s.objectURLPath(filename)
}

func (s *SupabaseStorage) objectURLPath(storagePath string) string {
	parts := strings.Split(strings.Trim(storagePath, "/"), "/")
	escaped := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			escaped = append(escaped, url.PathEscape(part))
		}
	}
	return s.BaseURL + "/storage/v1/object/" + url.PathEscape(s.Bucket) + "/" + strings.Join(escaped, "/")
}

func (s *SupabaseStorage) bulkDeleteURL() string {
	return s.BaseURL + "/storage/v1/object/" + url.PathEscape(s.Bucket)
}

func (s *SupabaseStorage) authHeaders(req *http.Request) {
	req.Header.Set("Authorization", "Bearer "+s.ServiceRoleKey)
	req.Header.Set("apikey", s.ServiceRoleKey)
}

// Save validates an image, generates a random safe filename, and uploads it
// to Supabase Storage.
func (s *SupabaseStorage) Save(ctx context.Context, r io.Reader, maxBytes int64) (SavedFile, error) {
	if maxBytes <= 0 {
		maxBytes = 10 << 20
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return SavedFile{}, fmt.Errorf("read upload: %w", err)
	}
	if len(data) == 0 {
		return SavedFile{}, ErrEmptyFile
	}
	if int64(len(data)) > maxBytes {
		return SavedFile{}, ErrTooLarge
	}
	headLen := len(data)
	if headLen > 512 {
		headLen = 512
	}
	ext, mimeType, ok := detectImage(data[:headLen])
	if !ok {
		return SavedFile{}, ErrUnsupportedType
	}
	randomFilename, err := newRandomFilename(ext)
	if err != nil {
		return SavedFile{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.objectURL(randomFilename), bytes.NewReader(data))
	if err != nil {
		return SavedFile{}, fmt.Errorf("build upload request: %w", err)
	}
	s.authHeaders(req)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "false")
	resp, err := s.Client.Do(req)
	if err != nil {
		return SavedFile{}, fmt.Errorf("upload to Supabase Storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return SavedFile{}, fmt.Errorf("Supabase Storage upload failed with status %d", resp.StatusCode)
	}
	return SavedFile{
		Filename:  randomFilename,
		MimeType:  mimeType,
		SizeBytes: int64(len(data)),
		URLPath:   "/media/" + randomFilename,
	}, nil
}

// Open fetches an object from Supabase Storage for the server-side /media
// route, so the bucket can remain private.
func (s *SupabaseStorage) Open(ctx context.Context, filename string) (Object, error) {
	if !SafeFilename(filename) {
		return Object{}, ErrNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.objectURL(filename), nil)
	if err != nil {
		return Object{}, fmt.Errorf("build media request: %w", err)
	}
	s.authHeaders(req)
	resp, err := s.Client.Do(req)
	if err != nil {
		return Object{}, fmt.Errorf("fetch media from Supabase Storage: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return Object{}, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
		return Object{}, fmt.Errorf("Supabase Storage fetch failed with status %d", resp.StatusCode)
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeForFilename(filename)
	}
	return Object{
		Body:        resp.Body,
		ContentType: contentType,
		Size:        resp.ContentLength,
		ModTime:     time.Now(),
	}, nil
}

// Remove deletes an object from Supabase Storage.
func (s *SupabaseStorage) Remove(ctx context.Context, filename string) error {
	if !SafeFilename(filename) {
		return errors.New("unsafe filename")
	}
	body, err := jsonBody(map[string]any{"prefixes": []string{filename}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.bulkDeleteURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build delete request: %w", err)
	}
	s.authHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("remove from Supabase Storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("Supabase Storage delete failed with status %d", resp.StatusCode)
	}
	return nil
}

// SaveDocument uploads a validated DOCX/TXT source document under the
// documents/ prefix in the configured bucket.
func (s *SupabaseStorage) SaveDocument(ctx context.Context, r io.Reader, ext string, maxBytes int64) (SavedDocument, error) {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext != ".docx" && ext != ".txt" {
		return SavedDocument{}, ErrUnsupportedType
	}
	if maxBytes <= 0 {
		maxBytes = 5 << 20
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return SavedDocument{}, fmt.Errorf("read document upload: %w", err)
	}
	if len(data) == 0 {
		return SavedDocument{}, ErrEmptyFile
	}
	if int64(len(data)) > maxBytes {
		return SavedDocument{}, ErrTooLarge
	}
	filename, err := newRandomFilename(ext)
	if err != nil {
		return SavedDocument{}, err
	}
	storagePath := "documents/" + filename
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.objectURLPath(storagePath), bytes.NewReader(data))
	if err != nil {
		return SavedDocument{}, fmt.Errorf("build document upload request: %w", err)
	}
	s.authHeaders(req)
	mimeType := contentTypeForFilename(filename)
	req.Header.Set("Content-Type", mimeType)
	req.Header.Set("x-upsert", "false")
	resp, err := s.Client.Do(req)
	if err != nil {
		return SavedDocument{}, fmt.Errorf("upload document to Supabase Storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return SavedDocument{}, fmt.Errorf("Supabase Storage document upload failed with status %d", resp.StatusCode)
	}
	return SavedDocument{Filename: filename, StoragePath: storagePath, MimeType: mimeType, SizeBytes: int64(len(data))}, nil
}

func validDocumentStoragePath(storagePath string) bool {
	if !strings.HasPrefix(storagePath, "documents/") {
		return false
	}
	return SafeFilename(strings.TrimPrefix(storagePath, "documents/"))
}

func (s *SupabaseStorage) OpenDocument(ctx context.Context, storagePath string) (Object, error) {
	if !validDocumentStoragePath(storagePath) {
		return Object{}, ErrNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.objectURLPath(storagePath), nil)
	if err != nil {
		return Object{}, fmt.Errorf("build document request: %w", err)
	}
	s.authHeaders(req)
	resp, err := s.Client.Do(req)
	if err != nil {
		return Object{}, fmt.Errorf("fetch document from Supabase Storage: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return Object{}, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
		return Object{}, fmt.Errorf("Supabase Storage document fetch failed with status %d", resp.StatusCode)
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = contentTypeForFilename(storagePath)
	}
	return Object{Body: resp.Body, ContentType: contentType, Size: resp.ContentLength, ModTime: time.Now()}, nil
}

func (s *SupabaseStorage) RemoveDocument(ctx context.Context, storagePath string) error {
	if !validDocumentStoragePath(storagePath) {
		return errors.New("unsafe document path")
	}
	body, err := jsonBody(map[string]any{"prefixes": []string{storagePath}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, s.bulkDeleteURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build document delete request: %w", err)
	}
	s.authHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("remove document from Supabase Storage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("Supabase Storage document delete failed with status %d", resp.StatusCode)
	}
	return nil
}

func jsonBody(value any) ([]byte, error) {
	// Kept local to the media package to avoid a dependency on encoding/json
	// callers outside storage code.
	return marshalJSON(value)
}
