package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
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
	a.catalog.wg.Go(func() { a.sources[i].Poll(ctx) })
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
	if in.Index < 0 || in.Index >= len(a.sources) || a.sources[in.Index].Name != in.Name || strings.TrimSpace(in.Name) == "" {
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
