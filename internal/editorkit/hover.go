package editorkit

import (
	"strings"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/expr"
)

// hoverKit is what the VS Code extension needs for its hovers: the grammar's item patterns as JavaScript sources and
// a text for each part the grammar marks. A hover explains a highlight; it is never a check.
type hoverKit struct {
	Range    string            `json:"range"`
	Loose    string            `json:"loose"`
	Item     string            `json:"item"`
	Time     string            `json:"time"`
	Texts    map[string]string `json:"texts"`
	Docs     string            `json:"docs"`
	Midnight string            `json:"midnight"`
}

// jsPattern turns an Oniguruma pattern of the grammar into a JavaScript one: JavaScript has no \G (a hover matches
// a single line, where it means the line's start) and writes code points as \u.
func jsPattern(p string) string {
	return strings.NewReplacer(`(?:^|\G)`, `^`, `\x{00A0}`, ` `).Replace(p)
}

func hovers(cfg *config.Config) hoverKit {
	ids := make([]string, len(cfg.States))
	for i, s := range cfg.States {
		ids[i] = s.ID
	}

	states := strings.Join(ids, ", ")

	return hoverKit{
		Range: jsPattern(rangeItem),
		Loose: jsPattern(looseRangeItem),
		Item:  jsPattern(badItem),
		Time:  "^" + jsPattern(goodTime) + "$",
		Texts: map[string]string{
			"missing-backticks": "Times are code spans: write `` `{text}` ``.",
			"separator":         "Only `to` goes between the two times, with a space on each side: `` `6:15` to `21:45` ``.",
			"missing-space":     "Put a space between the end time and the weekdays.",
			"time":              "A time is `H:MM` or `HH:MM`, hours 0 to 23: `` `6:15` ``, `` `21:45` ``.",
			"24:00":             "There is no 24:00. A range that runs until midnight ends at `` `00:00` ``.",
			"range-item":        "A STATE block holds only ranges: `` `6:15` to `21:45` MON-FRI ``.",
			"unknown-state":     "Not a state of this catalog's config. The states are: " + states + ".",
			"footer":            "Highlighting only: `canned-schedules` checks the schedule.",
		},
		Docs:     strings.TrimSuffix(expr.MinuteGapDocs, "#midnight"),
		Midnight: expr.MinuteGapDocs,
	}
}
