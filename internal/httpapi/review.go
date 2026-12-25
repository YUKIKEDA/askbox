package httpapi

import (
	"context"
	"net/http"
	"time"
)

func (a *api) Review(ctx context.Context) {
	for ctx.Err() == nil {
		h, cancel := context.WithTimeout(ctx, time.Minute)
		versions := map[string]string{}
		for i, s := range a.sources {
			if a.enabled(i) {
				versions[s.Name] = s.Reference(h)
			}
		}
		cancel()
		if ctx.Err() != nil {
			return
		}
		if changed, err := a.db.ReviewVersions(versions); err == nil && changed {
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
