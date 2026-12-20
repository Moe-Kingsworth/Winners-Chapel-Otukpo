// Package importer extracts and deterministically parses church documents
// (.docx and .txt) into draft Prayer Bulletin, Hymn and Announcement content.
package importer

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

var (
	ErrUnsupported = errors.New("unsupported document type")
	ErrEmpty       = errors.New("document is empty")
	ErrTooLarge    = errors.New("document is too large")
	ErrCorrupt     = errors.New("document is corrupted")
	ErrParse       = errors.New("document structure could not be parsed")
)

const (
	KindPrayerBulletin = "prayer_bulletin"
	KindHymn           = "hymn"
	KindAnnouncement   = "announcement"
)

// Extension returns the canonical supported extension for a filename.
func Extension(filename string) string {
	return strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
}

// ExtractText validates and extracts readable text from a .docx or .txt file.
// Paragraphs are separated by a blank line so downstream parsers can preserve
// document structure and line breaks.
func ExtractText(filename string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrEmpty
	}
	switch Extension(filename) {
	case ".docx":
		text, err := extractDOCX(data)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) == "" {
			return "", ErrEmpty
		}
		return text, nil
	case ".txt":
		text, err := extractTXT(data)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) == "" {
			return "", ErrEmpty
		}
		return text, nil
	default:
		return "", ErrUnsupported
	}
}

func extractTXT(data []byte) (string, error) {
	var text string
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		data = data[3:]
		if !utf8.Valid(data) {
			return "", fmt.Errorf("%w: text file is not valid UTF-8", ErrCorrupt)
		}
		text = string(data)
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		text = decodeUTF16(data[2:], true)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		text = decodeUTF16(data[2:], false)
	default:
		if !utf8.Valid(data) {
			// A text file may legitimately contain UTF-16 without a BOM only if
			// it has NUL bytes; reject it as binary/corrupted.
			return "", fmt.Errorf("%w: text file is not valid UTF-8", ErrCorrupt)
		}
		text = string(data)
	}
	if strings.ContainsRune(text, '\x00') {
		return "", fmt.Errorf("%w: text file contains binary data", ErrCorrupt)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimSpace(text), nil
}

func decodeUTF16(data []byte, littleEndian bool) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if littleEndian {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	return string(utf16.Decode(units))
}

func extractDOCX(data []byte) (string, error) {
	if len(data) < 4 || !bytes.Equal(data[:4], []byte{'P', 'K', 0x03, 0x04}) {
		return "", fmt.Errorf("%w: DOCX file is not a valid ZIP archive", ErrCorrupt)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	var documentFile *zip.File
	for _, file := range reader.File {
		if file.Name == "word/document.xml" {
			documentFile = file
			break
		}
	}
	if documentFile == nil {
		return "", fmt.Errorf("%w: DOCX is missing word/document.xml", ErrCorrupt)
	}
	stream, err := documentFile.Open()
	if err != nil {
		return "", fmt.Errorf("%w: open document.xml: %v", ErrCorrupt, err)
	}
	defer stream.Close()
	// 4 MiB of document XML is far beyond a reasonable church bulletin/hymn
	// document and protects against zip bombs while still allowing rich text.
	xmlBytes, err := io.ReadAll(io.LimitReader(stream, 4<<20+1))
	if err != nil {
		return "", fmt.Errorf("%w: read document.xml: %v", ErrCorrupt, err)
	}
	if len(xmlBytes) > 4<<20 {
		return "", ErrTooLarge
	}
	paragraphs, err := parseWordDocument(xmlBytes)
	if err != nil {
		return "", err
	}
	return strings.Join(paragraphs, "\n\n"), nil
}

func parseWordDocument(xmlBytes []byte) ([]string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var paragraphs []string
	var current strings.Builder
	inText := false
	inParagraph := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: invalid document.xml: %v", ErrCorrupt, err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "p":
				current.Reset()
				inParagraph = true
			case "t":
				inText = true
			case "br", "cr":
				if inParagraph {
					current.WriteByte('\n')
				}
			case "tab":
				if inParagraph {
					current.WriteByte('\t')
				}
			}
		case xml.EndElement:
			switch value.Name.Local {
			case "t":
				inText = false
			case "p":
				if inParagraph {
					text := strings.TrimRight(current.String(), " \t\r\n")
					if strings.TrimSpace(text) != "" {
						paragraphs = append(paragraphs, text)
					}
					current.Reset()
					inParagraph = false
					inText = false
				}
			}
		case xml.CharData:
			if inText && inParagraph {
				current.Write([]byte(value))
			}
		}
	}
	return paragraphs, nil
}

// ParsedDocument is the typed draft returned by ParseDocument.
type ParsedDocument struct {
	Kind         string
	Prayer       *models.PrayerBulletin
	Hymn         *models.Hymn
	Announcement *models.Announcement
	Warnings     []string
}

// ParseDocument extracts text from the document and parses the selected kind.
func ParseDocument(kind, filename string, data []byte) (*ParsedDocument, error) {
	text, err := ExtractText(filename, data)
	if err != nil {
		return nil, err
	}
	switch kind {
	case KindPrayerBulletin:
		bulletin, warnings, err := ParsePrayerBulletin(text)
		if err != nil {
			return nil, err
		}
		return &ParsedDocument{Kind: kind, Prayer: bulletin, Warnings: warnings}, nil
	case KindHymn:
		hymn, warnings, err := ParseHymn(text)
		if err != nil {
			return nil, err
		}
		return &ParsedDocument{Kind: kind, Hymn: hymn, Warnings: warnings}, nil
	case KindAnnouncement:
		announcement, warnings, err := ParseAnnouncement(text)
		if err != nil {
			return nil, err
		}
		return &ParsedDocument{Kind: kind, Announcement: announcement, Warnings: warnings}, nil
	default:
		return nil, ErrUnsupported
	}
}
