package investigation

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalGitHub(t *testing.T) {
	t.Setenv("ASKBOX_GITHUB_TOKEN", "read")
	t.Setenv("ASKBOX_ISSUE_TOKEN", "write")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/repos/demo/proj/") {
			t.Error(r.URL)
		}
		if r.Method == "POST" {
			if r.Header.Get("Authorization") != "Bearer write" {
				t.Error("wrong token")
			}
			_, _ = io.WriteString(w, `{"number":12}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer read" {
			t.Error("wrong token")
		}
		_, _ = io.WriteString(w, `[{"body":"テスト E102","html_url":"https://example.invalid/1"}]`)
	}))
	defer server.Close()
	s := Source{Repository: "demo/proj", API: server.URL, AllowIssue: true}
	if err := s.Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	s.m.client = server.Client()
	if err := s.metadata(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := s.Search(t.Context(), []string{"E102"}); len(got.Hits) != 4 {
		t.Fatal(got)
	}
	if num, err := s.CreateIssue(t.Context(), "テスト", "説明"); err != nil || num != 12 {
		t.Fatal(num, err)
	}
}
