package store

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"testing"
)

func TestDetailedReview(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	id, e := d.Create(Question{Body: "テスト"}, "owner")
	if e != nil {
		t.Fatal(e)
	}
	if e = d.Apply(id, "dev", "", "cancel", Action{}); e != nil {
		t.Fatal(e)
	}
	if e = d.Apply(id, "dev", "", "retry", Action{Detailed: true}); e != nil {
		t.Fatal(e)
	}
	j, e := d.Claim()
	if e != nil || !j.Detailed {
		t.Fatal(j, e)
	}
	flow := investigation.Flow{{Title: "確認", Text: "表示"}}
	e = d.Finish(j, map[string]any{"model": "phi3", "provider": "local", "system": "demo", "millis": 2400, "draft": investigation.Draft{Flow: flow}}, false)
	if e != nil {
		t.Fatal(e)
	}
	if e = d.Apply(id, "dev", "", "approve", Action{Flow: flow, Job: j.ID}); e != nil {
		t.Fatal(e)
	}
	q, e := d.Quality()
	if e != nil || len(q) != 1 || q[0].Unchanged != 1 || q[0].System != "demo" {
		t.Fatal(q, e)
	}
}
