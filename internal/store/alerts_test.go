package store

import "testing"

func TestMuteAndGroup(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	p, e := d.Settings()
	if e != nil {
		t.Fatal(e)
	}
	p.Muted = []string{"question.created"}
	p.GroupSeconds = 120
	if e = d.SaveSettings(p, "admin"); e != nil {
		t.Fatal(e)
	}
	id, e := d.Create(Question{Body: "テスト"}, "a")
	if e != nil {
		t.Fatal(e)
	}
	if n, e := d.Pending(); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	for _, s := range []string{"1", "2"} {
		if e = d.Answer(id, "dev", s); e != nil {
			t.Fatal(e)
		}
	}
	var n int
	if e = d.QueryRow("SELECT count(*) FROM deliveries").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if inbox, e := d.Inbox("a", ""); e != nil || len(inbox[id]) != 2 {
		t.Fatal(inbox, e)
	}
}
