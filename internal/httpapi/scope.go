package httpapi

import (
	"database/sql"
	"net/http"
)

func (a *api) restricted(name string) bool {
	if name == "" || a.admin(name) {
		return false
	}
	s, err := a.db.Settings()
	return err != nil || s.Restricted
}
func (a *api) allowed(name string, id int64) bool {
	if !a.restricted(name) {
		return true
	}
	var n int
	return a.db.QueryRow("SELECT 1 FROM assignments WHERE question=? AND developer=?", id, name).Scan(&n) == nil
}
func (a *api) assign(w http.ResponseWriter, r *http.Request) {
	name := a.user(r)
	if !a.admin(name) {
		http.NotFound(w, r)
		return
	}
	var in struct {
		ID   int64
		User string
	}
	if !read(w, r, &in) {
		return
	}
	if err := a.db.Assign(in.ID, name, in.User); err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(http.StatusNoContent)
}
func (a *api) permitted(name string, id int64) error {
	if !a.allowed(name, id) {
		return sql.ErrNoRows
	}
	return nil
}
