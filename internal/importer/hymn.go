package importer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

var (
	hymnVerseHeadingRe   = regexp.MustCompile(`(?i)^\s*(?:verse|stanza)\s*(\d+)?\s*[:\-–—.)]*\s*(.*)$`)
	hymnRefrainHeadingRe = regexp.MustCompile(`(?i)^\s*(?:refrain|chorus)\s*[:\-–—.)]*\s*(.*)$`)
	hymnNumberLineRe     = regexp.MustCompile(`(?i)^\s*(?:hymn\s*(?:no\.?|number)?\s*)?(\d{1,4})\s*[\.\):\-–—]\s*(.+)$`)
	hymnHeaderRe         = regexp.MustCompile(`(?i)^\s*hymn\s*(?:no\.?|number)?\s*[:\-–—]?\s*(\d{1,4})\b\s*[:\-–—.]?\s*(.*)$`)
)

// ParseHymn deterministically parses a hymn document into a draft hymn.
func ParseHymn(text string) (*models.Hymn, []string, error) {
	lines := linesOf(text)
	if len(lines) == 0 || strings.TrimSpace(text) == "" {
		return nil, nil, ErrEmpty
	}
	warnings := []string{}
	hymn := &models.Hymn{IsPublished: false}
	var contentLines []string
	titleFound := false
	numberFound := false

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			if titleFound || len(contentLines) > 0 {
				contentLines = append(contentLines, "")
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Title", "Hymn Title"); ok && !numberFound && !titleFound {
			// "Hymn:" alone as a title label; avoid consuming a "Hymn 1" header.
			if value != "" {
				hymn.Title = value
				titleFound = true
				continue
			}
		}
		if value, ok := cleanLabel(trimmed, "Author", "Author / Composer", "Author/Composer", "Composer", "Written by", "Written By"); ok {
			if hymn.Author == "" {
				hymn.Author = value
			} else {
				hymn.Author = hymn.Author + " · " + value
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Group", "Group Label", "Category", "Season", "Use"); ok {
			if hymn.GroupLabel == "" {
				hymn.GroupLabel = value
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Number", "Hymn Number", "Hymn No", "Hymn No.", "No", "No."); ok {
			if n, err := strconv.Atoi(strings.Fields(value + " ")[0]); err == nil {
				hymn.Number = n
				numberFound = true
				continue
			}
		}
		if m := hymnHeaderRe.FindStringSubmatch(trimmed); len(m) == 3 && !titleFound {
			if n, err := strconv.Atoi(m[1]); err == nil {
				hymn.Number = n
				numberFound = true
			}
			if strings.TrimSpace(m[2]) != "" {
				hymn.Title = strings.TrimSpace(m[2])
				titleFound = true
			}
			continue
		}
		if strings.HasPrefix(strings.ToLower(trimmed), "refrain:") || strings.HasPrefix(strings.ToLower(trimmed), "chorus:") {
			contentLines = append(contentLines, trimmed)
			continue
		}
		if !titleFound && !hymnVerseHeadingRe.MatchString(trimmed) && !hymnRefrainHeadingRe.MatchString(trimmed) {
			if m := hymnNumberLineRe.FindStringSubmatch(trimmed); len(m) == 3 && !numberFound {
				if n, err := strconv.Atoi(m[1]); err == nil {
					hymn.Number = n
					numberFound = true
				}
				hymn.Title = strings.TrimSpace(m[2])
				titleFound = true
				continue
			}
			// A line that is only a number followed by the title on the next line.
			if !numberFound && regexp.MustCompile(`^\d{1,4}$`).MatchString(trimmed) {
				if n, err := strconv.Atoi(trimmed); err == nil {
					hymn.Number = n
					numberFound = true
				}
				continue
			}
			hymn.Title = trimmed
			titleFound = true
			continue
		}
		contentLines = append(contentLines, trimmed)
	}

	if !titleFound {
		if hymn.Title == "" {
			hymn.Title = "Untitled Hymn"
		}
		warnings = append(warnings, "Hymn title was not found; please enter a title before saving.")
	}
	if !numberFound {
		warnings = append(warnings, "Hymn number was not found; enter a number before saving.")
	}

	explicitSections := false
	for _, line := range contentLines {
		if hymnVerseHeadingRe.MatchString(line) || hymnRefrainHeadingRe.MatchString(line) {
			explicitSections = true
			break
		}
	}
	if explicitSections {
		mode := ""
		var buffer []string
		refrains := []string{}
		flush := func() {
			value := strings.TrimSpace(strings.Join(buffer, "\n"))
			buffer = nil
			if value == "" {
				return
			}
			if mode == "refrain" {
				for _, existing := range refrains {
					if existing == value {
						return
					}
				}
				refrains = append(refrains, value)
			} else if mode == "verse" {
				hymn.Verses = append(hymn.Verses, value)
			}
		}
		for _, line := range contentLines {
			if m := hymnVerseHeadingRe.FindStringSubmatch(line); len(m) == 3 {
				flush()
				mode = "verse"
				if strings.TrimSpace(m[2]) != "" {
					buffer = append(buffer, strings.TrimSpace(m[2]))
				}
				continue
			}
			if m := hymnRefrainHeadingRe.FindStringSubmatch(line); len(m) == 2 {
				flush()
				mode = "refrain"
				if strings.TrimSpace(m[1]) != "" {
					buffer = append(buffer, strings.TrimSpace(m[1]))
				}
				continue
			}
			if line == "" {
				continue
			}
			if mode == "" {
				mode = "verse"
			}
			buffer = append(buffer, line)
		}
		flush()
		if len(refrains) > 0 {
			hymn.Refrain = strings.Join(refrains, "\n\n")
		}
	} else {
		// No explicit Verse/Refrain labels: split remaining content into
		// paragraphs on blank lines. Title/metadata lines were already removed.
		blocks := splitBlocks(strings.Join(contentLines, "\n"))
		for _, block := range blocks {
			trimmed := strings.TrimSpace(block)
			if trimmed == "" {
				continue
			}
			blockLines := strings.Split(trimmed, "\n")
			if len(blockLines) > 0 {
				if m := hymnRefrainHeadingRe.FindStringSubmatch(strings.TrimSpace(blockLines[0])); len(m) == 2 {
					rest := strings.TrimSpace(m[1])
					if rest == "" && len(blockLines) > 1 {
						rest = strings.TrimSpace(strings.Join(blockLines[1:], "\n"))
					} else if rest != "" && len(blockLines) > 1 {
						rest = rest + "\n" + strings.TrimSpace(strings.Join(blockLines[1:], "\n"))
					}
					if rest != "" && hymn.Refrain == "" {
						hymn.Refrain = rest
					}
					continue
				}
			}
			value := trimmed
			if len(blockLines) > 0 {
				if m := hymnNumberLineRe.FindStringSubmatch(strings.TrimSpace(blockLines[0])); len(m) == 3 {
					blockLines[0] = strings.TrimSpace(m[2])
					value = strings.TrimSpace(strings.Join(blockLines, "\n"))
				}
			}
			if value != "" {
				hymn.Verses = append(hymn.Verses, value)
			}
		}
	}

	if len(hymn.Verses) == 0 {
		return nil, warnings, fmt.Errorf("%w: no hymn stanzas were found", ErrParse)
	}
	return hymn, warnings, nil
}

func splitBlocks(text string) []string {
	normalized := normalizeText(text)
	rawBlocks := regexp.MustCompile(`\n\s*\n`).Split(normalized, -1)
	blocks := make([]string, 0, len(rawBlocks))
	for _, block := range rawBlocks {
		block = strings.TrimSpace(block)
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	return blocks
}

func isHymnMetadataBlock(block string, hymn *models.Hymn) bool {
	lines := strings.Split(block, "\n")
	metadata := true
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		isMetadata := strings.HasPrefix(lower, "title:") || strings.HasPrefix(lower, "author:") ||
			strings.HasPrefix(lower, "composer:") || strings.HasPrefix(lower, "group:") ||
			strings.HasPrefix(lower, "category:") || strings.HasPrefix(lower, "hymn number:") ||
			strings.HasPrefix(lower, "hymn no:") || strings.HasPrefix(lower, "number:") ||
			hymnHeaderRe.MatchString(trimmed) || (hymn.Number > 0 && hymnNumberLineRe.MatchString(trimmed) && strings.Contains(trimmed, hymn.Title))
		if !isMetadata {
			metadata = false
			break
		}
	}
	return metadata
}
