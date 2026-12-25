package store

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	push "github.com/SherClockHolmes/webpush-go"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWebPushExpiryAndTransfer(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	var received atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("Authorization") == "" {
			t.Error("push headers")
		}
		received.Add(1)
		w.WriteHeader(http.StatusGone)
	}))
	defer server.Close()
	private, public, err := push.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	c := Channels{Contact: "admin@example.invalid", Private: private, Public: public, PushHosts: []string{strings.TrimPrefix(server.URL, "https://")}}
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var subscription push.Subscription
	subscription.Endpoint = server.URL + "/push"
	subscription.Keys.P256dh = base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	subscription.Keys.Auth = base64.RawURLEncoding.EncodeToString([]byte("fixture-only-123"))
	id, err := d.Create(Question{Body: "テスト"}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	deliver := func() {
		t.Helper()
		if ok, e := d.Deliver(t.Context(), c, server.Client()); !ok || e != nil {
			t.Fatal(ok, e)
		}
	}
	deliver()
	for i := range 2 {
		if err = d.Subscribe("owner", subscription, c); err != nil {
			t.Fatal(err)
		}
		if err = d.Answer(id, "dev", "回答"); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			token, e := d.Transfer(id, "owner", false)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = d.Redeem(token, "other"); e != nil {
				t.Fatal(e)
			}
		}
		deliver()
		if received.Load() != 1 {
			t.Fatal("unexpected deliveries", received.Load())
		}
		var n int
		if err = d.QueryRow("SELECT count(*) FROM subscriptions").Scan(&n); err != nil || n != i {
			t.Fatal(err, n)
		}
	}
}
