package investigation

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPullEvidenceAndRestart(t *testing.T) {
	t.Setenv("ASKBOX_GITHUB_TOKEN", "")
	var fail atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/repos/demo/proj/") {
		case "issues":
			if r.URL.Query().Get("page") == "1" {
				_, _ = fmt.Fprintf(w, "[%s{}]", strings.Repeat("{},", 99))
				return
			}
			_, _ = io.WriteString(w, `[{"number":19,"pull_request":{},"body":"仕入"}]`)
		case "pulls/19/files":
			if r.URL.Query().Get("page") != "2" {
				_, _ = fmt.Fprintf(w, "[%s{}]", strings.Repeat("{},", 99))
				return
			}
			_, _ = io.WriteString(w, `[{"filename":"calc.go","patch":"+ quantity = 0 // E820"}]`)
		case "pulls/19/reviews":
			_, _ = io.WriteString(w, `[{"body":"修正対象 E820"}]`)
		default:
			_, _ = io.WriteString(w, "[]")
		}
	}))
	defer server.Close()
	root := t.TempDir()
	load := func() Source {
		s := Source{Repository: "demo/proj", API: server.URL}
		if e := s.Configure(root); e != nil {
			t.Fatal(e)
		}
		s.m.client = server.Client()
		return s
	}
	s := load()
	if e := s.metadata(t.Context()); e != nil {
		t.Fatal(e)
	}
	s.record("")
	fail.Store(true)
	if e := s.metadata(t.Context()); e == nil {
		t.Fatal("missing error")
	}
	s.record("failed")
	next := load()
	if len(next.Status().History) != 2 || next.Status().Metadata == "" {
		t.Fatal(next.Status())
	}
	if r := next.Search(t.Context(), []string{"E820"}); len(r.Hits) != 2 {
		t.Fatal(r)
	}
}
