package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iilei/canned-schedules/internal/cli"
)

// syncBuffer is a bytes.Buffer the watcher writes to while the test reads it.
type syncBuffer struct {
	b  bytes.Buffer
	mu sync.Mutex
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.b.String()
}

// waitFor polls cond for up to five seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestWatch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "s.md")
	jsonFile := filepath.Join(dir, "s.json")

	valid, err := os.ReadFile(basic)
	if err != nil {
		t.Fatal(err)
	}

	// No file yet: the watcher waits for it.
	w, diags := cli.ParseWatch([]string{"--poll-interval-ms", "5", "--json-output-file", jsonFile, file})
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	var out syncBuffer

	clock := time.Date(2026, 12, 12, 9, 15, 0, 0, time.UTC)
	wt := &watcher{opts: &w.Check, file: file, out: &out, now: func() time.Time { return clock }}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan int)

	go func() { done <- wt.run(ctx, 5*time.Millisecond) }()

	frames := func() int { return strings.Count(out.String(), " · 09:15:00 · ") }

	waitFor(t, "a frame for the missing file", func() bool { return strings.Contains(out.String(), "waiting for it") })

	if err := os.WriteFile(file, valid, 0o600); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the week", func() bool { return strings.Contains(out.String(), "· valid\n") })

	if !strings.Contains(out.String(), "\nMON ") {
		t.Errorf("no week in %q", out.String())
	}

	before, err := os.ReadFile(jsonFile)
	if err != nil {
		t.Fatalf("the JSON wasn't written: %v", err)
	}

	// Unchanged content draws nothing new, however often the file is read.
	n := frames()

	time.Sleep(50 * time.Millisecond)

	if frames() != n {
		t.Errorf("redrew an unchanged file: %d frames, then %d", n, frames())
	}

	broken := bytes.Replace(valid, []byte("MON-FRI"), []byte("MON-FRI,SAAT"), 1)
	if bytes.Equal(broken, valid) {
		t.Fatal("the fixture has no MON-FRI to break")
	}

	if err := os.WriteFile(file, broken, 0o600); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the diagnostics", func() bool {
		return strings.Contains(out.String(), "1 error, outputs from 09:15:00 kept")
	})

	if !strings.Contains(out.String(), "error[invalid-weekday]") {
		t.Errorf("no diagnostic in %q", out.String())
	}

	// Like a check, a broken schedule leaves the outputs of the last valid one alone.
	if after, err := os.ReadFile(jsonFile); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the JSON changed while the schedule was broken (%v)", err)
	}

	cancel()

	if code := <-done; code != exitOK {
		t.Errorf("exit %d after the context ended", code)
	}
}

func TestWatchTerminal(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	w, diags := cli.ParseWatch([]string{basic})
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	wt := &watcher{opts: &w.Check, file: basic, out: &out, tty: true, now: time.Now}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if code := wt.run(ctx, time.Millisecond); code != exitOK {
		t.Fatalf("exit %d", code)
	}

	s := out.String()

	// One frame drawn in place on the alternate screen, and the terminal given back.
	if !strings.HasPrefix(s, altScreenOn+home) || !strings.HasSuffix(s, clearBelow+altScreenOff) {
		t.Errorf("not drawn in place: %q", s)
	}

	for line := range strings.Lines(strings.TrimSuffix(strings.TrimPrefix(s, altScreenOn+home), clearBelow+altScreenOff)) {
		if !strings.HasSuffix(line, clearLine+"\n") {
			t.Errorf("a line doesn't clear what a longer one left: %q", line)
		}
	}
}

func TestWatchErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, want string
		args       []string
		code       int
	}{
		{name: "no file", args: []string{"watch"}, code: exitUsage, want: "e.g. canned-schedules watch"},
		{name: "two files", args: []string{"watch", basic, basic}, code: exitUsage, want: "expected one input file"},
		{
			name: "interval too short", args: []string{"watch", "--poll-interval-ms", "0", basic}, code: exitInvalid,
			want: "--poll-interval-ms 0: give milliseconds from 1 to 1000",
		},
		{
			name: "interval too long", args: []string{"watch", "--poll-interval-ms", "1001", basic}, code: exitInvalid,
			want: "--poll-interval-ms 1001",
		},
		{
			name: "--output", args: []string{"watch", "--output", "ascii", basic}, code: exitInvalid,
			want: "--output: watch shows the week",
		},
		{
			name: "an error report file", args: []string{"watch", "--error-output-file", "r.txt", basic},
			code: exitInvalid, want: "--error-output-file: watch shows",
		},
		{
			name: "a broken config", args: []string{"watch", "--set-config-at", "states", "--set-config-value", "[]", basic},
			code: exitInvalid, want: "error[config-schema]",
		},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(tc.args, &stdout, &stderr); code != tc.code || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%s: exit %d, stderr %q; want %d and %q", tc.name, code, stderr.String(), tc.code, tc.want)
		}

		if stdout.Len() > 0 {
			t.Errorf("%s: drew before the command line was checked: %s", tc.name, stdout.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"watch", "--help"}, &stdout, &stderr); code != exitOK ||
		!strings.Contains(stdout.String(), "Usage: canned-schedules watch [flags] schedule.md") {
		t.Errorf("--help: exit %d, %q", code, stdout.String())
	}

	// --poll-interval-ms belongs to watch only.
	stderr.Reset()

	if code := run([]string{"--poll-interval-ms", "5", basic}, &stdout, &stderr); code == exitOK ||
		!strings.Contains(stderr.String(), "flag provided but not defined: -poll-interval-ms") {
		t.Errorf("a check took --poll-interval-ms: exit %d, %q", code, stderr.String())
	}
}
