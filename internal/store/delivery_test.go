package store

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInboxAndHook(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Body: "秘密", Name: "個人"}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "秘密") || strings.Contains(string(raw), "個人") || r.Header.Get("Idempotency-Key") == "" {
			t.Error("invalid event")
		}
		count++
		if count == 1 {
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	c := Channels{Webhook: server.URL, PushHosts: []string{"example.org"}}
	if c.Allows("https://example.org.evil.org/") || !c.Allows("https://example.org/a") || c.Allows("http://example.org") {
		t.Fatal("push host")
	}
	for range 2 {
		if ok, e := d.Deliver(t.Context(), c, server.Client()); !ok || e != nil {
			t.Fatal(ok, e)
		}
		if _, err = d.Exec("UPDATE deliveries SET due=0"); err != nil {
			t.Fatal(err)
		}
	}
	if count != 2 {
		t.Fatal(count)
	}
	if err = d.Answer(id, "dev", "本文"); err != nil {
		t.Fatal(err)
	}
	inbox, err := d.Inbox("owner", "")
	if err != nil || len(inbox[id]) != 1 {
		t.Fatal(inbox, err)
	}
	if err = d.Seen("owner", "", id, inbox[id]); err != nil {
		t.Fatal(err)
	}
	if box, e := d.Inbox("owner", ""); e != nil || len(box) > 0 {
		t.Fatal(box, e)
	}
	token, err := d.Transfer(id, "owner", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Redeem(token, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Redeem(token, "other"); err == nil {
		t.Fatal("replay")
	}
	if old, e := d.List("owner", false, "", id); e != nil || len(old) > 0 {
		t.Fatal(old, e)
	}
	if ok, e := d.Deliver(t.Context(), c, server.Client()); !ok || e != nil || count != 2 {
		t.Fatal(ok, e, count)
	}
}
func TestReuse(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Body: "事例"}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Resolve(id, "owner", false, true); err != nil {
		t.Fatal(err)
	}
	guide := Guide{Title: "ボタン", Source: id, Flow: investigation.Flow{{Title: "確認", Text: "操作"}}}
	if err = d.PublishGuide(guide, "dev"); err != nil {
		t.Fatal(err)
	}
	if _, err = d.Create(Question{Body: "ボタン"}, "owner"); err != nil {
		t.Fatal(err)
	}
	j, err := d.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if used, e := d.Reuse(j, "ボタン"); used || e != nil {
		t.Fatal(used, e)
	}
	p, _ := d.Settings()
	p.Level = 2
	if err = d.SaveSettings(p, "dev"); err != nil {
		t.Fatal(err)
	}
	if used, e := d.Reuse(j, "別"); used || e != nil {
		t.Fatal(used, e)
	}
	if used, e := d.Reuse(j, "ボタン"); !used || e != nil {
		t.Fatal(used, e)
	}
	list, err := d.Guides(true)
	if err != nil {
		t.Fatal(err)
	}
	guide = list[0]
	guide.Retired = true
	if err = d.PublishGuide(guide, "dev"); err != nil {
		t.Fatal(err)
	}
	if err = d.PublishGuide(guide, "dev"); err == nil {
		t.Fatal("stale")
	}
	if open, e := d.Guides(false); len(open) > 0 || e != nil {
		t.Fatal(open, e)
	}
}
