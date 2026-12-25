package httpapi

import (
	"net/http"
	"strings"

	"github.com/YUKIKEDA/askbox/internal/store"
	"golang.org/x/crypto/bcrypt"
)

func (a *api) admin(user string) bool {
	var ok bool
	return user != "" && a.db.QueryRow("SELECT admin FROM users WHERE name=?", user).Scan(&ok) == nil && ok
}
func (a *api) accounts(w http.ResponseWriter, r *http.Request) {
	actor := a.user(r)
	if !a.admin(actor) {
		http.Error(w, "管理者のログインが必要です", http.StatusForbidden)
		return
	}
	if r.Method == "GET" {
		rows, err := a.db.Query("SELECT name FROM users WHERE admin=0 ORDER BY name")
		if err != nil {
			fail(w, err)
			return
		}
		defer func() { _ = rows.Close() }()
		names := []string{}
		for rows.Next() {
			var n string
			if err = rows.Scan(&n); err != nil {
				fail(w, err)
				return
			}
			names = append(names, n)
		}
		if err = rows.Err(); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, names)
		return
	}
	var in struct {
		Name, Password string
		Disable        bool
	}
	if !read(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 || (!in.Disable && (len(in.Password) < 12 || len(in.Password) > 72)) {
		http.Error(w, "名前とパスワードを確認してください", http.StatusBadRequest)
		return
	}
	var hash []byte
	if !in.Disable {
		var err error
		hash, err = bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(w, err)
			return
		}
	}
	if err := a.db.SetDeveloper(actor, in.Name, hash, in.Disable); err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(http.StatusNoContent)
}
func (a *api) access(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil && !local(r) {
		http.Error(w, "引き継ぎにはHTTPSが必要です", http.StatusForbidden)
		return
	}
	var in struct {
		ID     int64
		Token  string
		Action string
	}
	if !read(w, r, &in) {
		return
	}
	owner := cookie(r, "owner")
	admin := a.admin(a.user(r))
	if owner == "" {
		http.Error(w, "再読み込みしてください", http.StatusUnauthorized)
		return
	}
	var err error
	switch in.Action {
	case "issue":
		var token string
		token, err = a.db.Transfer(in.ID, owner, admin)
		if err == nil {
			jsonOut(w, map[string]string{"token": token})
			return
		}
	case "revoke":
		err = a.db.Revoke(in.ID, owner, admin)
	case "redeem":
		in.ID, err = a.db.Redeem(in.Token, owner)
	default:
		err = store.ErrConflict
	}
	if err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	jsonOut(w, map[string]int64{"id": in.ID})
}
