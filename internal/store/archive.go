package store

import (
	"context"
	"fmt"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

type contentTable struct {
	table          string
	hasPublishedAt bool
}

var contentTables = map[string]contentTable{
	"programmes":       {table: "weekly_programmes"},
	"service-units":    {table: "service_units"},
	"announcements":    {table: "announcements", hasPublishedAt: true},
	"prayer-bulletins": {table: "prayer_bulletins", hasPublishedAt: true},
	"hymns":            {table: "hymns"},
	"events":           {table: "events"},
}

func lookupContentTable(resource string) (contentTable, error) {
	table, ok := contentTables[resource]
	if !ok {
		return contentTable{}, fmt.Errorf("%w: unknown content resource %q", ErrNotFound, resource)
	}
	return table, nil
}

// SetContentArchived archives and unpublishes a content row, or restores an
// archived row to draft state. It never restores publication automatically.
func (s *Postgres) SetContentArchived(ctx context.Context, resource, id string, archived bool) error {
	table, err := lookupContentTable(resource)
	if err != nil {
		return err
	}
	var res interface{ RowsAffected() (int64, error) }
	if archived {
		query := fmt.Sprintf(`update public.%s set archived_at = coalesce(archived_at, now()), is_published = false`, table.table)
		if table.hasPublishedAt {
			query += `, published_at = null`
		}
		query += ` where id = $1::uuid`
		result, execErr := s.db.ExecContext(ctx, query, id)
		if execErr != nil {
			return mapErr(execErr)
		}
		res = result
	} else {
		result, execErr := s.db.ExecContext(ctx,
			fmt.Sprintf(`update public.%s set archived_at = null where id = $1::uuid`, table.table), id)
		if execErr != nil {
			return mapErr(execErr)
		}
		res = result
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetContentPublished publishes or unpublishes a content row. Publishing
// clears any archived state; unpublishing leaves the row as a draft.
func (s *Postgres) SetContentPublished(ctx context.Context, resource, id string, published bool) error {
	table, err := lookupContentTable(resource)
	if err != nil {
		return err
	}
	var result interface{ RowsAffected() (int64, error) }
	if published {
		query := fmt.Sprintf(`update public.%s set is_published = true, archived_at = null`, table.table)
		if table.hasPublishedAt {
			query += `, published_at = coalesce(published_at, now())`
		}
		query += ` where id = $1::uuid`
		res, execErr := s.db.ExecContext(ctx, query, id)
		if execErr != nil {
			return mapErr(execErr)
		}
		result = res
	} else {
		query := fmt.Sprintf(`update public.%s set is_published = false`, table.table)
		if table.hasPublishedAt {
			query += `, published_at = null`
		}
		query += ` where id = $1::uuid`
		res, execErr := s.db.ExecContext(ctx, query, id)
		if execErr != nil {
			return mapErr(execErr)
		}
		result = res
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Postgres) GetAdminDashboard(ctx context.Context) (*models.AdminDashboard, error) {
	dashboard := &models.AdminDashboard{}
	type countRow struct {
		total, published, draft, archived int
	}
	counts := map[string]contentTable{
		"programmes":       {table: "weekly_programmes"},
		"service_units":    {table: "service_units"},
		"announcements":    {table: "announcements"},
		"prayer_bulletins": {table: "prayer_bulletins"},
		"hymns":            {table: "hymns"},
		"events":           {table: "events"},
	}
	results := map[string]models.ContentCounts{}
	for name, table := range counts {
		var row countRow
		query := fmt.Sprintf(`
			select count(*)::int,
			       count(*) filter (where is_published and archived_at is null)::int,
			       count(*) filter (where not is_published and archived_at is null)::int,
			       count(*) filter (where archived_at is not null)::int
			  from public.%s`, table.table)
		if err := s.db.QueryRowContext(ctx, query).Scan(&row.total, &row.published, &row.draft, &row.archived); err != nil {
			return nil, err
		}
		results[name] = models.ContentCounts{Total: row.total, Published: row.published, Draft: row.draft, Archived: row.archived}
	}
	dashboard.Programmes = results["programmes"]
	dashboard.ServiceUnits = results["service_units"]
	dashboard.Announcements = results["announcements"]
	dashboard.PrayerBulletins = results["prayer_bulletins"]
	dashboard.Hymns = results["hymns"]
	dashboard.Events = results["events"]
	if err := s.db.QueryRowContext(ctx, `select count(*) filter (where status = 'new')::int, count(*)::int from public.submissions`).
		Scan(&dashboard.SubmissionsNew, &dashboard.SubmissionsTotal); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `select count(*)::int from public.media_assets`).Scan(&dashboard.MediaAssets); err != nil {
		return nil, err
	}
	if err := s.db.QueryRowContext(ctx, `select count(*)::int from public.import_documents`).Scan(&dashboard.ImportDocuments); err != nil {
		return nil, err
	}
	return dashboard, nil
}
