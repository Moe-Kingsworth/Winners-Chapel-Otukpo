package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

func TestValidationHelpers(t *testing.T) {
	if !validEmail("admin@example.org") || validEmail("not-an-email") || validEmail("a@b") {
		t.Fatal("email validation incorrect")
	}
	if !validUUID("11111111-1111-4111-8111-111111111111") || validUUID("not-a-uuid") {
		t.Fatal("uuid validation incorrect")
	}
	if !validPhone("+234 801 234 5678") || validPhone("abc") {
		t.Fatal("phone validation incorrect")
	}
	if got := stripHTMLTags("<em>Living Faith</em> Otukpo"); got != "Living Faith Otukpo" {
		t.Fatalf("stripHTMLTags = %q", got)
	}
	if !validSlug("technical-unit-media") || validSlug("Bad Slug") {
		t.Fatal("slug validation incorrect")
	}
	if !validateHTTPSURL("/media/a.png") || !validateHTTPSURL("https://example.org/a") || validateHTTPSURL("javascript:alert(1)") {
		t.Fatal("url validation incorrect")
	}
}

func TestDecodeJSONRejectsUnknownAndMalformed(t *testing.T) {
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"Ada","unknown":1}`))
	req.Header.Set("Content-Type", "application/json")
	var dst struct {
		Name string `json:"name"`
	}
	if apiErr := decodeJSON(httptest.NewRecorder(), req, &dst, 1024); apiErr == nil {
		t.Fatal("unknown JSON field should be rejected")
	}
	req2 := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":`))
	if apiErr := decodeJSON(httptest.NewRecorder(), req2, &dst, 1024); apiErr == nil {
		t.Fatal("malformed JSON should be rejected")
	}
}

func TestContentValidation(t *testing.T) {
	p := models.Programme{DayOfWeek: 0, StartTime: "07:00", Title: "First Service"}
	if fields := validateProgramme(&p); len(fields) != 0 {
		t.Fatalf("valid programme rejected: %v", fields)
	}
	p.DayOfWeek = 8
	if fields := validateProgramme(&p); fields["day_of_week"] == "" {
		t.Fatal("invalid day should be rejected")
	}

	a := models.Announcement{Title: "Welcome <em>home</em>", BGVariant: 2, SlideType: "content", Items: [][]string{{"07:00 AM", "First Service"}}}
	if fields := validateAnnouncement(&a); len(fields) != 0 {
		t.Fatalf("valid announcement rejected: %v", fields)
	}
	a.BGVariant = 9
	if fields := validateAnnouncement(&a); fields["bg_variant"] == "" {
		t.Fatal("invalid background variant should be rejected")
	}

	h := models.Hymn{Number: 1, Title: "A Hymn", Verses: []string{"Verse one"}}
	if fields := validateHymn(&h); len(fields) != 0 {
		t.Fatalf("valid hymn rejected: %v", fields)
	}
	h.Verses = nil
	if fields := validateHymn(&h); fields["verses"] == "" {
		t.Fatal("hymn without verses should be rejected")
	}

	u := models.ServiceUnit{Name: "Ushering Unit", Category: "welcome", Description: "Welcome team", Responsibilities: []string{"Welcome guests"}}
	if fields := validateServiceUnit(&u); len(fields) != 0 {
		t.Fatalf("valid service unit rejected: %v (slug %q)", fields, u.Slug)
	}
	u.Category = "unknown"
	if fields := validateServiceUnit(&u); fields["category"] == "" {
		t.Fatal("invalid category should be rejected")
	}
}
