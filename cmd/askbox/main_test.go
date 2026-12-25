package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	for _, config := range []string{"unknown: true", "listen: '127.0.0.1:1'\n---\ndata: a"} {
		if err := os.WriteFile(p, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := settings(p); err == nil {
			t.Fatal(config)
		}
	}
	t.Setenv("ASKBOX_LISTEN", "127.0.0.1:0")
	c, err := settings("")
	if err != nil || c.Listen != "127.0.0.1:0" {
		t.Fatal(c, err)
	}
}
