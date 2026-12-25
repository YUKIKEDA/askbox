package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotationAndRestoreLatestAccess(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "live")
	db, e := Open(live)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	id, e := db.Create(Question{Body: "original"}, "alice")
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(root, "copies")
	var last string
	for range 3 {
		last, e = db.Rotate(dir, 2)
		if e != nil {
			t.Fatal(e)
		}
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 2 {
		t.Fatal(e, len(entries))
	}
	if e = db.Manage(id, "alice", "", false, "edit", Change{Previous: "original", Body: "corrected"}); e != nil {
		t.Fatal(e)
	}
	key, e := db.Transfer(id, "alice", false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Redeem(key, "bob"); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(root, "restored")
	if e = RestoreWithHistory(last, target, live); e != nil {
		t.Fatal(e)
	}
	restored, e := Open(target)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = restored.Close() }()
	if items, e := restored.List("alice", false, "", 0); e != nil || len(items) != 0 {
		t.Fatal(items, e)
	}
	if items, e := restored.List("bob", false, "corrected", 0); e != nil || len(items) != 1 {
		t.Fatal(items, e)
	}
}
