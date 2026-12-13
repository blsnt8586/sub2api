package admin

import "testing"

func TestValidAnnouncementMediaSignatures(t *testing.T) {
	tests := []struct {
		name string
		ext  string
		data []byte
		want bool
	}{
		{"mp4", ".mp4", []byte("\x00\x00\x00\x18ftypisom"), true},
		{"webm", ".webm", []byte{0x1a, 0x45, 0xdf, 0xa3}, true},
		{"png", ".png", []byte("\x89PNG\r\n\x1a\n"), true},
		{"jpeg", ".jpg", []byte{0xff, 0xd8, 0xff}, true},
		{"webp", ".webp", []byte("RIFFxxxxWEBP"), true},
		{"mismatched mp4", ".mp4", []byte("not an mp4!!!"), false},
		{"too short", ".mp4", []byte("ftyp"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validAnnouncementMedia(tt.ext, tt.data); got != tt.want {
				t.Fatalf("validAnnouncementMedia(%q) = %v, want %v", tt.ext, got, tt.want)
			}
		})
	}
}
