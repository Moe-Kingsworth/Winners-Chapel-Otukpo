package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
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

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func makeImportUpload(t *testing.T, filename string, content []byte, kind string) *multipartPayload {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("kind", kind); err != nil {
		t.Fatalf("write kind: %v", err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create file part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &multipartPayload{body: buf.Bytes(), contentType: writer.FormDataContentType()}
}

func buildTestDOCX(t *testing.T, paragraphs ...string) []byte {
	t.Helper()
	var body strings.Builder
	for _, paragraph := range paragraphs {
		body.WriteString("<w:p><w:r><w:t>")
		body.WriteString(xmlEscape(paragraph))
		body.WriteString("</w:t></w:r></w:p>")
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() + `</w:body></w:document>`
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	file, err := writer.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create docx entry: %v", err)
	}
	if _, err := file.Write([]byte(doc)); err != nil {
		t.Fatalf("write docx entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close docx: %v", err)
	}
	return buf.Bytes()
}

func xmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\n", "</w:t><w:br/><w:t>")
	return replacer.Replace(value)
}

func TestImportArchiveDashboardAndRLSFeatures(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st := store.New(db)
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	cfg := config.Config{
		Addr: ":0", DatabaseURL: databaseURL, AppEnv: "test",
		WebDir: filepath.Join(root, "web"), AdminDir: filepath.Join(root, "admin"),
		UploadDir: t.TempDir(), SessionTTL: time.Hour, MaxUploadBytes: 2 << 20,
		MaxImportBytes: 4096, ReadHeaderTimeout: 5 * time.Second,
	}
	logger := discardLogger()
	server := httptest.NewServer(NewServer(cfg, st, logger).Handler())
	defer server.Close()

	// Verify migrations and seed Service Units are present.
	var migrationCount, unitCount int
	if err := db.QueryRowContext(ctx, `select count(*) from public.schema_migrations`).Scan(&migrationCount); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if migrationCount < 4 {
		t.Fatalf("expected at least 4 migrations, got %d", migrationCount)
	}
	if err := db.QueryRowContext(ctx, `select count(*) from public.service_units where is_published and archived_at is null`).Scan(&unitCount); err != nil {
		t.Fatalf("count service units: %v", err)
	}
	if unitCount != 13 {
		t.Fatalf("expected 13 published seed service units, got %d", unitCount)
	}

	public := newTestClient(t, server.URL)
	resp, raw := public.do(http.MethodGet, "/api/v1/service-units", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET service-units: %d %s", resp.StatusCode, raw)
	}
	var unitList struct {
		Items []models.ServiceUnit `json:"items"`
	}
	if err := json.Unmarshal(raw, &unitList); err != nil || len(unitList.Items) != 13 {
		t.Fatalf("expected 13 public service units, got %d (%v)", len(unitList.Items), err)
	}
	if len(unitList.Items[0].Responsibilities) == 0 || unitList.Items[0].Description == "" {
		t.Fatalf("service unit content is incomplete: %+v", unitList.Items[0])
	}

	// Admin login.
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	email := "feature-admin-" + suffix + "@example.org"
	password := "FeaturePass123!"
	hash, _ := auth.HashPassword(password)
	adminUser := &models.AdminUser{Email: email, Name: "Feature Admin", Role: "admin", IsActive: true}
	if err := st.CreateAdminUser(ctx, adminUser, hash); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`delete from public.admin_users where id = $1::uuid`, adminUser.ID) })
	admin := newTestClient(t, server.URL)
	admin.login(email, password)

	// Dashboard overview endpoint.
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/dashboard", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard: %d %s", resp.StatusCode, raw)
	}
	var dashboard models.AdminDashboard
	if err := json.Unmarshal(raw, &dashboard); err != nil {
		t.Fatalf("decode dashboard: %v", err)
	}
	if dashboard.ServiceUnits.Published != 13 {
		t.Fatalf("dashboard service units = %+v", dashboard.ServiceUnits)
	}

	// Import a prayer bulletin TXT document.
	prayerText := `Title: Covenant Hour of Prayers
Date: Monday 14th – Saturday 19th December 2026
Guidelines: Pray with faith.

MONDAY 14TH DECEMBER 2026 — Thanksgiving
1. Father, thank You for gathering us. (Psa. 118:23)
This is the Lord's doing.
2. Father, thank You for Your word. — Isa. 55:11
So shall my word be.`
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "prayer.txt", []byte(prayerText), "prayer_bulletin"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("import prayer txt: %d %s", resp.StatusCode, raw)
	}
	var importResult struct {
		Document models.ImportDocument `json:"document"`
		Kind     string                `json:"kind"`
		Draft    json.RawMessage       `json:"draft"`
		Warnings []string              `json:"warnings"`
	}
	if err := json.Unmarshal(raw, &importResult); err != nil {
		t.Fatalf("decode prayer import: %v", err)
	}
	var prayerDraft models.PrayerBulletin
	if err := json.Unmarshal(importResult.Draft, &prayerDraft); err != nil {
		t.Fatalf("decode prayer draft: %v", err)
	}
	if prayerDraft.IsPublished || prayerDraft.Title != "Covenant Hour of Prayers" || len(prayerDraft.Days) != 1 || len(prayerDraft.Days[0].Points) != 2 {
		t.Fatalf("unexpected prayer draft: %+v", prayerDraft)
	}
	if importResult.Document.ID == "" || importResult.Document.SHA256 == "" {
		t.Fatalf("missing import document metadata: %+v", importResult.Document)
	}
	// Duplicate same content is rejected.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "prayer-copy.txt", []byte(prayerText), "prayer_bulletin"))
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "duplicate_import") {
		t.Fatalf("duplicate import should be 409, got %d %s", resp.StatusCode, raw)
	}

	// Import a DOCX hymn.
	hymnDOCX := buildTestDOCX(t,
		"Title: Amazing Grace",
		"Hymn Number: 42",
		"Author: John Newton",
		"Verse 1",
		"Amazing grace! how sweet the sound",
		"Refrain",
		"I once was lost, but now am found",
		"Verse 2",
		"’Twas grace that taught my heart to fear",
	)
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "hymn.docx", hymnDOCX, "hymn"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("import hymn docx: %d %s", resp.StatusCode, raw)
	}
	var hymnResult struct {
		Draft json.RawMessage `json:"draft"`
	}
	_ = json.Unmarshal(raw, &hymnResult)
	var hymnDraft models.Hymn
	if err := json.Unmarshal(hymnResult.Draft, &hymnDraft); err != nil {
		t.Fatalf("decode hymn draft: %v", err)
	}
	if hymnDraft.IsPublished || hymnDraft.Number != 42 || len(hymnDraft.Verses) != 2 || hymnDraft.Refrain == "" {
		t.Fatalf("unexpected hymn draft: %+v", hymnDraft)
	}

	// Import an announcement TXT.
	announcementText := "Title: Youth Convention\nDate: Sunday, 21 December 2026\nCategory: Youth\nJoin us for a special youth convention.\n- 9:00 AM — Praise and worship"
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "announcement.txt", []byte(announcementText), "announcement"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("import announcement txt: %d %s", resp.StatusCode, raw)
	}
	var announcementResult struct {
		Draft models.Announcement `json:"draft"`
	}
	_ = json.Unmarshal(raw, &announcementResult)
	if err := json.Unmarshal(raw, &struct {
		Draft *models.Announcement `json:"draft"`
	}{Draft: &announcementResult.Draft}); err != nil {
		t.Fatalf("decode announcement draft: %v", err)
	}
	if announcementResult.Draft.IsPublished || announcementResult.Draft.Title != "Youth Convention" || announcementResult.Draft.Label != "Youth" {
		t.Fatalf("unexpected announcement draft: %+v", announcementResult.Draft)
	}

	// Invalid file formats, corrupt/empty files, and oversize documents.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "bad.pdf", []byte("pdf"), "hymn"))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsupported import should be 400: %d %s", resp.StatusCode, raw)
	}
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "empty.txt", []byte("   "), "hymn"))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty import should be 400: %d %s", resp.StatusCode, raw)
	}
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "broken.docx", []byte("not a zip"), "hymn"))
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("corrupt docx should be 400: %d %s", resp.StatusCode, raw)
	}
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "huge.txt", bytes.Repeat([]byte("a"), 6000), "hymn"))
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize import should be 413: %d %s", resp.StatusCode, raw)
	}

	// Imported documents list, download and delete.
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/import-documents", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "prayer.txt") || !strings.Contains(string(raw), "hymn.docx") {
		t.Fatalf("list imported documents: %d %s", resp.StatusCode, raw)
	}
	downloadReq, _ := http.NewRequest(http.MethodGet, server.URL+"/api/v1/admin/import-documents/"+importResult.Document.ID+"/download", nil)
	downloadResp, err := admin.client.Do(downloadReq)
	if err != nil {
		t.Fatalf("download import document: %v", err)
	}
	downloaded, _ := io.ReadAll(downloadResp.Body)
	downloadResp.Body.Close()
	if downloadResp.StatusCode != http.StatusOK || string(downloaded) != prayerText {
		t.Fatalf("downloaded import document: status=%d body=%q", downloadResp.StatusCode, downloaded)
	}
	resp, _ = admin.do(http.MethodDelete, "/api/v1/admin/import-documents/"+importResult.Document.ID, nil)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete import document: %d", resp.StatusCode)
	}
	// After deleting the stored document, the same file can be imported again.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/imports", makeImportUpload(t, "prayer.txt", []byte(prayerText), "prayer_bulletin"))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("re-import after delete: %d %s", resp.StatusCode, raw)
	}
	var reimportResult struct {
		Document models.ImportDocument `json:"document"`
	}
	_ = json.Unmarshal(raw, &reimportResult)

	// Archive / publish workflow and public visibility.
	unit := unitList.Items[0]
	resp, raw = admin.do(http.MethodPatch, "/api/v1/admin/content/service-units/"+unit.ID+"/archive", map[string]any{"archived": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive unit: %d %s", resp.StatusCode, raw)
	}
	resp, raw = public.do(http.MethodGet, "/api/v1/service-units", nil)
	var publicUnits struct {
		Items []models.ServiceUnit `json:"items"`
	}
	_ = json.Unmarshal(raw, &publicUnits)
	for _, u := range publicUnits.Items {
		if u.ID == unit.ID {
			t.Fatalf("archived unit is still publicly visible")
		}
	}
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/service-units", nil)
	var adminUnits struct {
		Items []models.ServiceUnit `json:"items"`
	}
	_ = json.Unmarshal(raw, &adminUnits)
	foundArchived := false
	for _, u := range adminUnits.Items {
		if u.ID == unit.ID && u.ArchivedAt != nil && !u.IsPublished {
			foundArchived = true
		}
	}
	if !foundArchived {
		t.Fatalf("archived unit missing from admin list with archive metadata")
	}
	resp, raw = admin.do(http.MethodPatch, "/api/v1/admin/content/service-units/"+unit.ID+"/publish", map[string]any{"is_published": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("publish unit: %d %s", resp.StatusCode, raw)
	}
	resp, raw = public.do(http.MethodGet, "/api/v1/service-units", nil)
	_ = json.Unmarshal(raw, &publicUnits)
	foundRestored := false
	for _, u := range publicUnits.Items {
		if u.ID == unit.ID {
			foundRestored = true
		}
	}
	if !foundRestored {
		t.Fatalf("restored/published unit is not publicly visible")
	}

	// Draft/published separation for announcements.
	resp, raw = admin.do(http.MethodPost, "/api/v1/admin/announcements", map[string]any{
		"title": "Draft Visibility Test " + suffix, "body": "Draft body", "slide_type": "content",
		"bg_variant": 2, "is_published": false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create draft announcement: %d %s", resp.StatusCode, raw)
	}
	var draftAnnouncement models.Announcement
	_ = json.Unmarshal(raw, &draftAnnouncement)
	resp, raw = public.do(http.MethodGet, "/api/v1/announcements", nil)
	if strings.Contains(string(raw), draftAnnouncement.ID) {
		t.Fatalf("draft announcement is publicly visible")
	}
	resp, raw = admin.do(http.MethodPatch, "/api/v1/admin/content/announcements/"+draftAnnouncement.ID+"/publish", map[string]any{"is_published": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("publish announcement: %d %s", resp.StatusCode, raw)
	}
	resp, raw = public.do(http.MethodGet, "/api/v1/announcements", nil)
	if !strings.Contains(string(raw), draftAnnouncement.ID) {
		t.Fatalf("published announcement is not publicly visible")
	}
	_, _ = admin.do(http.MethodDelete, "/api/v1/admin/announcements/"+draftAnnouncement.ID, nil)

	// Clean up imported documents.
	for _, id := range []string{importResult.Document.ID, reimportResult.Document.ID} {
		_, _ = admin.do(http.MethodDelete, "/api/v1/admin/import-documents/"+id, nil)
	}
	// Delete the two other imported docs (hymn and announcement) from list.
	resp, raw = admin.do(http.MethodGet, "/api/v1/admin/import-documents", nil)
	if resp.StatusCode == http.StatusOK {
		var docs struct {
			Items []models.ImportDocument `json:"items"`
		}
		_ = json.Unmarshal(raw, &docs)
		for _, doc := range docs.Items {
			if strings.Contains(doc.OriginalName, "hymn.docx") || strings.Contains(doc.OriginalName, "announcement.txt") {
				_, _ = admin.do(http.MethodDelete, "/api/v1/admin/import-documents/"+doc.ID, nil)
			}
		}
	}
}

func TestRLSPublicReadAndAdminDenial(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("conn: %v", err)
	}
	defer conn.Close()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	_, err = conn.ExecContext(ctx, `
		insert into public.service_units (slug, name, category, description, is_published)
		values ($1, 'RLS Draft Unit', 'welcome', 'Draft only', false)`, "rls-draft-"+suffix)
	if err != nil {
		t.Fatalf("insert draft unit: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `delete from public.service_units where slug = $1`, "rls-draft-"+suffix)
	}()
	if _, err := conn.ExecContext(ctx, `set role anon`); err != nil {
		t.Fatalf("set role anon: %v", err)
	}
	var publicCount, hiddenDraftCount int
	if err := conn.QueryRowContext(ctx, `select count(*) from public.service_units`).Scan(&publicCount); err != nil {
		t.Fatalf("anon read published units: %v", err)
	}
	if publicCount < 1 {
		t.Fatalf("anon sees %d public units, expected published seed units", publicCount)
	}
	if err := conn.QueryRowContext(ctx, `select count(*) from public.service_units where slug = $1`, "rls-draft-"+suffix).Scan(&hiddenDraftCount); err != nil {
		t.Fatalf("anon count draft: %v", err)
	}
	if hiddenDraftCount != 0 {
		t.Fatalf("anon can see draft service unit")
	}
	var unpublishedVisible int
	if err := conn.QueryRowContext(ctx, `select count(*) from public.service_units where not is_published or archived_at is not null`).Scan(&unpublishedVisible); err != nil {
		t.Fatalf("anon count unpublished units: %v", err)
	}
	if unpublishedVisible != 0 {
		t.Fatalf("anon sees %d unpublished/archived units", unpublishedVisible)
	}
	var anonBulletins, anonDays, anonPoints int
	if err := conn.QueryRowContext(ctx, `select count(*) from public.prayer_bulletins`).Scan(&anonBulletins); err != nil {
		t.Fatalf("anon read published prayer bulletins: %v", err)
	}
	if err := conn.QueryRowContext(ctx, `select count(*) from public.prayer_days`).Scan(&anonDays); err != nil {
		t.Fatalf("anon read published prayer days: %v", err)
	}
	if err := conn.QueryRowContext(ctx, `select count(*) from public.prayer_points`).Scan(&anonPoints); err != nil {
		t.Fatalf("anon read published prayer points: %v", err)
	}
	if anonBulletins == 0 || anonDays == 0 || anonPoints == 0 {
		t.Fatalf("anon could not read published prayer content: bulletins=%d days=%d points=%d", anonBulletins, anonDays, anonPoints)
	}
	if _, err := conn.ExecContext(ctx, `select count(*) from public.admin_users`); err == nil {
		t.Fatal("anon should not be able to read admin_users")
	}
	if _, err := conn.ExecContext(ctx, `select count(*) from public.submissions`); err == nil {
		t.Fatal("anon should not be able to read submissions")
	}
	if _, err := conn.ExecContext(ctx, `select count(*) from public.import_documents`); err == nil {
		t.Fatal("anon should not be able to read import_documents")
	}
	if _, err := conn.ExecContext(ctx, `insert into public.service_units (slug, name, category, description) values ($1, 'Forged', 'welcome', 'No')`, "rls-forged-"+suffix); err == nil {
		t.Fatal("anon should not be able to insert service_units")
	}
	if _, err := conn.ExecContext(ctx, `reset role`); err != nil {
		t.Fatalf("reset role: %v", err)
	}
	// Service role can perform administrative database operations.
	if _, err := conn.ExecContext(ctx, `set role service_role`); err != nil {
		t.Fatalf("set role service_role: %v", err)
	}
	var adminCount int
	if err := conn.QueryRowContext(ctx, `select count(*) from public.admin_users`).Scan(&adminCount); err != nil {
		t.Fatalf("service_role read admin users: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `reset role`); err != nil {
		t.Fatalf("reset role after service_role: %v", err)
	}

	// Database constraints/relationships: unique day date per bulletin and valid FK.
	var bulletinID string
	if err := conn.QueryRowContext(ctx, `insert into public.prayer_bulletins (title, week_start, week_end) values ('Constraint Test', '2027-02-01', '2027-02-06') returning id::text`).Scan(&bulletinID); err != nil {
		t.Fatalf("insert constraint bulletin: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `delete from public.prayer_bulletins where id = $1::uuid`, bulletinID)
	}()
	if _, err := conn.ExecContext(ctx, `insert into public.prayer_days (bulletin_id, day_name, day_date) values ($1::uuid, 'Monday', '2027-02-01')`, bulletinID); err != nil {
		t.Fatalf("insert prayer day: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `insert into public.prayer_days (bulletin_id, day_name, day_date) values ($1::uuid, 'Monday Again', '2027-02-01')`, bulletinID); err == nil {
		t.Fatal("duplicate prayer day date should violate unique constraint")
	}
	if _, err := conn.ExecContext(ctx, `insert into public.submissions (kind, name) values ('invalid_kind', 'Test')`); err == nil {
		t.Fatal("invalid submission kind should violate check constraint")
	}
}

func TestEditorAuthorizationAndSessionRevocation(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := database.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st := store.New(db)
	root, _ := filepath.Abs(filepath.Join("..", ".."))
	cfg := config.Config{
		Addr: ":0", DatabaseURL: databaseURL, AppEnv: "test",
		WebDir: filepath.Join(root, "web"), AdminDir: filepath.Join(root, "admin"),
		UploadDir: t.TempDir(), SessionTTL: time.Hour, MaxUploadBytes: 2 << 20,
		MaxImportBytes: 4096, ReadHeaderTimeout: 5 * time.Second,
	}
	server := httptest.NewServer(NewServer(cfg, st, discardLogger()).Handler())
	defer server.Close()

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	adminEmail := "auth-admin-" + suffix + "@example.org"
	editorEmail := "auth-editor-" + suffix + "@example.org"
	password := "AuthFeaturePass123!"
	hash, _ := auth.HashPassword(password)
	adminUser := &models.AdminUser{Email: adminEmail, Name: "Auth Admin", Role: "admin", IsActive: true}
	editorUser := &models.AdminUser{Email: editorEmail, Name: "Auth Editor", Role: "editor", IsActive: true}
	if err := st.CreateAdminUser(ctx, adminUser, hash); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := st.CreateAdminUser(ctx, editorUser, hash); err != nil {
		t.Fatalf("create editor: %v", err)
	}
	defer func() {
		// Remove any sessions created for these test users first.
		_, _ = db.Exec(`delete from public.admin_sessions where admin_user_id = any($1::uuid[])`, "{"+adminUser.ID+","+editorUser.ID+"}")
		_, _ = db.Exec(`delete from public.admin_users where id = any($1::uuid[])`, "{"+adminUser.ID+","+editorUser.ID+"}")
	}()

	editor := newTestClient(t, server.URL)
	editor.login(editorEmail, password)
	resp, _ := editor.do(http.MethodPut, "/api/v1/admin/church", map[string]any{"church_name": "Blocked"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor cannot update church settings: got %d", resp.StatusCode)
	}
	resp, _ = editor.do(http.MethodGet, "/api/v1/admin/users", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor cannot list admin users: got %d", resp.StatusCode)
	}
	resp, _ = editor.do(http.MethodGet, "/api/v1/admin/dashboard", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("editor can view dashboard: got %d", resp.StatusCode)
	}
	// Editor can upload/import? Allowed by design for content, but cannot delete submissions/media.
	resp, _ = editor.do(http.MethodDelete, "/api/v1/admin/submissions/00000000-0000-4000-8000-000000000000", nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("editor cannot delete submissions: got %d", resp.StatusCode)
	}
	// CSRF required for cookie mutations.
	noCSRF := newTestClient(t, server.URL)
	noCSRF.client = editor.client
	noCSRF.csrf = ""
	resp, raw := noCSRF.do(http.MethodPost, "/api/v1/admin/announcements", map[string]any{"title": "Blocked"})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "csrf_failed") {
		t.Fatalf("CSRF failure expected, got %d %s", resp.StatusCode, raw)
	}

	// Admin changes editor password -> existing editor session is revoked.
	admin := newTestClient(t, server.URL)
	admin.login(adminEmail, password)
	resp, raw = admin.do(http.MethodPut, "/api/v1/admin/users/"+editorUser.ID, map[string]any{
		"email": editorEmail, "name": "Auth Editor", "role": "editor", "is_active": true,
		"password": "NewEditorPass123!",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin update editor: %d %s", resp.StatusCode, raw)
	}
	resp, _ = editor.do(http.MethodGet, "/api/v1/admin/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session should be revoked after password change: got %d", resp.StatusCode)
	}
	// Old password no longer works; new password works.
	relogin := newTestClient(t, server.URL)
	resp, _ = relogin.do(http.MethodPost, "/api/v1/admin/login", map[string]string{"email": editorEmail, "password": password})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password should be rejected: got %d", resp.StatusCode)
	}
	relogin.login(editorEmail, "NewEditorPass123!")
	resp, _ = relogin.do(http.MethodGet, "/api/v1/admin/me", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new password login should work: got %d", resp.StatusCode)
	}
	// Deactivating user revokes session.
	resp, _ = admin.do(http.MethodPut, "/api/v1/admin/users/"+editorUser.ID, map[string]any{
		"email": editorEmail, "name": "Auth Editor", "role": "editor", "is_active": false,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("deactivate editor: %d", resp.StatusCode)
	}
	resp, _ = relogin.do(http.MethodGet, "/api/v1/admin/me", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("deactivated session should be rejected: got %d", resp.StatusCode)
	}
	resp, _ = newTestClient(t, server.URL).do(http.MethodPost, "/api/v1/admin/login", map[string]string{"email": editorEmail, "password": "NewEditorPass123!"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("deactivated user should not login: got %d", resp.StatusCode)
	}
}
