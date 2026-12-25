package httpapi

import (
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestAttachmentOnlyOfflineFallback(t *testing.T) {
	db, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ref, e := db.Create(store.Question{Body: "E731", Public: true}, "old")
	check(e)
	check(db.Answer(ref, "dev", "締め状況を確認"))
	check(db.Resolve(ref, "old", false, true))
	check(os.MkdirAll(db.Dir, 0700))
	check(os.WriteFile(filepath.Join(db.Dir, "sample"), []byte("E731"), 0600))
	_, e = db.Create(store.Question{Files: []store.File{{ID: "sample", Name: "log.txt"}}}, "new")
	check(e)
	j, e := db.Claim()
	check(e)
	offline := httptest.NewServer(http.NotFoundHandler())
	offline.Close()
	server := New(db, fstest.MapFS{}, false)
	check(server.runJob(t.Context(), j, investigation.AI{Provider: "local", Endpoint: offline.URL, AllowQuestion: true, AllowExtracts: true}))
	var raw string
	check(db.QueryRow("SELECT report FROM jobs WHERE id=?", j.ID).Scan(&raw))
	var r report
	check(json.Unmarshal([]byte(raw), &r))
	if r.Warning == "" || len(r.Related) != 1 || r.Related[0].ID != ref || len(r.Draft.Flow) != 1 || r.Draft.Flow[0].Text != "締め状況を確認" {
		t.Fatal(raw)
	}
}
