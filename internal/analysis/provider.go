// Package analysis contains the document understanding pipeline and provider adapters.
package analysis

import (
	"context"

	"docuforge-ai/internal/model"
)

type SourceDocument struct {
	ID       string
	FilePath string
	MimeType string
}

type Finding struct {
	Code       string  `json:"code"`
	Message    string  `json:"message"`
	Page       int     `json:"page,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

type Result struct {
	DocumentType string         `json:"documentType"`
	Template     model.Template `json:"template"`
	Confidence   float64        `json:"confidence"`
	Findings     []Finding      `json:"findings,omitempty"`
}

type Provider interface {
	Analyze(ctx context.Context, source SourceDocument) (Result, error)
	Name() string
}
