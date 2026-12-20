package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestLocalStorageOpenSaveRemove(t *testing.T) {
	dir := t.TempDir()
	storage := NewLocalStorage(dir)
	saved, err := storage.Save(context.Background(), bytes.NewReader(pngBytes), 1024)
	if err != nil {
		t.Fatalf("save local: %v", err)
	}
	obj, err := storage.Open(context.Background(), saved.Filename)
	if err != nil {
		t.Fatalf("open local: %v", err)
	}
	got, _ := io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if !bytes.Equal(got, pngBytes) || obj.ContentType != "image/png" {
		t.Fatalf("unexpected local object: type=%s len=%d", obj.ContentType, len(got))
	}
	if err := storage.Remove(context.Background(), saved.Filename); err != nil {
		t.Fatalf("remove local: %v", err)
	}
	if _, err := storage.Open(context.Background(), saved.Filename); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound after remove, got %v", err)
	}
}

func TestSupabaseStorageUploadOpenDelete(t *testing.T) {
	var mu sync.Mutex
	var uploaded []byte
	var deleted []string
	const secret = "service-role-test-secret"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("apikey") != secret {
			t.Errorf("missing service-role headers: %v", r.Header)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case http.MethodPost:
			if !strings.HasPrefix(r.URL.Path, "/storage/v1/object/church-media/") {
				t.Errorf("unexpected upload path: %s", r.URL.Path)
			}
			if r.Header.Get("x-upsert") != "false" || r.Header.Get("Content-Type") != "image/png" {
				t.Errorf("unexpected upload headers: %v", r.Header)
			}
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			uploaded = body
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"Key":"church-media/x"}`))
		case http.MethodGet:
			mu.Lock()
			data := append([]byte(nil), uploaded...)
			mu.Unlock()
			if len(data) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(data)
		case http.MethodDelete:
			if r.URL.Path != "/storage/v1/object/church-media" {
				t.Errorf("unexpected delete path: %s", r.URL.Path)
			}
			var payload struct {
				Prefixes []string `json:"prefixes"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode delete body: %v", err)
			}
			mu.Lock()
			deleted = append(deleted, payload.Prefixes...)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[]`))
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	storage := NewSupabaseStorage(server.URL, secret, "church-media", server.Client())
	ctx := context.Background()
	saved, err := storage.Save(ctx, bytes.NewReader(pngBytes), 1024)
	if err != nil {
		t.Fatalf("Supabase save: %v", err)
	}
	if saved.MimeType != "image/png" || saved.SizeBytes != int64(len(pngBytes)) || saved.URLPath != "/media/"+saved.Filename {
		t.Fatalf("unexpected saved metadata: %+v", saved)
	}
	if !SafeFilename(saved.Filename) {
		t.Fatalf("unsafe filename generated: %q", saved.Filename)
	}
	obj, err := storage.Open(ctx, saved.Filename)
	if err != nil {
		t.Fatalf("Supabase open: %v", err)
	}
	got, _ := io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if !bytes.Equal(got, pngBytes) || obj.ContentType != "image/png" {
		t.Fatalf("unexpected Supabase object: type=%s len=%d", obj.ContentType, len(got))
	}
	if err := storage.Remove(ctx, saved.Filename); err != nil {
		t.Fatalf("Supabase remove: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(deleted) != 1 || deleted[0] != saved.Filename {
		t.Fatalf("delete prefixes = %v, want [%s]", deleted, saved.Filename)
	}
	if len(uploaded) != len(pngBytes) {
		t.Fatalf("uploaded bytes = %d, want %d", len(uploaded), len(pngBytes))
	}
}

func TestSupabaseStorageRejectsUnsafeAndOversized(t *testing.T) {
	storage := NewSupabaseStorage("https://example.supabase.co", "secret", "church-media", nil)
	if _, err := storage.Save(context.Background(), bytes.NewReader(pngBytes), 4); err != ErrTooLarge {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	if _, err := storage.Open(context.Background(), "../secret"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for unsafe name, got %v", err)
	}
	if err := storage.Remove(context.Background(), "a/b.png"); err == nil {
		t.Fatal("expected unsafe filename removal to fail")
	}
}

func TestDocumentStorageLocalAndSupabase(t *testing.T) {
	docx := []byte{'P', 'K', 0x03, 0x04, 1, 2, 3, 4}
	local := NewLocalStorage(t.TempDir())
	saved, err := local.SaveDocument(context.Background(), bytes.NewReader(docx), ".docx", 1024)
	if err != nil {
		t.Fatalf("local save document: %v", err)
	}
	if saved.StoragePath != "documents/"+saved.Filename || saved.MimeType == "" {
		t.Fatalf("unexpected local document metadata: %+v", saved)
	}
	obj, err := local.OpenDocument(context.Background(), saved.StoragePath)
	if err != nil {
		t.Fatalf("local open document: %v", err)
	}
	got, _ := io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if !bytes.Equal(got, docx) {
		t.Fatalf("local document bytes differ")
	}
	if err := local.RemoveDocument(context.Background(), saved.StoragePath); err != nil {
		t.Fatalf("local remove document: %v", err)
	}
	if _, err := local.OpenDocument(context.Background(), saved.StoragePath); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	const secret = "document-service-key"
	var uploaded []byte
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("apikey") != secret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case http.MethodPost:
			uploaded, _ = io.ReadAll(r.Body)
			if r.Header.Get("x-upsert") != "false" || r.Header.Get("Content-Type") != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
				t.Errorf("unexpected document upload headers: %v", r.Header)
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
			_, _ = w.Write(uploaded)
		case http.MethodDelete:
			var payload struct {
				Prefixes []string `json:"prefixes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			deleted = append(deleted, payload.Prefixes...)
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	supabase := NewSupabaseStorage(server.URL, secret, "church-media", server.Client())
	remote, err := supabase.SaveDocument(context.Background(), bytes.NewReader(docx), ".docx", 1024)
	if err != nil {
		t.Fatalf("supabase save document: %v", err)
	}
	if remote.MimeType != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" || !strings.HasPrefix(remote.StoragePath, "documents/") {
		t.Fatalf("unexpected remote document metadata: %+v", remote)
	}
	obj, err = supabase.OpenDocument(context.Background(), remote.StoragePath)
	if err != nil {
		t.Fatalf("supabase open document: %v", err)
	}
	got, _ = io.ReadAll(obj.Body)
	_ = obj.Body.Close()
	if !bytes.Equal(got, docx) {
		t.Fatal("remote document bytes differ")
	}
	if err := supabase.RemoveDocument(context.Background(), remote.StoragePath); err != nil {
		t.Fatalf("supabase remove document: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != remote.StoragePath {
		t.Fatalf("deleted document prefixes = %v", deleted)
	}
	if _, err := supabase.OpenDocument(context.Background(), "../secret"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected invalid document path rejection, got %v", err)
	}
}
