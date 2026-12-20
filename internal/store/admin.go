package store

import (
	"context"
	"database/sql"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

func (s *Postgres) GetAdminUserByEmail(ctx context.Context, email string) (models.AdminUser, string, error) {
	var u models.AdminUser
	var hash string
	err := s.db.QueryRowContext(ctx, `
		select id::text, email, name, role, is_active, created_at, updated_at, password_hash
		  from public.admin_users
		 where lower(email) = lower($1)`, email).Scan(
		&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt, &hash)
	if err != nil {
		return u, "", mapErr(err)
	}
	return u, hash, nil
}

func (s *Postgres) GetSession(ctx context.Context, tokenHash string) (*AdminSession, *models.AdminUser, error) {
	var sess AdminSession
	var u models.AdminUser
	err := s.db.QueryRowContext(ctx, `
		select s.id::text, s.admin_user_id::text, s.token_hash, s.csrf_token_hash,
		       s.expires_at, s.ip_address, s.user_agent,
		       u.id::text, u.email, u.name, u.role, u.is_active, u.created_at, u.updated_at
		  from public.admin_sessions s
		  join public.admin_users u on u.id = s.admin_user_id
		 where s.token_hash = $1
		   and s.expires_at > now()
		   and u.is_active = true`, tokenHash).Scan(
		&sess.ID, &sess.AdminUserID, &sess.TokenHash, &sess.CSRFTokenHash,
		&sess.ExpiresAt, &sess.IPAddress, &sess.UserAgent,
		&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, nil, mapErr(err)
	}
	return &sess, &u, nil
}

func (s *Postgres) TouchSession(ctx context.Context, sessionID string) error {
	_, err := s.db.ExecContext(ctx, `update public.admin_sessions set last_used_at = now() where id = $1::uuid`, sessionID)
	return mapErr(err)
}

func (s *Postgres) CreateSession(ctx context.Context, session *AdminSession) error {
	err := s.db.QueryRowContext(ctx, `
		insert into public.admin_sessions
			(admin_user_id, token_hash, csrf_token_hash, expires_at, ip_address, user_agent)
		values ($1::uuid, $2, $3, $4, $5, $6)
		returning id::text`,
		session.AdminUserID, session.TokenHash, session.CSRFTokenHash,
		session.ExpiresAt, session.IPAddress, session.UserAgent,
	).Scan(&session.ID)
	return mapErr(err)
}

func (s *Postgres) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `delete from public.admin_sessions where token_hash = $1`, tokenHash)
	return mapErr(err)
}

func (s *Postgres) DeleteSessionsForAdminUser(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `delete from public.admin_sessions where admin_user_id = $1::uuid`, userID)
	return mapErr(err)
}

func (s *Postgres) DeleteExpiredSessions(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `delete from public.admin_sessions where expires_at < now()`)
	return mapErr(err)
}

func (s *Postgres) ListAdminUsers(ctx context.Context) ([]models.AdminUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id::text, email, name, role, is_active, created_at, updated_at
		  from public.admin_users order by created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.AdminUser{}
	for rows.Next() {
		var u models.AdminUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	return items, rows.Err()
}

func (s *Postgres) GetAdminUser(ctx context.Context, id string) (models.AdminUser, error) {
	var u models.AdminUser
	err := s.db.QueryRowContext(ctx, `
		select id::text, email, name, role, is_active, created_at, updated_at
		  from public.admin_users where id = $1::uuid`, id).Scan(
		&u.ID, &u.Email, &u.Name, &u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return u, mapErr(err)
	}
	return u, nil
}

func (s *Postgres) CreateAdminUser(ctx context.Context, u *models.AdminUser, passwordHash string) error {
	err := s.db.QueryRowContext(ctx, `
		insert into public.admin_users (email, name, role, password_hash, is_active)
		values ($1, $2, $3, $4, $5)
		returning id::text, created_at, updated_at`,
		u.Email, u.Name, u.Role, passwordHash, u.IsActive,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	return mapErr(err)
}

func (s *Postgres) UpdateAdminUser(ctx context.Context, u *models.AdminUser, passwordHash *string) error {
	var hash any
	if passwordHash != nil {
		hash = *passwordHash
	}
	res, err := s.db.ExecContext(ctx, `
		update public.admin_users set
			email = $2, name = $3, role = $4, is_active = $5,
			password_hash = coalesce($6, password_hash)
		where id = $1::uuid`,
		u.ID, u.Email, u.Name, u.Role, u.IsActive, hash,
	)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) DeleteAdminUser(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.admin_users where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

var _ = sql.ErrNoRows
