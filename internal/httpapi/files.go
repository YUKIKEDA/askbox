package httpapi

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/YUKIKEDA/askbox/internal/store"
	"github.com/google/uuid"
)

func (a *api) discard(files []store.File) {
	for _, f := range files {
		_ = os.Remove(filepath.Join(a.db.Dir, f.ID))
	}
}
func (a *api) readQuestion(w http.ResponseWriter, r *http.Request) (store.Question, bool) {
	var in struct {
		Name, Department, Body string
		Public                 bool
	}
	q := store.Question{}
	if r.Header.Get("Content-Type") == "application/json" {
		if !read(w, r, &in) {
			return q, false
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 520<<20)
		err := r.ParseMultipartForm(2 << 20)
		if r.MultipartForm != nil {
			defer func() { _ = r.MultipartForm.RemoveAll() }()
		}
		if err != nil || len(r.MultipartForm.File["files"]) > 5 {
			http.Error(w, "添付は5件、合計520MBまでです", http.StatusBadRequest)
			return q, false
		}
		in.Name = r.PostForm.Get("name")
		in.Department = r.PostForm.Get("department")
		in.Body = r.PostForm.Get("body")
		in.Public = r.PostForm.Get("public") == "true"
		if err := os.MkdirAll(a.db.Dir, 0700); err != nil {
			fail(w, err)
			return q, false
		}
		for index, part := range r.MultipartForm.File["files"] {
			f, err := saveFile(a.db.Dir, part)
			if err != nil {
				if errors.Is(err, errFormat) {
					http.Error(w, "添付の形式またはサイズを確認してください", http.StatusBadRequest)
				} else {
					fail(w, err)
				}
				return q, false
			}
			f.Shared = in.Public && r.PostForm.Get("share_"+strconv.Itoa(index)) == "true"
			q.Files = append(q.Files, f)
		}
	}
	q.Name = strings.TrimSpace(in.Name)
	q.Body = strings.TrimSpace(in.Body)
	q.Department = strings.TrimSpace(in.Department)
	q.Public = in.Public
	return q, true
}

var errFormat = errors.New("invalid file")

func saveFile(dir string, h *multipart.FileHeader) (store.File, error) {
	f := store.File{ID: uuid.NewString(), Name: filepath.Base(h.Filename), Size: h.Size, Type: "application/octet-stream"}
	if f.Size <= 0 || len(f.Name) > 255 || strings.ContainsAny(f.Name, "\r\n\x00") {
		return f, errFormat
	}
	src, err := h.Open()
	if err != nil {
		return f, err
	}
	defer func() { _ = src.Close() }()
	sample := make([]byte, min(f.Size, 512))
	if _, err = src.ReadAt(sample, 0); err != nil {
		return f, err
	}
	kind := http.DetectContentType(sample)
	ext := strings.ToLower(filepath.Ext(f.Name))
	limit := int64(100 << 20)
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp":
		limit = 20 << 20
		if ext == ".jpg" {
			ext = ".jpeg"
		}
		if kind != "image/"+ext[1:] {
			return f, errFormat
		}
		f.Type = kind
	case ".mov", ".mp4", ".webm":
		limit = 500 << 20
		if ext == ".webm" {
			if kind != "video/webm" {
				return f, errFormat
			}
		} else if len(sample) < 12 || string(sample[4:8]) != "ftyp" {
			return f, errFormat
		}
	case ".txt", ".log", ".csv":
		if bytes.Contains(sample, []byte{0}) || !utf8.ValidString(f.Name) || !strings.HasPrefix(kind, "text/plain") {
			return f, errFormat
		}
	case ".pdf":
		if kind != "application/pdf" {
			return f, errFormat
		}
	case ".xlsx", ".docx", ".pptx":
		if f.Size > limit {
			return f, errFormat
		}
		z, err := zip.NewReader(src, f.Size)
		if err != nil || len(z.File) > 10000 {
			return f, errFormat
		}
		path := map[string]string{".xlsx": "xl/workbook.xml", ".docx": "word/document.xml", ".pptx": "ppt/presentation.xml"}[ext]
		member, err := z.Open(path)
		if err != nil {
			return f, errFormat
		}
		_ = member.Close()
	default:
		return f, errFormat
	}
	if f.Size > limit {
		return f, errFormat
	}
	file := filepath.Join(dir, f.ID)
	dst, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return f, err
	}
	n, err := io.Copy(dst, src)
	closeErr := dst.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil && n != f.Size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		_ = os.Remove(file)
	}
	return f, err
}
func (a *api) download(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if uuid.Validate(id) != nil {
		http.NotFound(w, r)
		return
	}
	user := a.user(r)
	if a.restricted(user) {
		var question int64
		if a.db.QueryRow("SELECT question FROM attachments WHERE id=?", id).Scan(&question) != nil || !a.allowed(user, question) {
			http.NotFound(w, r)
			return
		}
	}
	var name, kind string
	var qid int64
	err := a.db.QueryRow(`SELECT a.name,a.type,a.question FROM attachments a JOIN grants g ON a.question=g.question WHERE a.id=? AND (g.owner=? OR ? OR a.id IN(SELECT file FROM public_files))`, id, store.Hash(cookie(r, "owner")), a.user(r) != "").Scan(&name, &kind, &qid)
	if err != nil {
		fail(w, err)
		return
	}
	if user == "" {
		user = "ログインなし"
	}
	if _, err = a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,strftime('%Y-%m-%dT%H:%M:%SZ','now'))", qid, user, "attachment.read"); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeFile(w, r, filepath.Join(a.db.Dir, id))
}
