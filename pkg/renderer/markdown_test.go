package renderer

import (
	"html"
	"regexp"
	"strings"
	"testing"
)

// build runs Markdown and then Liquid, as a site build does.
func build(t *testing.T, source string) string {
	t.Helper()
	converted, err := RenderMarkdown(source)
	if err != nil {
		t.Fatalf("RenderMarkdown: %v", err)
	}
	out, err := NewLiquidRenderer(t.TempDir()).RenderString(converted, map[string]interface{}{
		"page": map[string]interface{}{"title": "hanga"},
		"x":    "EXPANDED",
	})
	if err != nil {
		t.Fatalf("RenderString: %v\n%s", err, converted)
	}
	return out
}

func assertContains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

var codeElement = regexp.MustCompile(`(?s)<code[^>]*>(.*?)</code>`)

// codeText returns what a browser shows for each code element.
func codeText(out string) []string {
	var found []string
	for _, m := range codeElement.FindAllStringSubmatch(out, -1) {
		found = append(found, html.UnescapeString(m[1]))
	}
	return found
}

func TestTable(t *testing.T) {
	out := build(t, "| Name | Use |\n| --- | --- |\n| build | compiles |\n")
	assertContains(t, out,
		"<table>", "<th>Name</th>", "<th>Use</th>", "<td>build</td>", "<td>compiles</td>")
}

func TestHeadingIDs(t *testing.T) {
	source := "## Setup\n\n## Setup\n\n## 大工\n"
	out := build(t, source)
	assertContains(t, out,
		`<h2 id="setup">Setup</h2>`, `<h2 id="setup-1">Setup</h2>`, `<h2 id="heading">大工</h2>`)
	if again := build(t, source); again != out {
		t.Errorf("second build differs:\n%s\n%s", out, again)
	}
}

func TestCodeReadsAsWritten(t *testing.T) {
	const block = "#!/bin/sh\n#comment\n##two\n{{ x }}\n{% y %}\n{% endraw %}"
	const inline = "#! #comment {{ x }} {% y %}"
	indent := func(prefix, s string) string {
		return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
	}
	fenced := "```\n" + block + "\n```"

	tests := []struct {
		name, source, want string
	}{
		{"fenced", fenced, block + "\n"},
		{"tilde fence", "~~~\n" + block + "\n~~~", block + "\n"},
		{"unclosed fence", "```\n" + block, block},
		{"indented", indent("    ", block), block},
		{"inline", "Run `" + inline + "` now.", inline},
		{"inline over lines", "Run `echo\n#comment\n{{ x }}` now.", "echo #comment {{ x }}"},
		{"inline starting on its own line", "Run `\n#comment\n` now.", "#comment"},
		{"inline in a table", "| a |\n| - |\n| `{{ x \\| upcase }}` |", "{{ x | upcase }}"},
		{"fenced in a list", "- item\n\n" + indent("  ", fenced), block + "\n"},
		{"indented in a list", "- item\n\n" + indent("      ", block), block},
		{"inline in a list", "- `" + inline + "`", inline},
		{"fenced in a quote", indent("> ", fenced), block + "\n"},
		{"indented in a quote", indent(">     ", block), block},
		{"inline in a quote", "> `" + inline + "`", inline},
		{"Windows line endings", strings.ReplaceAll(fenced, "\n", "\r\n"),
			strings.ReplaceAll(block, "\n", "\r\n") + "\r\n"},
		{"inline over Windows lines", "Run `echo\r\n#comment` now.", "echo\r #comment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := build(t, tt.source)
			got := codeText(out)
			if len(got) != 1 {
				t.Fatalf("want one code element, got %q in:\n%s", got, out)
			}
			// The last line of an unclosed or indented block may or may not end in a newline.
			if strings.TrimRight(got[0], "\r\n") != strings.TrimRight(tt.want, "\r\n") {
				t.Errorf("code = %q, want %q", got[0], tt.want)
			}
		})
	}
}

func TestFencedBlockKeepsLanguageClass(t *testing.T) {
	assertContains(t, build(t, "```sh\necho\n```\n"), `<pre><code class="language-sh">echo`)
}

func TestFenceInfoIsNotATemplate(t *testing.T) {
	assertContains(t, build(t, "```{{x}}\necho\n```\n"), `class="language-&#123;&#123;x&#125;&#125;"`)
}

func TestLiquidOutsideCodeRuns(t *testing.T) {
	out := build(t, strings.Join([]string{
		"## About {{ page.title }}",
		"Body {{ x }}.",
		"",
		"[link {{ x }}](/a)",
		"",
		"| {{ page.title \\| upcase }} | second |",
		"| --- | --- |",
		"| {% if x %}yes{% endif %} | {{ x \\| downcase }} |",
		"",
	}, "\n"))
	assertContains(t, out,
		">About hanga</h2>", "<p>Body EXPANDED.</p>", `<a href="/a">link EXPANDED</a>`,
		"<th>HANGA</th>\n<th>second</th>", "<td>yes</td>\n<td>expanded</td>")
}

func TestLiquidTagsAroundCode(t *testing.T) {
	fenced := "```\n{{ x }}\n```"
	for name, source := range map[string]string{
		"raw around fenced": "{% raw %}\n" + fenced + "\n{% endraw %}\n",
		"raw around inline": "{% raw %}`{{ x }}`{% endraw %}\n",
		"if around fenced":  "{% if x %}\n" + fenced + "\n{% endif %}\n",
	} {
		t.Run(name, func(t *testing.T) {
			out := build(t, source)
			got := codeText(out)
			if len(got) != 1 || strings.TrimSpace(got[0]) != "{{ x }}" {
				t.Errorf("code = %q in:\n%s", got, out)
			}
			if strings.Contains(out, "{%") || strings.Contains(out, "&#123;%") {
				t.Errorf("tags show in:\n%s", out)
			}
		})
	}

	out := build(t, "{% comment %}\n"+fenced+"\n{% endcomment %}\n")
	if strings.Contains(out, "<code>") {
		t.Errorf("comment did not hide the code:\n%s", out)
	}
}

func TestHeadingSpacing(t *testing.T) {
	for name, tt := range map[string]struct{ source, want string }{
		"plain":              {"#Title\n", `<h1 id="title">Title</h1>`},
		"after fenced code":  {"```\n#no\n```\n#Title\n", `<h1 id="title">Title</h1>`},
		"after indented":     {"    #no\n#Title\n", `<h1 id="title">Title</h1>`},
		"after inline code":  {"`a\n#no`\n\n##Title\n", `<h2 id="title">Title</h2>`},
		"Windows endings":    {"```\r\n#no\r\n```\r\n#Title\r\n", `<h1 id="title">Title</h1>`},
		"raw pre, as before": {"<pre>\n#Title\n</pre>\n", "<pre>\n# Title\n</pre>"},
	} {
		t.Run(name, func(t *testing.T) {
			assertContains(t, build(t, tt.source), tt.want)
		})
	}
}
