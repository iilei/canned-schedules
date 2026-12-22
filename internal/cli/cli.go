// Package cli parses command-line arguments and runs the pipeline on one document.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"strconv"

	"github.com/iilei/canned-schedules/internal/canonical"
	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/diag"
	"github.com/iilei/canned-schedules/internal/myst"
	"github.com/iilei/canned-schedules/internal/render"
	"github.com/iilei/canned-schedules/internal/report"
	"github.com/iilei/canned-schedules/internal/schedule"
)

const minutesPerHour = 60

var errNotBool = errors.New(`want "true" or "false"`)

// Options is the parsed command line.
type Options struct {
	Sphinx    SphinxOptions
	Trace     TraceOptions
	Preview   PreviewOptions
	Report    ReportOptions
	Overrides []config.Override
	Args      []string
	Schedule  schedule.Options
	// Help is --help (also -h): print the help and exit.
	Help bool
	// Version is --version: print the version and exit.
	Version bool
}

// pending holds flag values that Parse turns into options after parsing.
type pending struct {
	symbols string
	at      []string
	values  []string
}

// SphinxOptions configure the Sphinx outputs.
type SphinxOptions struct {
	// MySTFile is --myst-output-file: the schedule as MyST.
	MySTFile string
	// KitFile is --sphinx-kit-output-file: the Sphinx kit zip.
	KitFile string
}

// TraceOptions configure the paint trace, a debugging aid outside the stability promise.
type TraceOptions struct {
	// File is --trace-output-file: the trace as JSON.
	File string
	// Verbose is --verbose: one line per trace entry on stderr.
	Verbose bool
}

// ReportOptions configure the error report.
type ReportOptions struct {
	// File is --error-output-file; empty means stderr.
	File string
	// Format is --error-output-format: txt (default) or json.
	Format string
	// Template is --error-report-template: empty or markdown-gfm. Mutually exclusive with Format.
	Template string
}

// Week is what the ASCII preview shows of a valid schedule, for comparing two versions (ASCIIChanges): the title and
// the bucketed week.
type Week struct {
	title string
	cells render.Preview
}

// newFlagSet registers every flag. The usage strings are the reference text: --help and the README's flag table are
// generated from them (FlagDocs), so they are written as sentences, with Markdown code spans.
func newFlagSet(opts *Options, p *pending) *flag.FlagSet {
	fs := flag.NewFlagSet("canned-schedules", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	fs.IntVar(&opts.Schedule.SampleInterval, "sample-interval", schedule.DefaultSampleInterval,
		"Every time must be a multiple of it, in minutes; must divide 60 (e.g. `5`, or `1` for any minute)")
	fs.Func("require-base", "`true`: the document must contain a BASE block; can't be combined with `--base`",
		func(s string) error {
			v, err := parseBool(s)
			opts.Schedule.RequireBase = v

			return err
		})
	fs.StringVar(&opts.Schedule.Base, "base", "", "Base state when the document has no BASE block")
	fs.Func("error-unless-alert-pattern", "Every alert other than a schedule directive must match (whole type, Go "+
		"syntax, `(?i)` for any case)", func(s string) error {
		re, err := regexp.Compile(`^(?:` + s + `)$`)
		opts.Schedule.AlertPattern = re

		// The syntax error alone: the full error quotes the anchored expression in backticks.
		if se := (*syntax.Error)(nil); errors.As(err, &se) {
			return errors.New(string(se.Code))
		}

		return err
	})
	fs.Func("set-config-at", "Config path to replace, e.g. `representation.styles.states[0]` (repeatable)",
		func(s string) error {
			p.at = append(p.at, s)

			return nil
		})
	fs.Func("set-config-value", "JSON value for the matching `--set-config-at` (repeatable)", func(s string) error {
		p.values = append(p.values, s)

		return nil
	})
	fs.StringVar(&p.symbols, "ascii-symbols", "", "Symbols in the ASCII preview: `ascii`, `braille` or `styles` "+
		"(shorthand for `--set-config-at representation.ascii.symbols`)")
	registerPreviewFlags(fs, &opts.Preview)
	fs.StringVar(&opts.Sphinx.MySTFile, "myst-output-file", "",
		"Write the schedule as MyST for Sphinx (only when the document has no errors)")
	fs.StringVar(&opts.Sphinx.KitFile, "sphinx-kit-output-file", "",
		"Write the Sphinx kit zip (only when the document has no errors)")
	fs.StringVar(&opts.Trace.File, "trace-output-file", "", "Write the paint trace as JSON: what each range covers, "+
		"where it shows and where later ranges paint over it; a debugging aid, its shape may change in any release "+
		"(only when the document has no errors)")
	fs.BoolVar(&opts.Trace.Verbose, "verbose", false, "Print the paint trace to stderr, one `file:line:col` line per "+
		"range and one for the base (only when the document has no errors)")
	fs.StringVar(&opts.Report.File, "error-output-file", "",
		"Write the error report to this file (always, even when empty)")
	fs.StringVar(&opts.Report.Format, "error-output-format", "", "Error report format: `txt` or `json`")
	fs.StringVar(&opts.Report.Template, "error-report-template", "",
		"Render the error report with the built-in `markdown-gfm` template instead")
	fs.BoolVar(&opts.Help, "help", false, "Print this help and exit")
	fs.BoolVar(&opts.Version, "version", false, "Print the version and exit")

	return fs
}

// Parse parses args (without the program name). Unknown or malformed flags become invalid-flag errors. -h and --help
// set Help, --version sets Version.
func Parse(args []string) (Options, diag.List) { return parse(args, nil) }

// parse is Parse with extra flags registered on the same flag set (a subcommand's own flags).
func parse(args []string, extra func(*flag.FlagSet)) (Options, diag.List) {
	var (
		opts Options
		p    pending
	)

	fs := newFlagSet(&opts, &p)
	if extra != nil {
		extra(fs)
	}

	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		opts.Help = true // -h, which isn't registered: the flag package reports it as a help request.

		return opts, nil
	} else if err != nil {
		return opts, diag.List{diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag, "%v", err)}
	}

	opts.Args = fs.Args()

	var diags diag.List

	if len(p.at) != len(p.values) {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"%d --set-config-at but %d --set-config-value: they must come in pairs", len(p.at), len(p.values)))
	} else {
		opts.Overrides = pairs(p)
	}

	diags = append(diags, asciiSymbols(&opts, p.symbols)...)

	if g := opts.Schedule.SampleInterval; g < 1 || minutesPerHour%g != 0 {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--sample-interval %d: must divide 60 (1, 2, 3, 4, 5, 6, 10, 12, 15, 20, 30, 60)", g))
	}

	diags = append(diags, reportFlags(opts.Report)...)
	diags = append(diags, checkPreviewFlags(&opts.Preview)...)

	if opts.Schedule.RequireBase && opts.Schedule.Base != "" {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--base can't be combined with --require-base true"))
	}

	return opts, diags
}

// pairs matches the n-th --set-config-at with the n-th --set-config-value; the counts are checked by the caller.
func pairs(p pending) []config.Override {
	var out []config.Override
	for i := range p.at {
		out = append(out, config.Override{Path: p.at[i], Value: p.values[i]})
	}

	return out
}

// Run evaluates one document with parsed options. It returns the output (nil on errors) and all diagnostics.
func Run(opts *Options, src []byte) (*schedule.Output, diag.List) {
	preview := 0
	if opts.Preview.Requested() {
		preview = opts.Preview.Downsample
	}

	return Evaluate(opts.Overrides, opts.Schedule, preview, src)
}

// Evaluate is Run without the command line, shared with the library: preview is the bucket size of a planned
// preview in minutes (it adds the preview-approximate warning when buckets mix states), 0 when none is planned.
func Evaluate(overrides []config.Override, so schedule.Options, preview int, src []byte) (*schedule.Output, diag.List) {
	cfg, diags := config.Load(overrides)
	if cfg == nil {
		return nil, diags
	}

	if b := so.Base; b != "" {
		if _, ok := cfg.State(b); !ok {
			return nil, append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag, "--base %q: no such state", b))
		}
	}

	out, evalDiags := schedule.Evaluate(src, cfg, so)
	diags = append(diags, evalDiags...)

	if out == nil {
		return nil, diags
	}

	if preview > 0 {
		if p := render.Downsample(out, cfg, preview); p.Mixed > 0 {
			diags = append(diags, diag.Warnf(diag.Pos{}, diag.CodePreviewApproximate,
				"the preview uses %d-minute buckets: %d of them mix states and show the one covering most of the "+
					"bucket (the JSON stays exact; see --preview-downsample)", p.Size, p.Mixed))
		}
	}

	// The output also carries the config and preview warnings, which Evaluate doesn't see.
	out.Warnings = schedule.Warnings(src, diags)
	if err := out.Finish(); err != nil {
		return nil, append(diags, diag.Errorf(diag.Pos{}, diag.CodeOutputSchema,
			"internal error, please report it: the output fails its own schema: %v", err))
	}

	return out, diags
}

// JSON encodes the canonical output exactly as the CLI prints and writes it (--json-output-file).
func JSON(out *schedule.Output) ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false) // Excerpts start with ">"; this JSON is not embedded in HTML.

	if err := enc.Encode(out); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// SVG renders the SVG preview of a successfully evaluated document with the same config overrides. With
// --svg-embed-source it carries the canonical form of src and the generator (the tool and version).
func SVG(opts *Options, out *schedule.Output, src []byte, generator string) ([]byte, error) {
	cfg, err := previewConfig(opts)
	if err != nil {
		return nil, err
	}

	var source *render.Source

	if opts.Preview.SVGEmbedSource {
		c, err := canonical.Render(src, cfg)
		if err != nil {
			return nil, err
		}

		source = &render.Source{Text: c, Generator: generator}
	}

	return render.SVG(out, cfg, opts.Preview.Downsample, svgOptions(opts, source))
}

// svgOptions collects the SVG settings of opts; Highlights uses them too, so its boxes match the SVG.
func svgOptions(opts *Options, source *render.Source) render.SVGOptions {
	return render.SVGOptions{
		Source: source, Theme: opts.Preview.SVGTheme, Annotations: opts.Preview.SVGAnnotations,
		WeekOnly: opts.Preview.SVGWeekOnly,
	}
}

// Canonical writes the canonical form of a successfully evaluated document.
func Canonical(opts *Options, src []byte) ([]byte, error) {
	cfg, err := previewConfig(opts)
	if err != nil {
		return nil, err
	}

	c, err := canonical.Render(src, cfg)

	return []byte(c), err
}

// Text writes the text form: the schedule in canonical form with the ASCII preview (ANSI colours when color is true).
func Text(opts *Options, out *schedule.Output, src []byte, color bool) ([]byte, error) {
	c, err := Canonical(opts, src)
	if err != nil {
		return nil, err
	}

	preview, err := ASCII(opts, out, color)
	if err != nil {
		return nil, err
	}

	return []byte(canonical.Text(string(c), preview)), nil
}

// ASCII renders the ASCII preview, with ANSI colours when color is true.
func ASCII(opts *Options, out *schedule.Output, color bool) ([]byte, error) {
	cfg, err := previewConfig(opts)
	if err != nil {
		return nil, err
	}

	return render.ASCII(out, cfg, opts.Preview.Downsample, color)
}

// ASCIIChanges renders the ASCII preview with what differs from prev (cells, the title) drawn in reverse video, and
// returns the week for the next comparison. The preview is nil when nothing changed (or prev is nil): draw the plain
// one.
func ASCIIChanges(opts *Options, out *schedule.Output, color bool, prev *Week) ([]byte, Week, error) {
	cfg, err := previewConfig(opts)
	if err != nil {
		return nil, Week{}, err
	}

	week := Week{title: render.ASCIITitle(out), cells: render.Downsample(out, cfg, opts.Preview.Downsample)}
	if prev == nil {
		return nil, week, nil
	}

	marks := render.Marks{Cells: render.Changed(prev.cells, week.cells), Title: prev.title != week.title}
	if marks.Cells == nil && !marks.Title {
		return nil, week, nil
	}

	marked, err := render.ASCIIMarked(out, cfg, week.cells, color, marks)

	return marked, week, err
}

// MyST renders the schedule of a successfully evaluated document as MyST.
func MyST(opts *Options, src []byte) ([]byte, error) {
	cfg, err := previewConfig(opts)
	if err != nil {
		return nil, err
	}

	out, err := myst.Render(src, cfg)

	return []byte(out), err
}

// Config loads the config with the overrides in opts, for outputs built outside this package (the Sphinx kit, which
// the CLI binary and the page build themselves, so the library never links the kit and its fonts).
func Config(opts *Options) (*config.Config, error) { return previewConfig(opts) }

// previewConfig reloads the config; Run already validated it, so this can't fail for a document that evaluated.
func previewConfig(opts *Options) (*config.Config, error) {
	cfg, diags := config.Load(opts.Overrides)
	if cfg == nil {
		return nil, fmt.Errorf("config: %v", diags)
	}

	return cfg, nil
}

func reportFlags(r ReportOptions) diag.List {
	var diags diag.List

	switch r.Format {
	case "", report.FormatTXT, report.FormatJSON:
	default:
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--error-output-format %q: use txt or json", r.Format))
	}

	switch r.Template {
	case "", report.TemplateMarkdownGFM:
	default:
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--error-report-template %q: the only built-in template is markdown-gfm; for other layouts use "+
				"--error-output-format json and your own tooling, such as gomplate", r.Template))
	}

	if r.Format != "" && r.Template != "" {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--error-output-format and --error-report-template can't be combined"))
	}

	return diags
}

// parseBool accepts exactly "true" or "false"; strconv.ParseBool would also take "1", "t", "TRUE" and so on.
func parseBool(s string) (bool, error) {
	switch s {
	case strconv.FormatBool(true):
		return true, nil
	case strconv.FormatBool(false):
		return false, nil
	default:
		return false, errNotBool
	}
}
