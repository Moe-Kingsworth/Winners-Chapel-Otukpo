package store

import (
	"context"
	"database/sql"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

func (s *Postgres) CreateSubmission(ctx context.Context, sub *models.Submission) error {
	var unitID any
	if sub.UnitID != nil && *sub.UnitID != "" {
		unitID = *sub.UnitID
	}
	err := s.db.QueryRowContext(ctx, `
		insert into public.submissions
			(kind, name, message, phone, area, unit_id, unit_name)
		values ($1, $2, $3, $4, $5, $6::uuid, $7)
		returning id::text, status, created_at, updated_at`,
		sub.Kind, sub.Name, sub.Message, sub.Phone, sub.Area, unitID, sub.UnitName,
	).Scan(&sub.ID, &sub.Status, &sub.CreatedAt, &sub.UpdatedAt)
	return mapErr(err)
}

const submissionColumns = `id::text, kind, name, message, phone, area,
	unit_id::text, unit_name, status, admin_notes, created_at, updated_at`

func scanSubmission(scanner interface{ Scan(...any) error }) (models.Submission, error) {
	var sub models.Submission
	var unitID sql.NullString
	err := scanner.Scan(&sub.ID, &sub.Kind, &sub.Name, &sub.Message, &sub.Phone,
		&sub.Area, &unitID, &sub.UnitName, &sub.Status, &sub.AdminNotes,
		&sub.CreatedAt, &sub.UpdatedAt)
	if err != nil {
		return sub, err
	}
	if unitID.Valid {
		id := unitID.String
		sub.UnitID = &id
	}
	return sub, nil
}

func (s *Postgres) ListSubmissions(ctx context.Context, kind, status string) ([]models.Submission, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+submissionColumns+`
		  from public.submissions
		 where ($1 = '' or kind = $1)
		   and ($2 = '' or status = $2)
		 order by created_at desc`, kind, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.Submission{}
	for rows.Next() {
		sub, err := scanSubmission(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, sub)
	}
	return items, rows.Err()
}

func (s *Postgres) UpdateSubmissionReview(ctx context.Context, id, status, adminNotes string) error {
	res, err := s.db.ExecContext(ctx, `
		update public.submissions set status = $2, admin_notes = $3
		where id = $1::uuid`, id, status, adminNotes)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteSubmission(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.submissions where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) ListMedia(ctx context.Context) ([]models.MediaAsset, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id::text, filename, original_name, mime_type, size_bytes,
		       url_path, alt_text, created_by::text, created_at
		  from public.media_assets
		 order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.MediaAsset{}
	for rows.Next() {
		var m models.MediaAsset
		var createdBy sql.NullString
		if err := rows.Scan(&m.ID, &m.Filename, &m.OriginalName, &m.MimeType,
			&m.SizeBytes, &m.URLPath, &m.AltText, &createdBy, &m.CreatedAt); err != nil {
			return nil, err
		}
		if createdBy.Valid {
			id := createdBy.String
			m.CreatedBy = &id
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func (s *Postgres) GetMedia(ctx context.Context, id string) (models.MediaAsset, error) {
	var m models.MediaAsset
	var createdBy sql.NullString
	err := s.db.QueryRowContext(ctx, `
		select id::text, filename, original_name, mime_type, size_bytes,
		       url_path, alt_text, created_by::text, created_at
		  from public.media_assets where id = $1::uuid`, id).Scan(
		&m.ID, &m.Filename, &m.OriginalName, &m.MimeType, &m.SizeBytes,
		&m.URLPath, &m.AltText, &createdBy, &m.CreatedAt)
	if err != nil {
		return m, mapErr(err)
	}
	if createdBy.Valid {
		id := createdBy.String
		m.CreatedBy = &id
	}
	return m, nil
}

func (s *Postgres) CreateMedia(ctx context.Context, m *models.MediaAsset) error {
	var createdBy any
	if m.CreatedBy != nil && *m.CreatedBy != "" {
		createdBy = *m.CreatedBy
	}
	err := s.db.QueryRowContext(ctx, `
		insert into public.media_assets
			(filename, original_name, mime_type, size_bytes, url_path, alt_text, created_by)
		values ($1, $2, $3, $4, $5, $6, $7::uuid)
		returning id::text, created_at`,
		m.Filename, m.OriginalName, m.MimeType, m.SizeBytes, m.URLPath, m.AltText, createdBy,
	).Scan(&m.ID, &m.CreatedAt)
	return mapErr(err)
}

func (s *Postgres) UpdateMediaAlt(ctx context.Context, id, altText string) error {
	res, err := s.db.ExecContext(ctx, `update public.media_assets set alt_text = $2 where id = $1::uuid`, id, altText)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteMedia(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.media_assets where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
