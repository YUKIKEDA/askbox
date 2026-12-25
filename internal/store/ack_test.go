package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderReceipt(t *testing.T) {
	db, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	dir := t.TempDir()
	if _, e = db.Create(Question{Body: "testing"}, "owner"); e != nil {
		t.Fatal(e)
	}
	if ok, e := db.ExportOne(dir); !ok || e != nil {
		t.Fatal(ok, e)
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 1 {
		t.Fatal(entries, e)
	}
	id := strings.TrimSuffix(entries[0].Name(), ".json")
	if n, e := db.Receive(dir); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if e = os.WriteFile(filepath.Join(dir, id+".ack"), []byte(id), 0600); e != nil {
		t.Fatal(e)
	}
	for _, want := range []int64{1, 0} {
		if n, e := db.Receive(dir); e != nil || n != want {
			t.Fatal(n, e)
		}
	}
}
