package investigation

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderContracts(t *testing.T) {
	t.Setenv("ASKBOX_AI_KEY", "fake")
	for _, provider := range []string{"azure", "openai", "local"} {
		t.Run(provider, func(t *testing.T) {
			fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				payload, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(payload), "include-me") || strings.Contains(string(payload), "hide-me") {
					t.Error("policy leak")
				}
				wantKey, wantToken := "", ""
				switch provider {
				case "azure":
					wantKey = "fake"
				case "openai":
					wantToken = "Bearer fake"
				}
				if r.Header.Get("api-key") != wantKey || r.Header.Get("Authorization") != wantToken {
					t.Error("wrong credentials")
				}
				_, _ = io.WriteString(w, `{"usage":{"prompt_tokens":46,"completion_tokens":12},"choices":[{"message":{"content":"{\"flow\":[{\"title\":\"確認\",\"text\":\"参照\"}]}"}}]}`)
			}))
			defer fake.Close()
			var usage Usage
			a := AI{Usage: &usage, Redact: []string{"hide-me"}, Provider: provider, AllowQuestion: true, AllowExtracts: true, Endpoint: fake.URL}
			if _, err := a.Generate(t.Context(), "質問 hide-me", "", "include-me", []Report{{Name: "hide-me"}}); err != nil {
				t.Fatal(err)
			}
			if usage.Input != 46 || usage.Output != 12 {
				t.Fatal(usage)
			}
		})
	}
}
func TestInvalidDraftAndLimits(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"flow":[{"title":"a","text":"b","choices":[{"label":"c","next":0}]}]}`}}}})
	}))
	defer fake.Close()
	a := AI{Provider: "local", AllowQuestion: true, Endpoint: fake.URL}
	if _, err := a.Generate(t.Context(), "test", "", "", nil); err != ErrFlow {
		t.Fatal(err)
	}
	if _, err := a.Generate(t.Context(), strings.Repeat("a", 130<<10), "", "", nil); err == nil {
		t.Fatal("oversize")
	}
	a.Endpoint = "https://outside.invalid"
	if _, e := a.Generate(t.Context(), "test", "", "", nil); e == nil {
		t.Fatal("outside loopback")
	}
}
