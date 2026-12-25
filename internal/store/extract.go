package store

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (d DB) Extract(ctx context.Context, id int64) (string, error) {
	q := Question{ID: id}
	if err := d.files(&q); err != nil {
		return "", err
	}
	var text strings.Builder
	for i, f := range q.Files {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		path := filepath.Join(d.Dir, f.ID)
		var content string
		switch strings.ToLower(filepath.Ext(f.Name)) {
		case ".txt", ".csv", ".log":
			file, err := os.Open(path)
			if err == nil {
				b, _ := io.ReadAll(io.LimitReader(file, 16000))
				_ = file.Close()
				content = string(b)
				if strings.EqualFold(filepath.Ext(f.Name), ".csv") {
					content = csvText(b)
				}
			}
		case ".xlsx":
			content = excelText(path) + embedded(ctx, path)
		case ".docx", ".pptx":
			content = officeText(path) + embedded(ctx, path)
		case ".pdf":
			content = pageText(ctx, path)
		case ".jpg", ".jpeg", ".png", ".webp":
			content = ocr(ctx, path)
		case ".mov", ".mp4", ".webm":
			content = analyzeVideo(ctx, path)
		}
		if strings.TrimSpace(content) == "" {
			content = "抽出できませんでした。原本をご確認ください。"
		}
		fmt.Fprintf(&text, "資料 %d\n%s\n", i+1, strings.ToValidUTF8(content, "�"))
		if text.Len() > 30000 {
			break
		}
	}
	return text.String(), nil
}
func officeText(path string) string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return ""
	}
	defer func() { _ = r.Close() }()
	var out strings.Builder
	budget := uint64(16 << 20)
	for _, f := range r.File {
		supported := (f.Name == "word/document.xml" || f.Name == "xl/sharedStrings.xml" || strings.HasPrefix(f.Name, "xl/worksheets/sheet") || strings.HasPrefix(f.Name, "ppt/slides/slide"))
		if !supported || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		if f.UncompressedSize64 > budget {
			break
		}
		budget -= f.UncompressedSize64
		reader, err := f.Open()
		if err != nil {
			continue
		}
		if strings.HasPrefix(f.Name, "ppt/slides/slide") {
			fmt.Fprintln(&out, "\n"+f.Name)
		}
		var start string
		dec := xml.NewDecoder(io.LimitReader(reader, 4<<20))
		for out.Len() < 16000 {
			tok, e := dec.Token()
			if e != nil {
				break
			}
			if el, ok := tok.(xml.StartElement); ok && strings.HasPrefix(f.Name, "ppt/") {
				attr := func(key string) string {
					for _, a := range el.Attr {
						if a.Name.Local == key && len(a.Value) < 1024 {
							return a.Value
						}
					}
					return ""
				}
				switch el.Name.Local {
				case "cNvPr":
					fmt.Fprintf(&out, "\n図形 %s %s %s ", attr("id"), attr("name"), attr("descr"))
				case "prstGeom":
					fmt.Fprintf(&out, "形状 %s ", attr("prst"))
				case "cxnSp":
					start = ""
				case "stCxn":
					start = attr("id")
				case "endCxn":
					if start != "" && attr("id") != "" {
						fmt.Fprintf(&out, "\n接続 %s → %s\n", start, attr("id"))
					}
				}
			}
			if t, ok := tok.(xml.CharData); ok {
				word := strings.TrimSpace(string(t))
				if word != "" && len(word) < 4096 {
					out.WriteString(word + " ")
				}
			}
		}
		_ = reader.Close()
		if out.Len() >= 16000 {
			break
		}
	}
	return out.String()
}
func runParser(cmd *exec.Cmd) error {
	closeJob, e := startParser(cmd)
	if e != nil {
		return e
	}
	defer closeJob()
	return cmd.Wait()
}
func output(ctx context.Context, name string, args ...string) string {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = parserEnv()
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	closeJob, e := startParser(cmd)
	if e != nil {
		_ = pipe.Close()
		return ""
	}
	defer closeJob()
	data, err := io.ReadAll(io.LimitReader(pipe, 16000))
	_ = pipe.Close()
	_ = cmd.Wait()
	if err != nil {
		return ""
	}
	return string(data)
}
func videoText(ctx context.Context, path string) string {
	dir, err := os.MkdirTemp("", "askbox-frames-")
	if err != nil {
		return ""
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cmd := exec.CommandContext(ctx, mediaTool("ffmpeg"), "-nostdin", "-protocol_whitelist", "file", "-format_whitelist", "mov,matroska,webm", "-threads", "2", "-i", path, "-t", "120", "-vf", "scale=1200:-2,select='eq(n,0)+gt(scene,0.015)+gte(t-prev_selected_t,10)'", "-vsync", "vfr", "-frames:v", "8", filepath.Join(dir, "%d.png"))
	cmd.Env = parserEnv()
	if runParser(cmd) != nil {
		return ""
	}
	var content strings.Builder
	for i := 1; i <= 8; i++ {
		frame := filepath.Join(dir, fmt.Sprintf("%d.png", i))
		if _, err = os.Stat(frame); err != nil {
			break
		}
		result := ocr(ctx, frame)
		if strings.TrimSpace(result) != "" && !strings.Contains(content.String(), result) {
			fmt.Fprintf(&content, "\n代表フレーム %d\n%s", i, result)
		}
		if content.Len() >= 16000 {
			break
		}
	}
	return content.String()
}
