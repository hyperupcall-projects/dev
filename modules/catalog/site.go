package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Page is the home page, a section (top-level directory), or a Markdown file.
type Page struct {
	Kind        string // "home", "section", or "page"
	Name        string // File name without its extension
	File        string // Absolute path of the Markdown file
	URL         string // Escaped absolute URL path, with a trailing slash
	Title       string
	Weight      int
	Content     template.HTML
	TOC         template.HTML
	Summary     string // Leading part of Content
	Description string // Summary as plain text
	Plain       string // Content as plain text

	Parent     *Page
	Pages      []*Page // Children, for the home page and sections
	Prev, Next *Page
}

// IndexSection is one block of links on the home page.
type IndexSection struct {
	Root  bool
	Title string
	Pages []*Page
}

// Site is an immutable snapshot of the catalog.
type Site struct {
	Version  string // Differs between snapshots; used for live reload
	Home     *Page
	Sections []*Page
	Other    *Page // The top-level "~Other.md", if it exists
	Index    []IndexSection
	ByPath   map[string]*Page // Keyed by unescaped URL path
}

// loadSite reads every top-level directory of contentDir as a section.
// Top-level files other than "~Other.md" are not part of the site.
func loadSite(contentDir string, order []string) (*Site, error) {
	entries, err := os.ReadDir(contentDir)
	if err != nil {
		return nil, err
	}

	site := &Site{
		Home:   &Page{Kind: "home", Title: "Catalog", URL: "/"},
		ByPath: map[string]*Page{},
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		section, err := loadSection(contentDir, entry.Name())
		if err != nil {
			return nil, err
		}
		if section != nil {
			section.Parent = site.Home
			site.Sections = append(site.Sections, section)
		}
	}
	if len(site.Sections) == 0 {
		return nil, fmt.Errorf("no directories with Markdown files in %s", contentDir)
	}
	slices.SortFunc(site.Sections, comparePages)

	other, err := loadPage(filepath.Join(contentDir, "~Other.md"), "page", "/other/")
	if err == nil {
		other.Parent = site.Home
		site.Other = other
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	site.link()
	site.Index = buildIndex(site, order)
	return site, nil
}

// loadSection returns nil if the directory has no Markdown files.
func loadSection(contentDir, name string) (*Page, error) {
	dir := filepath.Join(contentDir, name)
	files, err := filepath.Glob(filepath.Join(escapeGlob(dir), "*.md"))
	if err != nil || len(files) == 0 {
		return nil, err
	}

	path := "/" + slug(name) + "/"
	section := &Page{Kind: "section", Name: name, Title: name, URL: (&url.URL{Path: path}).EscapedPath(), File: dir}
	var pages []*Page
	for _, file := range files {
		base := strings.TrimSuffix(filepath.Base(file), ".md")
		if strings.HasPrefix(base, ".") {
			continue // Hidden files, including editors' temporary files
		}
		if base == "_index" {
			index, err := loadPage(file, "section", path)
			if err != nil {
				return nil, err
			}
			if index.Title == base {
				index.Title = name
			}
			index.Name = name
			section = index
			continue
		}
		page, err := loadPage(file, "page", path+slug(base)+"/")
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	slices.SortFunc(pages, comparePages)
	for _, page := range pages {
		page.Parent = section
	}
	section.Pages = pages
	return section, nil
}

func loadPage(file, kind, path string) (*Page, error) {
	source, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}

	meta, body, err := parseFrontMatter(source)
	if err != nil {
		// Do not take the whole site down for a typo in one file.
		log.Printf("%s: invalid front matter: %v", file, err)
	}
	content, toc, err := renderMarkdown(body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}

	page := &Page{
		Kind:    kind,
		Name:    strings.TrimSuffix(filepath.Base(file), ".md"),
		File:    file,
		URL:     (&url.URL{Path: path}).EscapedPath(),
		Weight:  meta.Weight,
		Content: template.HTML(content),
		TOC:     template.HTML(toc),
		Summary: summarize(content),
		Plain:   plainText(content),
	}
	page.Title = pageTitle(meta, body, page.Name)
	page.Description = plainText(page.Summary)
	return page, nil
}

type frontMatter struct {
	Title     string `yaml:"title"`
	LinkTitle string `yaml:"linkTitle"`
	Weight    int    `yaml:"weight"`
}

var frontMatterBlock = regexp.MustCompile(`(?s)\A---[ \t]*\n(.*?\n)??---[ \t]*(?:\n|\z)`)

// parseFrontMatter always returns a usable body, even when err is not nil.
func parseFrontMatter(source []byte) (meta frontMatter, body []byte, err error) {
	source = bytes.TrimPrefix(source, []byte("\uFEFF"))
	source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
	match := frontMatterBlock.FindSubmatch(source)
	if match == nil {
		return meta, source, nil
	}
	err = yaml.Unmarshal(match[1], &meta)
	return meta, source[len(match[0]):], err
}

var (
	firstHeading = regexp.MustCompile(`(?m)^#\s+(.+)$`)
	htmlComment  = regexp.MustCompile(`<!--.*?-->`)
)

// pageTitle prefers explicit front matter, then the first heading, then the
// file name.
func pageTitle(meta frontMatter, body []byte, name string) string {
	title := cmp.Or(meta.LinkTitle, meta.Title)
	if title == "" {
		title = name
		if match := firstHeading.FindSubmatch(body); match != nil {
			title = string(match[1])
		}
	}
	return strings.TrimSpace(htmlComment.ReplaceAllString(title, ""))
}

// link fills in ByPath and the previous and next pages.
func (s *Site) link() {
	s.ByPath[s.Home.URL] = s.Home
	var previous *Page
	visit := func(page *Page) {
		path, _ := url.PathUnescape(page.URL)
		if existing := s.ByPath[path]; existing != nil {
			log.Printf("%s: has the same URL as %s", page.File, existing.File)
		}
		s.ByPath[path] = page
		if page.Content == "" {
			return
		}
		if previous != nil {
			previous.Next, page.Prev = page, previous
		}
		previous = page
	}
	for _, section := range s.Sections {
		visit(section)
		for _, page := range section.Pages {
			visit(page)
		}
	}
	s.Home.Pages = slices.Clone(s.Sections)
	if s.Other != nil {
		visit(s.Other)
		s.Home.Pages = append(s.Home.Pages, s.Other)
	}
}

// AllPages returns every non-section page, sorted by title.
func (s *Site) AllPages() []*Page {
	var pages []*Page
	for _, page := range s.ByPath {
		if page.Kind == "page" {
			pages = append(pages, page)
		}
	}
	slices.SortFunc(pages, comparePages)
	return pages
}

func buildIndex(site *Site, order []string) []IndexSection {
	var index []IndexSection
	for _, name := range order {
		if name == "Root" {
			if site.Other != nil {
				index = append(index, IndexSection{Root: true, Title: "Root Files", Pages: []*Page{site.Other}})
			}
			continue
		}
		for _, section := range site.Sections {
			if section.Name == name {
				index = append(index, IndexSection{Title: section.Title, Pages: section.Pages})
			}
		}
	}
	return index
}

// comparePages orders by weight (unweighted pages last), then title.
func comparePages(a, b *Page) int {
	if (a.Weight == 0) != (b.Weight == 0) {
		if a.Weight == 0 {
			return 1
		}
		return -1
	}
	return cmp.Or(
		cmp.Compare(a.Weight, b.Weight),
		cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)),
		cmp.Compare(a.File, b.File),
	)
}

// slug converts a file name to a URL path segment: "Music & Audio" becomes
// "music--audio".
func slug(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return '-'
		case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsMark(r), strings.ContainsRune("._#+~-@", r):
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

func escapeGlob(path string) string {
	return regexp.MustCompile(`[*?\[\\]`).ReplaceAllString(path, `\$0`)
}
