package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// stylesheets are served concatenated, in this order, as /book.css.
var stylesheets = []string{
	"normalize", "variables", "utils", "book", "markdown", "shortcodes", "print", "themes", "custom",
}

// Server serves the current snapshot of the site.
type Server struct {
	assets        fs.FS // Holds static/ and templates/
	reloadAssets  bool  // Parse the templates again for every request
	baseURL       string
	settings      *SettingsStore
	templateCache *template.Template

	mu      sync.Mutex
	site    *Site
	changed chan struct{} // Closed when site is replaced
}

func newServer(assets fs.FS, reloadAssets bool, baseURL string, site *Site, settings *SettingsStore) (*Server, error) {
	templates, err := parseTemplates(assets)
	if err != nil {
		return nil, err
	}
	s := &Server{
		assets:        assets,
		reloadAssets:  reloadAssets,
		baseURL:       baseURL,
		settings:      settings,
		templateCache: templates,
		changed:       make(chan struct{}),
	}
	s.setSite(site)
	return s, nil
}

func parseTemplates(assets fs.FS) (*template.Template, error) {
	return template.ParseFS(assets, "templates/*.html")
}

// setSite replaces the site and tells open pages to reload.
func (s *Server) setSite(site *Site) {
	site.Version = fmt.Sprint(time.Now().UnixNano())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.site = site
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Server) current() (*Site, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.site, s.changed
}

func (s *Server) handler() (http.Handler, error) {
	static, err := fs.Sub(s.assets, "static")
	if err != nil {
		return nil, err
	}
	files := http.FileServerFS(static)

	mux := http.NewServeMux()
	mux.Handle("POST /api/files/open", localOnly(http.HandlerFunc(handleOpenFile)))
	mux.Handle("GET /api/todo", s.withToken(handleGetTodo))
	mux.Handle("POST /api/todo", s.withToken(handleAddTodo))
	mux.Handle("GET /settings/", localOnly(http.HandlerFunc(s.handleSettings)))
	mux.Handle("POST /settings/", localOnly(http.HandlerFunc(s.handleSaveSettings)))
	mux.Handle("POST /settings/token", localOnly(http.HandlerFunc(s.handleNewToken)))
	mux.HandleFunc("GET /events", s.handleEvents)
	mux.HandleFunc("GET /search-data.json", s.handleSearchData)
	mux.HandleFunc("GET /book.css", s.handleStylesheet)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if info, err := fs.Stat(static, strings.TrimPrefix(r.URL.Path, "/")); err == nil && !info.IsDir() {
			files.ServeHTTP(w, r)
			return
		}
		s.handlePage(w, r)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}), nil
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	site, _ := s.current()
	path := r.URL.Path
	if page := site.ByPath[path]; page != nil {
		s.render(w, http.StatusOK, "page.html", map[string]any{
			"Site": site, "Page": page, "BaseURL": s.baseURL,
		})
		return
	}
	if parent, ok := strings.CutSuffix(path, "index.xml"); ok {
		if page := site.ByPath[parent]; page != nil && page.Kind != "page" {
			s.serveFeed(w, site, page)
			return
		}
	}
	if page := site.ByPath[path+"/"]; page != nil {
		http.Redirect(w, r, page.URL, http.StatusFound)
		return
	}
	s.render(w, http.StatusNotFound, "404.html", nil)
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	templates := s.templateCache
	if s.reloadAssets {
		var err error
		if templates, err = parseTemplates(s.assets); err != nil {
			serverError(w, err)
			return
		}
	}
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func serverError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func (s *Server) handleStylesheet(w http.ResponseWriter, r *http.Request) {
	var css bytes.Buffer
	for _, name := range stylesheets {
		data, err := fs.ReadFile(s.assets, "static/styles/"+name+".css")
		if err != nil {
			serverError(w, err)
			return
		}
		css.Write(data)
		css.WriteByte('\n')
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Write(css.Bytes())
}

// handleSearchData serves the documents that search.js indexes.
func (s *Server) handleSearchData(w http.ResponseWriter, r *http.Request) {
	type document struct {
		ID      int    `json:"id"`
		Href    string `json:"href"`
		Title   string `json:"title"`
		Section string `json:"section"`
		Content string `json:"content"`
	}
	site, _ := s.current()
	documents := []document{}
	for _, page := range append(site.Sections[:len(site.Sections):len(site.Sections)], site.AllPages()...) {
		if page.Content != "" {
			documents = append(documents, document{len(documents), page.URL, page.Title, page.Parent.Title, page.Plain})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(documents)
}

// handleEvents sends the site version on connection and whenever it changes.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for {
		site, changed := s.current()
		fmt.Fprintf(w, "data: %s\n\n", site.Version)
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
	}
}

type rss struct {
	XMLName     xml.Name  `xml:"rss"`
	Version     string    `xml:"version,attr"`
	Title       string    `xml:"channel>title"`
	Link        string    `xml:"channel>link"`
	Description string    `xml:"channel>description"`
	Language    string    `xml:"channel>language"`
	Items       []rssItem `xml:"channel>item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	Description string `xml:"description"`
}

func (s *Server) serveFeed(w http.ResponseWriter, site *Site, page *Page) {
	feed := rss{
		Version:     "2.0",
		Title:       page.Title + " on Catalog",
		Link:        s.baseURL + page.URL,
		Description: "Recent content in " + page.Title + " on Catalog",
		Language:    "en",
	}
	pages := page.Pages
	if page.Kind == "home" {
		feed.Title, feed.Description = "Catalog", "Recent content on Catalog"
		pages = site.AllPages()
	}
	for _, p := range pages {
		link := s.baseURL + p.URL
		feed.Items = append(feed.Items, rssItem{p.Title, link, link, p.Summary})
	}
	data, err := xml.MarshalIndent(feed, "", "\t")
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Write([]byte(xml.Header))
	w.Write(data)
}
