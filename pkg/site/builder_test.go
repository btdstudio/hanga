package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/btdstudio/hanga/pkg/config"
)

func TestBuildMarkdownAndHTMLPages(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Config{
		Source:      filepath.Join(dir, "source"),
		Destination: filepath.Join(dir, "public"),
		Paginate:    10,
	}

	write := func(name, data string) {
		t.Helper()
		path := filepath.Join(cfg.Source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("_layouts/page.html", "<main>{{ content }}</main>\n")
	write("guide.md", "---\ntitle: Guide\n---\n"+
		"| a | b |\n| - | - |\n| 1 | 2 |\n\n"+
		"## Setup\n\n## Setup\n\n"+
		"```sh\n#!/bin/sh\n#comment\necho {{ x }} {% y %}\n```\n")
	write("raw.html", "---\nlayout: nil\n---\n"+
		"<pre><code>{{ page.url }} {% if true %}yes{% endif %}</code></pre>\n")

	if err := Build(cfg); err != nil {
		t.Fatalf("Build: %v", err)
	}

	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(cfg.Destination, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	guide := read("guide.html")
	for _, want := range []string{
		"<main><table>", "<td>1</td>", "<td>2</td>",
		`<h2 id="setup">Setup</h2>`, `<h2 id="setup-1">Setup</h2>`,
		"<pre><code class=\"language-sh\">#!/bin/sh\n#comment\n" +
			"echo &#123;&#123; x &#125;&#125; &#123;% y %&#125;\n</code></pre>",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("guide.html is missing %q:\n%s", want, guide)
		}
	}

	// Liquid in an HTML page still runs inside <pre>.
	want := "<pre><code>/raw.html yes</code></pre>\n"
	if got := read("raw.html"); got != want {
		t.Errorf("raw.html = %q, want %q", got, want)
	}
}
