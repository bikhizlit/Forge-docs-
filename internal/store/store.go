package store

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"docuforge-ai/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type Store struct{ Pool *pgxpool.Pool }

type Client struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	BrandColor string    `json:"brandColor"`
	LogoURL    string    `json:"logoUrl"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type TemplateRecord struct {
	ID           string         `json:"id"`
	ClientID     *string        `json:"clientId,omitempty"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	DocumentType string         `json:"documentType"`
	Template     model.Template `json:"template"`
	Version      int            `json:"version"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

type TemplateVersion struct {
	ID        string         `json:"id"`
	Version   int            `json:"version"`
	Template  model.Template `json:"template"`
	CreatedAt time.Time      `json:"createdAt"`
}

type AnalysisJobRef struct {
	ID         string
	DocumentID string
}

type AnalysisJob struct {
	ID           string          `json:"id"`
	DocumentID   string          `json:"documentId"`
	Status       string          `json:"status"`
	Provider     string          `json:"provider"`
	TemplateID   *string         `json:"templateId,omitempty"`
	Result       json.RawMessage `json:"result,omitempty"`
	ErrorMessage string          `json:"errorMessage,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	StartedAt    *time.Time      `json:"startedAt,omitempty"`
	CompletedAt  *time.Time      `json:"completedAt,omitempty"`
}

type DocumentRecord struct {
	ID               string    `json:"id"`
	ClientID         *string   `json:"clientId,omitempty"`
	OriginalFilename string    `json:"originalFilename"`
	MimeType         string    `json:"mimeType"`
	FileSize         int64     `json:"fileSize"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"createdAt"`
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{Pool: pool}, nil
}

func (s *Store) Close() { s.Pool.Close() }

func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	for _, name := range files {
		body, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func (s *Store) CreateClient(ctx context.Context, c Client) (Client, error) {
	err := s.Pool.QueryRow(ctx, `INSERT INTO clients (id,name,email,brand_color,logo_url) VALUES ($1,$2,$3,$4,$5) RETURNING created_at,updated_at`, c.ID, c.Name, c.Email, c.BrandColor, c.LogoURL).Scan(&c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Store) ListClients(ctx context.Context) ([]Client, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,email,brand_color,logo_url,created_at,updated_at FROM clients ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Client{}
	for rows.Next() {
		var c Client
		if err := rows.Scan(&c.ID, &c.Name, &c.Email, &c.BrandColor, &c.LogoURL, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateTemplate(ctx context.Context, id string, clientID *string, t model.Template, documentType string) (TemplateRecord, error) {
	body, err := json.Marshal(t)
	if err != nil {
		return TemplateRecord{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return TemplateRecord{}, err
	}
	defer tx.Rollback(ctx)
	var r TemplateRecord
	err = tx.QueryRow(ctx, `INSERT INTO templates (id,client_id,name,description,document_type,schema_json,version) VALUES ($1,$2,$3,$4,$5,$6,1) RETURNING created_at,updated_at`, id, clientID, t.Name, t.Description, documentType, body).Scan(&r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return TemplateRecord{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO template_versions (id,template_id,version,schema_json) VALUES ($1,$2,1,$3)`, newID(), id, body); err != nil {
		return TemplateRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TemplateRecord{}, err
	}
	r.ID = id
	r.ClientID = clientID
	r.Name = t.Name
	r.Description = t.Description
	r.DocumentType = documentType
	r.Template = t
	r.Version = 1
	return r, nil
}

func (s *Store) GetTemplate(ctx context.Context, id string) (TemplateRecord, error) {
	var r TemplateRecord
	var body []byte
	var clientID *string
	err := s.Pool.QueryRow(ctx, `SELECT id,client_id,name,description,document_type,schema_json,version,created_at,updated_at FROM templates WHERE id=$1`, id).Scan(&r.ID, &clientID, &r.Name, &r.Description, &r.DocumentType, &body, &r.Version, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return r, err
	}
	r.ClientID = clientID
	if err := json.Unmarshal(body, &r.Template); err != nil {
		return r, err
	}
	return r, nil
}

func (s *Store) ListTemplates(ctx context.Context, clientID string) ([]TemplateRecord, error) {
	query := `SELECT id,client_id,name,description,document_type,schema_json,version,created_at,updated_at FROM templates`
	args := []any{}
	if clientID != "" {
		query += ` WHERE client_id=$1`
		args = append(args, clientID)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateRecord{}
	for rows.Next() {
		var r TemplateRecord
		var body []byte
		var cid *string
		if err := rows.Scan(&r.ID, &cid, &r.Name, &r.Description, &r.DocumentType, &body, &r.Version, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.ClientID = cid
		if err := json.Unmarshal(body, &r.Template); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateTemplate(ctx context.Context, id string, clientID *string, t model.Template, documentType string) (TemplateRecord, error) {
	body, err := json.Marshal(t)
	if err != nil {
		return TemplateRecord{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return TemplateRecord{}, err
	}
	defer tx.Rollback(ctx)
	var r TemplateRecord
	var cid *string
	err = tx.QueryRow(ctx, `UPDATE templates SET client_id=COALESCE($6,client_id),name=$2,description=$3,document_type=$4,schema_json=$5,version=version+1,updated_at=NOW() WHERE id=$1 RETURNING id,client_id,name,description,document_type,version,created_at,updated_at`, id, t.Name, t.Description, documentType, body, clientID).Scan(&r.ID, &cid, &r.Name, &r.Description, &r.DocumentType, &r.Version, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return r, err
	}
	r.ClientID = cid
	r.Template = t
	if _, err = tx.Exec(ctx, `INSERT INTO template_versions (id,template_id,version,schema_json) VALUES ($1,$2,$3,$4)`, newID(), id, r.Version, body); err != nil {
		return r, err
	}
	if err = tx.Commit(ctx); err != nil {
		return r, err
	}
	return r, nil
}

func (s *Store) ListTemplateVersions(ctx context.Context, id string) ([]TemplateVersion, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,version,schema_json,created_at FROM template_versions WHERE template_id=$1 ORDER BY version DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateVersion{}
	for rows.Next() {
		var v TemplateVersion
		var body []byte
		if err := rows.Scan(&v.ID, &v.Version, &body, &v.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &v.Template); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) CreateDocument(ctx context.Context, d DocumentRecord, storagePath string) (DocumentRecord, error) {
	err := s.Pool.QueryRow(ctx, `INSERT INTO documents (id,client_id,original_filename,storage_path,mime_type,file_size,status) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, d.ID, d.ClientID, d.OriginalFilename, storagePath, d.MimeType, d.FileSize, d.Status).Scan(&d.CreatedAt)
	return d, err
}

func (s *Store) ListDocuments(ctx context.Context) ([]DocumentRecord, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,client_id,original_filename,mime_type,file_size,status,created_at FROM documents ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocumentRecord{}
	for rows.Next() {
		var d DocumentRecord
		if err := rows.Scan(&d.ID, &d.ClientID, &d.OriginalFilename, &d.MimeType, &d.FileSize, &d.Status, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDocumentPath(ctx context.Context, id string) (string, DocumentRecord, error) {
	var path string
	var d DocumentRecord
	err := s.Pool.QueryRow(ctx, `SELECT id,client_id,original_filename,storage_path,mime_type,file_size,status,created_at FROM documents WHERE id=$1`, id).Scan(&d.ID, &d.ClientID, &d.OriginalFilename, &path, &d.MimeType, &d.FileSize, &d.Status, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", d, pgx.ErrNoRows
	}
	return path, d, err
}

func NewID() string { return newID() }

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	hex := fmt.Sprintf("%x", b)
	return hex[:8] + "-" + hex[8:12] + "-" + hex[12:16] + "-" + hex[16:20] + "-" + hex[20:]
}

func (s *Store) CreateAnalysisJob(ctx context.Context, id, documentID, provider string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO analysis_jobs (id,document_id,status,provider) VALUES ($1,$2,'queued',$3)`, id, documentID, provider); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET status='queued' WHERE id=$1`, documentID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) StartAnalysisJob(ctx context.Context, id string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var documentID string
	err = tx.QueryRow(ctx, `UPDATE analysis_jobs SET status='running',started_at=NOW() WHERE id=$1 AND status='queued' RETURNING document_id`, id).Scan(&documentID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET status='analyzing' WHERE id=$1`, documentID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) CompleteAnalysisJob(ctx context.Context, id string, resultJSON []byte, template model.Template, documentType string) (TemplateRecord, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return TemplateRecord{}, err
	}
	defer tx.Rollback(ctx)

	var documentID string
	var clientID *string
	if err := tx.QueryRow(ctx, `SELECT j.document_id,d.client_id FROM analysis_jobs j JOIN documents d ON d.id=j.document_id WHERE j.id=$1 FOR UPDATE OF j`, id).Scan(&documentID, &clientID); err != nil {
		return TemplateRecord{}, err
	}

	templateID := newID()
	templateJSON, err := json.Marshal(template)
	if err != nil {
		return TemplateRecord{}, err
	}
	var record TemplateRecord
	err = tx.QueryRow(ctx, `INSERT INTO templates (id,client_id,name,description,document_type,schema_json,version) VALUES ($1,$2,$3,$4,$5,$6,1) RETURNING created_at,updated_at`, templateID, clientID, template.Name, template.Description, documentType, templateJSON).Scan(&record.CreatedAt, &record.UpdatedAt)
	if err != nil {
		return TemplateRecord{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO template_versions (id,template_id,version,schema_json) VALUES ($1,$2,1,$3)`, newID(), templateID, templateJSON); err != nil {
		return TemplateRecord{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE analysis_jobs SET status='succeeded',result_json=$2,template_id=$3,error_message='',completed_at=NOW() WHERE id=$1`, id, resultJSON, templateID); err != nil {
		return TemplateRecord{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET status='analyzed' WHERE id=$1`, documentID); err != nil {
		return TemplateRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return TemplateRecord{}, err
	}

	record.ID = templateID
	record.ClientID = clientID
	record.Name = template.Name
	record.Description = template.Description
	record.DocumentType = documentType
	record.Template = template
	record.Version = 1
	return record, nil
}

func (s *Store) FailAnalysisJob(ctx context.Context, id, message string) error {
	if len(message) > 1000 {
		message = message[:1000]
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var documentID string
	if err := tx.QueryRow(ctx, `UPDATE analysis_jobs SET status='failed',error_message=$2,completed_at=NOW() WHERE id=$1 RETURNING document_id`, id, message).Scan(&documentID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET status='failed' WHERE id=$1`, documentID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) GetAnalysisJob(ctx context.Context, id string) (AnalysisJob, error) {
	var job AnalysisJob
	var result []byte
	var templateID *string
	var startedAt, completedAt *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT id,document_id,status,provider,template_id,result_json,error_message,created_at,started_at,completed_at FROM analysis_jobs WHERE id=$1`, id).Scan(&job.ID, &job.DocumentID, &job.Status, &job.Provider, &templateID, &result, &job.ErrorMessage, &job.CreatedAt, &startedAt, &completedAt)
	if err != nil {
		return job, err
	}
	job.TemplateID = templateID
	job.StartedAt = startedAt
	job.CompletedAt = completedAt
	if len(result) > 0 {
		job.Result = json.RawMessage(result)
	}
	return job, nil
}

func (s *Store) RequeueInterruptedAnalysisJobs(ctx context.Context) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE analysis_jobs SET status='queued',started_at=NULL WHERE status='running'`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET status='queued' WHERE id IN (SELECT document_id FROM analysis_jobs WHERE status='queued')`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListQueuedAnalysisJobs(ctx context.Context) ([]AnalysisJobRef, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,document_id FROM analysis_jobs WHERE status='queued' ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []AnalysisJobRef{}
	for rows.Next() {
		var job AnalysisJobRef
		if err := rows.Scan(&job.ID, &job.DocumentID); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}
