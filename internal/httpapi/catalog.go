package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type catalog struct {
	lock    sync.RWMutex
	workers map[int]context.CancelFunc
	ctx     context.Context
	wg      sync.WaitGroup
}

func (a *api) StartSources(ctx context.Context) error {
	a.catalog.ctx = ctx
	rows, err := a.db.Query("SELECT value FROM settings WHERE key LIKE 'github:%' ORDER BY rowid")
	if err != nil {
		return err
	}
	for rows.Next() {
		var repo string
		if err = rows.Scan(&repo); err != nil {
			_ = rows.Close()
			return err
		}
		if s, ok := a.newSource(repo); ok {
			a.sources = append(a.sources, s)
		}
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if err = rows.Err(); err != nil {
		return err
	}
	a.catalog.workers = map[int]context.CancelFunc{}
	for i, s := range a.sources {
		var value string
		err := a.db.QueryRow("SELECT value FROM settings WHERE key=?", "source:"+s.Name).Scan(&value)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if value == "off" || value == "" && s.Optional {
			continue
		}
		a.startSource(i)
	}
	return nil
}
func (a *api) startSource(i int) {
	ctx, cancel := context.WithCancel(a.catalog.ctx)
	a.catalog.workers[i] = cancel
	s := a.sources[i]
	a.catalog.wg.Go(func() { s.Poll(ctx) })
}
func (a *api) WaitSources() { a.catalog.wg.Wait() }
func (a *api) enabled(i int) bool {
	a.catalog.lock.RLock()
	defer a.catalog.lock.RUnlock()
	return a.catalog.workers == nil || a.catalog.workers[i] != nil
}
func (a *api) register(w http.ResponseWriter, r *http.Request) {
	user := a.user(r)
	if !a.admin(user) || a.catalog.ctx == nil {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Index   int
		Enabled bool
		Name    string
	}
	if !read(w, r, &in) {
		return
	}
	if in.Index < 0 || in.Index >= len(a.sourceList()) || a.sourceList()[in.Index].Name != in.Name || strings.TrimSpace(in.Name) == "" {
		http.NotFound(w, r)
		return
	}
	a.catalog.lock.Lock()
	defer a.catalog.lock.Unlock()
	status := "off"
	if in.Enabled {
		status = "on"
	}
	if _, err := a.db.Exec("INSERT OR REPLACE INTO settings VALUES(?,?)", "source:"+in.Name, status); err != nil {
		fail(w, err)
		return
	}
	stop := a.catalog.workers[in.Index]
	if in.Enabled && stop == nil {
		a.startSource(in.Index)
	}
	if !in.Enabled && stop != nil {
		stop()
		delete(a.catalog.workers, in.Index)
	}
	if _, err := a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(0,?,?,datetime('now'))", user, "source."+status+" "+in.Name); err != nil {
		fail(w, err)
		return
	}
	a.broadcast()
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) sourceList() []investigation.Source {
	a.catalog.lock.RLock()
	defer a.catalog.lock.RUnlock()
	return slices.Clone(a.sources)
}
func (a *api) newSource(repo string) (investigation.Source, bool) {
	owner, _, _ := strings.Cut(repo, "/")
	s := investigation.Source{Name: repo, Repository: repo, Optional: true}
	if !slices.Contains(a.RepositoryOwners, owner) || len(a.sources) >= 25 || len(repo) > 150 {
		return s, false
	}
	for _, v := range a.sources {
		if strings.EqualFold(v.Name, repo) || strings.EqualFold(v.Repository, repo) {
			return s, false
		}
	}
	return s, s.Configure(filepath.Dir(a.db.Dir)) == nil
}
func (a *api) addRepository(w http.ResponseWriter, r *http.Request) {
	actor := a.user(r)
	if !a.admin(actor) || a.catalog.ctx == nil {
		http.NotFound(w, r)
		return
	}
	var in struct{ Repository string }
	if !read(w, r, &in) {
		return
	}
	a.catalog.lock.Lock()
	defer a.catalog.lock.Unlock()
	s, ok := a.newSource(strings.TrimSpace(in.Repository))
	if !ok {
		http.Error(w, "許可された組織・重複・登録数を確認してください", 400)
		return
	}
	if _, err := a.db.Exec("INSERT INTO settings VALUES(?,?)", "github:"+s.Name, s.Name); err != nil {
		fail(w, err)
		return
	}
	a.sources = append(a.sources, s)
	if _, err := a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(0,?,?,datetime('now'))", actor, "source.add "+s.Name); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
