package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/iilei/canned-schedules/internal/diag"
)

// WatchCommand is the subcommand that redraws a schedule's week on every save.
const WatchCommand = "watch"

// Poll intervals of the watch subcommand, in milliseconds.
const (
	DefaultPollInterval = 150
	maxPollInterval     = 1000
)

// watchUsage introduces the subcommand in its help.
const watchUsage = `Usage: canned-schedules watch [flags] schedule.md

Shows the schedule's ASCII week and draws it again every time the file changes, until Ctrl+C. When the schedule
has errors, the diagnostics show in place of the week. It takes the same flags as a check, so a catalog passes its
canned-schedules.args unchanged; the output file flags (--json-output-file, --svg-output-file, --text-output-file,
…) write their files on every valid save and leave them alone while the schedule has errors, as a check does. Flags
are read once: restart it after changing them. --output, --verbose and the error report flags are refused, since
the terminal shows the week and the diagnostics. On a terminal it draws in place on the alternate screen, which
gives the terminal back as it was on exit; otherwise each version is printed after the previous one.

  --poll-interval-ms <n>  How often to look at the file, in milliseconds, 1 to 1000 (default 150)
  --highlight-changes     Show the cells that changed since the last valid version in reverse video, for one poll
                          interval; only when drawing in place on a terminal
`

// WatchOptions is the parsed command line of the watch subcommand.
type WatchOptions struct {
	// Check is the rest: the same flags as a check, and the schedule file in Check.Args.
	Check Options
	// PollInterval is --poll-interval-ms: how often the file is read, in milliseconds.
	PollInterval int
	// HighlightChanges is --highlight-changes: changed cells show in reverse video for one poll interval.
	HighlightChanges bool
}

// ParseWatch parses the arguments after the subcommand with the check's flag set plus --poll-interval-ms and
// --highlight-changes. The file
// is left in Check.Args for the caller, like Parse does. The preview is always the ASCII week, so Check.Preview.Output
// is set to ascii (and a preview-approximate warning applies as for --output ascii).
func ParseWatch(args []string) (WatchOptions, diag.List) {
	var w WatchOptions

	opts, diags := parse(args, func(fs *flag.FlagSet) {
		fs.IntVar(&w.PollInterval, "poll-interval-ms", DefaultPollInterval, "How often to look at the file")
		fs.BoolVar(&w.HighlightChanges, "highlight-changes", false, "Show changed cells in reverse video")
	})
	w.Check = opts

	if opts.Help || opts.Version {
		return w, diags
	}

	if n := w.PollInterval; n < 1 || n > maxPollInterval {
		diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
			"--poll-interval-ms %d: give milliseconds from 1 to %d", n, maxPollInterval))
	}

	o := opts
	for _, f := range []struct {
		name string
		set  bool
	}{
		{flagOutput, o.Preview.Output != OutputJSON},
		{"--verbose", o.Trace.Verbose},
		{"--error-output-file", o.Report.File != ""},
		{"--error-output-format", o.Report.Format != ""},
		{"--error-report-template", o.Report.Template != ""},
	} {
		if f.set {
			diags = append(diags, diag.Errorf(diag.Pos{}, diag.CodeInvalidFlag,
				"%s: watch shows the week and the diagnostics in the terminal", f.name))
		}
	}

	w.Check.Preview.Output = OutputASCII

	return w, diags
}

// WatchHelp prints the subcommand's help, followed by a pointer to the flags it shares with a check.
func WatchHelp(w io.Writer) error {
	if _, err := fmt.Fprint(w, watchUsage+"\n"); err != nil {
		return err
	}

	_, err := fmt.Fprintln(w, "Flags shared with a check: see canned-schedules --help.")

	return err
}
