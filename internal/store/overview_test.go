package store

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOverviewScope(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	if e = d.SetDeveloper("admin", "dev", []byte("test"), false); e != nil {
		t.Fatal(e)
	}
	for i := range 3 {
		id, e := d.Create(Question{Body: strings.Repeat("記録", 120), Public: i == 1}, "owner")
		if e != nil {
			t.Fatal(e)
		}
		if e = d.Answer(id, "dev", "private note"); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			if e = d.Assign(id, "admin", "dev"); e != nil {
				t.Fatal(e)
			}
		}
	}
	for _, test := range []struct {
		owner, scope string
		dev          bool
		count        int
	}{{"visitor", "", false, 1}, {"owner", "", false, 3}, {"visitor", "dev", true, 1}, {"visitor", "", true, 3}} {
		list, e := d.ReadQuestions(test.owner, test.dev, "記録", 0, true, test.scope)
		if e != nil || len(list) != test.count {
			t.Fatal(e, list)
		}
		for _, q := range list {
			if len(q.Answers) > 0 || q.AnswerCount != 1 || len([]rune(q.Body)) > 180 || len(q.Jobs) > 0 || test.scope != "" && q.ID != 1 {
				t.Fatal(q)
			}
		}
	}
}
func TestLoad(t *testing.T) {
	if os.Getenv("ASKBOX_LOAD_TEST") != "1" {
		t.Skip("opt in load test")
	}
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	for i := range 600 {
		if _, err := d.Create(Question{Body: fmt.Sprintf("請求書の質問 %d", i), Public: i%3 == 0}, fmt.Sprint(i%150)); err != nil {
			t.Fatal(err)
		}
	}
	var group sync.WaitGroup
	start := time.Now()
	for i := range 150 {
		group.Go(func() {
			list, err := d.ReadQuestions(fmt.Sprint(i), false, "", 0, true, "")
			if err != nil || len(list) < 200 || len(list) > 204 {
				t.Errorf("unexpected visibility %v %d", err, len(list))
			}
		})
	}
	group.Wait()
	t.Logf("600 questions, 150 concurrent overview reads: %v", time.Since(start))
}

func TestOverviewAssignedProgress(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	id, e := d.Create(Question{Body: "test", Public: true}, "owner")
	if e != nil {
		t.Fatal(e)
	}
	if e = d.SetDeveloper("admin", "dev", []byte("test"), false); e != nil {
		t.Fatal(e)
	}
	if e = d.Assign(id, "admin", "dev"); e != nil {
		t.Fatal(e)
	}
	job, e := d.Claim()
	if e != nil || !d.Progress(job, "回答案を作成") {
		t.Fatal(e)
	}
	read := func(dev bool) Question {
		list, err := d.ReadQuestions("owner", dev, "", 0, true, "")
		if err != nil || len(list) != 1 {
			t.Fatal(err, list)
		}
		return list[0]
	}
	if q := read(true); q.Assignee != "dev" || q.JobStatus != "running" || q.Stage != "回答案を作成" {
		t.Fatal(q)
	}
	if q := read(false); q.JobStatus != "" || q.Stage != "" {
		t.Fatal(q)
	}
	if e = d.Finish(job, map[string]any{"draft": map[string]any{"flow": []string{"test"}}}, false); e != nil {
		t.Fatal(e)
	}
	if !read(true).HasDraft || read(false).HasDraft {
		t.Fatal("draft visibility")
	}
}
