// Package media validates and stores uploaded church website images.
package media

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrUnsupportedType = errors.New("only JPEG, PNG and WebP images are allowed")
	ErrTooLarge        = errors.New("uploaded file is too large")
	ErrEmptyFile       = errors.New("uploaded file is empty")
)

// SavedFile describes a validated image written to the upload directory.
type SavedFile struct {
	Filename  string
	MimeType  string
	SizeBytes int64
	URLPath   string
}

// Save validates the image signature and writes it under uploadDir with a
// random, non-executable filename.
func Save(uploadDir string, r io.Reader, maxBytes int64) (SavedFile, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return SavedFile{}, fmt.Errorf("read upload: %w", err)
	}
	if n == 0 {
		return SavedFile{}, ErrEmptyFile
	}
	head = head[:n]
	ext, mimeType, ok := detectImage(head)
	if !ok {
		return SavedFile{}, ErrUnsupportedType
	}

	if err := os.MkdirAll(uploadDir, 0o750); err != nil {
		return SavedFile{}, fmt.Errorf("create upload directory: %w", err)
	}
	filename, err := newRandomFilename(ext)
	if err != nil {
		return SavedFile{}, err
	}
	finalPath := filepath.Join(uploadDir, filename)
	tempPath := finalPath + ".tmp"

	file, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return SavedFile{}, fmt.Errorf("create upload file: %w", err)
	}
	cleanup := true
	defer func() {
		_ = file.Close()
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	limited := io.LimitReader(io.MultiReader(bytes.NewReader(head), r), maxBytes+1)
	written, err := io.Copy(file, limited)
	if err != nil {
		return SavedFile{}, fmt.Errorf("write upload: %w", err)
	}
	if written > maxBytes {
		return SavedFile{}, ErrTooLarge
	}
	if written == 0 {
		return SavedFile{}, ErrEmptyFile
	}
	if err := file.Close(); err != nil {
		return SavedFile{}, fmt.Errorf("close upload: %w", err)
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return SavedFile{}, fmt.Errorf("finalize upload: %w", err)
	}
	cleanup = false
	return SavedFile{
		Filename:  filename,
		MimeType:  mimeType,
		SizeBytes: written,
		URLPath:   "/media/" + filename,
	}, nil
}

func detectImage(head []byte) (string, string, bool) {
	switch {
	case len(head) >= 3 && head[0] == 0xff && head[1] == 0xd8 && head[2] == 0xff:
		return ".jpg", "image/jpeg", true
	case len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png", "image/png", true
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return ".webp", "image/webp", true
	default:
		return "", "", false
	}
}

// SafeFilename checks that a stored media filename cannot escape uploadDir.
func SafeFilename(name string) bool {
	if name == "" || len(name) > 100 || strings.ContainsAny(name, "/\\\x00") {
		return false
	}
	return filepath.Base(name) == name
}

// Remove deletes a previously uploaded file from the upload directory.
func Remove(uploadDir, filename string) error {
	if !SafeFilename(filename) {
		return errors.New("unsafe filename")
	}
	err := os.Remove(filepath.Join(uploadDir, filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func newRandomFilename(ext string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate filename: %w", err)
	}
	return hex.EncodeToString(random) + ext, nil
}

func marshalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal request body: %w", err)
	}
	return raw, nil
}
