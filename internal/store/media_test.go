package store

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMediaFixtures(t *testing.T) {
	if os.Getenv("ASKBOX_MEDIA_TEST") != "1" {
		t.Skip("run scripts/media.ps1 and node web/media.mjs")
	}
	root := filepath.Join(mediaRoot(), "fixtures")
	for _, name := range []string{"0.png", "0.jpg", "test.webp", "test.pdf", "test.mp4", "test.webm", "test.mov", "embedded.docx"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(root, name)
			var value string
			switch filepath.Ext(name) {
			case ".docx":
				data, e := os.ReadFile(filepath.Join(root, "0.png"))
				if e != nil {
					t.Fatal(e)
				}
				f, e := os.Create(filepath.Join(t.TempDir(), name))
				if e != nil {
					t.Fatal(e)
				}
				w := zip.NewWriter(f)
				item, e := w.Create("word/media/image1.png")
				if e != nil {
					t.Fatal(e)
				}
				if _, e = item.Write(data); e != nil {
					t.Fatal(e)
				}
				if e = w.Close(); e != nil {
					t.Fatal(e)
				}
				if e = f.Close(); e != nil {
					t.Fatal(e)
				}
				value = embedded(t.Context(), f.Name())
			case ".pdf":
				value = pageText(t.Context(), path)
			case ".mp4", ".webm", ".mov":
				value = analyzeVideo(t.Context(), path)
				if !strings.Contains(value, "87654") {
					t.Errorf("scene change missing %q", value)
				}
			default:
				value = ocr(t.Context(), path)
			}
			if !strings.Contains(value, "12345") {
				t.Fatalf("text missing: %q", value)
			}
		})
	}
}
