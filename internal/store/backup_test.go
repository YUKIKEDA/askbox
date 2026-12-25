package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackupManage(t *testing.T) {
	root := t.TempDir()
	d, err := Open(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	if err = os.MkdirAll(d.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(d.Dir, "file"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := d.Create(Question{Body: "投稿", Files: []File{{ID: "file"}}}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Manage(id, "other", "", false, "delete", Change{}); err == nil {
		t.Fatal("foreign delete")
	}
	if err = d.Manage(id, "me", "", false, "edit", Change{Body: "修正後", Previous: "投稿"}); err != nil {
		t.Fatal(err)
	}
	if err = d.Manage(id, "", "dev", false, "clarify", Change{Body: "確認"}); err != nil {
		t.Fatal(err)
	}
	if err = d.Manage(id, "me", "", false, "supplement", Change{Body: "回答"}); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backup")
	restored := filepath.Join(root, "restored")
	if err = d.Backup(backup); err != nil {
		t.Fatal(err)
	}
	if err = Restore(backup, restored); err != nil {
		t.Fatal(err)
	}
	if err = Restore(backup, restored); err == nil {
		t.Fatal("overwrite")
	}
	db, err := Open(restored)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var exported int
	if err = db.QueryRow("SELECT exported FROM events WHERE kind='question.created'").Scan(&exported); err != nil || exported != 2 {
		t.Fatal("restored event marked delivered", exported, err)
	}
	if list, e := db.List("me", false, "修正後", 0); e != nil || len(list) != 1 {
		t.Fatal(list, e)
	}
	if err = os.WriteFile(filepath.Join(backup, "attachments", "file"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Restore(backup, filepath.Join(root, "corrupt")); err == nil {
		t.Fatal("checksum")
	}
	if err = d.Manage(id, "me", "", false, "delete", Change{}); err != nil {
		t.Fatal(err)
	}
	if ok, e := d.PurgeOne(); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if list, e := d.List("me", true, "", 0); e != nil || len(list) != 0 {
		t.Fatal(list, e)
	}
}
