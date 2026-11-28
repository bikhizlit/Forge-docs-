package seed

import (
	"context"

	"docuforge-ai/internal/model"
	"docuforge-ai/internal/store"
)

const (
	sampleClientID   = "10000000-0000-4000-8000-000000000002"
	sampleTemplateID = "10000000-0000-4000-8000-000000000001"
)

func Apply(ctx context.Context, db *store.Store) error {
	var clientCount int
	if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM clients`).Scan(&clientCount); err != nil {
		return err
	}
	if clientCount == 0 {
		_, err := db.CreateClient(ctx, store.Client{ID: sampleClientID, Name: "Acme Studio", Email: "hello@example.com", BrandColor: "#2563eb"})
		if err != nil {
			return err
		}
	}
	var templateCount int
	if err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM templates`).Scan(&templateCount); err != nil {
		return err
	}
	if templateCount == 0 {
		t := SampleInvoice()
		_, err := db.CreateTemplate(ctx, sampleTemplateID, nil, t, "invoice")
		if err != nil {
			return err
		}
	}
	return nil
}

func SampleInvoice() model.Template {
	return model.Template{
		Version:     1,
		Name:        "Clean Business Invoice",
		Description: "A4 invoice starter template with editable business details and line items.",
		Document:    model.DocumentSpec{Width: 210, Height: 297, Unit: "mm", Orientation: "portrait", Background: "#ffffff"},
		Variables: map[string]any{
			"company.name": "Acme Studio", "company.email": "hello@example.com",
			"client.name": "Northwind Traders", "invoice.number": "INV-2026-001",
		},
		Components: []model.Component{
			{ID: "company-name", Type: "text", X: 18, Y: 17, Width: 100, Height: 11, Text: "ACME STUDIO", Style: model.ComponentStyle{FontFamily: "Arial", FontSize: 20, FontWeight: "700", Color: "#172554"}},
			{ID: "company-tagline", Type: "text", X: 18, Y: 29, Width: 100, Height: 7, Text: "Thoughtful work. Clear results.", Style: model.ComponentStyle{FontSize: 8, Color: "#64748b"}},
			{ID: "invoice-title", Type: "text", X: 137, Y: 18, Width: 55, Height: 13, Text: "INVOICE", Style: model.ComponentStyle{FontSize: 22, FontWeight: "700", Color: "#2563eb", TextAlign: "right"}},
			{ID: "invoice-number", Type: "text", X: 137, Y: 34, Width: 55, Height: 6, Text: "INV-2026-001", Style: model.ComponentStyle{FontSize: 9, Color: "#475569", TextAlign: "right"}},
			{ID: "top-rule", Type: "line", X: 18, Y: 49, Width: 174, Height: 0, Style: model.ComponentStyle{BorderColor: "#cbd5e1", BorderWidth: 0.35}},
			{ID: "bill-to-label", Type: "text", X: 18, Y: 61, Width: 70, Height: 6, Text: "BILL TO", Style: model.ComponentStyle{FontSize: 8, FontWeight: "700", Color: "#64748b"}},
			{ID: "customer-name", Type: "text", X: 18, Y: 69, Width: 85, Height: 7, Text: "Northwind Traders", Style: model.ComponentStyle{FontSize: 11, FontWeight: "700", Color: "#0f172a"}},
			{ID: "customer-address", Type: "text", X: 18, Y: 78, Width: 85, Height: 15, Text: "42 Market Street\nKathmandu, Nepal", Style: model.ComponentStyle{FontSize: 8.5, Color: "#475569", LineHeight: 1.3}},
			{ID: "date-label", Type: "text", X: 137, Y: 61, Width: 25, Height: 6, Text: "DATE", Style: model.ComponentStyle{FontSize: 8, FontWeight: "700", Color: "#64748b"}},
			{ID: "date-value", Type: "text", X: 137, Y: 69, Width: 55, Height: 7, Text: "27 Nov 2026", Style: model.ComponentStyle{FontSize: 9, Color: "#0f172a"}},
			{ID: "due-label", Type: "text", X: 137, Y: 81, Width: 25, Height: 6, Text: "DUE DATE", Style: model.ComponentStyle{FontSize: 8, FontWeight: "700", Color: "#64748b"}},
			{ID: "due-value", Type: "text", X: 137, Y: 89, Width: 55, Height: 7, Text: "11 Dec 2026", Style: model.ComponentStyle{FontSize: 9, Color: "#0f172a"}},
			{ID: "items-table", Type: "table", X: 18, Y: 108, Width: 174, Height: 65, Columns: []string{"Description", "Qty", "Unit price", "Amount"}, Rows: [][]string{{"Brand identity design", "1", "NPR 35,000", "NPR 35,000"}, {"Document templates", "3", "NPR 5,000", "NPR 15,000"}, {"Consultation", "2 hrs", "NPR 2,500", "NPR 5,000"}}, Style: model.ComponentStyle{FontSize: 8, Color: "#334155", BorderColor: "#cbd5e1"}},
			{ID: "subtotal-label", Type: "text", X: 130, Y: 185, Width: 30, Height: 7, Text: "Subtotal", Style: model.ComponentStyle{FontSize: 9, Color: "#64748b", TextAlign: "right"}},
			{ID: "subtotal-value", Type: "text", X: 163, Y: 185, Width: 29, Height: 7, Text: "NPR 55,000", Style: model.ComponentStyle{FontSize: 9, Color: "#334155", TextAlign: "right"}},
			{ID: "tax-label", Type: "text", X: 130, Y: 195, Width: 30, Height: 7, Text: "Tax (13%)", Style: model.ComponentStyle{FontSize: 9, Color: "#64748b", TextAlign: "right"}},
			{ID: "tax-value", Type: "text", X: 163, Y: 195, Width: 29, Height: 7, Text: "NPR 7,150", Style: model.ComponentStyle{FontSize: 9, Color: "#334155", TextAlign: "right"}},
			{ID: "total-rule", Type: "line", X: 130, Y: 207, Width: 62, Height: 0, Style: model.ComponentStyle{BorderColor: "#cbd5e1", BorderWidth: 0.35}},
			{ID: "total-label", Type: "text", X: 130, Y: 213, Width: 30, Height: 9, Text: "TOTAL", Style: model.ComponentStyle{FontSize: 9, FontWeight: "700", Color: "#172554", TextAlign: "right"}},
			{ID: "total-value", Type: "text", X: 163, Y: 211, Width: 29, Height: 11, Text: "NPR 62,150", Style: model.ComponentStyle{FontSize: 11, FontWeight: "700", Color: "#2563eb", TextAlign: "right"}},
			{ID: "payment-title", Type: "text", X: 18, Y: 218, Width: 90, Height: 7, Text: "PAYMENT DETAILS", Style: model.ComponentStyle{FontSize: 8, FontWeight: "700", Color: "#64748b"}},
			{ID: "payment-info", Type: "text", X: 18, Y: 227, Width: 95, Height: 20, Text: "Bank: Example Bank\nAccount: 00123456789\nPayment due within 14 days.", Style: model.ComponentStyle{FontSize: 8, Color: "#475569"}},
			{ID: "footer-rule", Type: "line", X: 18, Y: 269, Width: 174, Height: 0, Style: model.ComponentStyle{BorderColor: "#e2e8f0", BorderWidth: 0.3}},
			{ID: "footer-note", Type: "text", X: 18, Y: 275, Width: 174, Height: 7, Text: "Thank you for your business.", Style: model.ComponentStyle{FontSize: 8, Color: "#64748b", TextAlign: "center"}},
		},
	}
}
