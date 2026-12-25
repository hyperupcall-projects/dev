package main

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The enabled extensions mirror Hugo's Goldmark defaults, which the catalog was
// originally written against.
var markdown = goldmark.New(
	goldmark.WithExtensions(
		extension.Table,
		extension.Strikethrough,
		extension.TaskList,
		extension.DefinitionList,
		extension.Footnote,
		extension.Typographer,
		extension.NewLinkify(extension.WithLinkifyAllowedProtocols([]string{"http:", "https:"})),
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID(), parser.WithAttribute()),
	goldmark.WithRendererOptions(
		ghtml.WithUnsafe(), // The Markdown is the user's own and may contain HTML.
		renderer.WithNodeRenderers(util.Prioritized(headingRenderer{}, 100)),
	),
)

// renderMarkdown returns the HTML of a document and its table of contents.
func renderMarkdown(source []byte) (content, toc string, err error) {
	ctx := parser.NewContext(parser.WithIDs(&headingIDs{used: map[string]bool{}}))
	doc := markdown.Parser().Parse(text.NewReader(source), parser.WithContext(ctx))

	var buf bytes.Buffer
	if err := markdown.Renderer().Render(&buf, source, doc); err != nil {
		return "", "", err
	}
	toc, err = renderTOC(doc, source)
	return buf.String(), toc, err
}

// headingRenderer adds a "#" anchor link to every heading.
type headingRenderer struct{}

func (headingRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindHeading, func(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		level, id := node.(*ast.Heading).Level, html.EscapeString(headingID(node))
		if entering {
			fmt.Fprintf(w, `<h%d id="%s">`, level, id)
		} else {
			fmt.Fprintf(w, `<a class="anchor" href="#%s" aria-label="Link"></a></h%d>`+"\n", id, level)
		}
		return ast.WalkContinue, nil
	})
}

func headingID(node ast.Node) string {
	id, _ := node.AttributeString("id")
	b, _ := id.([]byte)
	return string(b)
}

var inlineLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// headingIDs generates GitHub-style heading IDs.
type headingIDs struct{ used map[string]bool }

func (h *headingIDs) Generate(value []byte, _ ast.NodeKind) []byte {
	// The value is raw Markdown. Only the visible text belongs in the ID.
	visible := inlineLink.ReplaceAllString(string(value), "$1")
	visible = htmlTag.ReplaceAllString(visible, "")
	base := strings.Map(func(r rune) rune {
		switch {
		case r == '-' || r == ' ':
			return '-'
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return -1
	}, strings.TrimSpace(visible))
	if base == "" {
		base = "heading"
	}
	id := base
	for i := 1; h.used[id]; i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	h.used[id] = true
	return []byte(id)
}

func (h *headingIDs) Put(value []byte) { h.used[string(value)] = true }

// renderTOC renders the level 2 and 3 headings as nested lists.
func renderTOC(doc ast.Node, source []byte) (string, error) {
	var b strings.Builder
	depth := 1 // Level of the innermost open list; 1 means none.
	b.WriteString(`<nav id="TableOfContents">`)
	for node := doc.FirstChild(); node != nil; node = node.NextSibling() {
		heading, ok := node.(*ast.Heading)
		if !ok || heading.Level > 3 {
			continue
		}
		if heading.Level == 1 { // Start a new list for every top-level heading.
			for ; depth > 1; depth-- {
				b.WriteString("</li></ul>")
			}
			continue
		}
		if depth >= heading.Level {
			b.WriteString("</li>")
		}
		for ; depth > heading.Level; depth-- {
			b.WriteString("</ul></li>")
		}
		for ; depth < heading.Level; depth++ {
			b.WriteString("<ul>")
			if depth+1 < heading.Level {
				b.WriteString("<li>")
			}
		}
		title, err := renderInline(heading, source)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, `<li><a href="#%s">%s</a>`, html.EscapeString(headingID(heading)), title)
	}
	for ; depth > 1; depth-- {
		b.WriteString("</li></ul>")
	}
	b.WriteString("</nav>")
	return b.String(), nil
}

var linkTag = regexp.MustCompile(`</?a\b[^>]*>`)

// renderInline renders a heading's children without links, so that the result
// can itself be placed in a link.
func renderInline(node ast.Node, source []byte) (string, error) {
	var buf bytes.Buffer
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		if err := markdown.Renderer().Render(&buf, source, child); err != nil {
			return "", err
		}
	}
	return linkTag.ReplaceAllString(buf.String(), ""), nil
}

var (
	blockBreaks = strings.NewReplacer("\n", " ", "</p>", "\n", "<br>", "\n", "<br />", "\n")
	htmlTag     = regexp.MustCompile(`(?s)<!--.*?-->|<[^>]*>`)
)

// plainText strips the tags from rendered HTML. Paragraphs end in a newline;
// other runs of whitespace are collapsed.
func plainText(content string) string {
	stripped := htmlTag.ReplaceAllString(blockBreaks.Replace(content), "")
	var b strings.Builder
	wasSpace := true
	for _, r := range html.UnescapeString(stripped) {
		isSpace := unicode.IsSpace(r)
		if !isSpace || !wasSpace {
			b.WriteRune(r)
		}
		wasSpace = isSpace
	}
	return b.String()
}

// summarize returns the leading paragraphs that hold at least 70 words, or
// everything if there are not that many.
func summarize(content string) string {
	const minWords = 70
	words, end := 0, 0
	for {
		i := strings.Index(content[end:], "</p>")
		if i < 0 {
			return content
		}
		for _, word := range strings.Fields(content[end : end+i]) {
			if !strings.HasPrefix(word, "<") {
				words++
			}
		}
		end += i + len("</p>")
		if words >= minWords {
			return content[:end]
		}
	}
}
