// Package store defines the persistence contract and its PostgreSQL
// implementation for the church website.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

var (
	ErrNotFound = errors.New("record not found")
	ErrConflict = errors.New("record already exists")
)

// AdminSession is a server-side session record. Only hashes of the session
// token and CSRF token are stored in PostgreSQL.
type AdminSession struct {
	ID            string
	AdminUserID   string
	TokenHash     string
	CSRFTokenHash string
	ExpiresAt     time.Time
	IPAddress     string
	UserAgent     string
}

// Store is the complete persistence interface used by HTTP handlers.
type Store interface {
	// Site aggregate
	GetSite(ctx context.Context) (*models.SiteData, error)

	// Church settings
	GetChurch(ctx context.Context) (models.ChurchSettings, error)
	UpdateChurch(ctx context.Context, settings models.ChurchSettings) error

	// Weekly programmes
	ListProgrammes(ctx context.Context, publishedOnly bool) ([]models.Programme, error)
	GetProgramme(ctx context.Context, id string) (models.Programme, error)
	CreateProgramme(ctx context.Context, p *models.Programme) error
	UpdateProgramme(ctx context.Context, p *models.Programme) error
	DeleteProgramme(ctx context.Context, id string) error

	// Service units
	ListServiceUnits(ctx context.Context, publishedOnly bool) ([]models.ServiceUnit, error)
	GetServiceUnit(ctx context.Context, id string) (models.ServiceUnit, error)
	CreateServiceUnit(ctx context.Context, u *models.ServiceUnit) error
	UpdateServiceUnit(ctx context.Context, u *models.ServiceUnit) error
	DeleteServiceUnit(ctx context.Context, id string) error

	// Announcements
	ListAnnouncements(ctx context.Context, publishedOnly bool) ([]models.Announcement, error)
	GetAnnouncement(ctx context.Context, id string) (models.Announcement, error)
	CreateAnnouncement(ctx context.Context, a *models.Announcement) error
	UpdateAnnouncement(ctx context.Context, a *models.Announcement) error
	DeleteAnnouncement(ctx context.Context, id string) error

	// Prayer bulletins
	ListPrayerBulletins(ctx context.Context, publishedOnly bool) ([]models.PrayerBulletin, error)
	GetCurrentPrayerBulletin(ctx context.Context) (*models.PrayerBulletin, error)
	GetPrayerBulletin(ctx context.Context, id string) (models.PrayerBulletin, error)
	CreatePrayerBulletin(ctx context.Context, b *models.PrayerBulletin) error
	UpdatePrayerBulletin(ctx context.Context, b *models.PrayerBulletin) error
	DeletePrayerBulletin(ctx context.Context, id string) error

	// Hymns
	ListHymns(ctx context.Context, publishedOnly bool) ([]models.Hymn, error)
	GetHymn(ctx context.Context, id string) (models.Hymn, error)
	CreateHymn(ctx context.Context, h *models.Hymn) error
	UpdateHymn(ctx context.Context, h *models.Hymn) error
	DeleteHymn(ctx context.Context, id string) error

	// Events
	ListEvents(ctx context.Context, publishedOnly bool) ([]models.Event, error)
	GetEvent(ctx context.Context, id string) (models.Event, error)
	CreateEvent(ctx context.Context, e *models.Event) error
	UpdateEvent(ctx context.Context, e *models.Event) error
	DeleteEvent(ctx context.Context, id string) error

	// Submissions
	CreateSubmission(ctx context.Context, s *models.Submission) error
	ListSubmissions(ctx context.Context, kind, status string) ([]models.Submission, error)
	UpdateSubmissionReview(ctx context.Context, id, status, adminNotes string) error
	DeleteSubmission(ctx context.Context, id string) error

	// Media
	ListMedia(ctx context.Context) ([]models.MediaAsset, error)
	GetMedia(ctx context.Context, id string) (models.MediaAsset, error)
	CreateMedia(ctx context.Context, m *models.MediaAsset) error
	UpdateMediaAlt(ctx context.Context, id, altText string) error
	DeleteMedia(ctx context.Context, id string) error

	// Content archiving / publication (resource is programmes, service-units,
	// announcements, prayer-bulletins, hymns or events)
	SetContentArchived(ctx context.Context, resource, id string, archived bool) error
	SetContentPublished(ctx context.Context, resource, id string, published bool) error
	GetAdminDashboard(ctx context.Context) (*models.AdminDashboard, error)

	// Imported source documents (DOCX/TXT uploads)
	FindImportDocumentByHash(ctx context.Context, kind, sha256 string) (*models.ImportDocument, error)
	CreateImportDocument(ctx context.Context, doc *models.ImportDocument) error
	ListImportDocuments(ctx context.Context) ([]models.ImportDocument, error)
	GetImportDocument(ctx context.Context, id string) (models.ImportDocument, error)
	DeleteImportDocument(ctx context.Context, id string) error

	// Admin authentication and users
	GetAdminUserByEmail(ctx context.Context, email string) (models.AdminUser, string, error)
	GetSession(ctx context.Context, tokenHash string) (*AdminSession, *models.AdminUser, error)
	TouchSession(ctx context.Context, sessionID string) error
	CreateSession(ctx context.Context, session *AdminSession) error
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteSessionsForAdminUser(ctx context.Context, userID string) error
	DeleteExpiredSessions(ctx context.Context) error
	ListAdminUsers(ctx context.Context) ([]models.AdminUser, error)
	GetAdminUser(ctx context.Context, id string) (models.AdminUser, error)
	CreateAdminUser(ctx context.Context, user *models.AdminUser, passwordHash string) error
	UpdateAdminUser(ctx context.Context, user *models.AdminUser, passwordHash *string) error
	DeleteAdminUser(ctx context.Context, id string) error

	// Health
	Ping(ctx context.Context) error
}
