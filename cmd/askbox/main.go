package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	push "github.com/SherClockHolmes/webpush-go"
	"github.com/YUKIKEDA/askbox/internal/httpapi"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"github.com/YUKIKEDA/askbox/web"
	"gopkg.in/yaml.v3"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type config struct {
	WindowsAliases   map[string]string      `yaml:"windows_aliases"`
	Backup           store.Schedule         `yaml:"backup"`
	RepositoryOwners []string               `yaml:"repository_owners"`
	Scanner          string                 `yaml:"scanner"`
	Workers          int                    `yaml:"workers"`
	Channels         store.Channels         `yaml:"channels"`
	AI               investigation.AI       `yaml:"ai"`
	Sources          []investigation.Source `yaml:"sources"`
	AllowLANHTTP     bool                   `yaml:"allow_lan_http"`
	Listen           string                 `yaml:"listen"`
	Data             string                 `yaml:"data"`
	Notifications    string                 `yaml:"notifications"`
	Cert             string                 `yaml:"cert"`
	Key              string                 `yaml:"key"`
}

func settings(path string) (config, error) {
	root := os.Getenv("ProgramData")
	if root == "" {
		root = ".local"
	}
	c := config{Listen: "127.0.0.1:8080", Data: filepath.Join(root, "Askbox")}
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return c, err
		}
		defer func() { _ = f.Close() }()
		dec := yaml.NewDecoder(f)
		dec.KnownFields(true)
		if err = dec.Decode(&c); err != nil {
			return c, err
		}
		if err = dec.Decode(new(any)); err != io.EOF {
			return c, errors.New("expected one YAML document")
		}
	}
	for k, v := range map[string]*string{"LISTEN": &c.Listen, "DATA": &c.Data, "NOTIFICATIONS": &c.Notifications, "CERT": &c.Cert, "KEY": &c.Key} {
		if s, ok := os.LookupEnv("ASKBOX_" + k); ok {
			*v = s
		}
	}
	if s, ok := os.LookupEnv("ASKBOX_ALLOW_LAN_HTTP"); ok {
		value, err := strconv.ParseBool(s)
		if err != nil {
			return c, err
		}
		c.AllowLANHTTP = value
	}
	if len(c.WindowsAliases) > 0 && (c.Cert == "" || len(os.Getenv("ASKBOX_PROXY_SECRET")) < 32) {
		return c, errors.New("windows_aliases requires TLS and ASKBOX_PROXY_SECRET of at least 32 bytes")
	}
	if len(c.Backup.Keys) > 0 && !c.Backup.IncludeConfig {
		return c, errors.New("backup.environment requires include_config")
	}
	if c.Backup.IncludeConfig {
		raw, e := os.ReadFile(path)
		if e != nil {
			return c, e
		}
		c.Backup.Sealed, e = store.SealConfig(raw, c.Backup.Keys)
		if e != nil {
			return c, e
		}
	}
	if !c.Backup.Valid() {
		return c, errors.New("invalid backup schedule")
	}
	if c.Workers == 0 {
		c.Workers = 2
	}
	if c.Workers < 1 || c.Workers > 8 {
		return c, errors.New("workers must be 1..8")
	}
	if c.Scanner != "" && !filepath.IsAbs(c.Scanner) {
		return c, errors.New("scanner requires absolute path")
	}
	if c.Data == "" || (c.Key == "") != (c.Cert == "") {
		return c, errors.New("check data, cert and key")
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return c, err
	}
	if !net.ParseIP(host).IsLoopback() && host != "localhost" && c.Cert == "" {
		if !c.AllowLANHTTP || !net.ParseIP(host).IsPrivate() {
			return c, errors.New("use TLS or explicitly allow LAN HTTP on a private IP")
		}
		log.Print("LAN HTTP is unencrypted. Use only non-sensitive evaluation data.")
	}
	return c, nil
}
func main() {
	path := flag.String("config", "", "YAML configuration")
	diagnostic := flag.Bool("doctor", false, "check local dependencies without external access")
	keys := flag.Bool("push-keys", false, "generate new Web Push keys")
	backup := flag.String("backup", "", "save snapshot in a new directory")
	restore := flag.String("restore", "", "restore a snapshot into a new data directory")
	history := flag.String("deletions-from", "", "use deletion records from the latest data directory during restore")
	recoverFile := flag.String("recover-config", "", "path to settings.enc")
	recoverDir := flag.String("recover-to", "", "new private directory for config recovery")
	flag.Parse()
	if *recoverFile != "" || *recoverDir != "" {
		if *recoverDir == "" || *recoverFile == "" {
			log.Fatal("provide -recover-config and -recover-to")
		}
		if err := store.RecoverConfig(*recoverFile, *recoverDir); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *history != "" && *restore == "" {
		log.Fatal("-deletions-from requires -restore")
	}
	if *keys {
		private, public, err := push.GenerateVAPIDKeys()
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("ASKBOX_PUSH_PRIVATE=%s\nASKBOX_PUSH_PUBLIC=%s\n", private, public)
		return
	}
	if *diagnostic {
		doctor()
		return
	}
	c, err := settings(*path)
	if err != nil {
		log.Fatal(err)
	}
	if *restore != "" {
		if *backup != "" {
			log.Fatal("choose backup or restore")
		}
		if err = store.RestoreWithHistory(*restore, c.Data, *history); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *backup != "" {
		if _, err = os.Stat(filepath.Join(c.Data, "askbox.db")); err != nil {
			log.Fatal(err)
		}
		db, e := store.Open(c.Data)
		if e != nil {
			log.Fatal(e)
		}
		err = db.BackupWithConfig(*backup, c.Backup.Sealed)
		_ = db.Close()
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if err = run(func(ctx context.Context) error { return serve(ctx, c) }); err != nil {
		log.Fatal(err)
	}
}
func console(start func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return start(ctx)
}
func serve(ctx context.Context, c config) error {
	db, err := store.Open(c.Data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	listener, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return err
	}
	defer func() { _ = listener.Close() }()
	worker, stop := context.WithCancel(ctx)
	for i := range c.Sources {
		if err := c.Sources[i].Configure(c.Data); err != nil {
			stop()
			return err
		}
	}
	handler := httpapi.New(db, web.Assets(), c.Notifications != "", c.Sources...)
	c.Channels.Private = os.Getenv("ASKBOX_PUSH_PRIVATE")
	c.Channels.Public = os.Getenv("ASKBOX_PUSH_PUBLIC")
	c.Channels.Webhook = os.Getenv("ASKBOX_WEBHOOK")
	handler.Channels = c.Channels
	handler.Scanner = c.Scanner
	handler.WindowsAliases = c.WindowsAliases
	handler.ProxySecret = os.Getenv("ASKBOX_PROXY_SECRET")
	if c.AI.AllowQuestion && c.AI.Provider != "" && c.AI.Provider != "off" {
		handler.Knowledge = c.AI.Knowledge
	}
	handler.RepositoryOwners = c.RepositoryOwners
	server := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Minute, IdleTimeout: time.Minute, BaseContext: func(net.Listener) context.Context { return worker }}
	var jobs sync.WaitGroup
	if err = handler.StartSources(worker); err != nil {
		stop()
		handler.WaitSources()
		return err
	}
	defer handler.WaitSources()
	jobs.Go(func() { handler.Review(worker) })
	jobs.Go(func() { db.Clean(worker) })
	jobs.Go(func() { db.ScheduleBackups(worker, c.Backup) })
	jobs.Go(func() { db.Maintain(worker) })
	jobs.Go(func() { db.Dispatch(worker, c.Channels) })
	for range c.Workers {
		jobs.Go(func() { handler.Work(worker, c.AI) })
	}
	defer jobs.Wait()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if c.Notifications != "" {
			db.Export(worker, c.Notifications)
		}
	}()
	defer func() { stop(); <-done }()
	scheme := "http"
	if c.Cert != "" {
		scheme = "https"
	}
	fmt.Printf("Askbox %s://%s\n", scheme, listener.Addr())
	result := make(chan error, 1)
	go func() {
		if c.Cert != "" {
			result <- server.ServeTLS(listener, c.Cert, c.Key)
		} else {
			result <- server.Serve(listener)
		}
	}()
	select {
	case err = <-result:
		return err
	case <-ctx.Done():
		// Allow idle TLS handshakes to age past net/http’s five-second StateNew threshold.
		shutdown, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
