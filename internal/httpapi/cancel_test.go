package httpapi

import (
	"context"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"
)

func TestCancelInFlight(t *testing.T) {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	server := New(db, fstest.MapFS{}, false)
	started := make(chan struct{})
	ended := make(chan struct{})
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
			close(ended)
		case <-time.After(6 * time.Second):
		}
	}))
	defer ai.Close()
	id, err := db.Create(store.Question{Body: "テスト"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	job, err := db.Claim()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- server.runJob(ctx, job, investigation.AI{Provider: "local", Endpoint: ai.URL, AllowQuestion: true})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("not started")
	}
	if err = db.Apply(id, "dev", "", "cancel", store.Action{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("not cancelled")
	}
	if e := <-done; e != store.ErrConflict {
		t.Fatal(e)
	}
}
