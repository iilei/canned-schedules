// Package schedule turns a schedule document into the canonical weekly output.
//
// Evaluate runs the stages in order: parse (internal/document), META validation, state and base resolution, range
// expressions (internal/expr) and painting.
package schedule

import (
	"regexp"
	"strings"

	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/diag"
	"github.com/iilei/canned-schedules/internal/document"
	"github.com/iilei/canned-schedules/internal/expr"
	"github.com/iilei/canned-schedules/schema"
)

// SchemaVersion is the schema version built into the binary (schema.Version). It applies when a document doesn't
// declare one.
const SchemaVersion = schema.Version

// DefaultSampleInterval is the --sample-interval used when none is given. On this grid an end one minute early (23:59)
// is an error, and a preview in its default buckets is exact.
const DefaultSampleInterval = 15

// Options are the command-line settings that affect evaluation.
type Options struct {
	// AlertPattern is --error-unless-alert-pattern (see document.Options).
	AlertPattern *regexp.Regexp
	// Base is the --base state; empty when not given.
	Base string
	// SampleInterval is --sample-interval in minutes; every time must be a multiple of it.
	SampleInterval int
	// RequireBase is --require-base.
	RequireBase bool
}

// Output is the canonical output of a schedule document. Field order is the JSON key order people read.
type Output struct {
	SchemaVersion string            `json:"schema-version"`
	Name          string            `json:"name"`
	Summary       string            `json:"summary,omitempty"`
	Annotations   map[string]string `json:"annotations"`
	Constraints   Constraints       `json:"constraints"`
	Base          string            `json:"base"`
	Week          Week              `json:"week"`
	Transitions   []Transition      `json:"transitions"`
	// Occurrences is absent only from outputs stored before the field existed.
	Occurrences []Occurrence `json:"occurrences,omitzero"`
	Warnings    []Warning    `json:"warnings"`
}

// Constraints are the rules the document was checked against: what the configuration and the flags allowed its author
// to write. They hold effective values only, so the same rules give the same output however they were set.
type Constraints struct { //nolint:govet // fieldalignment: field order is the JSON key order people read.
	// States lists the state ids in configuration order.
	States []string `json:"states"`
	// SampleInterval is the grid in minutes every time sits on.
	SampleInterval int `json:"sample-interval"`
	// RequireBase says whether the document must contain a BASE block.
	RequireBase bool `json:"require-base"`
	// DefaultBase is the state used without a BASE block; nil when the block is required.
	DefaultBase *string `json:"default-base"`
	// AlertPattern is what other alerts must match, as given; nil when any alert is allowed.
	AlertPattern *string `json:"alert-pattern"`
}

// Warning is a non-fatal diagnostic carried in the canonical output. It names no file, so the output depends only on
// the document and the flags, not on where the file lives.
type Warning struct { //nolint:govet // fieldalignment: field order is the JSON key order people read.
	Code    string        `json:"code"`
	Line    int           `json:"line,omitempty"`
	Column  int           `json:"column,omitempty"`
	Message string        `json:"message"`
	Example string        `json:"example,omitempty"`
	Excerpt *diag.Excerpt `json:"excerpt,omitempty"`
}

// Week lists the runs of each day, Monday first. Field order defines the JSON key order.
type Week struct {
	MON []Run `json:"MON"`
	TUE []Run `json:"TUE"`
	WED []Run `json:"WED"`
	THU []Run `json:"THU"`
	FRI []Run `json:"FRI"`
	SAT []Run `json:"SAT"`
	SUN []Run `json:"SUN"`
}

// Run is a half-open [Start, End) stretch of one day with a single state. End "00:00" means the end of the day.
type Run struct {
	Start string `json:"start"`
	End   string `json:"end"`
	State string `json:"state"`
}

// stateRange is one parsed range item together with the state it paints, its position and its STATE block's lines.
type stateRange struct {
	state config.State
	expr.Range
	block Lines
	pos   diag.Pos
}

// evaluation is what Evaluate and Explain share: the parsed document, its ranges in source order and the base.
type evaluation struct {
	doc    *document.Document
	meta   meta
	base   config.State
	ranges []stateRange
}

// Warnings converts the warnings among diags, sorted by position (those without a position first).
func Warnings(src []byte, diags diag.List) []Warning {
	sorted := append(diag.List(nil), diags...)
	sorted.Sort()

	lines := diag.SourceLines(src)
	out := []Warning{}

	for _, d := range sorted {
		if d.Severity != diag.Warn {
			continue
		}

		w := Warning{Code: d.Code, Message: diag.Sanitize(d.Message), Example: diag.Sanitize(d.Example)}
		if d.Pos != (diag.Pos{}) {
			w.Line, w.Column = d.Pos.Line, d.Pos.Col
			w.Excerpt = diag.MakeExcerpt(lines, d.Pos)
		}

		out = append(out, w)
	}

	return out
}

// Evaluate parses src and paints the week. The output is nil when there are errors.
func Evaluate(src []byte, cfg *config.Config, opts Options) (*Output, diag.List) {
	ev, diags := evaluate(src, cfg, opts)
	if ev == nil {
		return nil, diags
	}

	week := paint(ev.base, ev.ranges)
	out := &Output{
		SchemaVersion: ev.meta.schemaVersion,
		Name:          ev.doc.Name.Value,
		Summary:       ev.meta.summary,
		Annotations:   ev.meta.annotations,
		Constraints:   constraints(cfg, opts),
		Base:          ev.base.ID,
		Week:          weekRuns(week),
		Transitions:   transitions(week),
		Occurrences:   occurrences(week),
		Warnings:      Warnings(src, diags),
	}

	if err := out.Finish(); err != nil {
		return nil, append(diags, diag.Errorf(diag.Pos{}, diag.CodeOutputSchema,
			"internal error, please report it: the output fails its own schema: %v", err))
	}

	return out, diags
}

// constraints reports the rules of this run.
func constraints(cfg *config.Config, opts Options) Constraints {
	c := Constraints{
		States:         make([]string, 0, len(cfg.States)),
		SampleInterval: opts.SampleInterval,
		RequireBase:    opts.RequireBase,
	}

	for _, s := range cfg.States {
		c.States = append(c.States, s.ID)
	}

	if !opts.RequireBase {
		id := cfg.States[0].ID
		if t, ok := cfg.State(opts.Base); ok {
			id = t.ID
		}

		c.DefaultBase = &id
	}

	if opts.AlertPattern != nil {
		// The CLI and the library anchor the pattern as ^(?:…)$; the output shows it as given.
		s := strings.TrimSuffix(strings.TrimPrefix(opts.AlertPattern.String(), "^(?:"), ")$")
		c.AlertPattern = &s
	}

	return c
}

// evaluate parses src and resolves META, the ranges and the base. It returns nil when there are errors.
func evaluate(src []byte, cfg *config.Config, opts Options) (*evaluation, diag.List) {
	doc, diags := document.Parse(src, document.Options{AlertPattern: opts.AlertPattern})
	if diags.HasErrors() {
		return nil, diags
	}

	m, metaDiags := decodeMeta(doc.Meta)
	diags = append(diags, metaDiags...)

	ranges, stateDiags := resolveStates(doc, cfg, opts.SampleInterval)
	diags = append(diags, stateDiags...)

	base, baseDiags := resolveBase(doc, cfg, opts)
	diags = append(diags, baseDiags...)

	diags.Sort()

	if diags.HasErrors() {
		return nil, diags
	}

	return &evaluation{doc: doc, meta: m, ranges: ranges, base: base}, diags
}

// resolveStates maps every STATE block to its config state and parses its range items, in source order.
func resolveStates(doc *document.Document, cfg *config.Config, sampleInterval int) ([]stateRange, diag.List) {
	var (
		ranges []stateRange
		diags  diag.List
	)

	for i := range doc.States {
		d := &doc.States[i]
		block := blockLines(d)

		t, ok := cfg.State(d.Title.Value)
		if !ok {
			diags = append(diags, unknownState(cfg, d.Title))
		}

		for _, item := range d.Items {
			r, rangeDiags := expr.Parse(item, sampleInterval)
			diags = append(diags, rangeDiags...)

			if ok && !rangeDiags.HasErrors() {
				ranges = append(ranges, stateRange{state: t, Range: r, block: block, pos: item.Pos})
			}
		}
	}

	return ranges, diags
}

// resolveBase picks the base state: the document's BASE, then --base, then the first configured state.
func resolveBase(doc *document.Document, cfg *config.Config, opts Options) (config.State, diag.List) {
	switch {
	case doc.Base != nil:
		t, ok := cfg.State(doc.Base.Title.Value)
		if !ok {
			return config.State{}, diag.List{unknownState(cfg, doc.Base.Title)}
		}

		return t, nil
	case opts.RequireBase:
		return config.State{}, diag.List{diag.Errorf(diag.Pos{}, diag.CodeMissingBase,
			"--require-base true: the document needs a BASE block").WithExample("> [!SCHEDULE-BASE] Minimum")}
	case opts.Base != "":
		t, _ := cfg.State(opts.Base) // Validated by the CLI.

		return t, nil
	default:
		return cfg.States[0], nil
	}
}

func unknownState(cfg *config.Config, title document.Text) diag.Diagnostic {
	ids := make([]string, 0, len(cfg.States))
	for _, t := range cfg.States {
		ids = append(ids, t.ID)
	}

	return diag.Errorf(title.Pos, diag.CodeUnknownState, "unknown state %q; configured states: %s",
		title.Value, strings.Join(ids, ", "))
}
