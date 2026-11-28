package render

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func PDF(ctx context.Context, html []byte, browserBin string) ([]byte, error) {
	bin := browserBin
	if bin == "" {
		for _, candidate := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
			if path, err := exec.LookPath(candidate); err == nil {
				bin = path
				break
			}
		}
	}
	if bin == "" {
		return nil, fmt.Errorf("PDF export requires Chromium; install chromium or set BROWSER_BIN")
	}

	dir, err := os.MkdirTemp("", "docuforge-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	input := filepath.Join(dir, "document.html")
	output := filepath.Join(dir, "document.pdf")
	if err := os.WriteFile(input, html, 0o600); err != nil {
		return nil, err
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, bin,
		"--headless", "--disable-gpu", "--no-sandbox", "--disable-dev-shm-usage",
		"--user-data-dir="+filepath.Join(dir, "chromium-profile"),
		"--no-pdf-header-footer", "--print-to-pdf="+output, "file://"+input,
	)
	if outputBytes, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("chromium PDF export failed: %w (%s)", err, string(outputBytes))
	}
	pdf, err := os.ReadFile(output)
	if err != nil {
		return nil, fmt.Errorf("read generated PDF: %w", err)
	}
	if len(pdf) < 5 || string(pdf[:5]) != "%PDF-" {
		return nil, fmt.Errorf("chromium returned an invalid PDF")
	}
	return pdf, nil
}
