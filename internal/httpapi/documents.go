package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"docuforge-ai/internal/analysis"
	"docuforge-ai/internal/store"

	"github.com/jackc/pgx/v5"
)

const maxUploadSize = 20 << 20

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListDocuments(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list documents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) uploadDocument(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+(1<<20))
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		writeError(w, http.StatusBadRequest, "upload must be a multipart form and cannot exceed 20 MB")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()
	if header.Size > maxUploadSize {
		writeError(w, http.StatusRequestEntityTooLarge, "file cannot exceed 20 MB")
		return
	}
	buffer := make([]byte, 512)
	n, readErr := file.Read(buffer)
	if readErr != nil && readErr != io.EOF {
		writeError(w, http.StatusBadRequest, "could not read uploaded file")
		return
	}
	contentType := detectSupportedUploadType(buffer[:n])
	if contentType == "" {
		writeError(w, http.StatusUnsupportedMediaType, "supported file types are PDF, JPG, PNG, and WEBP")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, "could not process uploaded file")
		return
	}

	id := store.NewID()
	ext := extensionFor(contentType)
	path := filepath.Join(s.config.UploadDir, id+strings.ToLower(ext))
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not store uploaded file")
		return
	}
	size, copyErr := io.Copy(out, io.LimitReader(file, maxUploadSize+1))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil || size > maxUploadSize {
		_ = os.Remove(path)
		writeError(w, http.StatusInternalServerError, "could not save uploaded file")
		return
	}
	var clientID *string
	if raw := strings.TrimSpace(r.FormValue("client_id")); raw != "" {
		clientID = &raw
	}
	doc, err := s.store.CreateDocument(r.Context(), store.DocumentRecord{ID: id, ClientID: clientID, OriginalFilename: filepath.Base(header.Filename), MimeType: contentType, FileSize: size, Status: "uploaded"}, path)
	if err != nil {
		_ = os.Remove(path)
		writeError(w, http.StatusInternalServerError, "could not record uploaded document")
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) downloadDocument(w http.ResponseWriter, r *http.Request) {
	path, doc, err := s.store.GetDocumentPath(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load document")
		return
	}
	w.Header().Set("Content-Type", doc.MimeType)
	w.Header().Set("Content-Disposition", "inline; filename="+mime.QEncoding.Encode("utf-8", doc.OriginalFilename))
	http.ServeFile(w, r, path)
}

func (s *Server) analyzeDocument(w http.ResponseWriter, r *http.Request) {
	if s.provider == nil {
		writeError(w, http.StatusServiceUnavailable, "AI analysis is not configured. Set OPENAI_API_KEY and restart the API.")
		return
	}
	path, doc, err := s.store.GetDocumentPath(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load document")
		return
	}
	jobID := store.NewID()
	if err := s.store.CreateAnalysisJob(r.Context(), jobID, doc.ID, s.provider.Name()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not queue document analysis")
		return
	}
	go s.runAnalysisJob(jobID, analysis.SourceDocument{ID: doc.ID, FilePath: path, MimeType: doc.MimeType})
	job, err := s.store.GetAnalysisJob(r.Context(), jobID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "analysis was queued but its status could not be loaded")
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) getAnalysisJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.GetAnalysisJob(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "analysis job not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load analysis job")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) runAnalysisJob(jobID string, source analysis.SourceDocument) {
	select {
	case s.analysisSem <- struct{}{}:
		defer func() { <-s.analysisSem }()
	case <-time.After(s.config.AITimeout):
		_ = s.store.FailAnalysisJob(context.Background(), jobID, "analysis queue timed out before processing")
		return
	}

	jobCtx, cancel := context.WithTimeout(context.Background(), s.config.AITimeout)
	defer cancel()
	if err := s.store.StartAnalysisJob(jobCtx, jobID); err != nil {
		log.Printf("start analysis job %s: %v", jobID, err)
		return
	}

	result, err := s.provider.Analyze(jobCtx, source)
	if err != nil {
		log.Printf("analysis job %s failed: %v", jobID, err)
		if failErr := s.store.FailAnalysisJob(context.Background(), jobID, err.Error()); failErr != nil {
			log.Printf("mark analysis job %s failed: %v", jobID, failErr)
		}
		return
	}
	resultJSON, err := json.Marshal(result)
	if err != nil {
		log.Printf("encode analysis job %s result: %v", jobID, err)
		_ = s.store.FailAnalysisJob(context.Background(), jobID, "could not encode generated template")
		return
	}
	if _, err := s.store.CompleteAnalysisJob(jobCtx, jobID, resultJSON, result.Template, result.DocumentType); err != nil {
		log.Printf("complete analysis job %s: %v", jobID, err)
		_ = s.store.FailAnalysisJob(context.Background(), jobID, "could not save generated template")
	}
}

// detectSupportedUploadType uses file signatures instead of trusting a filename
// or browser-provided Content-Type. net/http does not recognize every WEBP file,
// so the RIFF/WEBP signature is handled explicitly.
func detectSupportedUploadType(header []byte) string {
	switch {
	case len(header) >= 5 && string(header[:5]) == "%PDF-":
		return "application/pdf"
	case len(header) >= 3 && header[0] == 0xff && header[1] == 0xd8 && header[2] == 0xff:
		return "image/jpeg"
	case len(header) >= 8 && string(header[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(header) >= 12 && string(header[:4]) == "RIFF" && string(header[8:12]) == "WEBP":
		return "image/webp"
	default:
		return ""
	}
}

func extensionFor(contentType string) string {
	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}
