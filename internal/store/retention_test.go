package store

import "testing"

func TestRetention(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	for i, id := range []string{"first", "second", "third"} {
		n, e := d.Create(Question{Body: "添付", Files: []File{{ID: id, Name: "demo.mp4"}}}, "me")
		if e != nil {
			t.Fatal(e)
		}
		if i != 1 {
			if e = d.Resolve(n, "me", false, true); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e = d.Exec("UPDATE events SET created='2020-01-01' WHERE kind='question.resolved' AND question=1"); e != nil {
		t.Fatal(e)
	}
	for _, enabled := range []bool{false, true} {
		p, _ := d.Settings()
		p.Retention.Enabled = enabled
		p.Retention.Videos = 5
		if e = d.SaveSettings(p, "admin"); e != nil {
			t.Fatal(e)
		}
		if e = d.Expire(); e != nil {
			t.Fatal(e)
		}
		var n int
		if e = d.QueryRow("SELECT count(*) FROM attachments").Scan(&n); e != nil || enabled && n != 2 || !enabled && n != 3 {
			t.Fatal(e, n)
		}
	}
}
