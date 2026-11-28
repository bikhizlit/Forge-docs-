package model_test

import (
	"strings"
	"testing"

	"docuforge-ai/internal/seed"
)

func TestSampleTemplateValidates(t *testing.T) {
	if err := seed.SampleInvoice().Validate(); err != nil {
		t.Fatalf("sample invoice should validate: %v", err)
	}
}

func TestTemplateRejectsDuplicateComponentIDs(t *testing.T) {
	tpl := seed.SampleInvoice()
	tpl.Components = append(tpl.Components, tpl.Components[0])
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate component id") {
		t.Fatalf("expected duplicate component error, got %v", err)
	}
}

func TestTemplateRejectsOutOfBoundsComponent(t *testing.T) {
	tpl := seed.SampleInvoice()
	tpl.Components[0].X = 205
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "extends outside") {
		t.Fatalf("expected out-of-bounds error, got %v", err)
	}
}

func TestTemplateRejectsUnsafeImageURL(t *testing.T) {
	tpl := seed.SampleInvoice()
	tpl.Components = append(tpl.Components, structToImage("bad-image"))
	if err := tpl.Validate(); err == nil || !strings.Contains(err.Error(), "unsupported image source") {
		t.Fatalf("expected unsafe image URL error, got %v", err)
	}
}
