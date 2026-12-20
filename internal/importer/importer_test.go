package importer

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"
)

func makeDOCX(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	file, err := writer.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create document.xml: %v", err)
	}
	xmlDoc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `</w:body></w:document>`
	if _, err := file.Write([]byte(xmlDoc)); err != nil {
		t.Fatalf("write document.xml: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close docx: %v", err)
	}
	return buf.Bytes()
}

func TestExtractTextTXTAndDOCX(t *testing.T) {
	txt := []byte("\xEF\xBB\xBFLine one\r\nLine two\r\n")
	text, err := ExtractText("note.txt", txt)
	if err != nil {
		t.Fatalf("extract txt: %v", err)
	}
	if text != "Line one\nLine two" {
		t.Fatalf("txt text = %q", text)
	}

	docx := makeDOCX(t, `<w:p><w:r><w:t>First paragraph</w:t></w:r></w:p><w:p><w:r><w:t>Second</w:t><w:br/><w:t>line</w:t></w:r></w:p>`)
	text, err = ExtractText("bulletin.docx", docx)
	if err != nil {
		t.Fatalf("extract docx: %v", err)
	}
	if !strings.Contains(text, "First paragraph") || !strings.Contains(text, "Second\nline") {
		t.Fatalf("unexpected docx text: %q", text)
	}

	if _, err := ExtractText("file.pdf", []byte("x")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected unsupported, got %v", err)
	}
	if _, err := ExtractText("file.docx", []byte("not a zip")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("expected corrupt docx, got %v", err)
	}
	if _, err := ExtractText("file.txt", nil); !errors.Is(err, ErrEmpty) {
		t.Fatalf("expected empty, got %v", err)
	}
}

func TestParsePrayerBulletin(t *testing.T) {
	text := `Title: Covenant Hour of Prayers
Date: Monday 14th – Saturday 19th December 2026
Guidelines: Pray with faith and expectation.

MONDAY 14TH DECEMBER 2026 — Thanksgiving and new births
1. Father, thank You for gathering us together. (Psa. 118:23)
This is the Lord's doing; it is marvellous in our eyes.
2. Father, thank You for Your Word. — Isa. 55:11
So shall my word be that goeth forth out of my mouth.

TUESDAY 15TH DECEMBER 2026 — Far Above encounters
1. Father, thank You for making it answer to its name.
Scripture Reference: Eph. 2:6
And hath raised us up together in heavenly places.

WEDNESDAY 16TH DECEMBER 2026 — Peace and answered prayer
1. Father, thank You for instant answers to prayer. (Psa. 65:2)
`
	bulletin, warnings, err := ParsePrayerBulletin(text)
	if err != nil {
		t.Fatalf("parse prayer: %v (warnings %v)", err, warnings)
	}
	if bulletin.IsPublished {
		t.Fatal("imported prayer bulletin must be a draft")
	}
	if bulletin.Title != "Covenant Hour of Prayers" {
		t.Fatalf("title = %q", bulletin.Title)
	}
	if bulletin.WeekStart != "2026-12-14" || bulletin.WeekEnd != "2026-12-19" {
		t.Fatalf("week = %s..%s", bulletin.WeekStart, bulletin.WeekEnd)
	}
	if len(bulletin.Days) != 3 {
		t.Fatalf("days = %d, want 3", len(bulletin.Days))
	}
	if bulletin.Days[0].DayName != "Monday" || bulletin.Days[0].DayDate != "2026-12-14" || bulletin.Days[0].Theme != "Thanksgiving and new births" {
		t.Fatalf("day 0 = %+v", bulletin.Days[0])
	}
	if len(bulletin.Days[0].Points) != 2 {
		t.Fatalf("day 0 points = %d: %+v", len(bulletin.Days[0].Points), bulletin.Days[0].Points)
	}
	if bulletin.Days[0].Points[0].ScriptureRef != "Psa. 118:23" || !strings.Contains(bulletin.Days[0].Points[0].ScriptureText, "marvellous") {
		t.Fatalf("point 0 scripture = %+v", bulletin.Days[0].Points[0])
	}
	if bulletin.Days[0].Points[1].ScriptureRef != "Isa. 55:11" || !strings.Contains(bulletin.Days[0].Points[1].ScriptureText, "So shall") {
		t.Fatalf("point 1 scripture = %+v", bulletin.Days[0].Points[1])
	}
	if bulletin.Days[1].Points[0].ScriptureRef != "Eph. 2:6" || !strings.Contains(bulletin.Days[1].Points[0].ScriptureText, "heavenly places") {
		t.Fatalf("day 1 scripture = %+v", bulletin.Days[1].Points[0])
	}
	if bulletin.Days[1].DayDate != "2026-12-15" || bulletin.Days[2].DayDate != "2026-12-16" {
		t.Fatalf("inferred dates = %q %q", bulletin.Days[1].DayDate, bulletin.Days[2].DayDate)
	}
}

func TestParsePrayerBulletinInferredWeekAndNoDaysError(t *testing.T) {
	bulletin, _, err := ParsePrayerBulletin("MONDAY\nTheme: Test\n1. Father, thank You. (John 3:16)")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if bulletin.Days[0].Theme != "Test" || len(bulletin.Days[0].Points) != 1 {
		t.Fatalf("unexpected bulletin: %+v", bulletin)
	}
	if _, _, err := ParsePrayerBulletin("Just some text without any day headings."); !errors.Is(err, ErrParse) {
		t.Fatalf("expected ErrParse, got %v", err)
	}
}

func TestParseHymnWithMetadataAndSections(t *testing.T) {
	text := `Title: Amazing Grace
Hymn Number: 42
Author: John Newton
Group: Sunday’s hymn

Verse 1
Amazing grace! how sweet the sound
That saved a wretch like me!

Refrain
I once was lost, but now am found,
Was blind, but now I see.

Verse 2
’Twas grace that taught my heart to fear
And grace my fears relieved.`
	hymn, warnings, err := ParseHymn(text)
	if err != nil {
		t.Fatalf("parse hymn: %v (warnings %v)", err, warnings)
	}
	if hymn.IsPublished {
		t.Fatal("imported hymn must be a draft")
	}
	if hymn.Title != "Amazing Grace" || hymn.Number != 42 || hymn.Author != "John Newton" || hymn.GroupLabel != "Sunday’s hymn" {
		t.Fatalf("unexpected metadata: %+v", hymn)
	}
	if len(hymn.Verses) != 2 || !strings.Contains(hymn.Verses[0], "how sweet the sound") || !strings.Contains(hymn.Verses[1], "taught my heart") {
		t.Fatalf("unexpected verses: %+v", hymn.Verses)
	}
	if !strings.Contains(hymn.Refrain, "once was lost") {
		t.Fatalf("unexpected refrain: %q", hymn.Refrain)
	}
}

func TestParseHymnSuppliedDocxStructure(t *testing.T) {
	docx := makeDOCX(t, `<w:p><w:r><w:t>I AM SO GLAD THAT OUR FATHER IN HEAVEN</w:t></w:r></w:p>
<w:p><w:r><w:t>Verse 1</w:t></w:r></w:p>
<w:p><w:r><w:t>I am so glad that our Father in heaven,</w:t></w:r></w:p>
<w:p><w:r><w:t>Tells of His love in the Book He has given;</w:t></w:r></w:p>
<w:p><w:r><w:t>Refrain</w:t></w:r></w:p>
<w:p><w:r><w:t>I am so glad that Jesus loves me,</w:t></w:r></w:p>
<w:p><w:r><w:t>Verse 2</w:t></w:r></w:p>
<w:p><w:r><w:t>Though I forget Him and wander away,</w:t></w:r></w:p>`)
	doc, err := ParseDocument(KindHymn, "hymn.docx", docx)
	if err != nil {
		t.Fatalf("parse docx: %v", err)
	}
	if doc.Hymn == nil || len(doc.Hymn.Verses) != 2 || !strings.Contains(doc.Hymn.Refrain, "Jesus loves me") {
		t.Fatalf("unexpected hymn: %+v", doc.Hymn)
	}
	if doc.Hymn.Title != "I AM SO GLAD THAT OUR FATHER IN HEAVEN" || doc.Hymn.IsPublished {
		t.Fatalf("unexpected title/published: %+v", doc.Hymn)
	}
}

func TestParseAnnouncement(t *testing.T) {
	text := `Title: Youth Convention
Date: Sunday, 21 December 2026
Category: Youth
Subtitle: All youth are invited

Join us for a special youth convention.
Bring a friend and come expectant.

- 9:00 AM — Praise and worship
- 10:00 AM — The Word
`
	announcement, warnings, err := ParseAnnouncement(text)
	if err != nil {
		t.Fatalf("parse announcement: %v (warnings %v)", err, warnings)
	}
	if announcement.IsPublished {
		t.Fatal("imported announcement must be a draft")
	}
	if announcement.Title != "Youth Convention" || announcement.Label != "Youth" || !strings.Contains(announcement.Subtitle, "21 December 2026") {
		t.Fatalf("unexpected metadata: %+v", announcement)
	}
	if !strings.Contains(announcement.Body, "special youth convention") || len(announcement.Items) != 2 {
		t.Fatalf("unexpected body/items: %q %+v", announcement.Body, announcement.Items)
	}
}

func TestParseDocumentKindsAndErrors(t *testing.T) {
	text := []byte("Title: Test\nBody")
	doc, err := ParseDocument(KindAnnouncement, "notice.txt", text)
	if err != nil || doc.Announcement == nil {
		t.Fatalf("parse announcement txt: %v", err)
	}
	if _, err := ParseDocument("unknown", "notice.txt", text); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected unsupported, got %v", err)
	}
	if _, err := ParseDocument(KindHymn, "empty.txt", []byte("   ")); !errors.Is(err, ErrEmpty) {
		t.Fatalf("expected empty, got %v", err)
	}
}

func TestParsePrayerBulletinUnnumberedPointsAndScriptureBlocks(t *testing.T) {
	text := `Title: Prayer Guide
Date: 3rd - 8th February 2027

Monday 3rd February 2027
Theme: Faith
Father, thank You for Your faithfulness.
Psa. 36:5
Thy mercy, O Lord, is in the heavens.

Father, thank You for answered prayer.
1 John 5:14
And this is the confidence that we have in him.

Tuesday 4th February 2027
Father, thank You for Your presence.
`
	bulletin, warnings, err := ParsePrayerBulletin(text)
	if err != nil {
		t.Fatalf("parse unnumbered: %v (warnings %v)", err, warnings)
	}
	if len(bulletin.Days) != 2 {
		t.Fatalf("days = %d, want 2", len(bulletin.Days))
	}
	monday := bulletin.Days[0]
	if monday.Theme != "Faith" || len(monday.Points) != 2 {
		t.Fatalf("monday = %+v", monday)
	}
	if monday.Points[0].ScriptureRef != "Psa. 36:5" || !strings.Contains(monday.Points[0].ScriptureText, "Thy mercy") {
		t.Fatalf("monday point 0 = %+v", monday.Points[0])
	}
	if monday.Points[1].ScriptureRef != "1 John 5:14" || !strings.Contains(monday.Points[1].ScriptureText, "confidence") {
		t.Fatalf("monday point 1 = %+v", monday.Points[1])
	}
	if bulletin.Days[1].DayDate != "2027-02-04" {
		t.Fatalf("tuesday date = %q", bulletin.Days[1].DayDate)
	}
}

func TestParseHymnParagraphStyleAndTXTEncoding(t *testing.T) {
	text := `Hymn 12 - O Come, All Ye Faithful
Author: John Francis Wade
Group: Christmas

O come, all ye faithful,
Joyful and triumphant,

O come ye, O come ye to Bethlehem;

Sing, choirs of angels,
Sing in exultation,
`
	parsed, warnings, err := ParseHymn(text)
	if err != nil {
		t.Fatalf("parse paragraph hymn: %v (warnings %v)", err, warnings)
	}
	if parsed.Number != 12 || parsed.Title != "O Come, All Ye Faithful" || parsed.Author != "John Francis Wade" {
		t.Fatalf("unexpected metadata: %+v", parsed)
	}
	if len(parsed.Verses) != 3 || !strings.Contains(parsed.Verses[0], "Joyful and triumphant") || !strings.Contains(parsed.Verses[1], "O come ye") || !strings.Contains(parsed.Verses[2], "choirs of angels") {
		t.Fatalf("unexpected paragraphs: %+v", parsed.Verses)
	}

	// UTF-16LE with BOM is accepted.
	utf16le := []byte{0xFF, 0xFE}
	for _, r := range "Title: Test\nBody line" {
		utf16le = append(utf16le, byte(r), byte(r>>8))
	}
	extracted, err := ExtractText("utf16.txt", utf16le)
	if err != nil || !strings.Contains(extracted, "Body line") {
		t.Fatalf("UTF-16 extraction failed: %q %v", extracted, err)
	}
}
