package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

const announcementColumns = `id::text, label, title, body, slide_type, bg_variant,
	items, subtitle, image_url, is_published, published_at, display_order,
	archived_at, created_at, updated_at`

func scanAnnouncement(scanner interface{ Scan(...any) error }) (models.Announcement, error) {
	var a models.Announcement
	var itemsRaw []byte
	var publishedAt sql.NullTime
	var archivedAt sql.NullTime
	err := scanner.Scan(&a.ID, &a.Label, &a.Title, &a.Body, &a.SlideType,
		&a.BGVariant, &itemsRaw, &a.Subtitle, &a.ImageURL, &a.IsPublished,
		&publishedAt, &a.DisplayOrder, &archivedAt, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return a, err
	}
	if err := decodeJSON(itemsRaw, &a.Items); err != nil {
		return a, err
	}
	if a.Items == nil {
		a.Items = [][]string{}
	}
	if publishedAt.Valid {
		t := publishedAt.Time
		a.PublishedAt = &t
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		a.ArchivedAt = &t
	}
	return a, nil
}

func (s *Postgres) ListAnnouncements(ctx context.Context, publishedOnly bool) ([]models.Announcement, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+announcementColumns+`
		  from public.announcements
		 where (not $1 or (is_published and archived_at is null))
		 order by display_order, created_at`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.Announcement{}
	for rows.Next() {
		a, err := scanAnnouncement(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}

func (s *Postgres) GetAnnouncement(ctx context.Context, id string) (models.Announcement, error) {
	a, err := scanAnnouncement(s.db.QueryRowContext(ctx,
		`select `+announcementColumns+` from public.announcements where id = $1::uuid`, id))
	if err != nil {
		return a, mapErr(err)
	}
	return a, nil
}

func (s *Postgres) CreateAnnouncement(ctx context.Context, a *models.Announcement) error {
	items, err := mustJSON(nonNilPairs(a.Items))
	if err != nil {
		return err
	}
	a.PublishedAt = boolFromPublished(a.IsPublished, a.PublishedAt)
	var publishedAt sql.NullTime
	var archivedAt sql.NullTime
	err = s.db.QueryRowContext(ctx, `
		insert into public.announcements
			(label, title, body, slide_type, bg_variant, items, subtitle, image_url,
			 is_published, published_at, display_order)
		values ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10, $11)
		returning `+announcementColumns,
		a.Label, a.Title, a.Body, a.SlideType, a.BGVariant, string(items),
		a.Subtitle, a.ImageURL, a.IsPublished, nullableTime(a.PublishedAt), a.DisplayOrder,
	).Scan(&a.ID, &a.Label, &a.Title, &a.Body, &a.SlideType, &a.BGVariant,
		&items, &a.Subtitle, &a.ImageURL, &a.IsPublished, &publishedAt,
		&a.DisplayOrder, &archivedAt, &a.CreatedAt, &a.UpdatedAt)
	if publishedAt.Valid {
		t := publishedAt.Time
		a.PublishedAt = &t
	} else {
		a.PublishedAt = nil
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		a.ArchivedAt = &t
	}
	return mapErr(err)
}

func (s *Postgres) UpdateAnnouncement(ctx context.Context, a *models.Announcement) error {
	items, err := mustJSON(nonNilPairs(a.Items))
	if err != nil {
		return err
	}
	a.PublishedAt = boolFromPublished(a.IsPublished, a.PublishedAt)
	res, err := s.db.ExecContext(ctx, `
		update public.announcements set
			label = $2, title = $3, body = $4, slide_type = $5, bg_variant = $6,
			items = $7::jsonb, subtitle = $8, image_url = $9, is_published = $10,
			published_at = $11, display_order = $12,
			archived_at = case when $10 then null else archived_at end
		where id = $1::uuid`,
		a.ID, a.Label, a.Title, a.Body, a.SlideType, a.BGVariant, string(items),
		a.Subtitle, a.ImageURL, a.IsPublished, nullableTime(a.PublishedAt), a.DisplayOrder,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteAnnouncement(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.announcements where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func nonNilPairs(in [][]string) [][]string {
	if in == nil {
		return [][]string{}
	}
	return in
}

const hymnColumns = `id::text, number, title, author, group_label, verses, refrain,
	is_published, display_order, archived_at, created_at, updated_at`

func scanHymn(scanner interface{ Scan(...any) error }) (models.Hymn, error) {
	var h models.Hymn
	var versesRaw []byte
	var archivedAt sql.NullTime
	err := scanner.Scan(&h.ID, &h.Number, &h.Title, &h.Author, &h.GroupLabel,
		&versesRaw, &h.Refrain, &h.IsPublished, &h.DisplayOrder, &archivedAt, &h.CreatedAt, &h.UpdatedAt)
	if err != nil {
		return h, err
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		h.ArchivedAt = &t
	}
	if err := decodeJSON(versesRaw, &h.Verses); err != nil {
		return h, err
	}
	if h.Verses == nil {
		h.Verses = []string{}
	}
	return h, nil
}

func (s *Postgres) ListHymns(ctx context.Context, publishedOnly bool) ([]models.Hymn, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+hymnColumns+`
		  from public.hymns
		 where (not $1 or (is_published and archived_at is null))
		 order by display_order, number`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.Hymn{}
	for rows.Next() {
		h, err := scanHymn(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, h)
	}
	return items, rows.Err()
}

func (s *Postgres) GetHymn(ctx context.Context, id string) (models.Hymn, error) {
	h, err := scanHymn(s.db.QueryRowContext(ctx,
		`select `+hymnColumns+` from public.hymns where id = $1::uuid`, id))
	if err != nil {
		return h, mapErr(err)
	}
	return h, nil
}

func (s *Postgres) CreateHymn(ctx context.Context, h *models.Hymn) error {
	verses, err := mustJSON(ensureStrings(h.Verses))
	if err != nil {
		return err
	}
	var archivedAt sql.NullTime
	err = s.db.QueryRowContext(ctx, `
		insert into public.hymns
			(number, title, author, group_label, verses, refrain, is_published, display_order)
		values ($1, $2, $3, $4, $5::jsonb, $6, $7, $8)
		returning `+hymnColumns,
		h.Number, h.Title, h.Author, h.GroupLabel, string(verses), h.Refrain,
		h.IsPublished, h.DisplayOrder,
	).Scan(&h.ID, &h.Number, &h.Title, &h.Author, &h.GroupLabel, &verses,
		&h.Refrain, &h.IsPublished, &h.DisplayOrder, &archivedAt, &h.CreatedAt, &h.UpdatedAt)
	if archivedAt.Valid {
		t := archivedAt.Time
		h.ArchivedAt = &t
	}
	return mapErr(err)
}

func (s *Postgres) UpdateHymn(ctx context.Context, h *models.Hymn) error {
	verses, err := mustJSON(ensureStrings(h.Verses))
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
		update public.hymns set
			number = $2, title = $3, author = $4, group_label = $5,
			verses = $6::jsonb, refrain = $7, is_published = $8, display_order = $9,
			archived_at = case when $8 then null else archived_at end
		where id = $1::uuid`,
		h.ID, h.Number, h.Title, h.Author, h.GroupLabel, string(verses),
		h.Refrain, h.IsPublished, h.DisplayOrder,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteHymn(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.hymns where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const eventColumns = `id::text, title, description, starts_at, ends_at,
	location, image_url, is_published, archived_at, created_at, updated_at`

func scanEvent(scanner interface{ Scan(...any) error }) (models.Event, error) {
	var e models.Event
	var endsAt sql.NullTime
	var archivedAt sql.NullTime
	err := scanner.Scan(&e.ID, &e.Title, &e.Description, &e.StartsAt, &endsAt,
		&e.Location, &e.ImageURL, &e.IsPublished, &archivedAt, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return e, err
	}
	if endsAt.Valid {
		t := endsAt.Time
		e.EndsAt = &t
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		e.ArchivedAt = &t
	}
	return e, nil
}

func (s *Postgres) ListEvents(ctx context.Context, publishedOnly bool) ([]models.Event, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+eventColumns+`
		  from public.events
		 where (not $1 or (is_published and archived_at is null))
		 order by starts_at`, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Postgres) GetEvent(ctx context.Context, id string) (models.Event, error) {
	e, err := scanEvent(s.db.QueryRowContext(ctx,
		`select `+eventColumns+` from public.events where id = $1::uuid`, id))
	if err != nil {
		return e, mapErr(err)
	}
	return e, nil
}

func (s *Postgres) CreateEvent(ctx context.Context, e *models.Event) error {
	var endsAt sql.NullTime
	var archivedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		insert into public.events
			(title, description, starts_at, ends_at, location, image_url, is_published)
		values ($1, $2, $3, $4, $5, $6, $7)
		returning `+eventColumns,
		e.Title, e.Description, e.StartsAt, nullableTime(e.EndsAt), e.Location,
		e.ImageURL, e.IsPublished,
	).Scan(&e.ID, &e.Title, &e.Description, &e.StartsAt, &endsAt, &e.Location,
		&e.ImageURL, &e.IsPublished, &archivedAt, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return mapErr(err)
	}
	if endsAt.Valid {
		t := endsAt.Time
		e.EndsAt = &t
	} else {
		e.EndsAt = nil
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		e.ArchivedAt = &t
	}
	return nil
}

func (s *Postgres) UpdateEvent(ctx context.Context, e *models.Event) error {
	res, err := s.db.ExecContext(ctx, `
		update public.events set
			title = $2, description = $3, starts_at = $4, ends_at = $5,
			location = $6, image_url = $7, is_published = $8,
			archived_at = case when $8 then null else archived_at end
		where id = $1::uuid`,
		e.ID, e.Title, e.Description, e.StartsAt, nullableTime(e.EndsAt),
		e.Location, e.ImageURL, e.IsPublished,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteEvent(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.events where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

var _ = time.Time{}
