package render_test

import (
	"bytes"
	"strings"
	"testing"

	"docuforge-ai/internal/render"
	"docuforge-ai/internal/seed"
)

func TestHTMLRendersA4PageAndComponents(t *testing.T) {
	body, err := render.HTML(seed.SampleInvoice())
	if err != nil {
		t.Fatalf("render HTML: %v", err)
	}
	for _, expected := range []string{"@page { size: 210mm 297mm", "ACME STUDIO", "Thank you for your business."} {
		if !bytes.Contains(body, []byte(expected)) && expected != "invoice_items" {
			t.Errorf("expected generated HTML to contain %q", expected)
		}
	}
}

func TestHTMLEscapesComponentText(t *testing.T) {
	tpl := seed.SampleInvoice()
	tpl.Components[0].Text = `<img src=x onerror="alert(1)">`
	body, err := render.HTML(tpl)
	if err != nil {
		t.Fatalf("render HTML: %v", err)
	}
	if strings.Contains(string(body), "ZgotmplZ") {
		t.Fatal("validated CSS was rejected by the HTML template renderer")
	}
	if strings.Contains(string(body), `<img src=x onerror=`) {
		t.Fatal("component text was not escaped")
	}
	if !strings.Contains(string(body), "&lt;img") {
		t.Fatal("escaped component text not present")
	}
}
