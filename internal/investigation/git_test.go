package investigation

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCommittedTree(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	git("init", "--quiet", "--template=")
	path := filepath.Join(dir, "sales.md")
	if err := os.WriteFile(path, []byte("売上管理\nE102 請求書を再発行できません\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "sales.md")
	git("-c", "user.name=fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=.no-hooks", "commit", "-qm", "fixture")
	if err := os.WriteFile(path, []byte("未公開の修正"), 0600); err != nil {
		t.Fatal(err)
	}
	src := Source{Name: "販売", Directory: dir}
	nested := Source{Directory: filepath.Join(dir, "child")}
	if err := os.Mkdir(nested.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	if nested.Reference(t.Context()) != "" || nested.Search(t.Context(), []string{"E102"}).SHA != "" {
		t.Fatal("escaped into parent repository")
	}
	r := src.Search(t.Context(), Keywords("E102 請求書のボタンが押せない"))
	if len(r.History) == 0 || r.Error != "" || len(r.Hits) != 1 || r.Hits[0].Path != "sales.md" || r.Hits[0].Line != 2 || r.SHA == "" {
		t.Fatalf("%+v", r)
	}
	old := r.SHA
	r = src.Search(t.Context(), []string{"未公開の修正"})
	if len(r.Hits) > 0 || r.Error != "" {
		t.Fatal(r)
	}
	git("add", "--", "sales.md")
	git("-c", "user.name=fixture", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=.no-hooks", "commit", "-qm", "next")
	if impact := src.Impact(t.Context(), old, src.Reference(t.Context()), []string{"sales.md"}); impact != "根拠ファイルに変更があります" {
		t.Fatal(impact)
	}
}
