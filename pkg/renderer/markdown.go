package renderer

import (
	"bufio"
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// markdownEngine is a pre-configured goldmark converter
var markdownEngine = goldmark.New(
	goldmark.WithExtensions(extension.Table),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(
		html.WithUnsafe(), // Enable raw HTML rendering (essential for Octopress posts)
		renderer.WithNodeRenderers(util.Prioritized(literalCode{}, 100)),
	),
)

// literalCode renders code as goldmark does, but with braces as HTML entities.
// Liquid runs after Markdown and must not see template syntax in code.
type literalCode struct{}

func (literalCode) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	html.NewRenderer().RegisterFuncs(codeOnly{reg})
}

// codeOnly registers goldmark's functions for code, wrapped, and drops the rest.
type codeOnly struct {
	reg renderer.NodeRendererFuncRegisterer
}

func (c codeOnly) Register(kind ast.NodeKind, render renderer.NodeRendererFunc) {
	switch kind {
	case ast.KindCodeBlock, ast.KindFencedCodeBlock, ast.KindCodeSpan:
		c.reg.Register(kind, escapeBraces(render))
	}
}

var braceEntities = strings.NewReplacer("{", "&#123;", "}", "&#125;")

// escapeBraces replaces the braces in everything render writes.
func escapeBraces(render renderer.NodeRendererFunc) renderer.NodeRendererFunc {
	return func(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		var out strings.Builder
		buf := bufio.NewWriter(&out)
		status, err := render(buf, source, n, entering)
		if err != nil {
			return status, err
		}
		if err := buf.Flush(); err != nil {
			return ast.WalkStop, err
		}
		_, err = braceEntities.WriteString(w, out.String())
		return status, err
	}
}

// Matches lines starting with hashes without a following space (e.g. ##Why? -> ## Why?)
var headingSpaceRegex = regexp.MustCompile(`(?m)^(#+)([^#\s].*)$`)

// spaceHeadings adds the missing space, except in code.
func spaceHeadings(source []byte) []byte {
	matches := headingSpaceRegex.FindAllSubmatchIndex(source, -1)
	if matches == nil {
		return source // no need to parse
	}
	code := codeSegments(source)
	var out bytes.Buffer
	last := 0
	for _, m := range matches {
		lineStart, hashesEnd := m[0], m[3]
		if slices.ContainsFunc(code, func(s text.Segment) bool {
			return s.Start <= lineStart && lineStart < s.Stop
		}) {
			continue
		}
		out.Write(source[last:hashesEnd])
		out.WriteByte(' ')
		last = hashesEnd
	}
	out.Write(source[last:])
	return out.Bytes()
}

// codeSegments returns the parts of source that Markdown reads as code.
func codeSegments(source []byte) []text.Segment {
	var found []text.Segment
	doc := markdownEngine.Parser().Parse(text.NewReader(source))
	// The walker never fails, so neither does Walk.
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindCodeBlock, ast.KindFencedCodeBlock:
			found = append(found, n.Lines().Sliced(0, n.Lines().Len())...)
		case ast.KindCodeSpan:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					found = append(found, t.Segment)
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return found
}

// RenderMarkdown converts Markdown content to HTML
func RenderMarkdown(content string) (string, error) {
	// Normalize space-less headers for compatibility with legacy Markdown engines
	source := spaceHeadings([]byte(content))

	var buf bytes.Buffer
	if err := markdownEngine.Convert(source, &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}
