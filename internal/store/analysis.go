package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	archivepath "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func csvText(data []byte) string {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	var out strings.Builder
	header, err := reader.Read()
	if err != nil || len(header) > 100 {
		return string(data)
	}
	type profile struct{ empty, number, text int }
	columns := make([]profile, len(header))
	n := 0
	for n < 500 {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Fprintln(&out, "CSVの形式を確認してください")
			break
		}
		n++
		if len(row) != len(header) {
			fmt.Fprintf(&out, "%d行目の列数が異なります\n", n+1)
			continue
		}
		for i, cell := range row {
			value := strings.TrimSpace(cell)
			if value == "" {
				columns[i].empty++
			} else if _, err := strconv.ParseFloat(value, 64); err == nil {
				columns[i].number++
			} else {
				columns[i].text++
			}
		}
	}
	fmt.Fprintf(&out, "先頭行を見出しとした標本 %d件\n", n)
	for i, col := range columns {
		fmt.Fprintf(&out, "%s 数値%d 文字%d 空欄%d", header[i], col.number, col.text, col.empty)
		if col.number > 0 && col.text > 0 {
			out.WriteString(" 型混在")
		}
		out.WriteByte('\n')
	}
	return out.String() + string(data)
}
func excelText(path string) string {
	r, err := zip.OpenReader(path)
	if err != nil {
		return ""
	}
	defer func() { _ = r.Close() }()
	var shared []string
	names := map[string]string{}
	refs := map[string]string{}
	var out strings.Builder
	budget := uint64(24 << 20)
	for pass := 0; pass < 2; pass++ {
		for _, entry := range r.File {
			sheet := strings.HasPrefix(entry.Name, "xl/worksheets/sheet") && strings.HasSuffix(entry.Name, ".xml")
			if (pass == 1) != sheet || (!sheet && entry.Name != "xl/_rels/workbook.xml.rels" && entry.Name != "xl/workbook.xml" && entry.Name != "xl/sharedStrings.xml") {
				continue
			}
			if entry.UncompressedSize64 > budget {
				return out.String()
			}
			budget -= entry.UncompressedSize64
			f, err := entry.Open()
			if err != nil {
				continue
			}
			dec := xml.NewDecoder(io.LimitReader(f, 8<<20))
			if sheet {
				name := entry.Name
				if label := names[refs[name]]; label != "" {
					name = label + " (" + name + ")"
				}
				fmt.Fprintln(&out, name)
			}
			for out.Len() < 16000 {
				token, e := dec.Token()
				if e != nil {
					break
				}
				tag, ok := token.(xml.StartElement)
				if !ok {
					continue
				}
				switch tag.Name.Local {
				case "Relationship":
					var rel struct {
						ID     string `xml:"Id,attr"`
						Target string `xml:"Target,attr"`
						Mode   string `xml:"TargetMode,attr"`
					}
					if entry.Name == "xl/_rels/workbook.xml.rels" && dec.DecodeElement(&rel, &tag) == nil && rel.ID != "" && rel.Mode != "External" {
						target := rel.Target
						if !strings.HasPrefix(target, "/") {
							target = archivepath.Join("xl", target)
						}
						refs[strings.TrimPrefix(target, "/")] = rel.ID
					}
				case "sheet":
					var label, id string
					for _, a := range tag.Attr {
						switch a.Name.Local {
						case "id":
							id = a.Value
						case "name":
							label = a.Value
						}
					}
					if id != "" && entry.Name == "xl/workbook.xml" {
						names[id] = label
					}
				case "si":
					var item struct {
						Text string   `xml:"t"`
						Runs []string `xml:"r>t"`
					}
					if dec.DecodeElement(&item, &tag) == nil {
						shared = append(shared, item.Text+strings.Join(item.Runs, ""))
					}
				case "c":
					var cell struct {
						Ref     string   `xml:"r,attr"`
						Type    string   `xml:"t,attr"`
						Value   string   `xml:"v"`
						Formula string   `xml:"f"`
						Text    string   `xml:"is>t"`
						Runs    []string `xml:"is>r>t"`
					}
					if dec.DecodeElement(&cell, &tag) != nil {
						continue
					}
					value := cell.Value + cell.Text + strings.Join(cell.Runs, "")
					if cell.Type == "s" {
						if i, e := strconv.Atoi(value); e == nil && i >= 0 && i < len(shared) {
							value = shared[i]
						}
					}
					if cell.Type == "e" {
						value = "エラー " + value
					}
					if cell.Formula != "" {
						value = "=" + cell.Formula + " → " + value
					}
					if value != "" && len(value) < 4096 {
						fmt.Fprintln(&out, cell.Ref, value)
					}
				}
			}
			_ = f.Close()
			if out.Len() >= 16000 {
				return out.String()
			}
		}
	}
	return out.String()
}
func pageText(ctx context.Context, path string) string {
	text := output(ctx, "pdftotext", "-f", "1", "-l", "10", path, "-")
	if strings.TrimSpace(text) != "" {
		return text
	}
	if !OCRAvailable() {
		return ""
	}
	dir, err := os.MkdirTemp("", "askbox-pages-")
	if err != nil {
		return ""
	}
	defer func() { _ = os.RemoveAll(dir) }()
	for page := 1; page <= 5; page++ {
		number := strconv.Itoa(page)
		prefix := filepath.Join(dir, number)
		cmd := exec.CommandContext(ctx, "pdftoppm", "-f", number, "-l", number, "-singlefile", "-scale-to", "1600", "-png", path, prefix)
		cmd.Env = parserEnv()
		if runParser(cmd) != nil {
			break
		}
		result := ocr(ctx, prefix+".png")
		if strings.TrimSpace(result) != "" {
			text += "\nページ " + number + "\n" + result
		}
		if len(text) > 16000 {
			break
		}
	}
	return text
}
func parserEnv() []string {
	var env []string
	for _, k := range []string{"SystemRoot", "PATH", "TEMP", "TMP", "TESSDATA_PREFIX", "ASKBOX_MEDIA", "ASKBOX_OCR_LANGUAGE", "LANG"} {
		env = append(env, k+"="+os.Getenv(k))
	}
	return append(env, "OMP_THREAD_LIMIT=2")
}

var videoSlot = make(chan struct{}, 1)

func analyzeVideo(ctx context.Context, path string) string {
	select {
	case videoSlot <- struct{}{}:
		defer func() { <-videoSlot }()
	case <-ctx.Done():
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	return videoText(ctx, path)
}
