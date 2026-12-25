package httpapi

import (
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"strconv"
)

func (a *api) history(w http.ResponseWriter, r *http.Request) {
	user := a.user(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if user == "" || a.restricted(user) || err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	rows, err := a.db.Query("SELECT title,flow,updated FROM guide_history WHERE guide=? ORDER BY id DESC LIMIT 30", id)
	if err != nil {
		fail(w, err)
		return
	}
	defer func() { _ = rows.Close() }()
	result := []store.Guide{}
	for rows.Next() {
		var g store.Guide
		var raw string
		if err = rows.Scan(&g.Title, &raw, &g.Updated); err != nil {
			fail(w, err)
			return
		}
		if err = json.Unmarshal([]byte(raw), &g.Flow); err != nil {
			fail(w, err)
			return
		}
		result = append(result, g)
	}
	if err = rows.Err(); err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, result)
}
