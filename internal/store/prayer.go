package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

const bulletinColumns = `id::text, title, to_char(week_start, 'YYYY-MM-DD'),
	to_char(week_end, 'YYYY-MM-DD'), guidelines, is_published, published_at,
	archived_at, created_at, updated_at`

func scanBulletin(scanner interface{ Scan(...any) error }) (models.PrayerBulletin, error) {
	var b models.PrayerBulletin
	var publishedAt sql.NullTime
	var archivedAt sql.NullTime
	err := scanner.Scan(&b.ID, &b.Title, &b.WeekStart, &b.WeekEnd, &b.Guidelines,
		&b.IsPublished, &publishedAt, &archivedAt, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return b, err
	}
	if publishedAt.Valid {
		t := publishedAt.Time
		b.PublishedAt = &t
	}
	if archivedAt.Valid {
		t := archivedAt.Time
		b.ArchivedAt = &t
	}
	b.Days = []models.PrayerDay{}
	return b, nil
}

func (s *Postgres) ListPrayerBulletins(ctx context.Context, publishedOnly bool) ([]models.PrayerBulletin, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+bulletinColumns+`
		  from public.prayer_bulletins
		 where (not $1 or (is_published and archived_at is null))
		 order by week_start desc, created_at desc`, publishedOnly)
	if err != nil {
		return nil, err
	}
	var bulletins []models.PrayerBulletin
	for rows.Next() {
		b, err := scanBulletin(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		bulletins = append(bulletins, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	for i := range bulletins {
		days, err := s.prayerDays(ctx, bulletins[i].ID)
		if err != nil {
			return nil, err
		}
		bulletins[i].Days = days
	}
	if bulletins == nil {
		bulletins = []models.PrayerBulletin{}
	}
	return bulletins, nil
}

func (s *Postgres) GetCurrentPrayerBulletin(ctx context.Context) (*models.PrayerBulletin, error) {
	b, err := scanBulletin(s.db.QueryRowContext(ctx, `
		select `+bulletinColumns+`
		  from public.prayer_bulletins
		 where is_published and archived_at is null
		 order by week_start desc, created_at desc
		 limit 1`))
	if err != nil {
		return nil, mapErr(err)
	}
	days, err := s.prayerDays(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	b.Days = days
	return &b, nil
}

func (s *Postgres) GetPrayerBulletin(ctx context.Context, id string) (models.PrayerBulletin, error) {
	b, err := scanBulletin(s.db.QueryRowContext(ctx,
		`select `+bulletinColumns+` from public.prayer_bulletins where id = $1::uuid`, id))
	if err != nil {
		return b, mapErr(err)
	}
	days, err := s.prayerDays(ctx, b.ID)
	if err != nil {
		return b, err
	}
	b.Days = days
	return b, nil
}

func (s *Postgres) prayerDays(ctx context.Context, bulletinID string) ([]models.PrayerDay, error) {
	rows, err := s.db.QueryContext(ctx, `
		select d.id::text, d.day_name, to_char(d.day_date, 'YYYY-MM-DD'),
		       d.theme, d.display_order,
		       coalesce(p.id::text, ''), coalesce(p.prayer_text, ''),
		       coalesce(p.scripture_ref, ''), coalesce(p.scripture_text, ''),
		       coalesce(p.display_order, 0)
		  from public.prayer_days d
		  left join public.prayer_points p on p.day_id = d.id
		 where d.bulletin_id = $1::uuid
		 order by d.display_order, d.day_date, p.display_order`, bulletinID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	days := []models.PrayerDay{}
	index := map[string]int{}
	for rows.Next() {
		var day models.PrayerDay
		var point models.PrayerPoint
		if err := rows.Scan(&day.ID, &day.DayName, &day.DayDate, &day.Theme,
			&day.DisplayOrder, &point.ID, &point.PrayerText, &point.ScriptureRef,
			&point.ScriptureText, &point.DisplayOrder); err != nil {
			return nil, err
		}
		idx, ok := index[day.ID]
		if !ok {
			day.Points = []models.PrayerPoint{}
			days = append(days, day)
			idx = len(days) - 1
			index[day.ID] = idx
		}
		if point.ID != "" {
			days[idx].Points = append(days[idx].Points, point)
		}
	}
	return days, rows.Err()
}

func (s *Postgres) CreatePrayerBulletin(ctx context.Context, b *models.PrayerBulletin) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	b.PublishedAt = boolFromPublished(b.IsPublished, b.PublishedAt)
	err = tx.QueryRowContext(ctx, `
		insert into public.prayer_bulletins
			(title, week_start, week_end, guidelines, is_published, published_at)
		values ($1, $2::date, $3::date, $4, $5, $6)
		returning id::text, created_at, updated_at`,
		b.Title, b.WeekStart, b.WeekEnd, b.Guidelines, b.IsPublished, nullableTime(b.PublishedAt),
	).Scan(&b.ID, &b.CreatedAt, &b.UpdatedAt)
	if err != nil {
		return mapErr(err)
	}
	if err := insertPrayerDays(ctx, tx, b); err != nil {
		return mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	saved, err := s.GetPrayerBulletin(ctx, b.ID)
	if err != nil {
		return err
	}
	*b = saved
	return nil
}

func (s *Postgres) UpdatePrayerBulletin(ctx context.Context, b *models.PrayerBulletin) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	b.PublishedAt = boolFromPublished(b.IsPublished, b.PublishedAt)
	res, err := tx.ExecContext(ctx, `
		update public.prayer_bulletins set
			title = $2, week_start = $3::date, week_end = $4::date,
			guidelines = $5, is_published = $6, published_at = $7,
			archived_at = case when $6 then null else archived_at end
		where id = $1::uuid`,
		b.ID, b.Title, b.WeekStart, b.WeekEnd, b.Guidelines, b.IsPublished, nullableTime(b.PublishedAt),
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `delete from public.prayer_days where bulletin_id = $1::uuid`, b.ID); err != nil {
		return mapErr(err)
	}
	if err := insertPrayerDays(ctx, tx, b); err != nil {
		return mapErr(err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	saved, err := s.GetPrayerBulletin(ctx, b.ID)
	if err != nil {
		return err
	}
	*b = saved
	return nil
}

func insertPrayerDays(ctx context.Context, tx *sql.Tx, b *models.PrayerBulletin) error {
	for i := range b.Days {
		day := &b.Days[i]
		if day.DisplayOrder == 0 && i > 0 {
			day.DisplayOrder = i
		}
		err := tx.QueryRowContext(ctx, `
			insert into public.prayer_days
				(bulletin_id, day_name, day_date, theme, display_order)
			values ($1::uuid, $2, $3::date, $4, $5)
			returning id::text`,
			b.ID, day.DayName, day.DayDate, day.Theme, day.DisplayOrder,
		).Scan(&day.ID)
		if err != nil {
			return err
		}
		for j := range day.Points {
			point := &day.Points[j]
			if point.DisplayOrder == 0 && j > 0 {
				point.DisplayOrder = j
			}
			err := tx.QueryRowContext(ctx, `
				insert into public.prayer_points
					(day_id, prayer_text, scripture_ref, scripture_text, display_order)
				values ($1::uuid, $2, $3, $4, $5)
				returning id::text`,
				day.ID, point.PrayerText, point.ScriptureRef, point.ScriptureText, point.DisplayOrder,
			).Scan(&point.ID)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Postgres) DeletePrayerBulletin(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.prayer_bulletins where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

var _ = errors.Is
