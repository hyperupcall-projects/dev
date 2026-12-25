package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
)

type todoRequest struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

type todoResponse struct {
	File  string `json:"file"`
	Added bool   `json:"added"` // False if the URL was already in the file
}

// todoMutex prevents simultaneous requests from adding the same URL twice.
var todoMutex sync.Mutex

// withToken serves requests from the browser extension. Its origin differs
// between installations, so it is recognized by the token instead.
func (s *Server) withToken(next func(http.ResponseWriter, *http.Request, Settings)) http.Handler {
	return loopbackHost(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		settings, err := s.settings.Load()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(token), []byte(settings.Token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Wrong token. Copy it again from the catalog's settings page."})
			return
		}
		next(w, r, settings)
	}))
}

// handleGetTodo lets the extension check its configuration.
func handleGetTodo(w http.ResponseWriter, r *http.Request, settings Settings) {
	file, err := resolveFile(settings.TodoFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, todoResponse{File: file})
}

func handleAddTodo(w http.ResponseWriter, r *http.Request, settings Settings) {
	var req todoRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body: " + err.Error()})
		return
	}
	address, line, err := todoLine(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	file, err := resolveFile(settings.TodoFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	added, err := appendTodo(file, address, line)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, todoResponse{file, added})
}

var (
	markdownEscaper = strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`, `<`, `\<`)
	linkEscaper     = strings.NewReplacer("(", "%28", ")", "%29", "<", "%3C", ">", "%3E", `\`, "%5C")
)

// todoLine formats a website like the rest of the catalog:
// "- [Title](url) - Description".
func todoLine(req todoRequest) (address, line string, err error) {
	address = strings.TrimSpace(req.URL)
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || strings.ContainsAny(address, " \t\r\n") {
		return "", "", errors.New("Expected url to be an http or https address")
	}
	// Page titles are arbitrary text; keep them on one line and inside the link.
	title := markdownEscaper.Replace(strings.Join(strings.Fields(req.Title), " "))
	if title == "" {
		title = markdownEscaper.Replace(address)
	}
	line = "- [" + title + "](" + linkEscaper.Replace(address) + ")"
	if description := strings.Join(strings.Fields(req.Description), " "); description != "" {
		line += " - " + markdownEscaper.Replace(description)
	}
	return address, line, nil
}

// appendTodo adds the line to the end of the file, unless the address is
// already somewhere in it. It only reports true after reading the line back.
func appendTodo(file, address, line string) (added bool, err error) {
	todoMutex.Lock()
	defer todoMutex.Unlock()

	data, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	content := string(data)
	if containsURL(content, address) || containsURL(content, linkEscaper.Replace(address)) {
		return false, nil
	}
	text := line + "\n"
	if content != "" && !strings.HasSuffix(content, "\n") {
		text = "\n" + text
	}

	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(text)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return false, err
	}
	if err := verifyTodo(file, line); err != nil {
		return false, err
	}
	return true, nil
}

// verifyTodo reads the file again, since an editor may have replaced it while
// the line was being added.
func verifyTodo(file, line string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("Could not verify that the website was added: %w", err)
	}
	if !strings.Contains("\n"+string(data), "\n"+line+"\n") {
		return fmt.Errorf("The website is not in %s after adding it. Was the file changed at the same time?", file)
	}
	return nil
}

// containsURL ignores longer URLs that merely contain the address.
func containsURL(content, address string) bool {
	const before, after = " \t\r\n(<[\"", " \t\r\n)>]\""
	for {
		i := strings.Index(content, address)
		if i < 0 {
			return false
		}
		rest := content[i+len(address):]
		if (i == 0 || strings.IndexByte(before, content[i-1]) >= 0) && (rest == "" || strings.IndexByte(after, rest[0]) >= 0) {
			return true
		}
		// Keep the preceding character for the next check.
		content = content[i+len(address)-1:]
	}
}
