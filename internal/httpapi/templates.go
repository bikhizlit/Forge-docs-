package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"docuforge-ai/internal/model"
	"docuforge-ai/internal/render"
	"docuforge-ai/internal/store"

	"github.com/jackc/pgx/v5"
)

type templateRequest struct {
	ClientID     *string        `json:"clientId,omitempty"`
	DocumentType string         `json:"documentType,omitempty"`
	Template     model.Template `json:"template"`
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTemplates(r.Context(), r.URL.Query().Get("client_id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list templates")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request) {
	var req templateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Template.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	docType := strings.TrimSpace(req.DocumentType)
	if docType == "" {
		docType = "custom"
	}
	record, err := s.store.CreateTemplate(r.Context(), store.NewID(), req.ClientID, req.Template, docType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create template")
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request) {
	record, err := s.store.GetTemplate(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load template")
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) updateTemplate(w http.ResponseWriter, r *http.Request) {
	var req templateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Template.Validate(); err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	docType := strings.TrimSpace(req.DocumentType)
	if docType == "" {
		docType = "custom"
	}
	record, err := s.store.UpdateTemplate(r.Context(), r.PathValue("id"), req.ClientID, req.Template, docType)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update template")
		return
	}
	writeJSON(w, http.StatusOK, record)
}

func (s *Server) listTemplateVersions(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTemplateVersions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list template versions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) exportTemplate(w http.ResponseWriter, r *http.Request) {
	record, err := s.store.GetTemplate(r.Context(), r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not load template")
		return
	}
	body, err := render.HTML(record.Template)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "" {
		format = "html"
	}
	filename := render.ContentDispositionFilename(strings.TrimSpace(record.Name) + "." + format)
	switch format {
	case "", "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename="+filename)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case "pdf":
		pdf, err := render.PDF(r.Context(), body, s.config.BrowserBin)
		if err != nil {
			writeError(w, http.StatusNotImplemented, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "attachment; filename="+filename)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdf)
	default:
		writeError(w, http.StatusBadRequest, "format must be html or pdf")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request body must contain one JSON value")
		}
		return err
	}
	return nil
}
