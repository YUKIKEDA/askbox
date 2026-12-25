package httpapi

import (
	"context"
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// An operator-supplied program receives one absolute path. Only exit code zero accepts the file.
func (a *api) scan(ctx context.Context, file store.File) bool {
	if a.Scanner == "" {
		return true
	}
	if !filepath.IsAbs(a.Scanner) {
		return false
	}
	path, e := filepath.Abs(filepath.Join(a.db.Dir, file.ID))
	if e != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.Scanner, path)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir(), "PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = time.Second
	return cmd.Run() == nil
}
func (a *api) scanAll(w http.ResponseWriter, r *http.Request, q store.Question) bool {
	for _, file := range q.Files {
		if !a.scan(r.Context(), file) {
			http.Error(w, "安全性を確認できない添付があります。ファイルを外すか、管理者にご相談ください。", http.StatusUnprocessableEntity)
			return false
		}
	}
	return true
}
