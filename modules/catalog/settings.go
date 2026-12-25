package main

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Settings are edited on the /settings/ page.
type Settings struct {
	TodoFile string `json:"todoFile"` // Empty for the default
	Token    string `json:"token"`    // Authenticates the browser extension
}

// SettingsStore keeps the settings in a file. The file is read every time, as
// several servers (bake dev and the service) may share it.
type SettingsStore struct {
	file            string
	defaultTodoFile string
	mu              sync.Mutex
}

// Load returns the settings with defaults filled in, creating the token on
// first use.
func (s *SettingsStore) Load() (Settings, error) {
	return s.Update(func(*Settings) {})
}

// Update applies a change and saves it.
func (s *SettingsStore) Update(change func(*Settings)) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var settings Settings
	data, err := os.ReadFile(s.file)
	if err == nil {
		err = json.Unmarshal(data, &settings)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("%s: %w", s.file, err)
	}

	before := settings
	change(&settings)
	if settings.Token == "" {
		settings.Token = rand.Text()
	}
	if settings != before {
		if err := s.save(settings); err != nil {
			return Settings{}, err
		}
	}
	settings.TodoFile = cmp.Or(settings.TodoFile, s.defaultTodoFile)
	return settings, nil
}

func (s *SettingsStore) save(settings Settings) error {
	data, err := json.MarshalIndent(settings, "", "\t")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o700); err != nil {
		return err
	}
	temporary := s.file + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.file)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.settings.Load()
	if err != nil {
		serverError(w, err)
		return
	}
	s.renderSettings(w, http.StatusOK, settings, "")
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	todoFile := strings.TrimSpace(r.FormValue("todoFile"))
	if todoFile != "" {
		resolved, err := resolveFile(todoFile)
		if err != nil {
			settings, loadErr := s.settings.Load()
			if loadErr != nil {
				serverError(w, loadErr)
				return
			}
			settings.TodoFile = todoFile
			s.renderSettings(w, http.StatusBadRequest, settings, err.Error())
			return
		}
		todoFile = resolved
	}
	s.updateSettings(w, r, func(settings *Settings) { settings.TodoFile = todoFile })
}

func (s *Server) handleNewToken(w http.ResponseWriter, r *http.Request) {
	s.updateSettings(w, r, func(settings *Settings) { settings.Token = "" })
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request, change func(*Settings)) {
	if _, err := s.settings.Update(change); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, "/settings/?saved", http.StatusSeeOther)
}

func (s *Server) renderSettings(w http.ResponseWriter, status int, settings Settings, problem string) {
	w.Header().Set("X-Frame-Options", "DENY") // The page shows a secret.
	s.render(w, status, "settings.html", map[string]any{
		"Settings": settings, "DefaultTodoFile": s.settings.defaultTodoFile, "BaseURL": s.baseURL, "Error": problem,
	})
}
