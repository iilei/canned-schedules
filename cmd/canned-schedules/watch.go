package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/iilei/canned-schedules/internal/cli"
	"github.com/iilei/canned-schedules/internal/config"
	"github.com/iilei/canned-schedules/internal/diag"
	"github.com/iilei/canned-schedules/internal/report"
)

// watchExample is the example attached to the watch subcommand's usage errors.
const watchExample = "canned-schedules watch [flags] schedule.md"

// Terminal control sequences for drawing in place.
const (
	altScreenOn  = "\x1b[?1049h\x1b[?25l" // alternate screen, cursor hidden
	altScreenOff = "\x1b[?25h\x1b[?1049l" // cursor shown, back to the main screen
	home         = "\x1b[H"
	clearLine    = "\x1b[K" // to the end of the line
	clearBelow   = "\x1b[J" // to the end of the screen
	dim          = "\x1b[2m"
	reset        = "\x1b[0m"
)

// watcher reads the file every poll interval and draws a new frame when its content has changed and held still for
// one interval, so a save caught halfway (an editor truncates, then writes) doesn't flash errors.
type watcher struct {
	out       io.Writer
	now       func() time.Time
	opts      *cli.Options
	file      string
	lastValid string // time of the last valid save, when outputs were written
	tty       bool
	color     bool
}

// runWatch shows the schedule's week and draws it again whenever the file changes (canned-schedules watch), until
// Ctrl+C or SIGTERM. Problems with the command line go to stderr as a txt report before anything is drawn.
func runWatch(args []string, stdout, stderr io.Writer) int {
	w, diags := cli.ParseWatch(args)

	switch {
	case w.Check.Help:
		if err := cli.WatchHelp(stdout); err != nil {
			return exitInvalid
		}

		return exitOK
	case w.Check.Version && !diags.HasErrors():
		s := buildStamp()
		fmt.Fprintf(stdout, "canned-schedules %s (%s, %s)\n", s.version, s.commit, s.date)

		return exitOK
	}

	file, d := inputFile(w.Check.Args)
	if d != nil {
		d.Example = watchExample
		diags = append(diags, *d)
	}

	// A broken config would show the same error on every save: refuse it up front.
	if !diags.HasErrors() {
		if _, more := config.Load(w.Check.Overrides); more.HasErrors() {
			diags = append(diags, more...)
		}
	}

	if diags.HasErrors() {
		var buf bytes.Buffer
		if err := report.Render(&buf, report.Build("", nil, diags), "", ""); err == nil {
			_, _ = stderr.Write(buf.Bytes())
		}

		if slices.ContainsFunc(diags, usageProblem) {
			return exitUsage
		}

		return exitInvalid
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	wt := &watcher{
		opts:  &w.Check,
		file:  file,
		out:   stdout,
		tty:   isTerminal(stdout),
		color: colorOn(w.Check.Preview.Color, stdout),
		now:   time.Now,
	}

	return wt.run(ctx, time.Duration(w.PollInterval)*time.Millisecond)
}

// isTerminal reports whether w is a terminal (a character device).
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}

	fi, err := f.Stat()

	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// run polls until ctx ends. It returns exitOK when stopped, exitInvalid when the terminal can't be written.
func (w *watcher) run(ctx context.Context, interval time.Duration) int {
	if w.tty {
		if _, err := io.WriteString(w.out, altScreenOn); err != nil {
			return exitInvalid
		}

		defer func() { _, _ = io.WriteString(w.out, altScreenOff) }()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	var shown, seen string

	drawn := false

	for {
		src, problem := readInput(w.file)

		// The key is what the frame depends on: the content, or the reason there is none.
		key := "=" + string(src)
		if problem != nil {
			key = "!" + problem.Message
		}

		switch {
		case drawn && key == shown:
		case !drawn || key == seen:
			if err := w.draw(src, problem); err != nil {
				return exitInvalid
			}

			shown, drawn = key, true
		}

		seen = key

		select {
		case <-ctx.Done():
			return exitOK
		case <-ticker.C:
		}
	}
}

// draw renders one frame and writes it in one go: on a terminal over the previous frame, otherwise after it.
func (w *watcher) draw(src []byte, problem *diag.Diagnostic) error {
	body := w.frame(src, problem)

	if !w.tty {
		_, err := io.WriteString(w.out, body+"\n")

		return err
	}

	// Each line clears what a longer previous line left behind, and the screen below the frame is cleared.
	var b strings.Builder

	b.WriteString(home)
	b.WriteString(strings.ReplaceAll(strings.TrimSuffix(body, "\n"), "\n", clearLine+"\n"))
	b.WriteString(clearLine + "\n" + clearBelow)

	_, err := io.WriteString(w.out, b.String())

	return err
}

// frame is the week (or the diagnostics) and a status line. The wording is not contract.
func (w *watcher) frame(src []byte, problem *diag.Diagnostic) string {
	var b bytes.Buffer

	stamp := w.now().Format(time.TimeOnly)
	var status string

	switch {
	case problem != nil:
		status = diag.Sanitize(problem.Message) + "; waiting for it"
	default:
		out, diags := cli.Run(w.opts, src)
		status = w.summary(diags)

		if !diags.HasErrors() {
			ascii, err := cli.ASCII(w.opts, out, w.color)
			if err == nil {
				b.Write(ascii)
				err = writeOutputs(w.opts, out, src)
			}

			// Not a diagnostic of the document: an output file that can't be written, or an internal error.
			if err != nil {
				fmt.Fprintf(&b, "\n%s\n", diag.Sanitize(err.Error()))
				status += ", outputs not written"
			} else {
				w.lastValid = stamp
			}
		}

		if len(diags) > 0 {
			if b.Len() > 0 {
				b.WriteString("\n")
			}

			_ = report.Render(&b, report.Build(display(w.file), src, diags), "", "")
		}
	}

	line := diag.Sanitize(display(w.file)) + " · " + stamp + " · " + status
	if w.color {
		line = dim + line + reset
	}

	if b.Len() > 0 && !bytes.HasSuffix(b.Bytes(), []byte("\n")) {
		b.WriteString("\n")
	}

	if b.Len() > 0 {
		b.WriteString("\n")
	}

	b.WriteString(line + "\n")

	return b.String()
}

// summary words the result for the status line.
func (w *watcher) summary(diags diag.List) string {
	errs, warns := 0, 0

	for i := range diags {
		if diags[i].Severity == diag.Error {
			errs++
		} else {
			warns++
		}
	}

	var s string

	switch {
	case errs > 0:
		s = plural(errs, "error")
		if w.writesOutputs() && w.lastValid != "" {
			s += ", outputs from " + w.lastValid + " kept"
		}
	default:
		s = "valid"
	}

	if warns > 0 {
		s += ", " + plural(warns, "warning")
	}

	return s
}

// writesOutputs reports whether any output file flag is set.
func (w *watcher) writesOutputs() bool {
	p, s, t := w.opts.Preview, w.opts.Sphinx, w.opts.Trace

	return p.JSONFile != "" || p.SVGFile != "" || p.ASCIIFile != "" || p.TextFile != "" || s.MySTFile != "" ||
		s.KitFile != "" || t.File != ""
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}
