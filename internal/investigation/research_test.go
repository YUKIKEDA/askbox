package investigation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestResearch(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls++
		if strings.Contains(string(raw), "person@example.com") || strings.Contains(string(raw), "secret123") {
			t.Error("sensitive input")
		}
		answer := ""
		if calls <= 2 {
			answer = `{"terms":["E500","E500"]}`
			if !strings.Contains(string(raw), "planner") {
				t.Error("route")
			}
		} else {
			if !strings.Contains(string(raw), "known cause") || !strings.Contains(string(raw), "writer") {
				t.Error("missing evidence")
			}
			answer = `{"flow":[{"title":"確認","text":"参照"}]}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	}))
	defer server.Close()
	a := AI{Provider: "local", Model: "writer", AllowQuestion: true, AllowCode: true, Endpoint: server.URL}
	b := a
	b.Model = "planner"
	a.Search = &b
	lookups := 0
	draft, err := a.Research(t.Context(), "person@example.com", "", "", nil, 3, func(terms []string) []Report {
		lookups++
		if strings.Join(terms, ",") != "E500" {
			t.Error(terms)
		}
		return []Report{{Name: "known cause", History: []string{"password=secret123"}}}
	}, nil)
	if err != nil || len(draft.Flow) != 1 || lookups != 1 || calls != 3 {
		t.Fatal(err, lookups, calls)
	}
}
func TestLocalInference(t *testing.T) {
	if os.Getenv("ASKBOX_TEST_PHI3") != "1" {
		t.Skip("opt-in")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	a := AI{Provider: "local", Structured: true, Model: "phi3", Endpoint: "http://127.0.0.1:11978/v1/chat/completions", AllowQuestion: true, MaxTokens: 800}
	d, e := a.Generate(ctx, "架空の練習用画面でE500が表示されます。", "", "", nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(len(d.Flow))
}
