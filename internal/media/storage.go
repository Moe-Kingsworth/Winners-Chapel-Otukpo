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

// Storage abstracts media persistence. The server uses local disk in
// development/tests and Supabase Storage when Supabase credentials are set.
type Storage interface {
	Save(ctx context.Context, r io.Reader, maxBytes int64) (SavedFile, error)
	Open(ctx context.Context, filename string) (Object, error)
	Remove(ctx context.Context, filename string) error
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

func contentTypeForFilename(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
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
	return s.BaseURL + "/storage/v1/object/" + url.PathEscape(s.Bucket) + "/" + url.PathEscape(filename)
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

func jsonBody(value any) ([]byte, error) {
	// Kept local to the media package to avoid a dependency on encoding/json
	// callers outside storage code.
	return marshalJSON(value)
}
