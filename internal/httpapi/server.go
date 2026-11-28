package httpapi

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"docuforge-ai/internal/analysis"
	"docuforge-ai/internal/config"
	"docuforge-ai/internal/store"
)

type Server struct {
	store       *store.Store
	config      config.Config
	provider    analysis.Provider
	analysisSem chan struct{}
	mux         *http.ServeMux
}

func New(db *store.Store, cfg config.Config, provider analysis.Provider) *Server {
	if cfg.AITimeout <= 0 {
		cfg.AITimeout = 150 * time.Second
	}
	s := &Server{store: db, config: cfg, provider: provider, analysisSem: make(chan struct{}, 2), mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.recover(s.cors(s.logging(s.mux)))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "docuforge-api"})
	})
	s.mux.HandleFunc("GET /api/v1/templates", s.listTemplates)
	s.mux.HandleFunc("POST /api/v1/templates", s.createTemplate)
	s.mux.HandleFunc("GET /api/v1/templates/{id}", s.getTemplate)
	s.mux.HandleFunc("PUT /api/v1/templates/{id}", s.updateTemplate)
	s.mux.HandleFunc("GET /api/v1/templates/{id}/versions", s.listTemplateVersions)
	s.mux.HandleFunc("GET /api/v1/templates/{id}/export", s.exportTemplate)
	s.mux.HandleFunc("GET /api/v1/clients", s.listClients)
	s.mux.HandleFunc("POST /api/v1/clients", s.createClient)
	s.mux.HandleFunc("GET /api/v1/documents", s.listDocuments)
	s.mux.HandleFunc("POST /api/v1/documents", s.uploadDocument)
	s.mux.HandleFunc("GET /api/v1/documents/{id}/file", s.downloadDocument)
	s.mux.HandleFunc("POST /api/v1/documents/{id}/analyze", s.analyzeDocument)
	s.mux.HandleFunc("GET /api/v1/analysis-jobs/{id}", s.getAnalysisJob)
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (origin == s.config.WebOrigin || strings.HasPrefix(s.config.WebOrigin, "*")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}

func (s *Server) recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("panic: %v", v)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

// ResumePendingAnalyses requeues jobs left running by a previous API process.
// The database is the durable source of truth; workers are recreated at startup.
func (s *Server) ResumePendingAnalyses(ctx context.Context) error {
	if s.provider == nil {
		return nil
	}
	if err := s.store.RequeueInterruptedAnalysisJobs(ctx); err != nil {
		return err
	}
	jobs, err := s.store.ListQueuedAnalysisJobs(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		path, doc, getErr := s.store.GetDocumentPath(ctx, job.DocumentID)
		if getErr != nil {
			_ = s.store.FailAnalysisJob(ctx, job.ID, "source document could not be loaded after API restart")
			continue
		}
		go s.runAnalysisJob(job.ID, analysis.SourceDocument{ID: doc.ID, FilePath: path, MimeType: doc.MimeType})
	}
	if len(jobs) > 0 {
		log.Printf("resumed %d queued document analysis job(s)", len(jobs))
	}
	return nil
}
