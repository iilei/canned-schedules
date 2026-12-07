package editorkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/document"
	"github.com/iilei/canned-schedules/internal/expr"
)

// Scope names: standard TextMate scope families where one fits. The suffix marks every scope as this grammar's.
const (
	suffix = ".canned-schedule"

	includeTime    = "#time"
	includeWeekday = "#weekday"

	scopeMarkerBegin = "punctuation.definition.admonition.begin" + suffix
	scopeMarkerEnd   = "punctuation.definition.admonition.end" + suffix
	scopeNamespace   = "entity.name.namespace.schedule" + suffix
	scopeSeparator   = "punctuation.separator.namespace" + suffix
	scopeKind        = "entity.name.type.directive" + suffix
	scopeSummary     = "string.unquoted.summary" + suffix
	scopeState       = "constant.language.state"
	scopeUnknown     = "invalid.illegal.unknown-state" + suffix
	scopeAttribute   = "variable.other.attribute" + suffix
	scopeKeyValue    = "punctuation.separator.key-value" + suffix
	scopeRange       = "meta.time-range" + suffix
	scopeTime        = "constant.other.time" + suffix
	scopeBadTime     = "invalid.illegal.time" + suffix
	scopeNoTicks     = "invalid.illegal.missing-backticks" + suffix
	scopeBadSep      = "invalid.illegal.separator" + suffix
	scopeBadItem     = "invalid.illegal.range-item" + suffix
	scopeTo          = "keyword.operator.range" + suffix
	scopeWeekday     = "constant.other.weekday" + suffix
	scopeDaySep      = "punctuation.separator.weekday" + suffix
	scopeQuote       = "punctuation.definition.quote.begin.markdown"
	scopeList        = "punctuation.definition.list.begin.markdown"
	scopeCode        = "markup.inline.raw.string.markdown"
	scopeCodeQuote   = "punctuation.definition.raw.markdown"
	markdownScope    = "text.html.markdown"
	fullScope        = markdownScope + suffix
	injectionScope   = "markdown" + suffix + ".injection"
	injectionExclude = "L:" + markdownScope + " -markup.fenced_code -markup.raw -comment"
)

// Regex pieces in Oniguruma syntax (TextMate). Whitespace is document.IsSpace: space, tab and no-break space.
const (
	ws       = `[ \t\x{00A0}]`
	quote    = `^[ ]{0,3}(>)`
	clock    = `[0-9]{1,2}:[0-9]{2}`
	goodTime = `(?<![0-9])(?:[01]?[0-9]|2[0-3]):[0-5][0-9](?![0-9])`
	itemLead = `(?:^|\G)` + ws + `*([-*+])` + ws + `+`
	// rangeTok is a time as written in a broken item: a code span, or a bare token starting with a digit.
	rangeTok = "(`[^`]*`|[0-9][^`\\s]*)"
)

// The range items of a STATE block, shared by the grammar and the VS Code extension's hovers (hover.go), so the hovers
// explain exactly what the grammar marks. Groups: rangeItem 1 dash, 2 and 4 backticks, 3 start, 5 to, 6 and 8
// backticks, 7 end, 9 weekdays; looseRangeItem 1 dash, 2 start, 3 to, 4 another separator, 5 end, 6 weekdays,
// 7 weekdays without a space before them; badItem 1 dash, 2 the item.
var (
	rangeItem = itemLead + "(`)" + ws + `*(` + clock + `)` + ws + "*(`)" + ws + `+(to)` + ws + "+(`)" + ws + `*(` +
		clock + `)` + ws + "*(`)" + `(` + ws + `+.*)$`
	looseRangeItem = itemLead + rangeTok + `(?:` + ws + `+(to)` + ws + `+|` + ws + `*(.*?)` + ws + `*)` + rangeTok +
		`(?:(` + ws + `.*)|(\S.*))?$`
	badItem = itemLead + `(.*\S)`
)

var (
	// metaKey is the META key rule of the META schema without its anchors.
	metaKey = regexp.MustCompile(`^\^(.*)\$$`)

	blocks = []rule{{Include: "#schedule-meta"}, {Include: "#schedule-base"}, {Include: "#schedule-state"}}
)

type rule struct {
	Comment       string          `json:"comment,omitempty"`
	Name          string          `json:"name,omitempty"`
	Match         string          `json:"match,omitempty"`
	Begin         string          `json:"begin,omitempty"`
	While         string          `json:"while,omitempty"`
	Captures      map[string]rule `json:"captures,omitempty"`
	BeginCaptures map[string]rule `json:"beginCaptures,omitempty"`
	WhileCaptures map[string]rule `json:"whileCaptures,omitempty"`
	Include       string          `json:"include,omitempty"`
	Patterns      []rule          `json:"patterns,omitempty"`
}

type grammar struct {
	Comment           string          `json:"comment"`
	Name              string          `json:"name,omitempty"`
	ScopeName         string          `json:"scopeName"`
	InjectionSelector string          `json:"injectionSelector,omitempty"`
	Repository        map[string]rule `json:"repository"`
	Patterns          []rule          `json:"patterns"`
}

// StateScope is the scope of the state at index i of the config, for themes and colour settings.
func StateScope(i int) string { return scopeState + ".state-" + strconv.Itoa(i) + suffix }

func named(n string) rule { return rule{Name: n} }

// alternation joins names for a case-insensitive group.
func alternation(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = regexp.QuoteMeta(n)
	}

	return strings.Join(q, "|")
}

// marker matches a directive line of the given kinds: quote, "[!", namespace, "-", kind, "]", title.
func marker(kinds ...document.Kind) string {
	k := make([]string, len(kinds))
	for i, kind := range kinds {
		k[i] = string(kind)
	}

	return quote + ws + `*(\[!)(?i:(` + alternation(document.Namespaces) + `))(-)(?i:(` + alternation(k) + `))(\])` +
		ws + `*(.*?)` + ws + `*$`
}

func markerCaptures(title *rule) map[string]rule {
	return map[string]rule{
		"1": named(scopeQuote), "2": named(scopeMarkerBegin), "3": named(scopeNamespace), "4": named(scopeSeparator),
		"5": named(scopeKind), "6": named(scopeMarkerEnd), "7": *title,
	}
}

func block(kind document.Kind, title *rule, patterns ...rule) rule {
	return rule{
		Name:          "meta.directive.schedule-" + strings.ToLower(string(kind)) + suffix,
		Begin:         marker(kind),
		BeginCaptures: markerCaptures(title),
		While:         quote + ws + `?`,
		WhileCaptures: map[string]rule{"1": named(scopeQuote)},
		Patterns:      patterns,
	}
}

// repository holds the rules both grammars share. The state names come from the effective config: a configured
// state gets its own scope, anything else on a BASE or STATE line is marked as unknown (a highlight, not a check).
func repository(cfg *config.Config) (map[string]rule, error) {
	key, err := metaKeyPattern()
	if err != nil {
		return nil, err
	}

	states := make([]rule, 0, len(cfg.States)+1)
	for i, s := range cfg.States {
		states = append(states, rule{
			Comment: s.ID,
			Match:   `(?<![\w-])(?i:` + regexp.QuoteMeta(s.ID) + `)(?![\w-])`,
			Name:    scopeState + suffix + " " + StateScope(i),
		})
	}

	states = append(states, rule{Match: `\S.*`, Name: scopeUnknown})

	days := alternation(expr.Weekdays)

	return map[string]rule{
		"schedule-meta": block(
			document.KindMeta,
			&rule{Name: scopeSummary},
			rule{Include: "#meta-item"},
			rule{Include: "#code-span"},
		),
		"schedule-base": block(document.KindBase, &rule{Patterns: []rule{{Include: "#state-name"}}}),
		"schedule-state": block(
			document.KindState,
			&rule{Patterns: []rule{{Include: "#state-name"}}},
			rule{Include: "#range-item"},
			rule{Include: "#loose-range-item"},
			rule{Include: "#bad-item"},
			rule{Include: "#code-span"},
			rule{Include: includeWeekday},
		),
		"state-name": {Patterns: states},
		"meta-item": {
			Match: itemLead + `(` + key + `)` + ws + `*(:)`,
			Captures: map[string]rule{
				"1": named(scopeList), "2": named(scopeAttribute), "3": named(scopeKeyValue),
			},
		},
		"range-item": {
			Name:  scopeRange,
			Match: rangeItem,
			Captures: map[string]rule{
				"1": named(scopeList), "2": named(scopeCodeQuote), "3": {Patterns: []rule{{Include: includeTime}}},
				"4": named(scopeCodeQuote), "5": named(scopeTo), "6": named(scopeCodeQuote),
				"7": {Patterns: []rule{{Include: includeTime}}}, "8": named(scopeCodeQuote),
				"9": {Patterns: []rule{{Include: includeWeekday}}},
			},
		},
		"loose-range-item": {
			Comment: "an item shaped like a range but broken: the broken part is marked",
			Name:    scopeRange,
			Match:   looseRangeItem,
			Captures: map[string]rule{
				"1": named(scopeList), "2": {Patterns: []rule{{Include: "#range-time"}}}, "3": named(scopeTo),
				"4": named(scopeBadSep), "5": {Patterns: []rule{{Include: "#range-time"}}},
				"6": {Patterns: []rule{{Include: includeWeekday}}}, "7": named(scopeBadSep),
			},
		},
		"range-time": {Patterns: []rule{
			{
				Match: "(`)([^`]*)(`)",
				Captures: map[string]rule{
					"1": named(scopeCodeQuote),
					"2": {Patterns: []rule{{Include: includeTime}}},
					"3": named(scopeCodeQuote),
				},
			},
			{Comment: "times are code spans", Match: `\S+`, Name: scopeNoTicks},
		}},
		"bad-item": {
			Comment:  "a STATE block holds ranges only",
			Match:    badItem,
			Captures: map[string]rule{"1": named(scopeList), "2": named(scopeBadItem)},
		},
		"time": {Patterns: []rule{
			{Match: goodTime, Name: scopeTime},
			{
				Comment: "there is no 24:00: a range that runs until midnight ends at 00:00",
				Match:   `\S+`,
				Name:    scopeBadTime,
			},
		}},
		"weekday": {Patterns: []rule{
			{Match: `\b(?:` + days + `)\b`, Name: scopeWeekday},
			{Match: `(?<=[A-Z])` + ws + `*[-,]` + ws + `*(?=[A-Z])`, Name: scopeDaySep},
		}},
		"code-span": {
			Name:     scopeCode,
			Match:    "(`+)(?!`)(.+?)(?<!`)(\\1)(?!`)",
			Captures: map[string]rule{"1": named(scopeCodeQuote), "3": named(scopeCodeQuote)},
		},
	}, nil
}

// metaKeyPattern builds the META key rule from the META schema: schema-version and the x-* pattern.
func metaKeyPattern() (string, error) {
	var s struct {
		Properties        map[string]json.RawMessage `json:"properties"`
		PatternProperties map[string]json.RawMessage `json:"patternProperties"`
	}

	if err := json.Unmarshal(metaSchema(), &s); err != nil {
		return "", fmt.Errorf("editor kit: meta schema: %w", err)
	}

	var parts []string

	for p := range s.PatternProperties {
		m := metaKey.FindStringSubmatch(p)
		if m == nil {
			return "", fmt.Errorf("editor kit: meta schema: unanchored key pattern %q", p)
		}

		parts = append(parts, "(?:"+m[1]+")")
	}

	for name := range s.Properties {
		parts = append(parts, regexp.QuoteMeta(name))
	}

	sortStrings(parts)

	return strings.Join(parts, "|"), nil
}

// textMate returns the grammars: the injection into Markdown (VS Code, whose Markdown stays Markdown) and the full
// grammar, which falls back to Markdown for everything else (TextMate bundles, e.g. in JetBrains IDEs).
func textMate(cfg *config.Config, stamp string) ([]byte, []byte, error) {
	repo, err := repository(cfg)
	if err != nil {
		return nil, nil, err
	}

	inj, err := encode(grammar{
		Comment:           stamp,
		ScopeName:         injectionScope,
		InjectionSelector: injectionExclude,
		Patterns:          blocks,
		Repository:        repo,
	})
	if err != nil {
		return nil, nil, err
	}

	fl, err := encode(grammar{
		Comment:    stamp,
		Name:       "Canned Schedule",
		ScopeName:  fullScope,
		Patterns:   append(append([]rule{}, blocks...), rule{Include: markdownScope}),
		Repository: repo,
	})

	return inj, fl, err
}

// encode writes JSON with two-space indentation and without HTML escaping, so regexes stay readable.
func encode(v any) ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("editor kit: %w", err)
	}

	return buf.Bytes(), nil
}
