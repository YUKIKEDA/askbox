package main

import (
	"context"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"testing"
)

func TestDataset(t *testing.T) {
	seen := map[string]bool{}
	cases := samples()
	if len(cases) != 30 {
		t.Fatal(len(cases))
	}
	for _, c := range cases {
		if seen[c.ID] || c.ID == "" || c.Question == "" || c.Expected == "" {
			t.Fatal(c.ID)
		}
		seen[c.ID] = true
	}
	for _, p := range []string{"gemini", "unknown"} {
		if _, err := run(context.Background(), investigation.AI{Provider: p, AllowQuestion: true}, cases[0]); err == nil {
			t.Fatal("accepted provider without configuration")
		}
	}
}
