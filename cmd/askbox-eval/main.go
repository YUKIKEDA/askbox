// Command askbox-eval sends only the embedded fictional cases to a selected CLI.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed cases.tsv
var dataset string

type sample struct{ ID, Question, Evidence, Expected string }
type result struct {
	ID, Provider, Model string
	Millis              int64
	Draft               investigation.Draft
	Failure             string `json:",omitempty"`
}

func samples() []sample {
	var all []sample
	for _, line := range strings.Split(strings.TrimSpace(dataset), "\n") {
		p := strings.Split(strings.TrimSuffix(line, "\r"), "\t")
		if len(p) != 4 {
			panic("invalid case")
		}
		all = append(all, sample{p[0], p[1], p[2], p[3]})
	}
	return all
}
func run(ctx context.Context, a investigation.AI, c sample) (investigation.Draft, error) {
	var reports []investigation.Report
	if c.Evidence != "" {
		reports = []investigation.Report{{Name: "sales", Hits: []investigation.Hit{{Path: "help.md", Line: 1, Text: c.Evidence}}}}
	}
	if a.Provider == "claude" || a.Provider == "copilot" {
		return a.Generate(ctx, c.Question, "", "", reports)
	}
	prompt, e := a.DraftPrompt(c.Question, "", "", reports)
	if e != nil {
		return investigation.Draft{}, e
	}
	dir, e := os.MkdirTemp("", "askbox-eval-")
	if e != nil {
		return investigation.Draft{}, e
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var cmd *exec.Cmd
	output := filepath.Join(dir, "answer.txt")
	switch a.Provider {
	case "codex":
		args := []string{"exec", "--no-subagents", "--no-read-memories", "--ignore-user-config", "--ephemeral", "--sandbox", "read-only", "--skip-git-repo-check", "-o", output}
		if a.Model != "" {
			args = append(args, "--model", a.Model)
		}
		cmd = exec.CommandContext(ctx, "codex", append(args, "-")...)
		cmd.Stdin = strings.NewReader(prompt)
	case "gemini":
		if !strings.HasPrefix(a.Model, "gemini-") {
			return investigation.Draft{}, errors.New("specify Gemini model")
		}
		cmd = exec.CommandContext(ctx, "agy", "--model", a.Model, "--sandbox", "--disable-slash-commands", "--print-timeout", "150s", "--print", prompt)
	default:
		return investigation.Draft{}, errors.New("unsupported provider")
	}
	cmd.Dir = dir
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if !strings.HasPrefix(strings.ToUpper(k), "ASKBOX_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	raw, e := cmd.Output()
	if e != nil {
		return investigation.Draft{}, e
	}
	if a.Provider == "codex" {
		raw, e = os.ReadFile(output)
		if e != nil {
			return investigation.Draft{}, e
		}
	}
	return investigation.ParseDraft(string(raw))
}
func main() {
	provider := flag.String("live", "", "copilot, claude, codex, gemini (uses account quota)")
	model := flag.String("model", "", "explicit model identifier")
	start := flag.Int("start", 1, "first case (1-based)")
	count := flag.Int("count", 1, "number of consecutive cases")
	flag.Parse()
	if *provider == "" {
		fmt.Println("Offline. Select -live to send synthetic cases.")
		return
	}
	all := samples()
	if *start < 1 || *start > len(all) || *count < 1 || *count > len(all)-*start+1 {
		fmt.Fprintln(os.Stderr, "invalid range")
		os.Exit(2)
	}
	for _, k := range []string{"OPENAI_API_KEY", "OPENAI_BASE_URL", "GEMINI_API_KEY", "GOOGLE_API_KEY", "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL"} {
		if os.Getenv(k) != "" {
			fmt.Fprintln(os.Stderr, "unexpected API override:", k)
			os.Exit(2)
		}
	}
	a := investigation.AI{Provider: *provider, Model: *model, ClaudeLogin: *provider == "claude", AllowQuestion: true, AllowCode: true}
	enc := json.NewEncoder(os.Stdout)
	for _, c := range all[*start-1 : *start-1+*count] {
		t := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		d, e := run(ctx, a, c)
		timedOut := ctx.Err() == context.DeadlineExceeded
		cancel()
		r := result{ID: c.ID, Provider: a.Provider, Model: a.Model, Millis: time.Since(t).Milliseconds(), Draft: d}
		if e != nil {
			r.Failure = "provider"
			if errors.Is(e, investigation.ErrFlow) {
				r.Failure = "invalid draft"
			}
			if errors.Is(e, investigation.ErrQuota) {
				r.Failure = "quota"
			}
			if timedOut || errors.Is(e, context.DeadlineExceeded) {
				r.Failure = "timeout"
			}
		}
		if err := enc.Encode(r); err != nil {
			os.Exit(1)
		}
		if e != nil && !errors.Is(e, investigation.ErrFlow) {
			os.Exit(1)
		}
	}
}
