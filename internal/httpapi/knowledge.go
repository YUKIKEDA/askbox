package httpapi

import (
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"strings"
)

func (a *api) knowledge(w http.ResponseWriter, r *http.Request) {
	user := a.user(r)
	if r.Method == "GET" {
		switch r.URL.Path {
		case "/api/guides":
			items, err := a.db.Guides(user != "" && !a.restricted(user))
			if err != nil {
				fail(w, err)
				return
			}
			jsonOut(w, items)
		case "/api/terms":
			if !a.admin(user) {
				http.NotFound(w, r)
				return
			}
			items, err := a.db.Terms()
			if err != nil {
				fail(w, err)
				return
			}
			jsonOut(w, items)
		}
		return
	}
	if user == "" || (!a.admin(user) && r.URL.Path != "/api/guides") {
		http.Error(w, "操作権限がありません", http.StatusForbidden)
		return
	}
	var err error
	switch r.URL.Path {
	case "/api/guides":
		var g store.Guide
		if !read(w, r, &g) {
			return
		}
		if !a.allowed(user, g.Source) || (a.restricted(user) && g.ID != 0) {
			http.NotFound(w, r)
			return
		}
		err = a.db.PublishGuide(g, user)
	case "/api/policy":
		var s store.Settings
		if !read(w, r, &s) {
			return
		}
		err = a.db.SaveSettings(s, user)
	case "/api/terms":
		var term struct{ Term, Meaning string }
		if !read(w, r, &term) {
			return
		}
		term.Term = strings.TrimSpace(term.Term)
		term.Meaning = strings.TrimSpace(term.Meaning)
		if term.Term == "" || len(term.Term) > 100 || len(term.Meaning) > 300 {
			err = store.ErrConflict
		} else if term.Meaning == "" {
			_, err = a.db.Exec("DELETE FROM glossary WHERE term=?", term.Term)
		} else {
			_, err = a.db.Exec("INSERT OR REPLACE INTO glossary VALUES(?,?)", term.Term, term.Meaning)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(http.StatusNoContent)
}
