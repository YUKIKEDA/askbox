package store

import "testing"

func TestExplicitFileVisibility(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	p, e := d.Settings()
	if e != nil {
		t.Fatal(e)
	}
	p.ShareFiles = true
	if e = d.SaveSettings(p, "admin"); e != nil {
		t.Fatal(e)
	}
	id, e := d.Create(Question{Body: "public", Public: true, Files: []File{{ID: "a", Shared: true}, {ID: "b"}}}, "alice")
	if e != nil {
		t.Fatal(e)
	}
	check := func(user string, n int) {
		t.Helper()
		q, e := d.List(user, false, "", id)
		if e != nil || len(q) != 1 || len(q[0].Files) != n {
			t.Fatal(q, e)
		}
	}
	check("bob", 1)
	check("alice", 2)
	p.ShareFiles = false
	if e = d.SaveSettings(p, "admin"); e != nil {
		t.Fatal(e)
	}
	check("bob", 0)
	check("alice", 2)
}
