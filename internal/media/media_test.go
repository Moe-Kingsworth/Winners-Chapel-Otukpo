package media

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

var pngBytes = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0x00}, 64)...)

func TestSaveValidPNG(t *testing.T) {
	dir := t.TempDir()
	saved, err := Save(dir, bytes.NewReader(pngBytes), 1024)
	if err != nil {
		t.Fatalf("save png: %v", err)
	}
	if saved.MimeType != "image/png" || saved.URLPath != "/media/"+saved.Filename {
		t.Fatalf("unexpected saved metadata: %+v", saved)
	}
	if saved.SizeBytes != int64(len(pngBytes)) {
		t.Fatalf("size = %d, want %d", saved.SizeBytes, len(pngBytes))
	}
	if !SafeFilename(saved.Filename) {
		t.Fatalf("generated filename should be safe: %q", saved.Filename)
	}
	if _, err := os.Stat(dir + "/" + saved.Filename); err != nil {
		t.Fatalf("saved file missing: %v", err)
	}
	if err := Remove(dir, saved.Filename); err != nil {
		t.Fatalf("remove saved file: %v", err)
	}
	if err := Remove(dir, saved.Filename); err != nil {
		t.Fatalf("remove missing file should be idempotent: %v", err)
	}
}

func TestSaveRejectsUnsafeUploads(t *testing.T) {
	dir := t.TempDir()
	if _, err := Save(dir, bytes.NewReader([]byte("<svg><script>alert(1)</script></svg>")), 1024); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("svg should be rejected, got %v", err)
	}
	if _, err := Save(dir, bytes.NewReader(nil), 1024); !errors.Is(err, ErrEmptyFile) {
		t.Fatalf("empty upload should be rejected, got %v", err)
	}
	if _, err := Save(dir, bytes.NewReader(pngBytes), 10); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized upload should be rejected, got %v", err)
	}
	if SafeFilename("../secret") || SafeFilename("sub/dir.png") || SafeFilename("") {
		t.Fatal("unsafe filenames must be rejected")
	}
}

func TestSaveJPEGAndWebP(t *testing.T) {
	dir := t.TempDir()
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{1}, 20)...)
	if saved, err := Save(dir, bytes.NewReader(jpeg), 1024); err != nil || saved.MimeType != "image/jpeg" {
		t.Fatalf("jpeg save failed: %+v %v", saved, err)
	}
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), bytes.Repeat([]byte{2}, 20)...)
	if saved, err := Save(dir, bytes.NewReader(webp), 1024); err != nil || saved.MimeType != "image/webp" {
		t.Fatalf("webp save failed: %+v %v", saved, err)
	}
}
