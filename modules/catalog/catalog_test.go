package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testServer(t *testing.T) (dir string, server *Server, handler http.Handler) {
	t.Helper()
	dir = t.TempDir()
	writeFile(t, filepath.Join(dir, "Self", "_index.md"), "---\ntitle: Self\nweight: 10\n---\n")
	writeFile(t, filepath.Join(dir, "Self", "Games & Fun.md"), "---\ntitle: Gaming\n---\n\n# Games\n\n## A\n")
	writeFile(t, filepath.Join(dir, "Self", "C#.md"), "# C#\n")
	writeFile(t, filepath.Join(dir, "Self", "Broken.md"), "---\ntitle: [\n---\n\n# Still works\n")
	writeFile(t, filepath.Join(dir, "~Other.md"), "# Misc\n")
	writeFile(t, filepath.Join(dir, "TODO.md"), "private\n")
	site, err := loadSite(dir, []string{"Root", "Self"})
	if err != nil {
		t.Fatal(err)
	}
	if server, err = newServer(embedded, false, "http://localhost:6006", site, &SettingsStore{
		file:            filepath.Join(t.TempDir(), "catalog", "settings.json"),
		defaultTodoFile: filepath.Join(dir, "TODO.md"),
	}); err != nil {
		t.Fatal(err)
	}
	if handler, err = server.handler(); err != nil {
		t.Fatal(err)
	}
	return dir, server, handler
}

func TestPages(t *testing.T) {
	_, _, handler := testServer(t)
	for _, test := range []struct {
		path, contains string
		status         int
	}{
		{"/", `href="/self/games--fun/">Games &amp; Fun</a>`, 200},
		{"/", `href="/other/">~Other</a>`, 200},
		{"/self/", `book-kind-section`, 200},
		{"/self/games--fun/", `<title>Gaming • Catalog</title>`, 200},
		{"/self/games--fun", ``, 302},
		{"/self/c%23/", `<title>C# • Catalog</title>`, 200},
		{"/self/broken/", `<title>Still works • Catalog</title>`, 200},
		{"/other/", `<title>Misc • Catalog</title>`, 200},
		{"/todo/", `<span>Not</span>`, 404},
		{"/styles/", `<span>Not</span>`, 404},
		{"/book.css", `.catalog-index`, 200},
		{"/favicon.svg", `<svg`, 200},
		{"/index.xml", `<title>Gaming</title>`, 200},
		{"/search-data.json", `"href":"/self/games--fun/"`, 200},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest("GET", test.path, nil))
		if rec.Code != test.status || !strings.Contains(rec.Body.String(), test.contains) {
			t.Errorf("GET %s: status %d, want %d containing %q", test.path, rec.Code, test.status, test.contains)
		}
	}
}

func TestRenderMarkdown(t *testing.T) {
	content, toc, err := renderMarkdown([]byte("# T\n\n### [X](https://x.y) & Z\n\n## Same\n\n## Same <!-- c -->\n\n# U\n\n## V\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{`id="x--z"`, `id="same"`, `id="same-1"`} {
		if !strings.Contains(content, id) {
			t.Errorf("%s not in %s", id, content)
		}
	}
	want := `<nav id="TableOfContents"><ul><li><ul><li><a href="#x--z">X &amp; Z</a></li></ul></li>` +
		`<li><a href="#same">Same</a></li><li><a href="#same-1">Same <!-- c --></a></li></ul>` +
		`<ul><li><a href="#v">V</a></li></ul></nav>`
	if toc != want {
		t.Errorf("got  %s\nwant %s", toc, want)
	}
}

func TestOpenFile(t *testing.T) {
	dir, _, handler := testServer(t)
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	writeFile(t, filepath.Join(bin, "code"), "#!/bin/sh\nprintf '%s\\n' \"$@\" > "+log+".tmp\n/bin/mv "+log+".tmp "+log+"\n")
	if err := os.Chmod(filepath.Join(bin, "code"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	file := filepath.Join(dir, "Self", "C#.md")

	post := func(host, site, body string) (int, string) {
		req := httptest.NewRequest("POST", "/api/files/open", strings.NewReader(body))
		req.Host = host
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	request := func(fields map[string]any) string {
		data, _ := json.Marshal(fields)
		return string(data)
	}
	valid := request(map[string]any{"editor": "vscode", "path": file})

	for _, test := range []struct {
		name, host, site, body, contains string
		status                           int
	}{
		{"cross-site", "localhost:6006", "cross-site", valid, "", 403},
		{"DNS rebinding", "evil.example:6006", "same-origin", valid, "localhost", 403},
		{"malformed", "localhost:6006", "", "{", "Invalid JSON", 400},
		{"unknown editor", "localhost:6006", "", request(map[string]any{"editor": "vi", "path": file}), "Expected editor", 400},
		{"relative path", "localhost:6006", "", request(map[string]any{"editor": "vscode", "path": "a.md"}), "absolute path", 400},
		{"directory", "localhost:6006", "", request(map[string]any{"editor": "vscode", "path": dir}), "not a file", 400},
		{"missing", "localhost:6006", "", request(map[string]any{"editor": "vscode", "path": dir + "/no"}), "does not exist", 400},
		{"column only", "localhost:6006", "", request(map[string]any{"editor": "vscode", "path": file, "column": 1}), "requires line", 400},
		{"line zero", "localhost:6006", "", request(map[string]any{"editor": "vscode", "path": file, "line": 0}), "Expected line", 400},
		{"not installed", "localhost:6006", "", request(map[string]any{"editor": "zed", "path": file}), "Could not find", 400},
	} {
		if status, body := post(test.host, test.site, test.body); status != test.status || !strings.Contains(body, test.contains) {
			t.Errorf("%s: got %d %s", test.name, status, body)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("a rejected request launched the editor")
	}

	status, body := post("127.0.0.1:6006", "same-origin", request(map[string]any{"editor": "vscode", "path": file, "line": 3, "column": 2}))
	if status != 200 {
		t.Fatalf("got %d %s", status, body)
	}
	want := "-r\n--goto\n" + file + ":3:2\n"
	for range 100 {
		if got, err := os.ReadFile(log); err == nil {
			if string(got) != want {
				t.Fatalf("editor arguments: got %q, want %q", got, want)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the editor was not launched")
}

func TestKateArgs(t *testing.T) {
	line, column := 3, 2
	got := editorArgs("kate", "/f", &line, &column)
	if want := []string{"--line", "3", "--column", "2", "/f"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestWatchAndEvents(t *testing.T) {
	dir, server, handler := testServer(t)
	err := watch([]string{dir}, func() {
		if site, err := loadSite(dir, nil); err == nil {
			server.setSite(site)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(handler)
	defer ts.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	event := func() string {
		buf := make([]byte, 100)
		n, err := resp.Body.Read(buf)
		if err != nil && err != io.EOF {
			t.Fatal(err)
		}
		return string(buf[:n])
	}
	first := event()
	writeFile(t, filepath.Join(dir, "New Section", "Page.md"), "# Page\n")
	if second := event(); second == first {
		t.Errorf("version did not change: %q", second)
	}
	site, _ := server.current()
	if site.ByPath["/new-section/page/"] == nil {
		t.Error("new page is not served")
	}
}
