package analysis

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const maxVisionImageBytes = 15 << 20

type preparedImage struct {
	Bytes     []byte
	MIMEType  string
	OCRText   string
	PageCount int
	Findings  []Finding
}

// prepareSource converts PDF page 1 to an image and normalizes raster images when
// ImageMagick is installed. It never follows paths supplied by the client; paths
// originate from the server-side document record.
func prepareSource(ctx context.Context, source SourceDocument) (preparedImage, error) {
	if source.FilePath == "" {
		return preparedImage{}, fmt.Errorf("source document path is empty")
	}
	info, err := os.Stat(source.FilePath)
	if err != nil {
		return preparedImage{}, fmt.Errorf("read source document: %w", err)
	}
	if info.Size() <= 0 {
		return preparedImage{}, fmt.Errorf("source document is empty")
	}

	tmpDir, err := os.MkdirTemp("", "docuforge-analysis-*")
	if err != nil {
		return preparedImage{}, fmt.Errorf("create analysis workspace: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	inputPath := source.FilePath
	mimeType := source.MimeType
	result := preparedImage{}
	if mimeType == "application/pdf" {
		result.PageCount = pdfPageCount(ctx, source.FilePath)
		outputBase := filepath.Join(tmpDir, "page")
		bin, lookErr := exec.LookPath("pdftoppm")
		if lookErr != nil {
			return preparedImage{}, fmt.Errorf("PDF analysis requires pdftoppm (install poppler-utils)")
		}
		cmd := exec.CommandContext(ctx, bin, "-f", "1", "-l", "1", "-scale-to", "1800", "-singlefile", "-png", source.FilePath, outputBase)
		if output, runErr := cmd.CombinedOutput(); runErr != nil {
			return preparedImage{}, fmt.Errorf("render first PDF page: %w (%s)", runErr, strings.TrimSpace(string(output)))
		}
		inputPath = outputBase + ".png"
		mimeType = "image/png"
		if result.PageCount > 1 {
			result.Findings = append(result.Findings, Finding{Code: "MULTIPAGE_SOURCE", Message: fmt.Sprintf("The uploaded PDF contains %d pages. This version analyzes only page 1; multi-page template generation is not enabled yet.", result.PageCount), Page: 1})
		}
	}

	// Normalize photographs: apply EXIF orientation, deskew small rotations, flatten transparency against
	// white, and cap dimensions. Fall back to the original supported image if
	// ImageMagick is unavailable; vision providers still receive the original.
	if bin, lookErr := imageMagickBinary(); lookErr == nil {
		normalized := filepath.Join(tmpDir, "normalized.jpg")
		args := []string{inputPath, "-auto-orient", "-deskew", "40%", "-background", "white", "-alpha", "remove", "-alpha", "off", "-strip", "-resize", "1800x1800>", "-quality", "88", normalized}
		cmd := exec.CommandContext(ctx, bin, args...)
		if output, runErr := cmd.CombinedOutput(); runErr == nil {
			inputPath = normalized
			mimeType = "image/jpeg"
		} else {
			result.Findings = append(result.Findings, Finding{Code: "PREPROCESSING_SKIPPED", Message: "Image normalization could not be completed; the original image was used."})
			_ = output
		}
	}

	result.OCRText = extractOCR(ctx, inputPath)
	body, err := os.ReadFile(inputPath)
	if err != nil {
		return preparedImage{}, fmt.Errorf("read prepared image: %w", err)
	}
	if len(body) == 0 {
		return preparedImage{}, fmt.Errorf("prepared image is empty")
	}
	if len(body) > maxVisionImageBytes {
		return preparedImage{}, fmt.Errorf("prepared image is larger than 15 MB; reduce the scan resolution and upload it again")
	}
	if mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp" {
		return preparedImage{}, fmt.Errorf("unsupported source image type %q", mimeType)
	}
	result.Bytes = body
	result.MIMEType = mimeType
	return result, nil
}

func extractOCR(ctx context.Context, path string) string {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return ""
	}
	cmd := exec.CommandContext(ctx, bin, path, "stdout", "--psm", "6", "tsv")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(string(output), "\n")
	if len(lines) < 2 {
		return ""
	}
	var transcript strings.Builder
	// TSV columns: level, page/block/paragraph/line/word, left, top,
	// width, height, confidence, text. Keep a bounded supplement for the model.
	for _, line := range lines[1:] {
		fields := strings.SplitN(line, "\t", 12)
		if len(fields) != 12 || fields[0] != "5" || strings.TrimSpace(fields[11]) == "" {
			continue
		}
		confidence, _ := strconv.ParseFloat(fields[10], 64)
		if confidence < 5 {
			continue
		}
		fmt.Fprintf(&transcript, "[%s,%s,%s,%s] %s\n", fields[6], fields[7], fields[8], fields[9], strings.TrimSpace(fields[11]))
		if transcript.Len() >= 14000 {
			break
		}
	}
	return transcript.String()
}

func imageMagickBinary() (string, error) {
	if bin, err := exec.LookPath("magick"); err == nil {
		return bin, nil
	}
	return exec.LookPath("convert")
}

var pagesPattern = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)

func pdfPageCount(ctx context.Context, path string) int {
	bin, err := exec.LookPath("pdfinfo")
	if err != nil {
		return 0
	}
	cmd := exec.CommandContext(ctx, bin, path)
	output, err := cmd.Output()
	if err != nil {
		return 0
	}
	match := pagesPattern.FindStringSubmatch(string(output))
	if len(match) != 2 {
		return 0
	}
	count, _ := strconv.Atoi(match[1])
	return count
}
