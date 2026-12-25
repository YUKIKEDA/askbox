package store

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigBundle(t *testing.T) {
	root := t.TempDir()
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	t.Setenv("ASKBOX_BACKUP_KEY", key)
	t.Setenv("ASKBOX_AI_KEY", "test-secret")
	bundle, e := SealConfig([]byte("workers: 3"), []string{"ASKBOX_AI_KEY"})
	if e != nil || strings.Contains(string(bundle), "test-secret") {
		t.Fatal(e)
	}
	path := filepath.Join(root, "settings.enc")
	if e = os.WriteFile(path, bundle, 0600); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "out")
	if e = RecoverConfig(path, dest); e != nil {
		t.Fatal(e)
	}
	if e = RecoverConfig(path, dest); e == nil {
		t.Fatal("overwrite")
	}
	raw, e := os.ReadFile(filepath.Join(dest, "environment.json"))
	if e != nil || !strings.Contains(string(raw), "test-secret") {
		t.Fatal(e)
	}
	t.Setenv("ASKBOX_BACKUP_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("z", 32))))
	if RecoverConfig(path, filepath.Join(root, "bad")) == nil {
		t.Fatal("wrong key accepted")
	}
}
