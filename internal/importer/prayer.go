package importer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

var (
	dayHeadingRe          = regexp.MustCompile(`(?i)^\s*(?:#+\s*|\*+\s*)?(?:day\s*\d+\s*[:\-–—.)]*\s*)?(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b\s*(.*)$`)
	numberedPointRe       = regexp.MustCompile(`^\s*(?:(?:prayer\s+)?point\s*|intercession\s*)?(\d{1,2})\s*[\.\):\-–—]\s*(.+)$`)
	prayerStartRe         = regexp.MustCompile(`(?i)^(?:father|dear\s+father|heavenly\s+father|lord|dear\s+lord|almighty|god|our\s+father|in\s+the\s+name|thank\s+you|we\s+thank|we\s+pray|oh\s+lord|o\s+lord|holy\s+spirit|jesus)\b`)
	themePrefixRe         = regexp.MustCompile(`(?i)^(?:theme|topic|focus)\s*[:\-–—]\s*(.+)$`)
	guidelinePrefixRe     = regexp.MustCompile(`(?i)^(?:prayer\s+guidelines?|guidelines?|note|instruction)\s*[:\-–—]\s*(.+)$`)
	leadingISODateRe      = regexp.MustCompile(`^(\d{4}-\d{1,2}-\d{1,2})\b\s*(.*)$`)
	leadingDayMonthDateRe = regexp.MustCompile(`(?i)^(\d{1,2})(?:st|nd|rd|th)?\s+(` + monthPattern + `)\s*,?\s*(\d{4})\b\s*(.*)$`)
	leadingMonthDayDateRe = regexp.MustCompile(`(?i)^(` + monthPattern + `)\s+(\d{1,2})(?:st|nd|rd|th)?\s*,?\s*(\d{4})\b\s*(.*)$`)
)

type prayerDayBuilder struct {
	name   string
	date   string
	theme  string
	points []models.PrayerPoint
}

// ParsePrayerBulletin deterministically parses a prayer bulletin document.
// It preserves prayer wording and line breaks, extracts scripture references
// and passages, and returns a draft (IsPublished=false).
func ParsePrayerBulletin(text string) (*models.PrayerBulletin, []string, error) {
	lines := linesOf(text)
	if len(lines) == 0 || strings.TrimSpace(text) == "" {
		return nil, nil, ErrEmpty
	}
	warnings := []string{}
	bulletin := &models.PrayerBulletin{Title: "", Guidelines: "", IsPublished: false}
	var preamble []string
	var days []*prayerDayBuilder
	var currentDay *prayerDayBuilder
	var currentPoint *models.PrayerPoint
	var pointTextLines []string
	var passageLines []string
	paragraphBreak := true

	flushPoint := func() {
		if currentDay == nil {
			currentPoint = nil
			pointTextLines = nil
			passageLines = nil
			return
		}
		if currentPoint == nil && len(pointTextLines) == 0 {
			passageLines = nil
			return
		}
		rawText := strings.TrimSpace(strings.Join(pointTextLines, "\n"))
		ref := ""
		passage := ""
		if currentPoint != nil {
			ref = currentPoint.ScriptureRef
			passage = currentPoint.ScriptureText
		}
		if rawText != "" && ref == "" {
			rawText, ref, passage = splitInlineScripture(rawText)
		}
		if passage == "" && len(passageLines) > 0 {
			passage = strings.TrimSpace(strings.Join(passageLines, "\n"))
		}
		if rawText != "" || ref != "" || passage != "" {
			point := models.PrayerPoint{
				PrayerText:    strings.TrimSpace(rawText),
				ScriptureRef:  strings.TrimSpace(ref),
				ScriptureText: strings.TrimSpace(passage),
				DisplayOrder:  len(currentDay.points),
			}
			if point.PrayerText != "" || point.ScriptureRef != "" {
				currentDay.points = append(currentDay.points, point)
			}
		}
		currentPoint = nil
		pointTextLines = nil
		passageLines = nil
	}

	for _, rawLine := range lines {
		line := strings.TrimRight(rawLine, " \t\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			paragraphBreak = true
			continue
		}
		if heading, rest, ok := parseDayHeading(trimmed, bulletin); ok {
			flushPoint()
			day := &prayerDayBuilder{name: heading}
			day.date, day.theme = parseDayHeadingDetails(rest, bulletin.WeekStart)
			days = append(days, day)
			currentDay = day
			paragraphBreak = true
			continue
		}
		if currentDay == nil {
			if value, ok := cleanLabel(trimmed, "Title", "Bulletin Title", "Prayer Bulletin"); ok {
				bulletin.Title = value
				continue
			}
			if value, ok := cleanLabel(trimmed, "Guidelines", "Prayer Guidelines"); ok {
				bulletin.Guidelines = appendLine(bulletin.Guidelines, value)
				continue
			}
			if value, ok := cleanLabel(trimmed, "Date", "Dates", "Week"); ok {
				if start, end, okRange := parseDateRange(value); okRange {
					bulletin.WeekStart, bulletin.WeekEnd = start, end
				}
				continue
			}
			if start, end, okRange := parseDateRange(trimmed); okRange {
				bulletin.WeekStart, bulletin.WeekEnd = start, end
				continue
			}
			if textValue, ok := cleanLabel(trimmed, "Guidelines", "Prayer Guidelines", "Note"); ok {
				bulletin.Guidelines = appendLine(bulletin.Guidelines, textValue)
				continue
			}
			preamble = append(preamble, trimmed)
			continue
		}

		// Inside a day section.
		if m := themePrefixRe.FindStringSubmatch(trimmed); len(m) == 2 {
			if currentDay.theme == "" {
				currentDay.theme = strings.TrimSpace(m[1])
			}
			paragraphBreak = true
			continue
		}
		if m := guidelinePrefixRe.FindStringSubmatch(trimmed); len(m) == 2 {
			flushPoint()
			bulletin.Guidelines = appendLine(bulletin.Guidelines, strings.TrimSpace(m[1]))
			paragraphBreak = true
			continue
		}
		if m := numberedPointRe.FindStringSubmatch(trimmed); len(m) == 3 {
			flushPoint()
			currentPoint = &models.PrayerPoint{}
			content := strings.TrimSpace(m[2])
			prayerText, ref, passage := splitInlineScripture(content)
			currentPoint.ScriptureRef = ref
			currentPoint.ScriptureText = passage
			pointTextLines = append(pointTextLines, prayerText)
			paragraphBreak = false
			continue
		}
		if isScriptureParagraph(trimmed) {
			ref, passage, ok := parseScriptureParagraph(trimmed)
			if ok {
				if currentPoint == nil {
					// A scripture block after a point belongs to the last point.
					if len(currentDay.points) > 0 {
						currentDay.points[len(currentDay.points)-1].ScriptureRef = ref
						if passage != "" {
							currentDay.points[len(currentDay.points)-1].ScriptureText = passage
						}
					}
					paragraphBreak = false
					continue
				}
				currentPoint.ScriptureRef = ref
				if passage != "" {
					currentPoint.ScriptureText = passage
				}
				paragraphBreak = false
				continue
			}
		}

		if currentPoint == nil {
			if currentDay.theme == "" && !prayerStartRe.MatchString(trimmed) && len(trimmed) <= 200 {
				currentDay.theme = trimmed
				paragraphBreak = true
				continue
			}
			currentPoint = &models.PrayerPoint{}
			prayerText, ref, passage := splitInlineScripture(trimmed)
			currentPoint.ScriptureRef = ref
			currentPoint.ScriptureText = passage
			pointTextLines = append(pointTextLines, prayerText)
			paragraphBreak = false
			continue
		}

		// If a blank line separated paragraphs, an unnumbered prayer paragraph
		// starts a new point; otherwise it continues the current point.
		if paragraphBreak && (prayerStartRe.MatchString(trimmed) || currentPoint.ScriptureRef != "") {
			flushPoint()
			currentPoint = &models.PrayerPoint{}
			prayerText, ref, passage := splitInlineScripture(trimmed)
			currentPoint.ScriptureRef = ref
			currentPoint.ScriptureText = passage
			pointTextLines = append(pointTextLines, prayerText)
			paragraphBreak = false
			continue
		}
		if currentPoint.ScriptureRef != "" && currentPoint.ScriptureText == "" && !prayerStartRe.MatchString(trimmed) {
			// Passage line following a scripture reference.
			passageLines = append(passageLines, trimmed)
			paragraphBreak = false
			continue
		}
		if paragraphBreak && currentPoint.ScriptureRef == "" && len(pointTextLines) > 0 {
			// A new unnumbered paragraph inside a day is a new prayer point.
			flushPoint()
			currentPoint = &models.PrayerPoint{}
			prayerText, ref, passage := splitInlineScripture(trimmed)
			currentPoint.ScriptureRef = ref
			currentPoint.ScriptureText = passage
			pointTextLines = append(pointTextLines, prayerText)
			paragraphBreak = false
			continue
		}
		prayerText, ref, passage := splitInlineScripture(trimmed)
		if ref != "" && currentPoint.ScriptureRef == "" {
			currentPoint.ScriptureRef = ref
			if passage != "" {
				currentPoint.ScriptureText = passage
			}
		}
		if prayerText != "" {
			pointTextLines = append(pointTextLines, prayerText)
		}
		paragraphBreak = false
	}
	flushPoint()

	if len(days) == 0 {
		return nil, nil, fmt.Errorf("%w: no daily sections were found (use headings such as Monday, Tuesday, ...)", ErrParse)
	}
	if bulletin.Title == "" {
		for _, line := range preamble {
			if start, end, okRange := parseDateRange(line); okRange {
				if bulletin.WeekStart == "" {
					bulletin.WeekStart, bulletin.WeekEnd = start, end
				}
				continue
			}
			if value, ok := cleanLabel(line, "Title", "Bulletin Title", "Prayer Bulletin"); ok {
				bulletin.Title = value
				continue
			}
			if value, ok := cleanLabel(line, "Guidelines", "Prayer Guidelines", "Note"); ok {
				bulletin.Guidelines = appendLine(bulletin.Guidelines, value)
				continue
			}
			if bulletin.Title == "" {
				bulletin.Title = line
			} else if bulletin.Guidelines == "" {
				bulletin.Guidelines = line
			}
		}
	}
	if bulletin.Title == "" {
		bulletin.Title = "Prayer Bulletin"
		warnings = append(warnings, "Bulletin title was not found; please enter a title before saving.")
	}
	if bulletin.WeekStart == "" || bulletin.WeekEnd == "" {
		if bulletin.WeekStart == "" {
			for _, day := range days {
				if day.date != "" && (bulletin.WeekStart == "" || day.date < bulletin.WeekStart) {
					bulletin.WeekStart = day.date
				}
			}
		}
		if bulletin.WeekEnd == "" {
			for _, day := range days {
				if day.date != "" && day.date > bulletin.WeekEnd {
					bulletin.WeekEnd = day.date
				}
			}
		}
	}
	for i, day := range days {
		if day.date == "" && bulletin.WeekStart != "" {
			day.date = inferDayDate(day.name, bulletin.WeekStart, bulletin.WeekEnd)
		}
		if day.date == "" {
			warnings = append(warnings, fmt.Sprintf("Date not detected for %s; enter it before saving.", day.name))
		}
		if day.theme == "" {
			warnings = append(warnings, fmt.Sprintf("Theme not detected for %s; review the day section.", day.name))
		}
		if len(day.points) == 0 {
			warnings = append(warnings, fmt.Sprintf("No prayer points were detected for %s.", day.name))
		}
		bulletin.Days = append(bulletin.Days, models.PrayerDay{
			DayName:      day.name,
			DayDate:      day.date,
			Theme:        day.theme,
			DisplayOrder: i,
			Points:       day.points,
		})
	}
	if bulletin.WeekStart == "" || bulletin.WeekEnd == "" {
		warnings = append(warnings, "Bulletin date range was not detected; enter week start and end dates before saving.")
	}
	return bulletin, warnings, nil
}

func appendLine(existing, line string) string {
	if strings.TrimSpace(existing) == "" {
		return strings.TrimSpace(line)
	}
	if strings.TrimSpace(line) == "" {
		return existing
	}
	return existing + "\n" + strings.TrimSpace(line)
}

func parseDayHeading(line string, bulletin *models.PrayerBulletin) (string, string, bool) {
	m := dayHeadingRe.FindStringSubmatch(line)
	if len(m) != 3 {
		return "", "", false
	}
	dayName := strings.Title(strings.ToLower(m[1]))
	rest := strings.TrimSpace(m[2])
	rest = strings.TrimLeft(rest, " \t,:–—|-")
	return dayName, rest, true
}

func parseDayHeadingDetails(rest, fallbackWeekStart string) (string, string) {
	rest = strings.TrimSpace(rest)
	rest = strings.TrimLeft(rest, " \t,:–—|-")
	if rest == "" {
		return "", ""
	}
	fallbackYear := 0
	if fallbackWeekStart != "" && len(fallbackWeekStart) >= 4 {
		fallbackYear = atoi(fallbackWeekStart[:4])
	}
	dateValue := ""
	remainder := rest
	if m := leadingISODateRe.FindStringSubmatch(rest); len(m) == 3 {
		if parsed, ok := parseSingleDate(m[1], fallbackYear); ok {
			dateValue = parsed
			remainder = m[2]
		}
	} else if m := leadingDayMonthDateRe.FindStringSubmatch(rest); len(m) == 5 {
		if parsed, ok := parseSingleDate(strings.Join(m[1:4], " "), fallbackYear); ok {
			dateValue = parsed
			remainder = m[4]
		}
	} else if m := leadingMonthDayDateRe.FindStringSubmatch(rest); len(m) == 5 {
		if parsed, ok := parseSingleDate(strings.Join(m[1:4], " "), fallbackYear); ok {
			dateValue = parsed
			remainder = m[4]
		}
	} else if m := themePrefixRe.FindStringSubmatch(rest); len(m) == 2 {
		return "", strings.TrimSpace(m[1])
	} else if parsed, ok := parseSingleDate(rest, fallbackYear); ok {
		dateValue = parsed
		remainder = ""
	}
	remainder = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(remainder), ",:–—|-"))
	if m := themePrefixRe.FindStringSubmatch(remainder); len(m) == 2 {
		remainder = strings.TrimSpace(m[1])
	}
	// Strip any leftover date-like text from the theme.
	return dateValue, strings.TrimSpace(remainder)
}
