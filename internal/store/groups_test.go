package store

import "testing"

func TestAssignmentGroup(t *testing.T) {
	db, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	for _, name := range []string{"a", "b", "c"} {
		if e = db.SetDeveloper("admin", name, []byte("test"), false); e != nil {
			t.Fatal(e)
		}
	}
	id, e := db.Create(Question{Body: "group only"}, "x")
	if e != nil {
		t.Fatal(e)
	}
	p, e := db.Settings()
	if e != nil {
		t.Fatal(e)
	}
	p.Restricted = true
	p.Groups = "sales|a|b"
	if e = db.SaveSettings(p, "admin"); e != nil {
		t.Fatal(e)
	}
	check := func(name string, n int) {
		t.Helper()
		items, e := db.ReadQuestions("", true, "group", id, true, name)
		if e != nil || len(items) != n {
			t.Fatal(name, items, e)
		}
	}
	check("b", 0)
	if e = db.Assign(id, "admin", "a"); e != nil {
		t.Fatal(e)
	}
	check("b", 1)
	check("c", 0)
	if e = db.SetDeveloper("admin", "b", nil, true); e != nil {
		t.Fatal(e)
	}
	check("b", 0)
}
