package render

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"strings"

	"docuforge-ai/internal/model"
)

type renderedComponent struct {
	Component model.Component
	CSS       template.CSS
	Text      string
}

type pageData struct {
	Name       string
	Width      template.CSS
	Height     template.CSS
	Background template.CSS
	Components []renderedComponent
}

var documentTemplate = template.Must(template.New("document").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
  @page { size: {{.Width}}mm {{.Height}}mm; margin: 0; }
  * { box-sizing: border-box; }
  html, body { margin: 0; padding: 0; background: #e8ebf0; }
  body { font-family: Arial, Helvetica, sans-serif; -webkit-print-color-adjust: exact; print-color-adjust: exact; }
  .page { position: relative; width: {{.Width}}mm; height: {{.Height}}mm; overflow: hidden; background: {{.Background}}; margin: 16px auto; box-shadow: 0 2px 18px rgba(15,23,42,.16); }
  .component { position: absolute; overflow: hidden; }
  .component.text { white-space: pre-wrap; overflow-wrap: anywhere; }
  .component.image img { width: 100%; height: 100%; object-fit: contain; display: block; }
  .component.rect { border-style: solid; }
  .component.line { min-height: 0; }
  .component.table table { width: 100%; height: 100%; border-collapse: collapse; table-layout: fixed; font-size: inherit; }
  .component.table th, .component.table td { border: 1px solid #cbd5e1; padding: 2mm; text-align: left; overflow-wrap: anywhere; }
  .component.table th { background: #f1f5f9; font-weight: 700; }
  .checkbox { display: inline-flex; align-items: center; gap: 2mm; }
  .checkbox-mark { width: 4mm; height: 4mm; border: .3mm solid #475569; display: inline-block; }
  @media print { html, body { background: white; } .page { margin: 0; box-shadow: none; } }
</style>
</head>
<body>
<div class="page">
{{range .Components}}
  {{if eq .Component.Type "text"}}
    <div class="component text" style="{{.CSS}}" data-component-id="{{.Component.ID}}" {{if .Component.Binding}}data-binding="{{.Component.Binding}}"{{end}}>{{.Text}}</div>
  {{else if eq .Component.Type "image"}}
    <div class="component image" style="{{.CSS}}" data-component-id="{{.Component.ID}}">{{if .Component.Src}}<img src="{{.Component.Src}}" alt="{{.Component.Name}}">{{end}}</div>
  {{else if eq .Component.Type "rect"}}
    <div class="component rect" style="{{.CSS}}" data-component-id="{{.Component.ID}}"></div>
  {{else if eq .Component.Type "line"}}
    <div class="component line" style="{{.CSS}}" data-component-id="{{.Component.ID}}"></div>
  {{else if eq .Component.Type "table"}}
    <div class="component table" style="{{.CSS}}" data-component-id="{{.Component.ID}}"><table><thead><tr>{{range .Component.Columns}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Component.Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table></div>
  {{else if eq .Component.Type "checkbox"}}
    <div class="component" style="{{.CSS}}" data-component-id="{{.Component.ID}}"><span class="checkbox"><span class="checkbox-mark">{{if .Component.Checked}}✓{{end}}</span><span>{{.Text}}</span></span></div>
  {{else if eq .Component.Type "page_number"}}
    <div class="component text" style="{{.CSS}}" data-component-id="{{.Component.ID}}">1</div>
  {{end}}
{{end}}
</div>
</body>
</html>`))

func HTML(t model.Template) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	data := pageData{Name: t.Name, Width: template.CSS(number(t.Document.Width)), Height: template.CSS(number(t.Document.Height)), Background: template.CSS(defaultValue(t.Document.Background, "#ffffff"))}
	for _, c := range t.Components {
		data.Components = append(data.Components, renderedComponent{Component: c, CSS: template.CSS(componentCSS(c)), Text: textFor(c)})
	}
	var out bytes.Buffer
	if err := documentTemplate.Execute(&out, data); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func componentCSS(c model.Component) string {
	parts := []string{
		"left:" + number(c.X) + "mm",
		"top:" + number(c.Y) + "mm",
		"width:" + number(c.Width) + "mm",
		"height:" + number(c.Height) + "mm",
	}
	if c.Style.FontFamily != "" {
		parts = append(parts, "font-family:"+safeFontStack(c.Style.FontFamily))
	}
	if c.Style.FontSize > 0 {
		parts = append(parts, "font-size:"+number(c.Style.FontSize)+"pt")
	}
	if c.Style.FontWeight != "" {
		parts = append(parts, "font-weight:"+c.Style.FontWeight)
	}
	if c.Style.Color != "" {
		parts = append(parts, "color:"+c.Style.Color)
	}
	if c.Style.Background != "" {
		parts = append(parts, "background:"+c.Style.Background)
	}
	if c.Style.TextAlign != "" {
		parts = append(parts, "text-align:"+c.Style.TextAlign)
	}
	if c.Style.BorderColor != "" || c.Style.BorderWidth > 0 {
		parts = append(parts, "border-color:"+defaultValue(c.Style.BorderColor, "#334155"), "border-width:"+number(c.Style.BorderWidth)+"mm")
	}
	if c.Type == "rect" && c.Style.BorderColor == "" && c.Style.BorderWidth == 0 {
		parts = append(parts, "border:0.25mm solid #334155")
	}
	if c.Style.LineHeight > 0 {
		parts = append(parts, "line-height:"+number(c.Style.LineHeight))
	}
	if c.Style.Padding > 0 {
		parts = append(parts, "padding:"+number(c.Style.Padding)+"mm")
	}
	if c.Style.BorderRadius > 0 {
		parts = append(parts, "border-radius:"+number(c.Style.BorderRadius)+"mm")
	}
	if c.Type == "line" {
		parts = append(parts, "height:0", "border-top:"+number(defaultFloat(c.Style.BorderWidth, 0.3))+"mm solid "+defaultValue(c.Style.BorderColor, "#94a3b8"))
	}
	return strings.Join(parts, ";")
}

func textFor(c model.Component) string {
	if c.Binding != "" && c.Text == "" {
		return "{{" + c.Binding + "}}"
	}
	return c.Text
}

func safeFontStack(font string) string {
	// Font family is intentionally limited to a small safe character set.
	font = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r == '-' || r == ',' {
			return r
		}
		return -1
	}, font)
	if font == "" {
		return "Arial, sans-serif"
	}
	return font
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
func defaultValue(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
func defaultFloat(v, fallback float64) float64 {
	if v <= 0 {
		return fallback
	}
	return v
}

func ContentDispositionFilename(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, name)
	if name == "" {
		name = "document"
	}
	return fmt.Sprintf("%q", name)
}
