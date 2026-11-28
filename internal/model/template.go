package model

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

const CurrentTemplateVersion = 1

var (
	idPattern    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)
	colorPattern = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$|^(transparent|white|black)$`)
)

type Template struct {
	Version     int            `json:"version"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Document    DocumentSpec   `json:"document"`
	Components  []Component    `json:"components"`
	Variables   map[string]any `json:"variables,omitempty"`
}

type DocumentSpec struct {
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	Unit        string  `json:"unit"`
	Orientation string  `json:"orientation"`
	Background  string  `json:"background"`
}

type Component struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Name    string         `json:"name,omitempty"`
	X       float64        `json:"x"`
	Y       float64        `json:"y"`
	Width   float64        `json:"width"`
	Height  float64        `json:"height"`
	Text    string         `json:"text,omitempty"`
	Binding string         `json:"binding,omitempty"`
	Src     string         `json:"src,omitempty"`
	Columns []string       `json:"columns,omitempty"`
	Rows    [][]string     `json:"rows,omitempty"`
	Checked bool           `json:"checked,omitempty"`
	Style   ComponentStyle `json:"style,omitempty"`
}

type ComponentStyle struct {
	FontFamily   string  `json:"fontFamily,omitempty"`
	FontSize     float64 `json:"fontSize,omitempty"`
	FontWeight   string  `json:"fontWeight,omitempty"`
	Color        string  `json:"color,omitempty"`
	Background   string  `json:"background,omitempty"`
	TextAlign    string  `json:"textAlign,omitempty"`
	BorderColor  string  `json:"borderColor,omitempty"`
	BorderWidth  float64 `json:"borderWidth,omitempty"`
	Padding      float64 `json:"padding,omitempty"`
	LineHeight   float64 `json:"lineHeight,omitempty"`
	BorderRadius float64 `json:"borderRadius,omitempty"`
}

func (t Template) Validate() error {
	if t.Version != CurrentTemplateVersion {
		return fmt.Errorf("unsupported template version %d; expected %d", t.Version, CurrentTemplateVersion)
	}
	if strings.TrimSpace(t.Name) == "" || len(t.Name) > 120 {
		return errors.New("template name is required and must be at most 120 characters")
	}
	if len(t.Description) > 2000 {
		return errors.New("template description must be at most 2000 characters")
	}
	if t.Document.Unit != "mm" {
		return errors.New("document unit must be mm")
	}
	if !finitePositive(t.Document.Width) || !finitePositive(t.Document.Height) || t.Document.Width > 1000 || t.Document.Height > 2000 {
		return errors.New("document width and height must be positive millimeter values within supported limits")
	}
	if t.Document.Orientation != "portrait" && t.Document.Orientation != "landscape" {
		return errors.New("document orientation must be portrait or landscape")
	}
	if !colorPattern.MatchString(t.Document.Background) {
		return errors.New("document background must be a supported hex color or named basic color")
	}
	if len(t.Components) > 500 {
		return errors.New("a template cannot contain more than 500 components")
	}
	seen := make(map[string]struct{}, len(t.Components))
	for i, c := range t.Components {
		if !idPattern.MatchString(c.ID) {
			return fmt.Errorf("component %d has an invalid id", i)
		}
		if _, ok := seen[c.ID]; ok {
			return fmt.Errorf("duplicate component id %q", c.ID)
		}
		seen[c.ID] = struct{}{}
		if !supportedType(c.Type) {
			return fmt.Errorf("component %q has unsupported type %q", c.ID, c.Type)
		}
		if !finiteNonNegative(c.X) || !finiteNonNegative(c.Y) || !finiteNonNegative(c.Width) || !finiteNonNegative(c.Height) {
			return fmt.Errorf("component %q has invalid position or dimensions", c.ID)
		}
		if c.X+c.Width > t.Document.Width+0.5 || c.Y+c.Height > t.Document.Height+0.5 {
			return fmt.Errorf("component %q extends outside the document page", c.ID)
		}
		if len(c.Name) > 120 || len(c.Binding) > 200 || len(c.Text) > 20000 || len(c.Src) > 4000 || len(c.Columns) > 30 || len(c.Rows) > 500 || len(c.Style.FontFamily) > 100 {
			return fmt.Errorf("component %q exceeds content limits", c.ID)
		}
		for _, column := range c.Columns {
			if len(column) > 200 {
				return fmt.Errorf("component %q has a column label that is too long", c.ID)
			}
		}
		for _, row := range c.Rows {
			for _, cell := range row {
				if len(cell) > 2000 {
					return fmt.Errorf("component %q has a table cell that is too long", c.ID)
				}
			}
		}
		if c.Type == "image" && c.Src != "" && !safeImageSource(c.Src) {
			return fmt.Errorf("component %q has an unsupported image source", c.ID)
		}
		if c.Style.FontSize < 0 || c.Style.FontSize > 200 || c.Style.BorderWidth < 0 || c.Style.BorderWidth > 20 || c.Style.Padding < 0 || c.Style.Padding > 50 || c.Style.BorderRadius < 0 || c.Style.BorderRadius > 100 || c.Style.LineHeight < 0 || c.Style.LineHeight > 5 {
			return fmt.Errorf("component %q has invalid style dimensions", c.ID)
		}
		for _, color := range []string{c.Style.Color, c.Style.Background, c.Style.BorderColor} {
			if color != "" && !colorPattern.MatchString(color) {
				return fmt.Errorf("component %q contains an unsupported color", c.ID)
			}
		}
		if c.Style.TextAlign != "" && c.Style.TextAlign != "left" && c.Style.TextAlign != "center" && c.Style.TextAlign != "right" {
			return fmt.Errorf("component %q has an invalid text alignment", c.ID)
		}
		if c.Style.FontWeight != "" && c.Style.FontWeight != "normal" && c.Style.FontWeight != "bold" && c.Style.FontWeight != "400" && c.Style.FontWeight != "500" && c.Style.FontWeight != "600" && c.Style.FontWeight != "700" && c.Style.FontWeight != "800" && c.Style.FontWeight != "900" {
			return fmt.Errorf("component %q has an invalid font weight", c.ID)
		}
	}
	return nil
}

func supportedType(t string) bool {
	switch t {
	case "text", "image", "rect", "line", "table", "checkbox", "page_number":
		return true
	default:
		return false
	}
}

func safeImageSource(src string) bool {
	s := strings.ToLower(strings.TrimSpace(src))
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "data:image/png;base64,") || strings.HasPrefix(s, "data:image/jpeg;base64,") || strings.HasPrefix(s, "data:image/webp;base64,") || strings.HasPrefix(s, "/")
}

func finitePositive(v float64) bool    { return finiteNonNegative(v) && v > 0 }
func finiteNonNegative(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 }
