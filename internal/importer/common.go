package importer

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var monthPattern = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

var (
	weekdayWordRe    = regexp.MustCompile(`(?i)\b(?:monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	ordinalRe        = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)\b`)
	isoRangeRe       = regexp.MustCompile(`(?i)(\d{4})-(\d{1,2})-(\d{1,2})\s*(?:to|until|-)\s*(\d{4})-(\d{1,2})-(\d{1,2})`)
	dayMonthFullRe   = regexp.MustCompile(`(?i)(\d{1,2})\s+(` + monthPattern + `)\s*,?\s*(\d{4})\s*(?:to|until|-)\s*(\d{1,2})\s+(` + monthPattern + `)\s*,?\s*(\d{4})`)
	monthDayFullRe   = regexp.MustCompile(`(?i)(` + monthPattern + `)\s+(\d{1,2})\s*,?\s*(\d{4})\s*(?:to|until|-)\s*(` + monthPattern + `)\s+(\d{1,2})\s*,?\s*(\d{4})`)
	dayRangeMonthRe  = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:to|until|-)\s*(\d{1,2})\s+(` + monthPattern + `)\s*,?\s*(\d{4})`)
	monthDayRangeRe  = regexp.MustCompile(`(?i)(` + monthPattern + `)\s+(\d{1,2})\s*(?:to|until|-)\s*(\d{1,2})\s*,?\s*(\d{4})`)
	dayMonthSingleRe = regexp.MustCompile(`(?i)(\d{1,2})\s+(` + monthPattern + `)\s*,?\s*(\d{4})?`)
	monthDaySingleRe = regexp.MustCompile(`(?i)(` + monthPattern + `)\s+(\d{1,2})\s*,?\s*(\d{4})?`)
	isoSingleRe      = regexp.MustCompile(`(?i)\b(\d{4})-(\d{1,2})-(\d{1,2})\b`)
)

func normalizeDateText(value string) string {
	value = strings.ReplaceAll(value, "–", "-")
	value = strings.ReplaceAll(value, "—", "-")
	value = strings.ReplaceAll(value, "−", "-")
	value = ordinalRe.ReplaceAllString(value, "$1")
	value = strings.Join(strings.Fields(value), " ")
	return value
}

func monthNumber(name string) (time.Month, bool) {
	switch strings.ToLower(strings.TrimSpace(name))[:minInt(len(strings.TrimSpace(name)), 3)] {
	case "jan":
		return time.January, true
	case "feb":
		return time.February, true
	case "mar":
		return time.March, true
	case "apr":
		return time.April, true
	case "may":
		return time.May, true
	case "jun":
		return time.June, true
	case "jul":
		return time.July, true
	case "aug":
		return time.August, true
	case "sep":
		return time.September, true
	case "oct":
		return time.October, true
	case "nov":
		return time.November, true
	case "dec":
		return time.December, true
	default:
		return 0, false
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func formatDate(year int, month time.Month, day int) (string, bool) {
	if year < 1900 || year > 2200 || day < 1 || day > 31 {
		return "", false
	}
	date := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || date.Month() != month || date.Day() != day {
		return "", false
	}
	return date.Format("2006-01-02"), true
}

func atoi(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

// parseDateRange detects common date and date-range forms found in church
// bulletins, announcements and DOCX/TXT headings.
func parseDateRange(text string) (string, string, bool) {
	value := normalizeDateText(text)
	value = weekdayWordRe.ReplaceAllString(value, " ")
	value = strings.Join(strings.Fields(value), " ")

	if m := isoRangeRe.FindStringSubmatch(value); len(m) == 7 {
		start, ok1 := formatDate(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]))
		end, ok2 := formatDate(atoi(m[4]), time.Month(atoi(m[5])), atoi(m[6]))
		if ok1 && ok2 {
			return start, end, true
		}
	}
	if m := dayMonthFullRe.FindStringSubmatch(value); len(m) == 7 {
		month1, _ := monthNumber(m[2])
		month2, _ := monthNumber(m[5])
		start, ok1 := formatDate(atoi(m[3]), month1, atoi(m[1]))
		end, ok2 := formatDate(atoi(m[6]), month2, atoi(m[4]))
		if ok1 && ok2 {
			return start, end, true
		}
	}
	if m := monthDayFullRe.FindStringSubmatch(value); len(m) == 7 {
		month1, _ := monthNumber(m[1])
		month2, _ := monthNumber(m[4])
		start, ok1 := formatDate(atoi(m[3]), month1, atoi(m[2]))
		end, ok2 := formatDate(atoi(m[6]), month2, atoi(m[5]))
		if ok1 && ok2 {
			return start, end, true
		}
	}
	if m := dayRangeMonthRe.FindStringSubmatch(value); len(m) == 5 {
		month, _ := monthNumber(m[3])
		start, ok1 := formatDate(atoi(m[4]), month, atoi(m[1]))
		end, ok2 := formatDate(atoi(m[4]), month, atoi(m[2]))
		if ok1 && ok2 {
			return start, end, true
		}
	}
	if m := monthDayRangeRe.FindStringSubmatch(value); len(m) == 5 {
		month, _ := monthNumber(m[1])
		start, ok1 := formatDate(atoi(m[4]), month, atoi(m[2]))
		end, ok2 := formatDate(atoi(m[4]), month, atoi(m[3]))
		if ok1 && ok2 {
			return start, end, true
		}
	}
	if start, ok := parseSingleDate(value, 0); ok {
		return start, start, true
	}
	return "", "", false
}

func parseSingleDate(text string, fallbackYear int) (string, bool) {
	value := normalizeDateText(text)
	value = weekdayWordRe.ReplaceAllString(value, " ")
	if m := isoSingleRe.FindStringSubmatch(value); len(m) == 4 {
		return formatDate(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]))
	}
	if m := dayMonthSingleRe.FindStringSubmatch(value); len(m) == 4 {
		month, ok := monthNumber(m[2])
		if !ok {
			return "", false
		}
		year := atoi(m[3])
		if m[3] == "" {
			year = fallbackYear
		}
		if year == 0 {
			return "", false
		}
		return formatDate(year, month, atoi(m[1]))
	}
	if m := monthDaySingleRe.FindStringSubmatch(value); len(m) == 4 {
		month, ok := monthNumber(m[1])
		if !ok {
			return "", false
		}
		year := atoi(m[3])
		if m[3] == "" {
			year = fallbackYear
		}
		if year == 0 {
			return "", false
		}
		return formatDate(year, month, atoi(m[2]))
	}
	return "", false
}

func normalizeText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimSpace(text)
}

func linesOf(text string) []string {
	return strings.Split(normalizeText(text), "\n")
}

func cleanLabel(value string, labels ...string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	lower := strings.ToLower(trimmed)
	for _, label := range labels {
		l := strings.ToLower(strings.TrimSpace(label))
		if l == "" || !strings.HasPrefix(lower, l) {
			continue
		}
		if len(trimmed) > len(label) {
			next, _ := utf8.DecodeRuneInString(trimmed[len(label):])
			// Avoid matching "Titles" for "Title"; require a label delimiter.
			if !strings.ContainsRune(":：-–— \t", next) {
				continue
			}
		}
		rest := trimmed[len(label):]
		rest = strings.TrimLeft(rest, " \t:：-–—")
		return strings.TrimSpace(rest), true
	}
	return "", false
}

func weekdayFromDate(dateValue string) (string, bool) {
	parsed, err := time.Parse("2006-01-02", dateValue)
	if err != nil {
		return "", false
	}
	return parsed.Weekday().String(), true
}

func inferDayDate(dayName, weekStart, weekEnd string) string {
	start, err := time.Parse("2006-01-02", weekStart)
	if err != nil {
		return ""
	}
	end := start.AddDate(0, 0, 6)
	if parsedEnd, err := time.Parse("2006-01-02", weekEnd); err == nil {
		end = parsedEnd
	}
	for d := start; !d.After(end) && d.Before(start.AddDate(0, 0, 14)); d = d.AddDate(0, 0, 1) {
		if strings.EqualFold(d.Weekday().String(), strings.TrimSpace(dayName)) {
			return d.Format("2006-01-02")
		}
	}
	return ""
}

var scriptureRefRe = regexp.MustCompile(`(?i)\b(?:[1-3]\s*)?(?:Genesis|Gen\.?|Exodus|Exo\.?|Leviticus|Lev\.?|Numbers|Num\.?|Deuteronomy|Deut\.?|Joshua|Josh\.?|Judges|Judg\.?|Ruth|Samuel|Sam\.?|Kings|Kgs\.?|Chronicles|Chr\.?|Ezra|Nehemiah|Neh\.?|Esther|Esth\.?|Job|Psalms?|Psa\.?|Ps\.?|Proverbs|Prov\.?|Ecclesiastes|Eccl\.?|Song\s+of\s+Solomon|Song|Isaiah|Isa\.?|Jeremiah|Jer\.?|Lamentations|Lam\.?|Ezekiel|Ezek\.?|Daniel|Dan\.?|Hosea|Hos\.?|Joel|Amos|Obadiah|Obad\.?|Jonah|Micah|Mic\.?|Nahum|Nah\.?|Habakkuk|Hab\.?|Zephaniah|Zeph\.?|Haggai|Hag\.?|Zechariah|Zech\.?|Malachi|Mal\.?|Matthew|Matt\.?|Mark|Luke|John|Acts|Romans|Rom\.?|Corinthians|Cor\.?|Galatians|Gal\.?|Ephesians|Eph\.?|Philippians|Phil\.?|Colossians|Col\.?|Thessalonians|Thess\.?|Timothy|Tim\.?|Titus|Philemon|Philem\.?|Hebrews|Heb\.?|James|Jas\.?|Peter|Pet\.?|Jude|Revelation|Rev\.?)\s+\d+(?::\d+(?:[-–—]\d+)?(?:[;,]\s*\d+(?:[-–—]\d+)?)*)?`)

// splitInlineScripture extracts a scripture reference (and optional passage)
// from a prayer point. It recognises parenthetical references and trailing
// reference/passage forms, leaving the prayer wording otherwise unchanged.
func splitInlineScripture(text string) (prayerText, ref, passage string) {
	prayerText = strings.TrimSpace(text)
	matches := scriptureRefRe.FindAllStringIndex(prayerText, -1)
	if len(matches) == 0 {
		return prayerText, "", ""
	}
	// Prefer a reference at the end of the line or enclosed in parentheses.
	for _, match := range matches {
		start, end := match[0], match[1]
		before := strings.TrimRight(prayerText[:start], " \t")
		after := strings.TrimSpace(prayerText[end:])
		if strings.HasSuffix(before, "(") && strings.HasPrefix(after, ")") {
			ref = strings.TrimSpace(prayerText[start:end])
			prayerText = strings.TrimSpace(before[:len(before)-1] + after[1:])
			return prayerText, ref, ""
		}
		sep := ""
		switch {
		case strings.HasSuffix(before, "—"):
			sep = "—"
		case strings.HasSuffix(before, "–"):
			sep = "–"
		case strings.HasSuffix(before, "-"):
			sep = "-"
		}
		if sep != "" {
			ref = strings.TrimSpace(prayerText[start:end])
			passage = strings.TrimSpace(strings.TrimLeft(after, "—–-: |"))
			prayerText = strings.TrimSpace(strings.TrimSuffix(before, sep))
			return prayerText, ref, passage
		}
		if after == "" && len(before) > 0 {
			// Trailing "Psa. 118:23" after a separator or whitespace.
			ref = strings.TrimSpace(prayerText[start:end])
			prayerText = strings.TrimSpace(strings.TrimRight(before, "—–-: |"))
			return prayerText, ref, ""
		}
	}
	return prayerText, "", ""
}

func parseScriptureParagraph(text string) (ref, passage string, ok bool) {
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	for _, label := range []string{"scripture reference:", "scripture ref:", "scripture reading:", "scripture passage:", "scripture:", "text:", "reading:", "ref:"} {
		if strings.HasPrefix(lower, label) {
			trimmed = strings.TrimSpace(trimmed[len(label):])
			lower = strings.ToLower(trimmed)
			break
		}
	}
	loc := scriptureRefRe.FindStringIndex(trimmed)
	if loc == nil || loc[0] != 0 {
		return "", "", false
	}
	ref = strings.TrimSpace(trimmed[loc[0]:loc[1]])
	passage = strings.TrimSpace(trimmed[loc[1]:])
	passage = strings.TrimSpace(strings.TrimLeft(passage, "—–-: |"))
	return ref, passage, true
}

func isScriptureParagraph(text string) bool {
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	for _, label := range []string{"scripture reference:", "scripture ref:", "scripture reading:", "scripture passage:", "scripture:", "text:", "reading:", "ref:"} {
		if strings.HasPrefix(lower, label) {
			return true
		}
	}
	loc := scriptureRefRe.FindStringIndex(trimmed)
	return loc != nil && loc[0] == 0
}
