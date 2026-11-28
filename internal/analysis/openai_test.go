package analysis

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"docuforge-ai/internal/model"
)

func TestTruncateRunesKeepsUTF8WithinByteLimit(t *testing.T) {
	input := "नेपाली कागजात"
	got := truncateRunes(input, 10)
	if len(got) > 10 {
		t.Fatalf("truncated string is %d bytes, want at most 10", len(got))
	}
	if !utf8.ValidString(got) {
		t.Fatalf("truncated string is not valid UTF-8: %q", got)
	}
}

func TestNormalizeResultCleansIDsAndBounds(t *testing.T) {
	result := Result{
		DocumentType: "invoice",
		Confidence:   0.85,
		Template: model.Template{
			Version: 1,
			Name:    "Test Invoice",
			Document: model.DocumentSpec{
				Width: 210, Height: 297, Unit: "mm", Orientation: "portrait", Background: "#ffffff",
			},
			Components: []model.Component{
				{ID: "Company name / heading", Type: "text", X: 205, Y: 280, Width: 30, Height: 30, Text: "Company", Style: model.ComponentStyle{FontWeight: "semibold", Color: "red", TextAlign: "diagonal"}},
				{ID: "Company name / heading", Type: "line", X: 10, Y: 20, Width: 50, Height: 3, Style: model.ComponentStyle{FontWeight: "bold", Color: "#111111", TextAlign: "left"}},
			},
		},
	}
	if err := normalizeResult(&result); err != nil {
		t.Fatalf("normalizeResult() error = %v", err)
	}
	first, second := result.Template.Components[0], result.Template.Components[1]
	if first.ID == second.ID || strings.Contains(first.ID, " ") {
		t.Fatalf("component IDs were not made unique and safe: %q, %q", first.ID, second.ID)
	}
	if first.X+first.Width > result.Template.Document.Width || first.Y+first.Height > result.Template.Document.Height {
		t.Fatalf("component was not clamped to page bounds: %+v", first)
	}
	if first.Style.FontWeight != "normal" || first.Style.Color != "#222222" || first.Style.TextAlign != "left" {
		t.Fatalf("invalid style values were not normalized: %+v", first.Style)
	}
	if second.Height != 0 {
		t.Fatalf("line height should be normalized to zero, got %v", second.Height)
	}
}

func TestAnalysisSchemaObjectsAreStrict(t *testing.T) {
	var walk func(any)
	walk = func(value any) {
		t.Helper()
		switch current := value.(type) {
		case map[string]any:
			if current["type"] == "object" {
				if current["additionalProperties"] != false {
					t.Errorf("object schema must set additionalProperties=false: %#v", current)
				}
				properties, _ := current["properties"].(map[string]any)
				requiredRaw, _ := current["required"].([]string)
				required := map[string]bool{}
				for _, key := range requiredRaw {
					required[key] = true
				}
				for key := range properties {
					if !required[key] {
						t.Errorf("schema property %q is not required", key)
					}
				}
			}
			for _, child := range current {
				walk(child)
			}
		case []any:
			for _, child := range current {
				walk(child)
			}
		}
	}
	walk(analysisJSONSchema())
}

func TestResponsesOutputText(t *testing.T) {
	response := responsesAPIResponse{Output: []struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}{
		{Type: "message", Content: []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{{Type: "output_text", Text: `{"ok":true}`}}},
	}}
	if got := response.outputText(); got != `{"ok":true}` {
		t.Fatalf("outputText() = %q", got)
	}
}

func TestOpenAIProviderSendsImageAndParsesStructuredOutput(t *testing.T) {
	templateResult := Result{
		DocumentType: "letter",
		Confidence:   0.92,
		Template: model.Template{
			Version:    1,
			Name:       "Detected letter",
			Document:   model.DocumentSpec{Width: 210, Height: 297, Unit: "mm", Orientation: "portrait", Background: "#ffffff"},
			Components: []model.Component{{ID: "title", Type: "text", Name: "Title", X: 20, Y: 20, Width: 100, Height: 12, Text: "LETTER", Style: model.ComponentStyle{FontSize: 18, FontWeight: "bold", Color: "#111111", TextAlign: "left", BorderColor: "#cbd5e1"}}},
		},
	}
	resultJSON, err := json.Marshal(templateResult)
	if err != nil {
		t.Fatal(err)
	}
	responseJSON, err := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": string(resultJSON)}}}}})
	if err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing API authorization")
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if payload["store"] != false {
			t.Errorf("expected store=false, got %#v", payload["store"])
		}
		format := payload["text"].(map[string]any)["format"].(map[string]any)
		if format["type"] != "json_schema" {
			t.Errorf("expected structured JSON schema output")
		}
		input := payload["input"].([]any)[0].(map[string]any)["content"].([]any)
		imageInput := input[1].(map[string]any)
		if imageInput["type"] != "input_image" || !strings.HasPrefix(imageInput["image_url"].(string), "data:image/jpeg;base64,") {
			t.Errorf("missing image input: %#v", imageInput)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(responseJSON)
	}))
	defer server.Close()

	imagePath := filepath.Join(t.TempDir(), "test.jpg")
	file, err := os.Create(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.White)
		}
	}
	if err := jpeg.Encode(file, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	provider := NewOpenAIProvider(OpenAIConfig{APIKey: "test-key", Model: "gpt-4o-mini", APIURL: server.URL + "/v1/responses", Timeout: 5 * time.Second})
	got, err := provider.Analyze(context.Background(), SourceDocument{ID: "doc-1", FilePath: imagePath, MimeType: "image/jpeg"})
	if err != nil {
		t.Fatalf("Analyze() error = %v", err)
	}
	if got.DocumentType != "letter" || got.Template.Name != "Detected letter" || got.Confidence != 0.92 {
		t.Fatalf("unexpected analysis result: %+v", got)
	}
}
