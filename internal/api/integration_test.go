package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/auth"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/config"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/database"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/store"
	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/migrations"
)

type testClient struct {
	t      *testing.T
	base   string
	client *http.Client
	csrf   string
}

func newTestClient(t *testing.T, base string) *testClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	return &testClient{t: t, base: base, client: &http.Client{Jar: jar, Timeout: 15 * time.Second}}
}

func (c *testClient) do(method, path string, body any) (*http.Response, []byte) {
	c.t.Helper()
	var reader io.Reader
	contentType := ""
	switch value := body.(type) {
	case nil:
	case *multipartPayload:
		reader = bytes.NewReader(value.body)
		contentType = value.contentType
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			c.t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(raw)
		contentType = "application/json"
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read response: %v", err)
	}
	return resp, raw
}

func (c *testClient) login(email, password string) {
	c.t.Helper()
	resp, raw := c.do(http.MethodPost, "/api/v1/admin/login", map[string]string{"email": email, "password": password})
	if resp.StatusCode != http.StatusOK {
		c.t.Fatalf("login %s: status %d body %s", email, resp.StatusCode, raw)
	}
	var payload struct {
		User      models.AdminUser `json:"user"`
		CSRFToken string           `json:"csrf_token"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		c.t.Fatalf("decode login: %v", err)
	}
	if payload.CSRFToken == "" {
		c.t.Fatal("login did not return a csrf token")
	}
	c.csrf = payload.CSRFToken
}

type multipartPayload struct {
	body        []byte
	contentType string
}

func makeUpload(t *testing.T, filename string, content []byte, alt string) *multipartPayload {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("alt_text", alt); err != nil {
		t.Fatalf("write alt field: %v", err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &multipartPayload{body: buf.Bytes(), contentType: writer.FormDataContentType()}
}

func TestServerIntegrationAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st := store.New(db)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve root: %v", err)
	}
	cfg := config.Config{
		Addr:              ":0",
		DatabaseURL:       databaseURL,
		AppEnv:            "test",
		WebDir:            filepath.Join(root, "web"),
		AdminDir:          filepath.Join(root, "admin"),
		UploadDir:         t.TempDir(),
		SessionTTL:        time.Hour,
		MaxUploadBytes:    2 << 20,
		ReadHeaderTimeout: 5 * time.Second,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := httptest.NewServer(NewServer(cfg, st, logger).Handler())
	defer server.Close()

	public := newTestClient(t, server.URL)

	// 1. Public site seed and aggregate shape.
	resp, raw := public.do(http.MethodGet, "/api/v1/site", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /site: %d %s", resp.StatusCode, raw)
	}
	var site models.SiteData
	if err := json.Unmarshal(raw, &site); err != nil {
		t.Fatalf("decode site: %v", err)
	}
	if site.Church.ChurchName != "Living Faith Church Otukpo" || !strings.Contains(site.Church.Address, "St. Anne") {
		t.Fatalf("unexpected church identity: %+v", site.Church)
	}
	if len(site.ServiceUnits) != 13 || len(site.Programmes) != 12 || len(site.Announcements) != 9 || len(site.Hymns) != 1 {
		t.Fatalf("unexpected seed counts: units=%d programmes=%d announcements=%d hymns=%d",
			len(site.ServiceUnits), len(site.Programmes), len(site.Announcements), len(site.Hymns))
	}
	if site.PrayerBulletin == nil || len(site.PrayerBulletin.Days) != 6 || len(site.PrayerBulletin.Days[0].Points) != 5 {
		t.Fatalf("unexpected prayer bulletin seed: %+v", site.PrayerBulletin)
	}

	// 2. Public form validation and submissions.
	resp, raw = public.do(http.MethodPost, "/api/v1/prayer-requests", map[string]string{})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "validation_error") {
		t.Fatalf("empty prayer request should fail validation: %d %s", resp.StatusCode, raw)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	resp, raw = public.do(http.MethodPost, "/api/v1/prayer-requests", map[string]string{
		"name": "Integration Test", "message": "Please pray for the integration test " + suffix,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create prayer request: %d %s", resp.StatusCode, raw)
	}
	var prayerCreated struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &prayerCreated); err != nil || prayerCreated.ID == "" {
		t.Fatalf("decode created submission: %v %s", err, raw)
	}
	resp, raw = public.do(http.MethodPost, "/api/v1/testimonies", map[string]string{
		"name": "Integration Test", "message": "A testimony " + suffix,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create testimony: %d %s", resp.StatusCode, raw)
	}
	var testimonyCreated struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &testimonyCreated)
	unitID := site.ServiceUnits[0].ID
	resp, raw = public.do(http.MethodPost, "/api/v1/service-unit-interests", map[string]string{
		"name": "Integration Test", "phone": "+234 801 234 5678", "unit_id": unitID,
		"unit_name": site.ServiceUnits[0].Name, "message": "I would like to join.",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create unit interest: %d %s", resp.StatusCode, raw)
	}
	var unitInterest struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &unitInterest)
	resp, raw = public.do(http.MethodPost, "/api/v1/fellowship-interests", map[string]string{"area": "GRA Otukpo"})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create fellowship interest: %d %s", resp.StatusCode, raw)
	}
	var fellowship struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &fellowship)

	// Cleanup submissions at the end.
	t.Cleanup(func() {
		for _, id := range []string{prayerCreated.ID, testimonyCreated.ID, unitInterest.ID, fellowship.ID} {
			if id != "" {
				_, _ = db.Exec(`delete from public.submissions where id = $1::uuid`, id)
			}
		}
	})

	// 3. Create test administrators directly, then exercise auth/session/CSRF.
	adminEmail := "integration-admin-" + suffix + "@example.org"
	editorEmail := "integration-editor-" + suffix + "@example.org"
	password := "IntegrationPass123!"
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	adminUser := &models.AdminUser{Email: adminEmail, Name: "Integration Admin", Role: "admin", IsActive: true}
	if err := st.CreateAdminUser(ctx, adminUser, hash); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	editorUser := &models.AdminUser{Email: editorEmail, Name: "Integration Editor", Role: "editor", IsActive: true}
	if err := st.CreateAdminUser(ctx, editorUser, hash); err != nil {
		t.Fatalf("create editor: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`delete from public.admin_users where id = any($1::uuid[])`, "{"+adminUser.ID+","+editorUser.ID+"}")
	})

	anon := newTestClient(t, server.URL)
	resp, _ = anon.do(http.MethodGet, "/api/v1/admin/submissions", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated admin endpoint should be 401, got %d", resp.StatusCode)
	}
	wrongPassword := newTestClient(t, server.URL)
	resp, _ = wrongPassword.do(http.MethodPost, "/api/v1/admin/login", map[string]string{"email": adminEmail, "password": "wrong-password"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password should be 401, got %d", resp.StatusCode)
	}

	admin := newTestClient(t, server.URL)
	admin.login(adminEmail, password)
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/me", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), adminEmail) {
		t.Fatalf("admin me: %d %s", resp.StatusCode, raw)
	}

	// CSRF is required for cookie-authenticated mutations.
	noCSRF := newTestClient(t, server.URL)
	noCSRF.client = admin.client
	noCSRF.csrf = ""
	resp, raw = noCSRF.do(http.MethodPut, "/api/v1/admin/church", map[string]any{"church_name": "Blocked"})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "csrf_failed") {
		t.Fatalf("mutation without CSRF should be 403, got %d %s", resp.StatusCode, raw)
	}

	// Editor role can manage content but cannot change settings or users.
	editor := newTestClient(t, server.URL)
	editor.login(editorEmail, password)
	resp, _ = editor.do(http.MethodPut, "/api/v1/admin/church", map[string]any{"church_name": "Blocked"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor church update should be 403, got %d", resp.StatusCode)
	}
	resp, _ = editor.do(http.MethodGet, "/api/v1/admin/users", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor users list should be 403, got %d", resp.StatusCode)
	}

	// 4. Church settings update.
	resp, raw = admin.do(http.MethodPut, "/api/v1/admin/church", map[string]any{
		"church_name": site.Church.ChurchName, "alias": site.Church.Alias, "tagline": site.Church.Tagline,
		"address": site.Church.Address, "phone": site.Church.Phone, "email": site.Church.Email,
		"giving_info": site.Church.GivingInfo, "map_url": site.Church.MapURL,
		"facebook_url": site.Church.FacebookURL, "youtube_url": site.Church.YouTubeURL,
		"instagram_url": site.Church.InstagramURL, "x_url": site.Church.XURL,
		"domi_radio_url": site.Church.DomiRadioURL, "domi_radio_app_url": site.Church.DomiRadioAppURL,
		"domi_radio_play_url": site.Church.DomiRadioPlayURL, "office_hours": "Office hours " + suffix,
		"programme_note": site.Church.ProgrammeNote,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Office hours "+suffix) {
		t.Fatalf("update church: %d %s", resp.StatusCode, raw)
	}

	// 5. Programme CRUD.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/programmes", map[string]any{
		"day_of_week": 1, "start_time": "05:30", "title": "Integration Prayer " + suffix,
		"display_order": 9, "is_published": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create programme: %d %s", resp.StatusCode, raw)
	}
	var programme models.Programme
	_ = json.Unmarshal(raw, &programme)
	resp, raw = admin.do(http.MethodPut, "/api/v1/admin/programmes/"+programme.ID, map[string]any{
		"day_of_week": 1, "start_time": "05:30", "title": "Integration Prayer Updated " + suffix,
		"display_order": 9, "is_published": true,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Updated") {
		t.Fatalf("update programme: %d %s", resp.StatusCode, raw)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/programmes/"+programme.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete programme: %d", resp.StatusCode)
	}

	// 6. Service unit CRUD + validation.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/service-units", map[string]any{
		"name": "Integration Unit " + suffix, "slug": "integration-unit-" + suffix, "category": "teach",
		"icon": "★", "tagline": "Test unit", "description": "Integration test unit.",
		"responsibilities": []string{"Test the site"}, "leadership": []map[string]string{{"role": "Unit Head", "name": "Test Leader"}},
		"members": []string{"Member One"}, "membership_requirements": []string{"Be faithful"},
		"how_to_join": []string{"Send interest"}, "display_order": 99, "is_published": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create unit: %d %s", resp.StatusCode, raw)
	}
	var unit models.ServiceUnit
	_ = json.Unmarshal(raw, &unit)
	resp, _ = admin.do(http.MethodPut, "/api/v1/admin/service-units/"+unit.ID, map[string]any{
		"name": unit.Name, "slug": unit.Slug, "category": "invalid", "description": "nope",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid unit category should be 400, got %d", resp.StatusCode)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/service-units/"+unit.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete unit: %d", resp.StatusCode)
	}

	// 7. Announcement CRUD.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/announcements", map[string]any{
		"label": "Test", "title": "Integration <em>Announcement</em>", "body": "Test body",
		"slide_type": "content", "bg_variant": 3, "items": [][]string{{"10:00 AM", "Test item"}},
		"display_order": 99, "is_published": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create announcement: %d %s", resp.StatusCode, raw)
	}
	var announcement models.Announcement
	_ = json.Unmarshal(raw, &announcement)
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/announcements/"+announcement.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete announcement: %d", resp.StatusCode)
	}

	// 8. Prayer bulletin CRUD with nested days/points.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/prayer-bulletins", map[string]any{
		"title": "Integration Prayer Bulletin " + suffix, "week_start": "2027-01-04", "week_end": "2027-01-09",
		"guidelines": "Test guidelines", "is_published": true,
		"days": []map[string]any{{
			"day_name": "Monday", "day_date": "2027-01-04", "theme": "Test theme", "display_order": 0,
			"points": []map[string]any{{"prayer_text": "Test prayer", "scripture_ref": "John 3:16", "scripture_text": "For God so loved the world", "display_order": 0}},
		}},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create prayer bulletin: %d %s", resp.StatusCode, raw)
	}
	var bulletin models.PrayerBulletin
	_ = json.Unmarshal(raw, &bulletin)
	if len(bulletin.Days) != 1 || len(bulletin.Days[0].Points) != 1 {
		t.Fatalf("prayer bulletin nested save failed: %+v", bulletin)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/prayer-bulletins/"+bulletin.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete prayer bulletin: %d", resp.StatusCode)
	}

	// 9. Hymn CRUD.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/hymns", map[string]any{
		"number": 777, "title": "Integration Hymn " + suffix, "author": "Test",
		"verses": []string{"First verse\nsecond line", "Second verse"}, "refrain": "Refrain",
		"display_order": 99, "is_published": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create hymn: %d %s", resp.StatusCode, raw)
	}
	var hymn models.Hymn
	_ = json.Unmarshal(raw, &hymn)
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/hymns/"+hymn.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete hymn: %d", resp.StatusCode)
	}

	// 10. Event CRUD.
	start := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/events", map[string]any{
		"title": "Integration Event " + suffix, "description": "Test event",
		"starts_at": start.Format(time.RFC3339), "location": "Church auditorium", "is_published": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create event: %d %s", resp.StatusCode, raw)
	}
	var event models.Event
	_ = json.Unmarshal(raw, &event)
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/events/"+event.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete event: %d", resp.StatusCode)
	}

	// 11. Submissions review + role-protected delete.
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/submissions?status=new", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), prayerCreated.ID) {
		t.Fatalf("list submissions: %d %s", resp.StatusCode, raw)
	}
	resp, raw = admin.do(http.MethodPut, "/api/v1/admin/submissions/"+prayerCreated.ID, map[string]any{
		"status": "reviewed", "admin_notes": "Prayed with the team",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "reviewed") {
		t.Fatalf("review submission: %d %s", resp.StatusCode, raw)
	}
	resp, _ = editor.do(http.MethodDelete, "/api/v1/admin/submissions/"+testimonyCreated.ID, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor delete submission should be 403, got %d", resp.StatusCode)
	}

	// 12. Media upload, public serve, alt update, delete.
	png := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, bytes.Repeat([]byte{0}, 64)...)
	upload := makeUpload(t, "integration.png", png, "Integration image")
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/media", upload)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload media: %d %s", resp.StatusCode, raw)
	}
	var asset models.MediaAsset
	_ = json.Unmarshal(raw, &asset)
	if asset.URLPath == "" || !strings.HasPrefix(asset.URLPath, "/media/") {
		t.Fatalf("media asset url missing: %+v", asset)
	}
	mediaResp, err := http.Get(server.URL + asset.URLPath)
	if err != nil || mediaResp.StatusCode != http.StatusOK || mediaResp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("serve media: %v %+v", err, mediaResp)
	}
	mediaResp.Body.Close()
	resp, raw = admin.do(http.MethodPatch, "/api/v1/admin/media/"+asset.ID, map[string]string{"alt_text": "Updated alt"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Updated alt") {
		t.Fatalf("update media alt: %d %s", resp.StatusCode, raw)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/media/"+asset.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete media: %d", resp.StatusCode)
	}
	afterDelete, err := http.Get(server.URL + asset.URLPath)
	if err != nil {
		t.Fatalf("check deleted media: %v", err)
	}
	afterDelete.Body.Close()
	if afterDelete.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted media should return 404, got %d", afterDelete.StatusCode)
	}

	// 13. Administrator management.
	newUserEmail := "integration-created-" + suffix + "@example.org"
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/users", map[string]any{
		"email": newUserEmail, "name": "Created User", "role": "editor", "password": "CreatedPass123!", "is_active": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.StatusCode, raw)
	}
	var createdUser models.AdminUser
	_ = json.Unmarshal(raw, &createdUser)
	resp, raw = admin.do(http.MethodPut, "/api/v1/admin/users/"+createdUser.ID, map[string]any{
		"email": newUserEmail, "name": "Created User Updated", "role": "editor", "is_active": true,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "Updated") {
		t.Fatalf("update user: %d %s", resp.StatusCode, raw)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/users/"+createdUser.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete user: %d", resp.StatusCode)
	}

	// 14. Logout invalidates the session cookie.
	resp, _ = admin.do(http.MethodPost, "/api/v1/admin/logout", nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	resp, _ = admin.do(http.MethodGet, "/api/v1/admin/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("me after logout should be 401, got %d", resp.StatusCode)
	}
}

var _ = sql.ErrNoRows
