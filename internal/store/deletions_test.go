package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRestoringAfterDeletion(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "live")
	d, err := Open(live)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if err = os.Mkdir(d.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(d.Dir, "fixture"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := d.Create(Question{Body: "removed", Files: []File{{ID: "fixture"}}}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Create(Question{Body: "keep"}, "me"); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "snapshot")
	if err = d.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if err = d.Manage(id, "me", "", false, "delete", Change{}); err != nil {
		t.Fatal(err)
	}
	result := filepath.Join(root, "restored")
	if err = RestoreWithHistory(backup, result, live); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(result)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close() }()
	list, err := restored.List("me", true, "", 0)
	if err != nil || len(list) != 1 || list[0].Body != "keep" {
		t.Fatal(list, err)
	}
	if _, err = os.Stat(filepath.Join(restored.Dir, "fixture")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	foreign := t.TempDir()
	other, err := Open(foreign)
	if err != nil {
		t.Fatal(err)
	}
	_ = other.Close()
	if RestoreWithHistory(backup, filepath.Join(root, "wrong"), foreign) == nil {
		t.Fatal("accepted foreign history")
	}
}
