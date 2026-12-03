package highlight

import (
	"strings"
	"testing"
)

func TestHighlightXSSAndGoTokens(t *testing.T) {
	lines := []string{
		`package main`,
		`// <script>alert(1)</script>`,
		`func greet(name string) int {`,
		`    return len("hi") + 42`,
		`}`,
	}

	got := HighlightLines("main.go", lines)
	if len(got) != len(lines) {
		t.Fatalf("expected %d lines, got %d", len(lines), len(got))
	}
	if !strings.Contains(got[0], `<span class="tok-kw">package</span>`) {
		t.Fatalf("expected package keyword span, got %q", got[0])
	}
	if strings.Contains(got[1], "<script>") {
		t.Fatalf("XSS vulnerability: raw <script> tag found in %q", got[1])
	}
	if !strings.Contains(got[1], "&lt;script&gt;") {
		t.Fatalf("expected escaped script tag in comment, got %q", got[1])
	}
	if !strings.Contains(got[2], `<span class="tok-fn">greet</span>`) {
		t.Fatalf("expected function token for greet, got %q", got[2])
	}
	if !strings.Contains(got[3], `<span class="tok-str">&#34;hi&#34;</span>`) {
		t.Fatalf("expected string token, got %q", got[3])
	}
	if !strings.Contains(got[3], `<span class="tok-num">42</span>`) {
		t.Fatalf("expected number token, got %q", got[3])
	}
}

func TestHighlightJSONAndMarkdown(t *testing.T) {
	jsonOut := HighlightLine("config.json", `  "port": 8080,`)
	if !strings.Contains(jsonOut, `class="tok-attr"`) || !strings.Contains(jsonOut, `class="tok-num"`) {
		t.Fatalf("unexpected JSON highlight: %s", jsonOut)
	}

	mdOut := HighlightLine("README.md", `# Hello World`)
	if !strings.Contains(mdOut, `class="tok-kw"`) {
		t.Fatalf("unexpected Markdown highlight: %s", mdOut)
	}
}
