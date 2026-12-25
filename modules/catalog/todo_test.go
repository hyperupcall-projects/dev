package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTodo(t *testing.T) {
	dir, server, handler := testServer(t)
	settings, err := server.settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	todo := filepath.Join(dir, "TODO.md")
	writeFile(t, todo, "https://a.example/long\n[A](https://b.example/)") // No final newline

	send := func(method, host, token, body string) (int, string) {
		req := httptest.NewRequest(method, "/api/todo", strings.NewReader(body))
		req.Host = host
		req.Header.Set("Origin", "moz-extension://0000")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, test := range []struct {
		name, method, host, token, body, contains string
		status                                    int
	}{
		{"check", "GET", "localhost:6006", settings.Token, "", todo, 200},
		{"no token", "POST", "localhost:6006", "", `{"url":"https://no.example"}`, "Wrong token", 401},
		{"wrong token", "POST", "localhost:6006", "x", `{"url":"https://no.example"}`, "Wrong token", 401},
		{"DNS rebinding", "POST", "evil.example", settings.Token, `{"url":"https://no.example"}`, "localhost", 403},
		{"malformed", "POST", "localhost:6006", settings.Token, `{`, "Invalid JSON", 400},
		{"scheme", "POST", "localhost:6006", settings.Token, `{"url":"javascript:alert(1)"}`, "Expected url", 400},
		{"newline", "POST", "localhost:6006", settings.Token, `{"url":"https://no.example/\n# x"}`, "Expected url", 400},
		{"duplicate", "POST", "localhost:6006", settings.Token, `{"url":"https://b.example/"}`, `"added":false`, 200},
		{"prefix of another", "POST", "localhost:6006", settings.Token, `{"url":"https://a.example/"}`, `"added":true`, 200},
		{"escaping", "POST", "localhost:6006", settings.Token, `{"title":" [x]\n# y ","url":"https://c.example/C_(d)","description":"One\ntwo"}`, `"added":true`, 200},
		{"escaped duplicate", "POST", "localhost:6006", settings.Token, `{"url":"https://c.example/C_(d)"}`, `"added":false`, 200},
	} {
		if status, body := send(test.method, test.host, test.token, test.body); status != test.status || !strings.Contains(body, test.contains) {
			t.Errorf("%s: got %d %s", test.name, status, body)
		}
	}

	got, err := os.ReadFile(todo)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://a.example/long\n[A](https://b.example/)\n" +
		"- [https://a.example/](https://a.example/)\n" +
		"- [\\[x\\] # y](https://c.example/C_%28d%29) - One two\n"
	if string(got) != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestSettings(t *testing.T) {
	dir, server, handler := testServer(t)
	before, err := server.settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, host, site, todoFile string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(url.Values{"todoFile": {todoFile}}.Encode()))
		req.Host = host
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	other := filepath.Join(dir, "~Other.md")
	for _, test := range []struct {
		name, method, path, host, site, todoFile, contains string
		status                                             int
	}{
		{"shown", "GET", "/settings/", "localhost:6006", "none", "", before.Token, 200},
		{"DNS rebinding", "GET", "/settings/", "evil.example", "same-origin", "", "localhost", 403},
		{"cross-site", "POST", "/settings/", "localhost:6006", "cross-site", other, "", 403},
		{"cross-site token", "POST", "/settings/token", "localhost:6006", "cross-site", "", "", 403},
		{"missing file", "POST", "/settings/", "localhost:6006", "same-origin", dir + "/no.md", "does not exist", 400},
		{"saved", "POST", "/settings/", "localhost:6006", "same-origin", other, "", 303},
	} {
		if status, body := send(test.method, test.path, test.host, test.site, test.todoFile); status != test.status || !strings.Contains(body, test.contains) {
			t.Errorf("%s: got %d %s", test.name, status, body)
		}
	}
	if after, _ := server.settings.Load(); after.TodoFile != other || after.Token != before.Token {
		t.Errorf("got %+v", after)
	}
	if status, _ := send("POST", "/settings/token", "localhost:6006", "same-origin", ""); status != 303 {
		t.Errorf("replacing the token: got %d", status)
	}
	if after, _ := server.settings.Load(); after.TodoFile != other || after.Token == before.Token {
		t.Errorf("got %+v", after)
	}
}

func TestTodoNotAdded(t *testing.T) {
	dir, server, handler := testServer(t)
	settings, err := server.settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	todo := filepath.Join(dir, "TODO.md")
	if err := os.Chmod(todo, 0o444); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "http://localhost:6006/api/todo", strings.NewReader(`{"url":"https://a.example/"}`))
	req.Header.Set("Authorization", "Bearer "+settings.Token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if os.Geteuid() != 0 && (rec.Code != 500 || !strings.Contains(rec.Body.String(), "error")) {
		t.Errorf("read-only file: got %d %s", rec.Code, rec.Body)
	}

	line := "- [A](https://a.example/)"
	for content, ok := range map[string]bool{
		line + "\n":            true,
		"x\n" + line + "\ny\n": true,
		"x\n":                  false,
		line[:10]:              false,
		line:                   false, // The end was cut off
	} {
		writeFile(t, filepath.Join(dir, "verify.md"), content)
		if err := verifyTodo(filepath.Join(dir, "verify.md"), line); (err == nil) != ok {
			t.Errorf("%q: got %v", content, err)
		}
	}
	if verifyTodo(filepath.Join(dir, "missing.md"), line) == nil {
		t.Error("a missing file was verified")
	}
}
