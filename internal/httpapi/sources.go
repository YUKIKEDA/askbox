package httpapi

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"net/http"
	"strconv"
	"strings"
)

func (a *api) sourcesAPI(w http.ResponseWriter, r *http.Request) {
	user := a.user(r)
	if user == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" {
		list := []investigation.SyncStatus{}
		for i, s := range a.sourceList() {
			status := s.Status()
			status.Enabled = a.enabled(i)
			if !status.Enabled {
				status.Write = false
				if !a.admin(user) {
					status = investigation.SyncStatus{}
				}
			}
			list = append(list, status)
		}
		jsonOut(w, list)
		return
	}
	var in struct {
		Index                   int
		ID                      int64
		Title, Body, Repository string
		Confirmed               bool
	}
	if !read(w, r, &in) {
		return
	}
	if in.Index < 0 || in.Index >= len(a.sourceList()) || !a.enabled(in.Index) {
		http.NotFound(w, r)
		return
	}
	s := a.sourceList()[in.Index]
	if r.URL.Path == "/api/sync" && a.admin(user) {
		s.Wake()
		w.WriteHeader(204)
		return
	}
	if r.URL.Path != "/api/issue" || !in.Confirmed || in.Repository != s.Repository || in.ID <= 0 || !s.Status().Write {
		http.NotFound(w, r)
		return
	}
	if !a.allowed(user, in.ID) {
		http.NotFound(w, r)
		return
	}
	var n int
	if err := a.db.QueryRow("SELECT id FROM questions WHERE id=?", in.ID).Scan(&n); err != nil {
		fail(w, err)
		return
	}
	if _, err := a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,datetime('now'))", in.ID, user, "issue.request "+s.Repository); err != nil {
		fail(w, err)
		return
	}
	number, err := s.CreateIssue(r.Context(), in.Title, in.Body)
	if err != nil {
		http.Error(w, "作成結果が不明です。再送前にGitHubを確認してください。", http.StatusBadGateway)
		return
	}
	link := strings.TrimRight(s.Origin, "/") + "/" + s.Repository + "/issues/" + strconv.Itoa(number)
	_, err = a.db.Exec("INSERT INTO notes(question,actor,body,created) VALUES(?,?,?,datetime('now'))", in.ID, user, link)
	if err != nil {
		http.Error(w, "作成済み "+link, http.StatusInternalServerError)
		return
	}
	a.broadcast()
	jsonOut(w, map[string]string{"link": link})
}
