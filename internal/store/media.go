package store

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func mediaRoot() string {
	dir := os.Getenv("ASKBOX_MEDIA")
	if !filepath.IsAbs(dir) {
		return ""
	}
	return dir
}
func mediaTool(name string) string {
	if root := mediaRoot(); root != "" && name == "ffmpeg" {
		path := filepath.Join(root, "node_modules", "@ffmpeg-installer", "win32-x64", "ffmpeg.exe")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return name
}
func ocr(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if root := mediaRoot(); root != "" {
		return output(ctx, "node", "--max-old-space-size=384", filepath.Join(root, "ocr.cjs"), path)
	}
	return output(ctx, "tesseract", path, "stdout", "-l", "jpn+eng")
}
func embedded(ctx context.Context, path string) string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return ""
	}
	defer func() { _ = r.Close() }()
	dir, err := os.MkdirTemp("", "askbox-media-")
	if err != nil {
		return ""
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var result strings.Builder
	budget := uint64(12 << 20)
	count := 0
	for _, entry := range r.File {
		if count == 4 || ctx.Err() != nil || result.Len() > 12000 {
			break
		}
		if !strings.HasPrefix(entry.Name, "word/media/") && !strings.HasPrefix(entry.Name, "ppt/media/") && !strings.HasPrefix(entry.Name, "xl/media/") {
			continue
		}
		if entry.UncompressedSize64 > budget {
			continue
		}
		budget -= entry.UncompressedSize64
		reader, err := entry.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(reader, 6<<20))
		_ = reader.Close()
		if err != nil || len(data) != int(entry.UncompressedSize64) {
			continue
		}
		info, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || info.Width < 80 || info.Height < 32 || int64(info.Width)*int64(info.Height) > 16000000 {
			continue
		}
		count++
		tmp := filepath.Join(dir, "image")
		if os.WriteFile(tmp, data, 0600) != nil {
			continue
		}
		text := strings.TrimSpace(ocr(ctx, tmp))
		if text == "" {
			text = "文字を読み取れませんでした"
		}
		fmt.Fprintf(&result, "\n埋め込み画像 %d（%d × %d）\n%s", count, info.Width, info.Height, text)
	}
	return result.String()
}
func OCRAvailable() bool {
	if dir := mediaRoot(); dir != "" {
		_, err := os.Stat(filepath.Join(dir, "ocr.cjs"))
		_, e := exec.LookPath("node")
		return err == nil && e == nil
	}
	_, err := exec.LookPath("tesseract")
	return err == nil
}
func VideoAvailable() bool { _, err := exec.LookPath(mediaTool("ffmpeg")); return err == nil }
