package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

// Postgres implements Store against PostgreSQL.
type Postgres struct {
	db *sql.DB
}

func New(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

func (s *Postgres) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrConflict
		case "23503":
			return fmt.Errorf("%w: referenced record is missing", ErrNotFound)
		case "22P02":
			return ErrNotFound
		}
	}
	return err
}

func mustJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("marshal json: %w", err)
	}
	return raw, nil
}

func decodeJSON(raw []byte, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode json: %w", err)
	}
	return nil
}

func boolFromPublished(published bool, existing *time.Time) *time.Time {
	if !published {
		return nil
	}
	if existing != nil && !existing.IsZero() {
		return existing
	}
	now := time.Now()
	return &now
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func (s *Postgres) GetSite(ctx context.Context) (*models.SiteData, error) {
	church, err := s.GetChurch(ctx)
	if err != nil {
		return nil, err
	}
	programmes, err := s.ListProgrammes(ctx, true)
	if err != nil {
		return nil, err
	}
	units, err := s.ListServiceUnits(ctx, true)
	if err != nil {
		return nil, err
	}
	announcements, err := s.ListAnnouncements(ctx, true)
	if err != nil {
		return nil, err
	}
	bulletin, err := s.GetCurrentPrayerBulletin(ctx)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	hymns, err := s.ListHymns(ctx, true)
	if err != nil {
		return nil, err
	}
	events, err := s.ListEvents(ctx, true)
	if err != nil {
		return nil, err
	}
	return &models.SiteData{
		Church:         church,
		Programmes:     programmes,
		ServiceUnits:   units,
		Announcements:  announcements,
		PrayerBulletin: bulletin,
		Hymns:          hymns,
		Events:         events,
	}, nil
}

func (s *Postgres) GetChurch(ctx context.Context) (models.ChurchSettings, error) {
	var c models.ChurchSettings
	err := s.db.QueryRowContext(ctx, `
		select church_name, alias, tagline, address, phone, email, giving_info,
		       map_url, facebook_url, youtube_url, instagram_url, x_url,
		       domi_radio_url, domi_radio_app_url, domi_radio_play_url,
		       office_hours, programme_note, updated_at
		  from public.church_settings where id = 1`).Scan(
		&c.ChurchName, &c.Alias, &c.Tagline, &c.Address, &c.Phone, &c.Email,
		&c.GivingInfo, &c.MapURL, &c.FacebookURL, &c.YouTubeURL,
		&c.InstagramURL, &c.XURL, &c.DomiRadioURL, &c.DomiRadioAppURL,
		&c.DomiRadioPlayURL, &c.OfficeHours, &c.ProgrammeNote, &c.UpdatedAt,
	)
	if err != nil {
		return c, mapErr(err)
	}
	return c, nil
}

func (s *Postgres) UpdateChurch(ctx context.Context, c models.ChurchSettings) error {
	res, err := s.db.ExecContext(ctx, `
		update public.church_settings set
			church_name = $1, alias = $2, tagline = $3, address = $4,
			phone = $5, email = $6, giving_info = $7, map_url = $8,
			facebook_url = $9, youtube_url = $10, instagram_url = $11,
			x_url = $12, domi_radio_url = $13, domi_radio_app_url = $14,
			domi_radio_play_url = $15, office_hours = $16, programme_note = $17
		where id = 1`,
		c.ChurchName, c.Alias, c.Tagline, c.Address, c.Phone, c.Email,
		c.GivingInfo, c.MapURL, c.FacebookURL, c.YouTubeURL, c.InstagramURL,
		c.XURL, c.DomiRadioURL, c.DomiRadioAppURL, c.DomiRadioPlayURL,
		c.OfficeHours, c.ProgrammeNote,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const programmeColumns = `id::text, day_of_week, to_char(start_time, 'HH24:MI'),
	coalesce(to_char(end_time, 'HH24:MI'), ''), title, note, highlight,
	display_order, is_published, archived_at, created_at, updated_at`

func scanProgramme(scanner interface{ Scan(...any) error }) (models.Programme, error) {
	var p models.Programme
	var archivedAt sql.NullTime
	err := scanner.Scan(&p.ID, &p.DayOfWeek, &p.StartTime, &p.EndTime, &p.Title,
		&p.Note, &p.Highlight, &p.DisplayOrder, &p.IsPublished, &archivedAt, &p.CreatedAt, &p.UpdatedAt)
	if err == nil && archivedAt.Valid {
		t := archivedAt.Time
		p.ArchivedAt = &t
	}
	return p, err
}

func (s *Postgres) ListProgrammes(ctx context.Context, publishedOnly bool) ([]models.Programme, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+programmeColumns+`
		  from public.weekly_programmes
		 where (not $1 or (is_published and archived_at is null))
		 order by day_of_week, start_time, display_order`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.Programme{}
	for rows.Next() {
		p, err := scanProgramme(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Postgres) GetProgramme(ctx context.Context, id string) (models.Programme, error) {
	p, err := scanProgramme(s.db.QueryRowContext(ctx,
		`select `+programmeColumns+` from public.weekly_programmes where id = $1::uuid`, id))
	if err != nil {
		return p, mapErr(err)
	}
	return p, nil
}

func (s *Postgres) CreateProgramme(ctx context.Context, p *models.Programme) error {
	var archivedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		insert into public.weekly_programmes
			(day_of_week, start_time, end_time, title, note, highlight, display_order, is_published)
		values ($1, $2::time, nullif($3, '')::time, $4, $5, $6, $7, $8)
		returning `+programmeColumns,
		p.DayOfWeek, p.StartTime, p.EndTime, p.Title, p.Note, p.Highlight,
		p.DisplayOrder, p.IsPublished,
	).Scan(&p.ID, &p.DayOfWeek, &p.StartTime, &p.EndTime, &p.Title, &p.Note,
		&p.Highlight, &p.DisplayOrder, &p.IsPublished, &archivedAt, &p.CreatedAt, &p.UpdatedAt)
	if archivedAt.Valid {
		t := archivedAt.Time
		p.ArchivedAt = &t
	}
	return mapErr(err)
}

func (s *Postgres) UpdateProgramme(ctx context.Context, p *models.Programme) error {
	res, err := s.db.ExecContext(ctx, `
		update public.weekly_programmes set
			day_of_week = $2, start_time = $3::time,
			end_time = nullif($4, '')::time, title = $5, note = $6,
			highlight = $7, display_order = $8, is_published = $9,
			archived_at = case when $9 then null else archived_at end
		where id = $1::uuid`,
		p.ID, p.DayOfWeek, p.StartTime, p.EndTime, p.Title, p.Note,
		p.Highlight, p.DisplayOrder, p.IsPublished,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteProgramme(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.weekly_programmes where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const unitColumns = `id::text, slug, name, category, icon, tagline, description,
	responsibilities, leadership, members, meeting_info, membership_requirements,
	how_to_join, contact_info, display_order, is_published, archived_at, created_at, updated_at`

func scanServiceUnit(scanner interface{ Scan(...any) error }) (models.ServiceUnit, error) {
	var u models.ServiceUnit
	var respRaw, leadRaw, membersRaw, reqRaw, joinRaw []byte
	var archivedAt sql.NullTime
	err := scanner.Scan(&u.ID, &u.Slug, &u.Name, &u.Category, &u.Icon, &u.Tagline,
		&u.Description, &respRaw, &leadRaw, &membersRaw, &u.MeetingInfo, &reqRaw,
		&joinRaw, &u.ContactInfo, &u.DisplayOrder, &u.IsPublished, &archivedAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return u, err
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		u.ArchivedAt = &t
	}
	if err := decodeJSON(respRaw, &u.Responsibilities); err != nil {
		return u, err
	}
	if err := decodeJSON(leadRaw, &u.Leadership); err != nil {
		return u, err
	}
	if err := decodeJSON(membersRaw, &u.Members); err != nil {
		return u, err
	}
	if err := decodeJSON(reqRaw, &u.MembershipRequirements); err != nil {
		return u, err
	}
	if err := decodeJSON(joinRaw, &u.HowToJoin); err != nil {
		return u, err
	}
	if u.Responsibilities == nil {
		u.Responsibilities = []string{}
	}
	if u.Leadership == nil {
		u.Leadership = []models.LeadershipEntry{}
	}
	if u.Members == nil {
		u.Members = []string{}
	}
	if u.MembershipRequirements == nil {
		u.MembershipRequirements = []string{}
	}
	if u.HowToJoin == nil {
		u.HowToJoin = []string{}
	}
	return u, nil
}

func (s *Postgres) ListServiceUnits(ctx context.Context, publishedOnly bool) ([]models.ServiceUnit, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+unitColumns+`
		  from public.service_units
		 where (not $1 or (is_published and archived_at is null))
		 order by display_order, name`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.ServiceUnit{}
	for rows.Next() {
		u, err := scanServiceUnit(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	return items, rows.Err()
}

func (s *Postgres) GetServiceUnit(ctx context.Context, id string) (models.ServiceUnit, error) {
	u, err := scanServiceUnit(s.db.QueryRowContext(ctx,
		`select `+unitColumns+` from public.service_units where id = $1::uuid`, id))
	if err != nil {
		return u, mapErr(err)
	}
	return u, nil
}

func (s *Postgres) CreateServiceUnit(ctx context.Context, u *models.ServiceUnit) error {
	resp, err := mustJSON(ensureStrings(u.Responsibilities))
	if err != nil {
		return err
	}
	lead, err := mustJSON(nonNilLeadership(u.Leadership))
	if err != nil {
		return err
	}
	members, err := mustJSON(ensureStrings(u.Members))
	if err != nil {
		return err
	}
	req, err := mustJSON(ensureStrings(u.MembershipRequirements))
	if err != nil {
		return err
	}
	join, err := mustJSON(ensureStrings(u.HowToJoin))
	if err != nil {
		return err
	}
	var archivedAt sql.NullTime
	err = s.db.QueryRowContext(ctx, `
		insert into public.service_units
			(slug, name, category, icon, tagline, description, responsibilities,
			 leadership, members, meeting_info, membership_requirements, how_to_join,
			 contact_info, display_order, is_published)
		values ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, $10,
		        $11::jsonb, $12::jsonb, $13, $14, $15)
		returning `+unitColumns,
		u.Slug, u.Name, u.Category, u.Icon, u.Tagline, u.Description, string(resp),
		string(lead), string(members), u.MeetingInfo, string(req), string(join),
		u.ContactInfo, u.DisplayOrder, u.IsPublished,
	).Scan(&u.ID, &u.Slug, &u.Name, &u.Category, &u.Icon, &u.Tagline, &u.Description,
		&resp, &lead, &members, &u.MeetingInfo, &req, &join, &u.ContactInfo,
		&u.DisplayOrder, &u.IsPublished, &archivedAt, &u.CreatedAt, &u.UpdatedAt)
	if archivedAt.Valid {
		t := archivedAt.Time
		u.ArchivedAt = &t
	}
	return mapErr(err)
}

func (s *Postgres) UpdateServiceUnit(ctx context.Context, u *models.ServiceUnit) error {
	resp, err := mustJSON(ensureStrings(u.Responsibilities))
	if err != nil {
		return err
	}
	lead, err := mustJSON(nonNilLeadership(u.Leadership))
	if err != nil {
		return err
	}
	members, err := mustJSON(ensureStrings(u.Members))
	if err != nil {
		return err
	}
	req, err := mustJSON(ensureStrings(u.MembershipRequirements))
	if err != nil {
		return err
	}
	join, err := mustJSON(ensureStrings(u.HowToJoin))
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		update public.service_units set
			slug = $2, name = $3, category = $4, icon = $5, tagline = $6,
			description = $7, responsibilities = $8::jsonb, leadership = $9::jsonb,
			members = $10::jsonb, meeting_info = $11,
			membership_requirements = $12::jsonb, how_to_join = $13::jsonb,
			contact_info = $14, display_order = $15, is_published = $16,
			archived_at = case when $16 then null else archived_at end
		where id = $1::uuid`,
		u.ID, u.Slug, u.Name, u.Category, u.Icon, u.Tagline, u.Description,
		string(resp), string(lead), string(members), u.MeetingInfo, string(req),
		string(join), u.ContactInfo, u.DisplayOrder, u.IsPublished,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteServiceUnit(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.service_units where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func ensureStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilLeadership(in []models.LeadershipEntry) []models.LeadershipEntry {
	if in == nil {
		return []models.LeadershipEntry{}
	}
	return in
}
