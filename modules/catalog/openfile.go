package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

var editorIDs = []string{"vscode", "zed", "sublime", "kate"}

var editorBinaries = map[string][]string{
	"vscode":  {"code", "code-insiders"},
	"zed":     {"zed"},
	"sublime": {"subl", "sublime_text"},
	"kate":    {"kate"},
}

type openFileRequest struct {
	Editor string `json:"editor"`
	Path   string `json:"path"`
	Line   *int   `json:"line"`
	Column *int   `json:"column"`
}

type openFileResponse struct {
	Editor string `json:"editor"`
	Opened string `json:"opened"`
	Line   *int   `json:"line"`
	Column *int   `json:"column"`
}

// handleOpenFile serves POST /api/files/open. It launches programs, so it must
// only be reachable from this site's own pages: see localOnly.
func handleOpenFile(w http.ResponseWriter, r *http.Request) {
	var req openFileRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body: " + err.Error()})
		return
	}
	opened, err := openFile(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, openFileResponse{req.Editor, opened, req.Line, req.Column})
}

// openFile opens a file in an editor, reusing an already open window where the
// editor supports it. It returns the resolved path.
func openFile(req openFileRequest) (string, error) {
	if !slices.Contains(editorIDs, req.Editor) {
		return "", fmt.Errorf("Expected editor to be one of: %s", strings.Join(editorIDs, ", "))
	}
	path, err := resolveFile(req.Path)
	if err != nil {
		return "", err
	}
	if req.Line != nil && *req.Line < 1 {
		return "", errors.New("Expected line to be an integer >= 1")
	}
	if req.Column != nil && req.Line == nil {
		return "", errors.New("column requires line")
	}
	if req.Column != nil && *req.Column < 1 {
		return "", errors.New("Expected column to be an integer >= 1")
	}

	for _, name := range editorBinaries[req.Editor] {
		if binary, err := exec.LookPath(name); err == nil {
			return path, startDetached(binary, editorArgs(req.Editor, path, req.Line, req.Column))
		}
	}
	return "", fmt.Errorf("Could not find the %s executable. Install it or add it to PATH.", req.Editor)
}

func resolveFile(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("Expected an absolute path or ~/…")
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("File does not exist: %s", path)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("Path is not a file: %s", path)
	}
	return path, nil
}

func editorArgs(editor, path string, line, column *int) []string {
	if editor == "kate" {
		var args []string
		if line != nil {
			args = append(args, "--line", strconv.Itoa(*line))
		}
		if column != nil {
			args = append(args, "--column", strconv.Itoa(*column))
		}
		return append(args, path)
	}

	location := path
	if line != nil {
		location += ":" + strconv.Itoa(*line)
	}
	if column != nil {
		location += ":" + strconv.Itoa(*column)
	}
	switch editor {
	case "vscode":
		return []string{"-r", "--goto", location}
	case "sublime":
		return []string{"-a", location}
	default:
		return []string{location}
	}
}

// startDetached runs a program in its own session so it outlives the server.
func startDetached(binary string, args []string) error {
	cmd := exec.Command(binary, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // Reap the process when it exits.
	return nil
}

// localOnly rejects requests made by other websites, including those that use
// DNS rebinding to appear to be same-origin.
func localOnly(next http.Handler) http.Handler {
	return loopbackHost(http.NewCrossOriginProtection().Handler(next))
}

// loopbackHost rejects requests that were not addressed to this machine, which
// is what DNS rebinding looks like.
func loopbackHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if host != "localhost" && !strings.HasSuffix(host, ".localhost") && (ip == nil || !ip.IsLoopback()) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Only available from localhost"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
