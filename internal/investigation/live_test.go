package investigation

import (
	"os"
	"strings"
	"testing"
)

func TestAskboxPublicMirror(t *testing.T) {
	if os.Getenv("ASKBOX_TEST_PUBLIC_MIRROR") != "1" {
		t.Skip("opt-in read-only GitHub test")
	}
	s := Source{Name: "askbox", Repository: "YUKIKEDA/askbox", Revision: "codex/askbox-initial"}
	if err := s.Configure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := s.fetch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.metadata(t.Context()); err != nil {
		t.Fatal(err)
	}
	hit := false
	for _, h := range s.Search(t.Context(), []string{"Askbox"}).Hits {
		if !strings.HasPrefix(h.Path, "GitHub ") {
			hit = true
		}
	}
	t.Log("metadata entries", len(s.m.documents))
	if !hit || len(s.m.documents) == 0 {
		t.Fatal("expected code and metadata")
	}
}
