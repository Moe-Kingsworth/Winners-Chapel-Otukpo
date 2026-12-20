// Package models contains the database and API data types shared by the
// public site and the administration API.
package models

import "time"

type ChurchSettings struct {
	ID               int       `json:"-"`
	ChurchName       string    `json:"church_name"`
	Alias            string    `json:"alias"`
	Tagline          string    `json:"tagline"`
	Address          string    `json:"address"`
	Phone            string    `json:"phone"`
	Email            string    `json:"email"`
	GivingInfo       string    `json:"giving_info"`
	MapURL           string    `json:"map_url"`
	FacebookURL      string    `json:"facebook_url"`
	YouTubeURL       string    `json:"youtube_url"`
	InstagramURL     string    `json:"instagram_url"`
	XURL             string    `json:"x_url"`
	DomiRadioURL     string    `json:"domi_radio_url"`
	DomiRadioAppURL  string    `json:"domi_radio_app_url"`
	DomiRadioPlayURL string    `json:"domi_radio_play_url"`
	OfficeHours      string    `json:"office_hours"`
	ProgrammeNote    string    `json:"programme_note"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Programme struct {
	ID           string     `json:"id"`
	DayOfWeek    int        `json:"day_of_week"`
	StartTime    string     `json:"start_time"`
	EndTime      string     `json:"end_time,omitempty"`
	Title        string     `json:"title"`
	Note         string     `json:"note,omitempty"`
	Highlight    bool       `json:"highlight"`
	DisplayOrder int        `json:"display_order"`
	IsPublished  bool       `json:"is_published"`
	ArchivedAt   *time.Time `json:"archived_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type LeadershipEntry struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

type ServiceUnit struct {
	ID                     string            `json:"id"`
	Slug                   string            `json:"slug"`
	Name                   string            `json:"name"`
	Category               string            `json:"category"`
	Icon                   string            `json:"icon"`
	Tagline                string            `json:"tagline"`
	Description            string            `json:"description"`
	Responsibilities       []string          `json:"responsibilities"`
	Leadership             []LeadershipEntry `json:"leadership"`
	Members                []string          `json:"members"`
	MeetingInfo            string            `json:"meeting_info"`
	MembershipRequirements []string          `json:"membership_requirements"`
	HowToJoin              []string          `json:"how_to_join"`
	ContactInfo            string            `json:"contact_info"`
	DisplayOrder           int               `json:"display_order"`
	IsPublished            bool              `json:"is_published"`
	ArchivedAt             *time.Time        `json:"archived_at,omitempty"`
	CreatedAt              time.Time         `json:"created_at"`
	UpdatedAt              time.Time         `json:"updated_at"`
}

type Announcement struct {
	ID           string     `json:"id"`
	Label        string     `json:"label"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	SlideType    string     `json:"slide_type"`
	BGVariant    int        `json:"bg_variant"`
	Items        [][]string `json:"items"`
	Subtitle     string     `json:"subtitle"`
	ImageURL     string     `json:"image_url"`
	IsPublished  bool       `json:"is_published"`
	PublishedAt  *time.Time `json:"published_at,omitempty"`
	DisplayOrder int        `json:"display_order"`
	ArchivedAt   *time.Time `json:"archived_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type PrayerBulletin struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	WeekStart   string      `json:"week_start"`
	WeekEnd     string      `json:"week_end"`
	Guidelines  string      `json:"guidelines"`
	IsPublished bool        `json:"is_published"`
	PublishedAt *time.Time  `json:"published_at,omitempty"`
	Days        []PrayerDay `json:"days"`
	ArchivedAt  *time.Time  `json:"archived_at,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

type PrayerDay struct {
	ID           string        `json:"id"`
	DayName      string        `json:"day_name"`
	DayDate      string        `json:"day_date"`
	Theme        string        `json:"theme"`
	DisplayOrder int           `json:"display_order"`
	Points       []PrayerPoint `json:"points"`
}

type PrayerPoint struct {
	ID            string `json:"id"`
	PrayerText    string `json:"prayer_text"`
	ScriptureRef  string `json:"scripture_ref"`
	ScriptureText string `json:"scripture_text"`
	DisplayOrder  int    `json:"display_order"`
}

type Hymn struct {
	ID           string     `json:"id"`
	Number       int        `json:"number"`
	Title        string     `json:"title"`
	Author       string     `json:"author"`
	GroupLabel   string     `json:"group_label"`
	Verses       []string   `json:"verses"`
	Refrain      string     `json:"refrain"`
	IsPublished  bool       `json:"is_published"`
	DisplayOrder int        `json:"display_order"`
	ArchivedAt   *time.Time `json:"archived_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Event struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	StartsAt    time.Time  `json:"starts_at"`
	EndsAt      *time.Time `json:"ends_at,omitempty"`
	Location    string     `json:"location"`
	ImageURL    string     `json:"image_url"`
	IsPublished bool       `json:"is_published"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Submission struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Message    string    `json:"message"`
	Phone      string    `json:"phone"`
	Area       string    `json:"area"`
	UnitID     *string   `json:"unit_id,omitempty"`
	UnitName   string    `json:"unit_name"`
	Status     string    `json:"status"`
	AdminNotes string    `json:"admin_notes"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type MediaAsset struct {
	ID           string    `json:"id"`
	Filename     string    `json:"filename"`
	OriginalName string    `json:"original_name"`
	MimeType     string    `json:"mime_type"`
	SizeBytes    int64     `json:"size_bytes"`
	URLPath      string    `json:"url_path"`
	AltText      string    `json:"alt_text"`
	CreatedBy    *string   `json:"created_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type AdminUser struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ImportDocument struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Filename     string    `json:"filename"`
	OriginalName string    `json:"original_name"`
	MimeType     string    `json:"mime_type"`
	SizeBytes    int64     `json:"size_bytes"`
	SHA256       string    `json:"sha256"`
	StoragePath  string    `json:"-"`
	UploadedBy   *string   `json:"uploaded_by,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type ContentCounts struct {
	Total     int `json:"total"`
	Published int `json:"published"`
	Draft     int `json:"draft"`
	Archived  int `json:"archived"`
}

type AdminDashboard struct {
	Programmes       ContentCounts `json:"programmes"`
	ServiceUnits     ContentCounts `json:"service_units"`
	Announcements    ContentCounts `json:"announcements"`
	PrayerBulletins  ContentCounts `json:"prayer_bulletins"`
	Hymns            ContentCounts `json:"hymns"`
	Events           ContentCounts `json:"events"`
	SubmissionsNew   int           `json:"submissions_new"`
	SubmissionsTotal int           `json:"submissions_total"`
	MediaAssets      int           `json:"media_assets"`
	ImportDocuments  int           `json:"import_documents"`
}

// SiteData is the aggregate public payload used by the website frontend.
type SiteData struct {
	Church         ChurchSettings  `json:"church"`
	Programmes     []Programme     `json:"programmes"`
	ServiceUnits   []ServiceUnit   `json:"service_units"`
	Announcements  []Announcement  `json:"announcements"`
	PrayerBulletin *PrayerBulletin `json:"prayer_bulletin"`
	Hymns          []Hymn          `json:"hymns"`
	Events         []Event         `json:"events"`
}
