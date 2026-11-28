package httpapi

import "testing"

func TestDetectSupportedUploadType(t *testing.T) {
	tests := []struct {
		name   string
		header []byte
		want   string
	}{
		{name: "PDF", header: []byte("%PDF-1.7"), want: "application/pdf"},
		{name: "JPEG", header: []byte{0xff, 0xd8, 0xff, 0xe0}, want: "image/jpeg"},
		{name: "PNG", header: []byte("\x89PNG\r\n\x1a\n"), want: "image/png"},
		{name: "WEBP", header: []byte("RIFF\x10\x00\x00\x00WEBPVP8 "), want: "image/webp"},
		{name: "unsupported", header: []byte("not an image"), want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectSupportedUploadType(tt.header); got != tt.want {
				t.Fatalf("detectSupportedUploadType() = %q, want %q", got, tt.want)
			}
		})
	}
}
