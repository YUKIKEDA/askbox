package investigation

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestDraftPolicy(t *testing.T) {
	a := AI{}
	if _, err := a.DraftPrompt("x", "", "", nil); err == nil {
		t.Fatal("questions disabled")
	}
	a.AllowQuestion = true
	prompt, err := a.DraftPrompt("example", "", "excluded-attachment", []Report{{Name: "excluded-repo"}})
	if err != nil || strings.Contains(prompt, "excluded-") {
		t.Fatal("unexpected transmission", err)
	}
	for _, s := range []string{"example", "見えるのはflowのみ", "表示期間", "再送", "一度に", `"label"`} {
		if !strings.Contains(prompt, s) {
			t.Errorf("missing %s", s)
		}
	}
}

func TestParseDraftContract(t *testing.T) {
	raw := `{"flow":[{"title":"A","text":"B","choices":[]}]}`
	if _, err := ParseDraft("\x60\x60\x60json\n" + raw + "\n\x60\x60\x60"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", raw + raw, `{"flow":[{"title":"X","text":"Y","choices":[{"label":"loop","next":0}]}]}`} {
		if _, err := ParseDraft(v); !errors.Is(err, ErrFlow) {
			t.Fatal("invalid draft accepted")
		}
	}
}

func TestClaudeLoginConflict(t *testing.T) {
	t.Setenv("CLAUDE_CLI_PATH", "does-not-exist-askbox")
	t.Setenv("ANTHROPIC_API_KEY", "fake-key")
	a := AI{Provider: "claude", ClaudeLogin: true}
	if _, err := a.agent(context.Background(), ""); err == nil || !strings.Contains(err.Error(), "conflicts") || strings.Contains(err.Error(), "fake-key") {
		t.Fatal("credential override allowed or exposed")
	}
	a.ClaudeLogin = false
	if _, err := a.agent(context.Background(), ""); err == nil || strings.Contains(err.Error(), "conflicts") {
		t.Fatal("default mode blocked")
	}
}
