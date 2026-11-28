package httpapi

import (
	"net/http"
	"strings"

	"docuforge-ai/internal/store"
)

type clientRequest struct {
	Name       string `json:"name"`
	Email      string `json:"email"`
	BrandColor string `json:"brandColor"`
	LogoURL    string `json:"logoUrl"`
}

func (s *Server) listClients(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListClients(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list clients")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) createClient(w http.ResponseWriter, r *http.Request) {
	var req clientRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 120 {
		writeError(w, http.StatusUnprocessableEntity, "client name is required and must be at most 120 characters")
		return
	}
	if req.BrandColor == "" {
		req.BrandColor = "#2563eb"
	}
	client, err := s.store.CreateClient(r.Context(), store.Client{ID: store.NewID(), Name: req.Name, Email: strings.TrimSpace(req.Email), BrandColor: req.BrandColor, LogoURL: strings.TrimSpace(req.LogoURL)})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create client")
		return
	}
	writeJSON(w, http.StatusCreated, client)
}
