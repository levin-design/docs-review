package app

import (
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
	return markBlankHeads(out.String())
}
