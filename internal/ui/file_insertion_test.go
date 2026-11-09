package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectAndFormatPath(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "diagram.png")
	if err := os.WriteFile(imgPath, []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	codePath := filepath.Join(tmpDir, "server.go")
	if err := os.WriteFile(codePath, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	customFilePath := filepath.Join(tmpDir, "custom.xyz")
	if err := os.WriteFile(customFilePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		input      string
		wantFmt    string
		wantDetect bool
	}{
		{
			name:       "Existing image file",
			input:      imgPath,
			wantFmt:    "[imagen: " + imgPath + "]",
			wantDetect: true,
		},
		{
			name:       "Existing code file",
			input:      codePath,
			wantFmt:    "[archivo: " + codePath + "]",
			wantDetect: true,
		},
		{
			name:       "Existing non-standard extension file",
			input:      customFilePath,
			wantFmt:    "[archivo: " + customFilePath + "]",
			wantDetect: true,
		},
		{
			name:       "Non-existent file with known code extension",
			input:      "missing_file.py",
			wantFmt:    "[archivo: missing_file.py]",
			wantDetect: true,
		},
		{
			name:       "Non-existent file with image extension",
			input:      "screenshots/app_view.webp",
			wantFmt:    "[imagen: screenshots/app_view.webp]",
			wantDetect: true,
		},
		{
			name:       "Already formatted badge preserved",
			input:      "[imagen: existing.png]",
			wantFmt:    "[imagen: existing.png]",
			wantDetect: true,
		},
		{
			name:       "Plain word without path or file traits",
			input:      "helloWorld",
			wantFmt:    "helloWorld",
			wantDetect: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFmt, gotDetect := DetectAndFormatPath(tc.input)
			if gotDetect != tc.wantDetect {
				t.Errorf("DetectAndFormatPath(%q) gotDetect = %v, want %v", tc.input, gotDetect, tc.wantDetect)
			}
			if gotFmt != tc.wantFmt {
				t.Errorf("DetectAndFormatPath(%q) gotFmt = %q, want %q", tc.input, gotFmt, tc.wantFmt)
			}
		})
	}
}

func TestFormatSentFilesComprehensive(t *testing.T) {
	tmpDir := t.TempDir()
	docPath := filepath.Join(tmpDir, "notes.md")
	if err := os.WriteFile(docPath, []byte("# Notes"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Quoted path with extra arguments
	in1 := `"` + docPath + `" please review this documentation`
	out1 := formatSentFiles(in1)
	expectedPrefix1 := "[archivo: " + docPath + "] please review this documentation"
	if out1 != expectedPrefix1 {
		t.Errorf("formatSentFiles quoted path failed: got %q, want %q", out1, expectedPrefix1)
	}

	// 2. Multiline paste with image path and instructions
	in2 := "screenshots/mockup.png check this layout\nline two of explanation"
	out2 := formatSentFiles(in2)
	lines := strings.Split(out2, "\n")
	if !strings.HasPrefix(lines[0], "[imagen: screenshots/mockup.png]") {
		t.Errorf("formatSentFiles multiline failed: got line 0 %q", lines[0])
	}
	if lines[1] != "line two of explanation" {
		t.Errorf("formatSentFiles multiline second line altered: got %q", lines[1])
	}

	// 3. Existing badges not duplicated or corrupted
	in3 := "[archivo: internal/ui/form.go] review line 10"
	out3 := formatSentFiles(in3)
	if out3 != in3 {
		t.Errorf("formatSentFiles touched already formatted badge: got %q, want %q", out3, in3)
	}
}
