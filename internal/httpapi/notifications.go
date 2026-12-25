package httpapi

import (
	push "github.com/SherClockHolmes/webpush-go"
	"net/http"
)

func (a *api) notifications(w http.ResponseWriter, r *http.Request) {
	owner := cookie(r, "owner")
	var err error
	if r.URL.Path == "/api/read" {
		var body struct {
			ID     int64
			Events []string
		}
		if !read(w, r, &body) {
			return
		}
		if !a.allowed(a.user(r), body.ID) {
			http.NotFound(w, r)
			return
		}
		err = a.db.Seen(owner, a.user(r), body.ID, body.Events)
	} else {
		if r.TLS == nil && !local(r) {
			http.NotFound(w, r)
			return
		}
		var sub push.Subscription
		if !read(w, r, &sub) {
			return
		}
		err = a.db.Subscribe(owner, sub, a.Channels)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
