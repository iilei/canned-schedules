package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/iilei/canned-schedules/internal/diag"
)

// EditorKitCommand is the subcommand that writes the editor kit.
const EditorKitCommand = "editor-kit"

// editorKitUsage introduces the subcommand in its help.
const editorKitUsage = `Usage: canned-schedules editor-kit --output-dir <dir> [flags]

Writes editor support for this config into <dir>: a nano syntax file, a VS Code extension (.vsix, and unpacked
under vscode/), a TextMate bundle (textmate/, e.g. for JetBrains IDEs) and a README on loading them. Directives,
weekdays and META keys come from the tool itself, the states and their colours from the config, so pass the same
flags as for checks (a catalog's canned-schedules.args): --set-config-at/--set-config-value shape the kit, the other
evaluation flags are accepted and have no effect. Output flags of a check are refused. Every file is written
atomically; files the kit doesn't contain are left alone.

  --output-dir <dir>  Where the kit's files go (created when missing)
`

// EditorKitOptions is the parsed command line of the editor-kit subcommand.
type EditorKitOptions struct {
	// OutputDir is --output-dir: where the kit's files go.
	OutputDir string
	// Check is the rest: the same flags as a check, so a catalog passes its canned-schedules.args unchanged. Only the
	// config (--set-config-at, --set-config-value) shapes the kit.
	Check Options
}

// ParseEditorKit parses the arguments after the subcommand. The check flags are parsed by the same flag set as a
// check; output flags and file arguments are refused, since the kit is the only output.
func ParseEditorKit(args []string) (EditorKitOptions, diag.List) {
	var (
		ek EditorKitOptions
		p  pending
	)

	fs := newFlagSet(&ek.Check, &p)
	fs.StringVar(&ek.OutputDir, "output-dir", "", "Where the kit's files go")

	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		ek.Check.Help = true

		return ek, nil
	} else if err != nil {
		return ek, diag.List{diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag, "%v", err)}
	}

	if ek.Check.Help || ek.Check.Version {
		return ek, nil
	}

	var diags diag.List

	if rest := fs.Args(); len(rest) > 0 {
		d := diag.Errorf(diag.Pos{}, diag.CodeInvalidArgs, "editor-kit reads no schedule file, got %q", rest[0])
		d.Example = "canned-schedules editor-kit --output-dir .editor-support"
		diags = append(diags, d)
	}

	if ek.OutputDir == "" {
		d := diag.Errorf(diag.Pos{}, diag.CodeInvalidArgs, "editor-kit needs --output-dir")
		d.Example = "canned-schedules editor-kit --output-dir .editor-support"
		diags = append(diags, d)
	}

	if len(p.at) != len(p.values) {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"%d --set-config-at but %d --set-config-value: they must come in pairs", len(p.at), len(p.values)))
	} else {
		ek.Check.Overrides = pairs(p)
	}

	diags = append(diags, asciiSymbols(&ek.Check, p.symbols)...)

	o := ek.Check
	for _, f := range []struct {
		name string
		set  bool
	}{
		{flagOutput, o.Preview.Output != OutputJSON},
		{"--json-output-file", o.Preview.JSONFile != ""},
		{"--svg-output-file", o.Preview.SVGFile != ""},
		{"--ascii-output-file", o.Preview.ASCIIFile != ""},
		{"--text-output-file", o.Preview.TextFile != ""},
		{"--myst-output-file", o.Sphinx.MySTFile != ""},
		{"--sphinx-kit-output-file", o.Sphinx.KitFile != ""},
		{"--trace-output-file", o.Trace.File != ""},
		{"--error-output-file", o.Report.File != ""},
		{"--verbose", o.Trace.Verbose},
	} {
		if f.set {
			diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
				"%s: editor-kit writes only the kit (into --output-dir)", f.name))
		}
	}

	return ek, diags
}

// EditorKitHelp prints the subcommand's help, followed by the flags it shares with a check.
func EditorKitHelp(w io.Writer) error {
	if _, err := fmt.Fprint(w, editorKitUsage+"\n"); err != nil {
		return err
	}

	_, err := fmt.Fprintln(w, "Flags shared with a check (see canned-schedules --help): --set-config-at, "+
		"--set-config-value,\n--ascii-symbols, --sample-interval, --require-base, --base, --error-unless-alert-pattern.")

	return err
}
