package httpapi

import (
	"context"
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"time"
)

func (a *api) Review(ctx context.Context) {
	for ctx.Err() == nil {
		h, cancel := context.WithTimeout(ctx, time.Minute)
		versions := map[string]string{}
		refs, _ := a.db.References()
		reasons := map[store.EvidenceKey]string{}
		for i, s := range a.sourceList() {
			if a.enabled(i) {
				versions[s.Name] = s.Reference(h)
				for k, paths := range refs {
					if k.Name == s.Name && k.SHA != versions[s.Name] && h.Err() == nil {
						reasons[k] = s.Impact(h, k.SHA, versions[s.Name], paths)
					}
				}
			}
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if changed, err := a.db.ReviewImpact(versions, reasons); err == nil && changed {
			a.broadcast()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}
func (a *api) flagGuide(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID int64 }
	if !read(w, r, &in) {
		return
	}
	if _, err := a.db.Exec("INSERT OR IGNORE INTO review SELECT id,'利用者からの指摘' FROM guides WHERE id=? AND id NOT IN (SELECT guide FROM retired)", in.ID); err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(http.StatusNoContent)
}
