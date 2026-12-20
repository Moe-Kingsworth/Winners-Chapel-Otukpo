package importer

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

var (
	announcementItemLineRe = regexp.MustCompile(`^\s*[-*•]\s*(.+)$`)
	announcementPairSepRe  = regexp.MustCompile(`\s+(?:\||—|–|-)\s+`)
)

// ParseAnnouncement deterministically parses an announcement document into a
// draft announcement. Date and Category metadata map onto the existing
// announcement Subtitle and Label fields respectively.
func ParseAnnouncement(text string) (*models.Announcement, []string, error) {
	lines := linesOf(text)
	if len(lines) == 0 || strings.TrimSpace(text) == "" {
		return nil, nil, ErrEmpty
	}
	warnings := []string{}
	announcement := &models.Announcement{
		SlideType:   "content",
		BGVariant:   2,
		Items:       [][]string{},
		IsPublished: false,
	}
	dateText := ""
	categoryText := ""
	var bodyLines []string
	titleFound := false
	bodyStarted := false
	inItemsSection := false

	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if !inItemsSection && bodyStarted {
				bodyLines = append(bodyLines, "")
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Title", "Announcement Title", "Announcement"); ok && !titleFound && !bodyStarted {
			if !strings.EqualFold(trimmed, "Announcement") {
				announcement.Title = value
				titleFound = true
				continue
			}
		}
		if value, ok := cleanLabel(trimmed, "Date", "Event Date", "Announcement Date"); ok {
			dateText = value
			continue
		}
		if value, ok := cleanLabel(trimmed, "Category", "Label"); ok {
			categoryText = value
			continue
		}
		if value, ok := cleanLabel(trimmed, "Subtitle", "Sub-title", "Sub title"); ok {
			announcement.Subtitle = value
			continue
		}
		if value, ok := cleanLabel(trimmed, "Slide Type", "Slide type", "Type"); ok {
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "title", "content", "close":
				announcement.SlideType = strings.ToLower(strings.TrimSpace(value))
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Background", "Background Variant", "Background variant", "BG", "Bg"); ok {
			if n, err := strconv.Atoi(strings.Fields(value + " ")[0]); err == nil && n >= 1 && n <= 5 {
				announcement.BGVariant = n
			}
			continue
		}
		if value, ok := cleanLabel(trimmed, "Image URL", "Image Url", "Image"); ok {
			announcement.ImageURL = value
			continue
		}
		if value, ok := cleanLabel(trimmed, "Items", "Schedule", "Service Times"); ok {
			inItemsSection = true
			if strings.TrimSpace(value) != "" {
				if pair, okPair := parseAnnouncementPair(value); okPair {
					announcement.Items = append(announcement.Items, pair)
				}
			}
			continue
		}
		if itemMatch := announcementItemLineRe.FindStringSubmatch(trimmed); len(itemMatch) == 2 {
			if pair, okPair := parseAnnouncementPair(strings.TrimSpace(itemMatch[1])); okPair {
				announcement.Items = append(announcement.Items, pair)
				inItemsSection = true
				continue
			}
		}
		if !titleFound && !bodyStarted && len(announcement.Items) == 0 {
			announcement.Title = trimmed
			titleFound = true
			continue
		}
		bodyStarted = true
		inItemsSection = false
		bodyLines = append(bodyLines, line)
	}

	if announcement.Title == "" {
		return nil, warnings, fmt.Errorf("%w: no announcement title was found", ErrParse)
	}
	if categoryText != "" {
		announcement.Label = categoryText
	}
	if dateText != "" {
		if announcement.Subtitle == "" {
			announcement.Subtitle = dateText
		} else {
			announcement.Subtitle = strings.TrimSpace(announcement.Subtitle + " · " + dateText)
		}
	}
	body := collapseBlankLines(strings.Join(bodyLines, "\n"))
	announcement.Body = strings.TrimSpace(body)
	if announcement.Body == "" && len(announcement.Items) == 0 {
		warnings = append(warnings, "Announcement body was not found; please enter body text before saving.")
	}
	return announcement, warnings, nil
}

func parseAnnouncementPair(value string) ([]string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, false
	}
	if idx := strings.Index(value, "|"); idx >= 0 {
		left := strings.TrimSpace(value[:idx])
		right := strings.TrimSpace(value[idx+1:])
		if left != "" && right != "" {
			return []string{left, right}, true
		}
	}
	if sep := announcementPairSepRe.FindStringIndex(value); sep != nil {
		left := strings.TrimSpace(value[:sep[0]])
		right := strings.TrimSpace(value[sep[1]:])
		if left != "" && right != "" {
			return []string{left, right}, true
		}
	}
	return nil, false
}

func collapseBlankLines(text string) string {
	lines := strings.Split(normalizeText(text), "\n")
	var out []string
	blankCount := 0
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			blankCount++
			if blankCount > 2 {
				continue
			}
			out = append(out, "")
			continue
		}
		blankCount = 0
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.Join(out, "\n")
}
