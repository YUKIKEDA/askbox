package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"strings"
	"testing"
)

func TestJobsAndApproval(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Body: "確認", Public: true}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan Job, 8)
	for range 8 {
		go func() {
			j, e := d.Claim()
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				t.Error(e)
			}
			ch <- j
		}()
	}
	var job Job
	for range 8 {
		j := <-ch
		if j.ID != 0 {
			if job.ID != 0 {
				t.Fatal("double claim")
			}
			job = j
		}
	}
	if job.ID == 0 {
		t.Fatal("no job")
	}
	if _, err = d.Exec("UPDATE jobs SET deadline=0"); err != nil {
		t.Fatal(err)
	}
	second, err := d.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(d.Finish(job, nil, false), ErrConflict) {
		t.Fatal("expired lease")
	}
	if err = d.Finish(second, "secret", false); err != nil {
		t.Fatal(err)
	}
	flow := investigation.Flow{{Title: "状態", Text: "確認", Choices: []investigation.Choice{{Label: "次", Next: 1}}}, {Title: "終端", Text: "案内"}}
	input := Action{Job: job.ID, Flow: flow}
	if err = d.Apply(id, "", "owner", "approve", input); err == nil {
		t.Fatal("unprivileged approval")
	}
	flow[0].Choices[0].Next = 0
	if !errors.Is(d.Apply(id, "dev", "", "approve", input), investigation.ErrFlow) {
		t.Fatal("cycle")
	}
	flow[0].Choices[0].Next = 1
	if err = d.Apply(id, "dev", "", "approve", input); err != nil {
		t.Fatal(err)
	}
	list, err := d.List("owner", false, "", id)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "secret") || list[0].Guidance == nil {
		t.Fatal(string(raw))
	}
	step := Action{Revision: list[0].Guidance.Revision, Path: []int{0}}
	if err = d.Apply(id, "", "other", "step", step); err == nil {
		t.Fatal("unprivileged step")
	}
	if err = d.Apply(id, "", "owner", "step", step); err != nil {
		t.Fatal(err)
	}
	if err = d.Apply(id, "", "owner", "handoff", step); err != nil {
		t.Fatal(err)
	}
	list, err = d.List("", true, "", id)
	if err != nil || !list[0].Guidance.Handoff || len(list[0].Guidance.Path) != 1 {
		t.Fatal(list, err)
	}
	if err = d.Answer(id, "dev", "回答"); err != nil {
		t.Fatal(err)
	}
	list, err = d.List("", true, "", id)
	if err != nil || list[0].Guidance.Handoff || len(list[0].Guidance.Path) != 1 {
		t.Fatal(list, err)
	}
	if err = d.Apply(id, "", "owner", "handoff", step); err != nil {
		t.Fatal(err)
	}
}
