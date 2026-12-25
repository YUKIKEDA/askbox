package investigation

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatBoundary(t *testing.T) {
	t.Setenv("ASKBOX_AI_KEY", "never-forward")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "private") || r.Header.Get("Authorization") != "" {
			t.Error("outbound policy")
		}
		data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": `{"flow":[{"title":"確認","text":"案内","choices":[]}]}`}}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", data)
	}))
	defer ts.Close()
	a := AI{Provider: "local", Endpoint: ts.URL}
	if _, err := a.Generate(t.Context(), "private", "", "", nil); err == nil {
		t.Fatal("should deny")
	}
	a.AllowQuestion = true
	d, err := a.Generate(t.Context(), "test", "", "private", []Report{{Name: "private"}})
	if err != nil || d.Flow[0].Text != "案内" {
		t.Fatal(d, err)
	}
}
