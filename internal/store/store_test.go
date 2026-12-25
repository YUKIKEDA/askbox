package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateLifecycle(t *testing.T) {
	dir := t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Name: "テスト", Body: "明細の検索 %_ 請求書"}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Answer(id, "developer", "発行履歴を確認"); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"明", "明細", "%_", "請求書", "発行履歴", ""} {
		for _, s := range []struct {
			name string
			dev  bool
			want int
		}{{"owner", false, 1}, {"other", false, 0}, {"other", true, 1}} {
			list, err := d.List(s.name, s.dev, term, 0)
			if err != nil || len(list) != s.want {
				t.Fatalf("%s %s %v %v", s.name, term, list, err)
			}
		}
	}
	if err = d.Resolve(id, "other", false, true); err == nil {
		t.Fatal("non-owner resolved")
	}
	if err = d.Resolve(id, "owner", false, true); err != nil {
		t.Fatal(err)
	}
	if err = d.Answer(id, "developer", "duplicate"); err != ErrSolved {
		t.Fatal("expected conflict")
	}
}
func TestNotificationRecovery(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	id, err := d.Create(Question{Name: "非公開", Body: "本文"}, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.ExportOne(filepath.Join(out, "absent")); err == nil {
		t.Fatal("lost output failure")
	}
	if err = d.Close(); err != nil {
		t.Fatal(err)
	}
	d, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if ok, err := d.ExportOne(out); !ok || err != nil {
		t.Fatal(err)
	}
	if _, err = d.Exec("UPDATE events SET exported=0"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.ExportOne(out); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	data, err := os.ReadFile(filepath.Join(out, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil || len(fields) != 5 || fields["event"] != "question.created" || fields["question_id"] != float64(id) || fields["schema_version"] != float64(1) || fields["event_id"].(string)+".json" != entries[0].Name() || fields["created_at"] == nil {
		t.Fatal(string(data), err)
	}
	if n, err := d.Pending(); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
func TestRollback(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if _, err = d.Exec("DROP TABLE events"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Create(Question{Body: "投稿"}, "x"); err == nil {
		t.Fatal("expected rollback")
	}
	list, err := d.List("x", true, "", 0)
	if err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}
