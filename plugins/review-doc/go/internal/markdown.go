package app

import (
	"regexp"
	"strings"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	ghtml "github.com/yuin/goldmark/renderer/html"
)

// One parser for the process, guarded, as python-markdown's reused instance was.
var (
	mdOnce   sync.Once
	mdEngine goldmark.Markdown
	mdLock   sync.Mutex
)

func mdParser() goldmark.Markdown {
	mdOnce.Do(func() {
		mdEngine = goldmark.New(
			goldmark.WithExtensions(extension.Table),
			// Raw HTML and inline SVG pass through: that is how a screen carries
			// a diagram rather than describing one.
			goldmark.WithRendererOptions(ghtml.WithUnsafe()),
		)
	})
	return mdEngine
}

// Md renders a Markdown block to review HTML.
func Md(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	var out strings.Builder
	mdLock.Lock()
	err := mdParser().Convert([]byte(text), &out)
	mdLock.Unlock()
	if err != nil {
		return ""
	}
	return markBlankHeads(mermaidBlocks(out.String()))
}

// A ```mermaid fence becomes a live diagram in the review page. The block is
// emitted as <pre class="mermaid"> holding the escaped source: mermaid.js reads
// that text and swaps in the SVG, and when the script is unavailable (a file://
// page, or a syntax error) the source is exactly what stays on screen. The
// block never carries data-edit-id — maskPre lifts it out before editables are
// stamped — so a diagram is not editable prose, matching the code block it
// replaces.
var reMermaidPre = regexp.MustCompile(`(?s)<pre><code class="language-mermaid">(.*?)</code></pre>`)

func mermaidBlocks(html string) string {
	return reMermaidPre.ReplaceAllString(html, `<pre class="mermaid">$1</pre>`)
}
