package store

import (
	"context"
	"database/sql"

	"github.com/Moe-Kingsworth/Winners-Chapel-Otukpo/internal/models"
)

const importDocumentColumns = `id::text, kind, filename, original_name, mime_type,
	size_bytes, sha256, storage_path, uploaded_by::text, created_at`

func scanImportDocument(scanner interface{ Scan(...any) error }) (models.ImportDocument, error) {
	var doc models.ImportDocument
	var uploadedBy sql.NullString
	err := scanner.Scan(&doc.ID, &doc.Kind, &doc.Filename, &doc.OriginalName, &doc.MimeType,
		&doc.SizeBytes, &doc.SHA256, &doc.StoragePath, &uploadedBy, &doc.CreatedAt)
	if err != nil {
		return doc, err
	}
	if uploadedBy.Valid {
		id := uploadedBy.String
		doc.UploadedBy = &id
	}
	return doc, nil
}

func (s *Postgres) FindImportDocumentByHash(ctx context.Context, kind, sha256 string) (*models.ImportDocument, error) {
	doc, err := scanImportDocument(s.db.QueryRowContext(ctx, `
		select `+importDocumentColumns+`
		  from public.import_documents
		 where kind = $1 and sha256 = $2`, kind, sha256))
	if err != nil {
		return nil, mapErr(err)
	}
	return &doc, nil
}

func (s *Postgres) CreateImportDocument(ctx context.Context, doc *models.ImportDocument) error {
	var uploadedBy any
	if doc.UploadedBy != nil && *doc.UploadedBy != "" {
		uploadedBy = *doc.UploadedBy
	}
	err := s.db.QueryRowContext(ctx, `
		insert into public.import_documents
			(kind, filename, original_name, mime_type, size_bytes, sha256, storage_path, uploaded_by)
		values ($1, $2, $3, $4, $5, $6, $7, $8::uuid)
		returning id::text, created_at`,
		doc.Kind, doc.Filename, doc.OriginalName, doc.MimeType, doc.SizeBytes,
		doc.SHA256, doc.StoragePath, uploadedBy,
	).Scan(&doc.ID, &doc.CreatedAt)
	return mapErr(err)
}

func (s *Postgres) ListImportDocuments(ctx context.Context) ([]models.ImportDocument, error) {
	rows, err := s.db.QueryContext(ctx, `
		select `+importDocumentColumns+`
		  from public.import_documents
		 order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []models.ImportDocument{}
	for rows.Next() {
		doc, err := scanImportDocument(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, doc)
	}
	return items, rows.Err()
}

func (s *Postgres) GetImportDocument(ctx context.Context, id string) (models.ImportDocument, error) {
	doc, err := scanImportDocument(s.db.QueryRowContext(ctx, `
		select `+importDocumentColumns+`
		  from public.import_documents where id = $1::uuid`, id))
	if err != nil {
		return doc, mapErr(err)
	}
	return doc, nil
}

func (s *Postgres) DeleteImportDocument(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `delete from public.import_documents where id = $1::uuid`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
