package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"golang.org/x/crypto/bcrypt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type api struct {
	WindowsAliases   map[string]string
	ProxySecret      string
	Knowledge        *investigation.AI
	proposals        chan struct{}
	RepositoryOwners []string
	Scanner          string
	catalog          catalog
	Channels         store.Channels
	sources          []investigation.Source
	db               store.DB
	output           bool
	mu               sync.Mutex
	subs             map[chan struct{}]bool
}

type Server struct {
	http.Handler
	*api
}

func New(db store.DB, files fs.FS, output bool, sources ...investigation.Source) *Server {
	a := &api{proposals: make(chan struct{}, 1), db: db, output: output, subs: make(map[chan struct{}]bool)}
	a.sources = sources
	m := http.NewServeMux()
	for _, route := range []string{"GET /api/guides", "POST /api/guides", "POST /api/terms", "GET /api/terms", "POST /api/policy"} {
		m.HandleFunc(route, a.knowledge)
	}
	m.HandleFunc("POST /api/proposal", a.proposal)
	m.HandleFunc("POST /api/read", a.notifications)
	m.HandleFunc("POST /api/push", a.notifications)
	for _, route := range []string{"GET /api/sources", "POST /api/sync", "POST /api/issue"} {
		m.HandleFunc(route, a.sourcesAPI)
	}
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var n int
		if err := db.QueryRowContext(ctx, "SELECT 1 FROM settings WHERE key='installation'").Scan(&n); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("X-Askbox-Health", "ready")
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("GET /api/operations", a.operations)
	m.HandleFunc("POST /api/assign", a.assign)
	m.HandleFunc("POST /api/repositories", a.addRepository)
	m.HandleFunc("POST /api/register", a.register)
	m.HandleFunc("POST /api/flag", a.flagGuide)
	m.HandleFunc("GET /api/guides/{id}/history", a.history)
	m.HandleFunc("GET /api/me", a.me)
	m.HandleFunc("GET /api/accounts", a.accounts)
	m.HandleFunc("POST /api/accounts", a.accounts)
	m.HandleFunc("POST /api/access", a.access)
	m.HandleFunc("POST /api/setup", a.login)
	m.HandleFunc("POST /api/login", a.login)
	m.HandleFunc("POST /api/logout", a.logout)
	m.HandleFunc("GET /api/questions", a.questions)
	m.HandleFunc("POST /api/related", a.related)
	m.HandleFunc("POST /api/investigate", a.investigate)
	m.HandleFunc("POST /api/questions", a.create)
	m.HandleFunc("POST /api/questions/{id}/{action}", a.change)
	m.HandleFunc("GET /api/updates", a.updates)
	m.HandleFunc("GET /api/files/{id}", a.download)
	m.HandleFunc("/api/", http.NotFound)
	m.Handle("/", http.FileServerFS(files))
	protected := http.NewCrossOriginProtection().Handler(m)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		upload := r.URL.Path == "/api/questions" && r.Header.Get("X-Askbox-Upload") == "1"
		if r.Method == "POST" && r.Header.Get("Content-Type") != "application/json" && !upload {
			http.Error(w, "JSONのみ送信できます", http.StatusUnsupportedMediaType)
			return
		}
		protected.ServeHTTP(w, r)
	})
	return &Server{handler, a}
}
func jsonOut(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Print(err)
	}
}
func read(w http.ResponseWriter, r *http.Request, data any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(data) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "入力内容を確認してください", http.StatusBadRequest)
		return false
	}
	return true
}
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, investigation.ErrFlow), errors.Is(err, store.ErrConflict):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "質問を確認できません", http.StatusNotFound)
	case errors.Is(err, store.ErrSolved):
		http.Error(w, "解決済みです", http.StatusConflict)
	default:
		log.Print(err)
		http.Error(w, "処理できませんでした", http.StatusInternalServerError)
	}
}
func cookie(r *http.Request, key string) string {
	c, err := r.Cookie(key)
	if err != nil {
		return ""
	}
	return c.Value
}
func set(w http.ResponseWriter, r *http.Request, k, v string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: k, Value: v, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
}
func local(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(host).IsLoopback()
}
func (a *api) user(r *http.Request) string {
	if !local(r) && r.TLS == nil {
		return ""
	}
	if r.Header.Get("X-Askbox-Windows") != "" || r.Header.Get("X-Askbox-Proxy") != "" {
		if !local(r) || r.TLS == nil || len(a.ProxySecret) < 32 || len(r.Header.Values("X-Askbox-Windows")) != 1 || len(r.Header.Values("X-Askbox-Proxy")) != 1 || subtle.ConstantTimeCompare([]byte(a.ProxySecret), []byte(r.Header.Get("X-Askbox-Proxy"))) != 1 {
			return ""
		}
		alias := a.WindowsAliases[r.Header.Get("X-Askbox-Windows")]
		var dev string
		if alias != "" && a.db.QueryRow("SELECT name FROM users WHERE name=? AND admin=0", alias).Scan(&dev) == nil {
			return dev
		}
		return ""
	}
	var name string
	err := a.db.QueryRow("SELECT name FROM sessions WHERE token=? AND expires>?", store.Hash(cookie(r, "session")), time.Now().Unix()).Scan(&name)
	if err != nil {
		return ""
	}
	return name
}
func (a *api) me(w http.ResponseWriter, r *http.Request) {
	if cookie(r, "owner") == "" {
		set(w, r, "owner", rand.Text(), 365*86400)
	}
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil {
		fail(w, err)
		return
	}
	name := a.user(r)
	pending := 0
	if name != "" && a.output {
		var err error
		pending, err = a.db.Pending()
		if err != nil {
			fail(w, err)
			return
		}
	}
	policy, err := a.db.Settings()
	if err != nil {
		fail(w, err)
		return
	}
	inbox, err := a.db.Inbox(cookie(r, "owner"), name)
	if err != nil {
		fail(w, err)
		return
	}
	if !a.admin(name) {
		policy.Groups = ""
		policy.Rules = ""
		policy.Limits = nil
	}
	if a.restricted(name) {
		pending = 0
		for id := range inbox {
			if !a.allowed(name, id) {
				delete(inbox, id)
			}
		}
	}
	jsonOut(w, map[string]any{"inbox": inbox, "push": a.Channels.Key(), "policy": policy, "name": name, "admin": a.admin(name), "setup": count == 0 && local(r) && r.Header.Get("X-Askbox-Proxy") == "", "login": local(r) || r.TLS != nil, "output": a.output && name != "", "pending": pending})
}
func (a *api) login(w http.ResponseWriter, r *http.Request) {
	setup := r.URL.Path == "/api/setup"
	if r.Header.Get("X-Askbox-Proxy") != "" || r.Header.Get("X-Askbox-Windows") != "" || !local(r) && (setup || r.TLS == nil) {
		http.Error(w, "ホストPCから操作してください", http.StatusForbidden)
		return
	}
	var in struct{ Name, Password string }
	if !read(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 || len(in.Password) < 12 || len(in.Password) > 72 {
		http.Error(w, "名前とパスワード（12〜72バイト）を確認してください", http.StatusBadRequest)
		return
	}
	if setup {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(w, err)
			return
		}
		result, err := a.db.Exec("INSERT INTO users SELECT ?,?,1 WHERE NOT EXISTS(SELECT 1 FROM users)", in.Name, hash)
		if err != nil {
			fail(w, err)
			return
		}
		if n, _ := result.RowsAffected(); n != 1 {
			http.Error(w, "初期設定済みです", http.StatusConflict)
			return
		}
	} else {
		var hash []byte
		err := a.db.QueryRow("SELECT password FROM users WHERE name=?", in.Name).Scan(&hash)
		if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil {
			http.Error(w, "名前またはパスワードが違います", http.StatusUnauthorized)
			return
		}
	}
	token := rand.Text()
	if _, err := a.db.Exec("INSERT INTO sessions VALUES(?,?,?)", store.Hash(token), in.Name, time.Now().Add(8*time.Hour).Unix()); err != nil {
		fail(w, err)
		return
	}
	if _, err := a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(0,?,?,?)", in.Name, r.URL.Path, time.Now().UTC().Format(time.RFC3339)); err != nil {
		fail(w, err)
		return
	}
	set(w, r, "session", token, 8*3600)
	w.WriteHeader(204)
}
func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := a.db.Exec("DELETE FROM sessions WHERE token=? OR expires<=?", store.Hash(cookie(r, "session")), time.Now().Unix()); err != nil {
		fail(w, err)
		return
	}
	set(w, r, "session", "", -1)
	w.WriteHeader(204)
}
func (a *api) questions(w http.ResponseWriter, r *http.Request) {
	term := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(term) > 600 {
		http.Error(w, "検索語を短くしてください", http.StatusBadRequest)
		return
	}
	name := a.user(r)
	scope := ""
	if a.restricted(name) {
		scope = name
	}
	var id int64
	if value := r.URL.Query().Get("id"); value != "" {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 1 {
			http.NotFound(w, r)
			return
		}
		id = n
	}
	list, err := a.db.ReadQuestions(cookie(r, "owner"), name != "", term, id, id == 0 || r.URL.Query().Get("view") == "overview", scope)
	if err != nil {
		fail(w, err)
		return
	}
	if name != "" && id > 0 && len(list) == 1 && !list[0].Public {
		if _, err = a.db.Exec("INSERT INTO audit(question,actor,action,created) SELECT ?,?,'private.read',? WHERE NOT EXISTS (SELECT 1 FROM audit WHERE question=? AND actor=? AND action='private.read' AND unixepoch(created)>unixepoch()-60)", id, name, time.Now().UTC().Format(time.RFC3339), id, name); err != nil {
			fail(w, err)
			return
		}
	}
	jsonOut(w, list)
}
func (a *api) investigate(w http.ResponseWriter, r *http.Request) {
	if a.user(r) == "" {
		http.Error(w, "回答担当者または管理者としてログインしてください", http.StatusForbidden)
		return
	}
	var in struct{ ID int64 }
	if !read(w, r, &in) {
		return
	}
	if err := a.permitted(a.user(r), in.ID); err != nil {
		fail(w, err)
		return
	}
	var body string
	if err := a.db.QueryRow("SELECT body FROM questions WHERE id=?", in.ID).Scan(&body); err != nil {
		fail(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	terms := investigation.Keywords(body)
	reports := []investigation.Report{}
	for i, s := range a.sourceList() {
		if !a.enabled(i) {
			continue
		}
		reports = append(reports, s.Search(ctx, terms))
	}
	jsonOut(w, reports)
}
func (a *api) related(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Body    string
		Exclude int64
	}
	if !read(w, r, &in) {
		return
	}
	list, err := a.db.Related(a.db.Expand(in.Body), in.Exclude)
	if err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, list)
}
func (a *api) create(w http.ResponseWriter, r *http.Request) {
	owner := cookie(r, "owner")
	if owner == "" {
		http.Error(w, "ページを再読み込みしてください", http.StatusUnauthorized)
		return
	}
	q, ok := a.readQuestion(w, r)
	keep := false
	defer func() {
		if !keep {
			a.discard(q.Files)
		}
	}()
	if !ok {
		return
	}
	policy, err := a.db.Settings()
	if err != nil {
		fail(w, err)
		return
	}
	if policy.Name == "hidden" {
		q.Name = ""
	}
	if policy.Dept == "hidden" {
		q.Department = ""
	}
	if policy.Public == "private" {
		q.Public = false
	}
	if (policy.Name == "required" && q.Name == "") || (policy.Dept == "required" && q.Department == "") || (q.Body == "" && len(q.Files) == 0) || len(q.Name) > 200 || len(q.Department) > 200 || len(q.Body) > 128<<10 {
		http.Error(w, "名前と質問内容を確認してください", http.StatusBadRequest)
		return
	}
	if !a.scanAll(w, r, q) {
		return
	}
	id, err := a.db.Create(q, owner)
	if err != nil {
		fail(w, err)
		return
	}
	keep = true
	a.broadcast()
	jsonOut(w, map[string]int64{"id": id})
}
func (a *api) change(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	user := a.user(r)
	if err = a.permitted(user, id); err != nil {
		fail(w, err)
		return
	}
	switch r.PathValue("action") {
	case "edit", "editAnswer", "delete", "supplement", "clarify", "forget":
		var change store.Change
		if !read(w, r, &change) {
			return
		}
		err = a.db.Manage(id, cookie(r, "owner"), user, a.admin(user), r.PathValue("action"), change)
	case "answers":
		if user == "" {
			http.Error(w, "回答担当者または管理者としてログインしてください", http.StatusForbidden)
			return
		}
		var in struct{ Body string }
		if !read(w, r, &in) {
			return
		}
		body := strings.TrimSpace(in.Body)
		if body == "" {
			http.Error(w, "回答を入力してください", http.StatusBadRequest)
			return
		}
		err = a.db.Answer(id, user, body)
	case "resolve", "reopen":
		err = a.db.Resolve(id, cookie(r, "owner"), user != "", r.PathValue("action") == "resolve")
	case "step", "handoff", "approve", "reject", "assign", "retry", "cancel", "note", "accept":
		var in store.Action
		if !read(w, r, &in) {
			return
		}
		err = a.db.Apply(id, user, cookie(r, "owner"), r.PathValue("action"), in)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(204)
}

// Send only an invalidation signal. The next read checks the current permissions.
func (a *api) broadcast() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (a *api) updates(w http.ResponseWriter, r *http.Request) {
	ch := make(chan struct{}, 1)
	a.mu.Lock()
	a.subs[ch] = true
	a.mu.Unlock()
	defer func() { a.mu.Lock(); delete(a.subs, ch); a.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	data := "data: refresh\n\n"
	for {
		if _, err := io.WriteString(w, data); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			data = ": ping\n\n"
		case <-ch:
			data = "data: refresh\n\n"
		}
	}
}
