package editorkit

import (
	"strconv"
	"strings"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/document"
)

// MarkerJS is the JavaScript source (flag i) of a directive line: group 1 the kind, group 2 the title to the end of
// the line. The VS Code extension and the playground's editor paint their bars from it, so both find blocks exactly
// as the grammars do.
func MarkerJS() string {
	kinds := []string{string(document.KindMeta), string(document.KindBase), string(document.KindState)}

	return `^ {0,3}>[ \t ]*\[!(?:` + alternation(document.Namespaces) + `)-(` + alternation(kinds) +
		`)\][ \t ]*(.*)$`
}

// PageCSS colours the playground editor's bars (classes cs-bar state-N) from the config's state styles, the light
// colour by default and the dark one for the page's dark theme and for "system" on a dark OS, like the page's other
// state colours.
func PageCSS(cfg *config.Config) string {
	var b strings.Builder

	b.WriteString("/* canned-schedules: the editor's state bars, generated from the config's state styles. */\n")

	for i := range cfg.States {
		c := cfg.Style(i).Color
		sel := ".cm-editor .cs-bar.state-" + strconv.Itoa(i)
		b.WriteString(sel + " { background-color: " + c.Light + "; }\n")
		b.WriteString(`:root[data-theme="dark"] ` + sel + " { background-color: " + c.Dark + "; }\n")
		b.WriteString(`@media (prefers-color-scheme: dark) { :root[data-theme="system"] ` + sel +
			" { background-color: " + c.Dark + "; } }\n")
	}

	return b.String()
}
