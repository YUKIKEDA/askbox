package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/YUKIKEDA/askbox/internal/store"
)

func TestAPI(t *testing.T) {
	db, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	api := New(db, fstest.MapFS{}, true)
	var owner, session *http.Cookie
	call := func(code int, path, body string, c *http.Cookie, remote bool) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodPost
		if body == "" {
			method = http.MethodGet
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if !remote {
			r.RemoteAddr = "127.0.0.1:1234"
		}
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s: %d want %d %s", path, w.Code, code, w.Body)
		}
		return w
	}
	owner = call(200, "/api/me", "", nil, false).Result().Cookies()[0]
	credentials := `{"name":"test","password":"test-password-123"}`
	call(403, "/api/setup", credentials, nil, true)
	session = call(204, "/api/setup", credentials, nil, false).Result().Cookies()[0]
	call(409, "/api/setup", credentials, nil, false)
	call(400, "/api/questions", `{"body":"hello"}`, owner, false)
	call(400, "/api/questions", `{"name":"a","body":"   "}`, owner, false)
	call(400, "/api/questions", `{"name":"a","body":"b","email":"test"}`, owner, false)
	call(200, "/api/questions", `{"name":"a","body":"非公開の内容"}`, owner, false)
	call(403, "/api/questions/1/answers", `{"body":"answer"}`, owner, false)
	call(404, "/api/questions/1/resolve", "{}", nil, false)
	call(204, "/api/questions/1/answers", `{"body":"answer"}`, session, false)
	call(204, "/api/questions/1/resolve", "{}", owner, false)
	call(204, "/api/questions/1/reopen", "{}", owner, false)
	for _, c := range []*http.Cookie{owner, session, nil} {
		var list []store.Question
		res := call(200, "/api/questions?id=1", "", c, false)
		if e := json.NewDecoder(res.Body).Decode(&list); e != nil {
			t.Fatal(e)
		}
		if c == nil && len(list) != 0 || c != nil && (len(list) != 1 || len(list[0].Answers) != 1) {
			t.Fatalf("bad visibility: %v", list)
		}
	}
	member := `{"name":"member","password":"test-password-123"}`
	call(204, "/api/accounts", member, session, false)
	restricted := call(204, "/api/login", member, nil, false).Result().Cookies()[0]
	call(204, "/api/policy", `{"name":"hidden","dept":"hidden","public":"private","restricted":true,"level":3,"rules":"テスト|テスト項目"}`, session, false)
	if strings.Contains(call(200, "/api/me", "", owner, false).Body.String(), "テスト項目") {
		t.Fatal("rule exposed")
	}
	if strings.Contains(call(200, "/api/questions", "", restricted, false).Body.String(), "非公開") {
		t.Fatal("scope")
	}
	call(404, "/api/questions/1/answers", `{"body":"answer"}`, restricted, false)
	call(204, "/api/assign", `{"id":1,"user":"member"}`, session, false)
	call(204, "/api/questions/1/answers", `{"body":"answer"}`, restricted, false)
	call(200, "/api/questions", `{"name":"非収集","department":"非収集","body":"テスト","public":true}`, owner, false)
	if strings.Contains(call(200, "/api/questions", "", owner, false).Body.String(), "非収集") {
		t.Fatal("hidden fields")
	}
	job, err := db.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := db.Automatic(job, "テスト"); err != nil || !ok {
		t.Fatal(err, ok)
	}
	call(204, "/api/logout", "{}", session, false)
	call(403, "/api/questions/1/answers", `{"body":"answer"}`, session, false)
	call(204, "/api/login", credentials, nil, false)
	req := httptest.NewRequest("POST", "/api/questions", io.NopCloser(strings.NewReader("{}")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatal(rec.Code)
	}
}
