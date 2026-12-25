package investigation

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SyncStatus struct {
	History    []SyncRecord `json:"history,omitempty"`
	Enabled    bool         `json:"enabled"`
	Name       string       `json:"name"`
	Repository string       `json:"repository"`
	Code       string       `json:"code"`
	Metadata   string       `json:"metadata"`
	Warning    string       `json:"warning"`
	Write      bool         `json:"write"`
}
type mirror struct {
	sync.RWMutex
	status    SyncStatus
	documents []document
	wake      chan struct{}
	client    *http.Client
}
type document struct {
	Number int       `json:"number,omitempty"`
	Pull   *struct{} `json:"pull_request,omitempty"`
	Title  string
	Name   string
	Body   string
	URL    string `json:"html_url"`
}

var repoName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
var errSync = errors.New("source unavailable")

func (s *Source) Configure(root string) error {
	if s.Repository == "" {
		return nil
	}
	if s.Folder || !repoName.MatchString(s.Repository) {
		return errSync
	}
	if s.API == "" {
		s.API = "https://api.github.com"
	}
	if s.Origin == "" {
		s.Origin = "https://github.com"
	}
	for _, base := range []string{s.API, s.Origin} {
		u, err := url.Parse(base)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errSync
		}
	}
	if s.Directory == "" {
		s.Directory = filepath.Join(root, "mirrors", s.Repository+".git")
	} else {
		return errors.New("configured GitHub sources use a dedicated mirror, omit directory")
	}
	if s.CodeMinutes < 1 {
		s.CodeMinutes = 15
	}
	if s.MetadataMinutes < 1 {
		s.MetadataMinutes = 30
	}
	s.m = &mirror{client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, wake: make(chan struct{}, 1), status: SyncStatus{Name: s.Name, Repository: s.Repository, Write: s.AllowIssue && os.Getenv("ASKBOX_ISSUE_TOKEN") != ""}}
	if raw, e := os.ReadFile(s.Directory + ".status"); e == nil {
		var old SyncStatus
		if json.Unmarshal(raw, &old) == nil && old.Repository == s.Repository {
			s.m.status.History = old.History
			s.m.status.Code = old.Code
			s.m.status.Metadata = old.Metadata
			s.m.status.Warning = old.Warning
		}
	}
	data, err := os.ReadFile(s.Directory + ".json")
	if err == nil {
		_ = json.Unmarshal(data, &s.m.documents)
	}
	return nil
}
func (s Source) Status() SyncStatus {
	if s.m == nil {
		return SyncStatus{Name: s.Name}
	}
	s.m.RLock()
	defer s.m.RUnlock()
	return s.m.status
}
func (s Source) Wake() {
	if s.m != nil {
		select {
		case s.m.wake <- struct{}{}:
		default:
		}
	}
}
func (s Source) request(ctx context.Context, path string, payload []byte, result any) error {
	method, key := "GET", "ASKBOX_GITHUB_TOKEN"
	if payload != nil {
		method, key = "POST", "ASKBOX_ISSUE_TOKEN"
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.API, "/")+"/repos/"+s.Repository+"/"+path, bytes.NewReader(payload))
	if err != nil {
		return errSync
	}
	if token := os.Getenv(key); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := s.m.client.Do(req)
	if err != nil {
		return errSync
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode/100 != 2 {
		return errSync
	}
	return json.NewDecoder(io.LimitReader(res.Body, 12<<20)).Decode(result)
}
func (s Source) CreateIssue(ctx context.Context, title, body string) (int, error) {
	if !s.Status().Write || strings.TrimSpace(title) == "" || strings.TrimSpace(body) == "" {
		return 0, errSync
	}
	raw, _ := json.Marshal(map[string]string{"title": title, "body": body})
	var result struct{ Number int }
	if err := s.request(ctx, "issues", raw, &result); err != nil || result.Number < 1 {
		return 0, errSync
	}
	return result.Number, nil
}
func (s Source) metadata(ctx context.Context) error {
	all, err := s.collect(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Directory), 0700); err != nil {
		return err
	}
	raw, _ := json.Marshal(all)
	if err := os.WriteFile(s.Directory+".part", raw, 0600); err != nil {
		return err
	}
	if err := os.Rename(s.Directory+".part", s.Directory+".json"); err != nil {
		return err
	}
	s.m.Lock()
	s.m.documents = all
	s.m.status.Metadata = time.Now().UTC().Format(time.RFC3339)
	s.m.Unlock()
	return nil
}
func (s Source) fetch(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(s.Directory, "HEAD")); errors.Is(err, os.ErrNotExist) {
		if err := exec.CommandContext(ctx, "git", "init", "--bare", "--template=", s.Directory).Run(); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, "git", "-C", s.Directory, "--git-dir=.", "-c", "http.followRedirects=false", "-c", "credential.helper=", "fetch", "--no-recurse-submodules", "--prune", strings.TrimRight(s.Origin, "/")+"/"+s.Repository+".git", "+HEAD:refs/askbox/default", "+refs/heads/*:refs/heads/*", "+refs/tags/*:refs/tags/*")
	cmd.Env = []string{"GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_ALLOW_PROTOCOL=https"}
	for _, key := range []string{"SystemRoot", "PATH", "HOME", "TEMP", "TMP", "USERPROFILE"} {
		cmd.Env = append(cmd.Env, key+"="+os.Getenv(key))
	}
	if token := os.Getenv("ASKBOX_GITHUB_TOKEN"); token != "" {
		cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token)))
	}
	if err := cmd.Run(); err != nil {
		return err
	}
	s.m.Lock()
	s.m.status.Code = time.Now().UTC().Format(time.RFC3339)
	s.m.Unlock()
	return nil
}
func (s Source) Poll(ctx context.Context) {
	if s.m == nil {
		return
	}
	var nextCode, nextMeta time.Time
	var codeErr, metaErr error
	for ctx.Err() == nil {
		now := time.Now()
		job, cancel := context.WithTimeout(ctx, 5*time.Minute)
		if now.After(nextCode) {
			codeErr = s.fetch(job)
			nextCode = now.Add(time.Duration(s.CodeMinutes) * time.Minute)
		}
		if now.After(nextMeta) {
			metaErr = s.metadata(job)
			nextMeta = now.Add(time.Duration(s.MetadataMinutes) * time.Minute)
		}
		cancel()
		message := ""
		if codeErr != nil {
			message = "Git取得失敗。版・接続・権限を確認してください。"
		}
		if metaErr != nil {
			message += "Issue・PR・リリース取得失敗。取得済みの情報を使用します。"
		}
		s.record(message)
		select {
		case <-ctx.Done():
			return
		case <-s.m.wake:
			nextCode = time.Time{}
			nextMeta = time.Time{}
		case <-time.After(time.Until(nextCode)):
		case <-time.After(time.Until(nextMeta)):
		}
	}
}
func (s Source) Search(ctx context.Context, terms []string) Report {
	if s.m != nil && s.Revision == "" {
		s.Revision = "refs/askbox/default"
	}
	if s.Folder {
		return s.folder(ctx, terms)
	}
	report := s.searchGit(ctx, terms)
	s.history(ctx, &report, terms)
	if s.m == nil {
		return report
	}
	s.m.RLock()
	defer s.m.RUnlock()
	report.Error += s.m.status.Warning
	for i, doc := range s.m.documents {
		if len(report.Hits) >= 18 {
			break
		}
		text := doc.Title + " " + doc.Name + " " + doc.Body
		for _, k := range terms {
			if index := strings.Index(strings.ToLower(text), strings.ToLower(k)); index >= 0 {
				chars := []rune(text)
				start := max(0, len([]rune(text[:min(len(text), index)]))-60)
				report.Hits = append(report.Hits, Hit{Path: "GitHub " + strconv.Itoa(i+1) + " " + doc.URL, Text: string(chars[start:min(len(chars), start+320)])})
				break
			}
		}
	}
	return report
}
