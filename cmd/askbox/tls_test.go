package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTLSRestart(t *testing.T) {
	t.Setenv("ASKBOX_WEBHOOK", "")
	root := t.TempDir()
	ref := httptest.NewTLSServer(http.NotFoundHandler())
	defer ref.Close()
	cli := ref.Client()
	cli.Timeout = 2 * time.Second
	cli.Jar, _ = cookiejar.New(nil)
	cert := ref.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	c := config{Data: root, Workers: 1, Cert: filepath.Join(root, "test.crt"), Key: filepath.Join(root, "test.key")}
	for path, block := range map[string]*pem.Block{c.Cert: {Type: "CERTIFICATE", Bytes: cert.Certificate[0]}, c.Key: {Type: "PRIVATE KEY", Bytes: key}} {
		if err = os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for pass := range 2 {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		c.Listen = l.Addr().String()
		_ = l.Close()
		base := "https://" + c.Listen + "/api/"
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- serve(ctx, c) }()
		var response *http.Response
		for range 80 {
			response, e = cli.Get(base + "me")
			if e == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if pass == 0 {
			cookies := response.Cookies()
			if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
				cancel()
				t.Fatal("missing secure cookie")
			}
			response, e = cli.Post(base+"questions", "application/json", strings.NewReader(`{"name":"tester","body":"永続化の確認"}`))
		} else {
			response, e = cli.Get(base + "questions?id=1")
		}
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		raw, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		cli.CloseIdleConnections()
		cancel()
		if e = <-done; e != nil {
			t.Fatal(e)
		}
		if response.StatusCode != 200 || pass == 1 && !strings.Contains(string(raw), "永続化の確認") {
			t.Fatal(response.StatusCode, string(raw))
		}
	}
}
