package store

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"testing"
)

func TestReviewOnEvidenceChange(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Body: "手順"}, "a")
	if err != nil {
		t.Fatal(err)
	}
	job, err := d.Claim()
	if err != nil {
		t.Fatal(err)
	}
	report := map[string]any{"code": []investigation.Report{{Name: "demo", SHA: "sha1", Hits: []investigation.Hit{{Path: "file"}}}}}
	if err = d.Finish(job, report, false); err != nil {
		t.Fatal(err)
	}
	if err = d.Resolve(id, "a", false, true); err != nil {
		t.Fatal(err)
	}
	if err = d.PublishGuide(Guide{Source: id, Title: "手順", Flow: investigation.Flow{{Title: "手順", Text: "説明"}}}, "dev"); err != nil {
		t.Fatal(err)
	}
	if changed, e := d.ReviewVersions(map[string]string{"demo": "sha1"}); changed || e != nil {
		t.Fatal(changed, e)
	}
	if changed, e := d.ReviewVersions(map[string]string{"demo": "sha2"}); !changed || e != nil {
		t.Fatal(changed, e)
	}
	p, _ := d.Settings()
	p.Level = 2
	if err = d.SaveSettings(p, "dev"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Create(Question{Body: "手順"}, "b"); err != nil {
		t.Fatal(err)
	}
	job, err = d.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if used, e := d.Reuse(job, "手順"); used || e != nil {
		t.Fatal(used, e)
	}
}
